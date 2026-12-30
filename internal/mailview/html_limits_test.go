package mailview

import (
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"
)

func TestRenderComplexHTML(t *testing.T) {
	renderer := NewRenderer(NewSigner([32]byte{1}))
	for _, tc := range []struct{ name, content string }{
		{"nested elements", strings.Repeat("<div>", 192) + `<p onmouseover="ignored()">嵌套正文</p>` + strings.Repeat("</div>", 192)},
		{"repeated attributes", `<p` + strings.Repeat(` title="重复" onclick="ignored()"`, 1024) + `>重复属性正文</p>`},
		{"incomplete doctype", `<!DOCTYPE html PUBLIC><p onfocus="ignored()">文档正文</p><script>ignored()</script>`},
		{"foreign namespaces", `<math onclick="ignored()"><mtext>公式</mtext></math><svg onload="ignored()"><title>图形</title></svg>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			done := make(chan string, 1)
			go func() {
				clean, _ := renderer.Render("fixture", tc.content+"<p>安全正文</p>", nil, false, time.Now())
				done <- clean
			}()
			var clean string
			select {
			case clean = <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("复杂 HTML 未在时限内净化完成")
			}
			if !strings.Contains(clean, "安全正文") {
				t.Fatal("净化丢弃了正常正文")
			}
			z := html.NewTokenizer(strings.NewReader(clean))
			for kind := z.Next(); kind != html.ErrorToken; kind = z.Next() {
				if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
					continue
				}
				tok := z.Token()
				switch tok.Data {
				case "script", "svg", "math":
					t.Errorf("净化后仍有标签 %q", tok.Data)
				}
				for _, attr := range tok.Attr {
					if strings.HasPrefix(strings.ToLower(attr.Key), "on") {
						t.Errorf("净化后仍有事件属性 %q", attr.Key)
					}
				}
			}
		})
	}
}
