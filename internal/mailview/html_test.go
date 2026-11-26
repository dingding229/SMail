package mailview

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"

	"smail/internal/store"
)

func TestHTMLSanitizationAndSignedMedia(t *testing.T) {
	now := time.Unix(1800000000, 0)
	signer := NewSigner([32]byte{1})
	view := NewRenderer(signer)
	raw := `<p style="color: red; position: fixed; background-image: url(https://img.example.test/css.png)">正文</p>
	<img src="cid:fixture%40test" onerror="alert(1)"><img src="https://img.example.test/p.png" srcset="https://img.example.test/2.png 2x">
	<a href="javascript:alert(2)">坏链接</a><a href="https://example.test/page">安全链接</a>
	<svg><script>alert(3)</script></svg><style>@import 'https://img.example.test/style.css';</style><base href="https://base.example.test/">
	<meta http-equiv="refresh" content="0;url=https://refresh.example.test/"><iframe src="https://frame.example.test"></iframe><object data="test"></object><form action="https://form.example.test"><button>submit</button></form>`
	parts := []store.Attachment{{ID: "a", ContentID: "fixture@test", ContentType: "image/png", Inline: true}}
	for _, allow := range []bool{false, true} {
		got, remote := view.Render("m", raw, parts, allow, now)
		if !remote || !strings.Contains(got, `<p style="color: red`) || !strings.Contains(got, `rel="noopener noreferrer"`) || !strings.Contains(got, `target="_blank"`) {
			t.Fatalf("正文或图片提示丢失：%s", got)
		}
		for _, bad := range []string{"onerror", "javascript:", "<svg", "<script", "@import", "<base", "http-equiv", "<iframe", "<object", "<form", "position:"} {
			if strings.Contains(got, bad) {
				t.Errorf("未清洗 %q：%s", bad, got)
			}
		}
		if !allow && (strings.Contains(got, "img.example.test") || !strings.Contains(got, "data:image/gif")) {
			t.Fatalf("默认拦截失败：%s", got)
		}
		var cid, proxy, srcset bool
		for _, root := range parseHTML(got) {
			walkHTML(root, func(n *html.Node) {
				src := attr(n, "src")
				if u, err := url.Parse(src); err == nil && strings.HasPrefix(u.Path, "/api/") {
					key := "inline"
					if u.Path == ProxyPath {
						key = "url"
						proxy = true
					} else {
						cid = true
					}
					if !signer.Verify(u.Path, u.Query(), key, now) {
						t.Errorf("生成 URL 签名无效：%s", u.Path)
					}
				}
				if value := attr(n, "srcset"); value != "" {
					srcset = true
					u, err := url.Parse(strings.Fields(value)[0])
					if err != nil || !signer.Verify(u.Path, u.Query(), "url", now) {
						t.Error("没有签名 srcset")
					}
				}
			})
		}
		if !cid || proxy != allow || srcset != allow || strings.Contains(got, "url(") {
			t.Fatalf("图片改写不完整，allow=%v；%s", allow, got)
		}
	}
}

func TestSignerExpiryAndTampering(t *testing.T) {
	now := time.Unix(1800000000, 0)
	signer := NewSigner([32]byte{2})
	u, err := url.Parse(signer.Attachment("mail", "part", now))
	if err != nil {
		t.Fatal(err)
	}
	if !signer.Verify(u.Path, u.Query(), "inline", now.Add(Lifetime-time.Second)) || signer.Verify(u.Path, u.Query(), "inline", now.Add(Lifetime)) {
		t.Fatal("签名过期判断错误")
	}
	if signer.Verify(AttachmentPath("mail", "other"), u.Query(), "inline", now) {
		t.Fatal("签名未绑定附件路径")
	}
	versions := []func(url.Values){func(q url.Values) { q.Set("inline", "false") }, func(q url.Values) { q.Add("inline", "true") }, func(q url.Values) { q.Set("exp", "1") }, func(q url.Values) { q.Set("x", "1") }}
	for _, alter := range versions {
		q := u.Query()
		alter(q)
		if signer.Verify(u.Path, q, "inline", now) {
			t.Fatal("签名允许篡改参数")
		}
	}
}

