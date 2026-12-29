package mailtext

import (
	"strings"
	"testing"
)

func TestLegacyHTMLModes(t *testing.T) {
	raw := `<style>样式</style><script>脚本</script><blockquote>引用</blockquote><p>正文 &amp; 甲</p><img src="cid:part"><img src=" //example.invalid/example.png ">`
	text, remote := DisplayHTMLText(raw)
	if text != "引用 正文 & 甲" || !remote {
		t.Fatal("展示后备文本或外部图片标记发生变化")
	}
	if got := LegacyHTMLText(raw, 64); got != text {
		t.Fatal("历史缓存比较文本使用了不同的空白或引用规则")
	}
	if got := LegacyHTMLText(raw, 4); got != "引" {
		t.Fatal("历史前缀截断破坏 UTF-8 边界")
	}
	if got := LegacyHTMLText(raw, 0); got != "" {
		t.Fatal("零预算应返回空前缀")
	}
	if text, remote = DisplayHTMLText(`<img src="cid:part"><img src="local.png">`); text != "" || remote {
		t.Fatal("内嵌或相对图片不应报告为外部图片")
	}
	large := `<div data-fixture="` + strings.Repeat("a", (256<<10)+1) + `">正文</div><img src="https://example.invalid/img">`
	if got := LegacyHTMLText(large, 16); got != "" {
		t.Fatal("历史模式不应越过超出分词缓冲区的标记")
	}
	if text, remote = DisplayHTMLText(large); text != "正文" || !remote {
		t.Fatal("展示模式不应沿用历史模式的分词或输出限制")
	}

}

func TestRunePrefix(t *testing.T) {
	for _, tc := range []struct {
		input  string
		budget int
		want   string
	}{
		{"甲🙂乙", 2, "甲🙂"}, {"甲🙂乙", 0, ""}, {"甲🙂乙", 8, "甲🙂乙"}, {"x\xffy", 2, "x\xff"},
	} {
		if got := RunePrefix(tc.input, tc.budget); got != tc.want {
			t.Errorf("截断 %q 到 %d 个字符：%q，期望 %q", tc.input, tc.budget, got, tc.want)
		}
	}
}
