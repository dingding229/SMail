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
		var cid, proxy, srcset, bg bool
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
				if value := attr(n, "style"); strings.Contains(value, "background-image") {
					bg = true
					matches := cssURL.FindStringSubmatch(value)
					if len(matches) == 0 {
						t.Error("背景 URL 未按预期改写")
						return
					}
					u, err := url.Parse(matches[1])
					if err != nil || !signer.Verify(u.Path, u.Query(), "url", now) {
						t.Error("没有签名背景图片")
					}
				}
			})
		}
		if !cid || proxy != allow || srcset != allow || bg != allow {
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