func TestScopedStylesheetAndCSSInjection(t *testing.T) {
	view := NewRenderer(NewSigner([32]byte{1}))
	mail := `<style>
 @import "https://blocked.invalid/i.css";
 @font-face {font-family:f;src:url(https://blocked.invalid/f);}
 :root, body {width:99999px; position:fixed; color:green;}
 body .hero, #notice {color:rgb(1,2,3); padding:6px; behavior:url(https://blocked.invalid/b); -moz-binding:url(https://blocked.invalid/x);}
 .a {width:expression(1); background-image:u\72l(https://blocked.invalid/a);}
 @media screen and (max-width: 600px) { .hero {width:100%;border:0!important;display:block;} }
 @media (orientation: landscape) { .bad {color:purple;} }
 @supports (display: grid) { .bad {color:blue;} }
 .hack { color:"<img onerror=bad>"; }
 </style><p class="hero" id="notice" data-smail-mail="attacker">正文</p>`
	for _, allow := range []bool{false, true} {
		got, remote := view.Render("m", mail, nil, allow, time.Now())
		if !remote {
			t.Error("被丢弃的样式外部资源没有留下提示")
		}
		for _, good := range []string{`<style>`, `<div data-smail-mail="">`, `[data-smail-mail] .hero`, `[data-smail-mail] #notice`, `[data-smail-mail]{color:green}`, `color:rgb(1,2,3)`, `@media screen and (max-width:600px)`, `width:100%`, `class="hero"`} {
			if !strings.Contains(got, good) {
				t.Errorf("安全样式丢失 %q：%s", good, got)
			}
		}
		for _, bad := range []string{"@import", "@font-face", "blocked.invalid", "position:", "!important", "99999px", "expression", "behavior", "-moz-binding", "orientation", "@supports", "onerror", "attacker", "u\\72l"} {
			if strings.Contains(got, bad) {
				t.Errorf("保留了未授权 CSS 内容 %q：%s", bad, got)
			}
		}
	}
	got, _ := view.Render("m", `<style>`+strings.Repeat(`.a{color:green;}`, maxMailCSS/10)+`</style><p>正常正文</p>`, nil, false, time.Now())
	if strings.Contains(got, "<style>") || !strings.Contains(got, "正常正文") {
		t.Fatal("没有限制 CSS 总大小，或丢失正常正文")
	}
}

func TestGoogleStyleSecurityAlert(t *testing.T) {
	raw := `<table width="600" cellpadding="12" cellspacing="0" bgcolor="#ffffff"><tr><td align="center" valign="top" style="padding-top: 32px; min-width: 200px; border-bottom: 1px solid #dadce0">桌面端上的新登录</td></tr><tr><td style="padding-top: 32px; text-align: center"><a href="https://accounts.example.test/security" style="display: inline-block; padding: 10px 24px; border-radius: 4px; background: #1a73e8; color: #fff; opacity: 0; position: fixed; margin-top: var(--danger); background: url(https://tracking.example.test/pixel); letter-spacing: 1px !important">查看活动</a></td></tr></table>`
	got, remote := NewRenderer(NewSigner([32]byte{})).Render("fixture", raw, nil, true, time.Now())
	t.Logf("净化前：%s", raw)
	t.Logf("净化后：%s", got)
	// 表格排版属性按白名单保留（居中、底色、间距），危险样式仍须去除。
	for _, want := range []string{`width="600"`, `cellpadding="12"`, `cellspacing="0"`, `bgcolor="#ffffff"`, `align="center"`, `valign="top"`, "padding-top: 32px", "min-width: 200px", "border-bottom: 1px solid #dadce0", "display: inline-block", "padding: 10px 24px", "border-radius: 4px", "background: #1a73e8"} {
		if !strings.Contains(got, want) {
			t.Errorf("安全布局未保留：%s", want)
		}
	}
	for _, bad := range []string{"opacity", "position", "var(", "url(", "!important"} {
		if strings.Contains(got, bad) {
			t.Errorf("不允许的样式或旧属性：%s", bad)
		}
	}
	if !remote {
		t.Fatal("丢弃的背景图片应被识别为远程内容")
	}
}

func TestTableLayoutAttributes(t *testing.T) {
	raw := `<table align="center" width="580" cellpadding="0" cellspacing="0" border="0" bgcolor="#ffffff">` +
		`<tr valign="top"><td align="center" width="100%" height="40px" bgcolor="red">x</td></tr></table>` +
		`<table align="javascript:alert(1)" width="100%;x:y" bgcolor="url(x)" cellpadding="9999" border="1 onload=x"><tr><td valign="expression(1)">y</td></tr></table>` +
		`<p align="CENTER">z</p><img src="data:image/png;base64,AAAA" align="left" width="10%">`
	got, _ := NewRenderer(NewSigner([32]byte{})).Render("fixture", raw, nil, true, time.Now())
	for _, want := range []string{`align="center"`, `width="580"`, `cellpadding="0"`, `cellspacing="0"`, `border="0"`, `bgcolor="#ffffff"`, `valign="top"`, `width="100%"`, `height="40px"`, `bgcolor="red"`, `align="CENTER"`, `align="left"`, `width="10%"`} {
		if !strings.Contains(got, want) {
			t.Fatalf("应保留排版属性 %s：%s", want, got)
		}
	}
	for _, bad := range []string{"javascript", "100%;x", "url(x)", "9999", "onload", "expression"} {
		if strings.Contains(got, bad) {
			t.Fatalf("非法取值 %q 未被过滤：%s", bad, got)
		}
	}
}
