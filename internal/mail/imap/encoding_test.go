package imap

import (
	"encoding/base64"
	"io"
	"mime"
	"strings"
	"testing"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
)

func TestWordDecoderLegacyCharsets(t *testing.T) {
	for _, label := range []string{"eucgb2312_cn", "EUC-CN", "x-euc-cn", "cp936", "ms936", "x-gbk", "gb_2312-80", "big5-hkscs", "x-x-big5", "big5_tw"} {
		t.Run(label, func(t *testing.T) {
			var enc encoding.Encoding = simplifiedchinese.GBK
			want := "简体中文测试"
			if strings.Contains(label, "big5") {
				enc, want = traditionalchinese.Big5, "繁體中文測試"
			}
			raw, err := enc.NewEncoder().String(want)
			if err != nil {
				t.Fatal(err)
			}
			word := "=?" + label + "?b?" + base64.StdEncoding.EncodeToString([]byte(raw)) + "?="
			got, err := WordDecoder().DecodeHeader("Re: " + word)
			if err != nil || got != "Re: "+want {
				t.Fatalf("解码为 %q，错误：%v", got, err)
			}
		})
	}
}

func TestUnknownCharsetFallback(t *testing.T) {
	const want = "补充字符𠀀"
	raw, err := simplifiedchinese.GB18030.NewEncoder().String(want)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ raw, want string }{{raw, want}, {"好!", "好!"}, {"\xff!", "�!"}} {
		r, err := charsetReader("unknown-fixture-charset", strings.NewReader(tc.raw))
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(r)
		if err != nil || string(data) != tc.want {
			t.Fatalf("回退结果 %q，期望 %q，错误：%v", data, tc.want, err)
		}
		word := mime.BEncoding.Encode("unknown-fixture-charset", tc.raw)
		decoded, err := WordDecoder().DecodeHeader(word)
		if err != nil || decoded != tc.want {
			t.Fatalf("回退主题为 %q，期望 %q，错误：%v", decoded, tc.want, err)
		}
	}
}
