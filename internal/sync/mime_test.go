package sync

import (
	"strings"
	"testing"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"

	"smail/internal/store"
)

func TestLegacyTextEncodings(t *testing.T) {
	for _, tc := range []struct {
		label, text string
		enc         encoding.Encoding
	}{
		{"gb18030", "补充字符𠀀测试", simplifiedchinese.GB18030},
		{"eucgb2312_cn", "简体中文测试", simplifiedchinese.GBK},
		{"unknown-fixture-charset", "补充字符𠀀测试", simplifiedchinese.GB18030},
		{"unknown-fixture-charset-utf8", "好!", encoding.Nop},
		{"big5_tw", "傳統中文測試", traditionalchinese.Big5},
	} {
		t.Run(tc.label, func(t *testing.T) {
			encoded, err := tc.enc.NewEncoder().String(tc.text)
			must(t, err)
			var m store.Message
			data := rawMail("charset@fixture.test", "fixture", encoded, tc.label, "Content-Disposition: inline\r\n")
			parts, err := decodeBody(&m, []byte(data))
			must(t, err)
			if len(parts) != 0 || strings.TrimSpace(m.Text) != tc.text || m.Snippet != tc.text {
				t.Fatal("旧字符集内联正文没有正确解析")
			}
		})
	}
}
