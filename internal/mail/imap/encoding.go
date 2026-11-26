package imap

import (
	"bytes"
	"io"
	"log/slog"
	"mime"
	"strings"
	"unicode/utf8"

	"github.com/emersion/go-message"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/htmlindex"
	"golang.org/x/text/encoding/ianaindex"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/transform"
)

var charsetAliases = map[string]encoding.Encoding{
	"eucgb2312_cn": simplifiedchinese.GBK,
	"euc-cn":       simplifiedchinese.GBK,
	"x-euc-cn":     simplifiedchinese.GBK,
	"cp936":        simplifiedchinese.GBK,
	"ms936":        simplifiedchinese.GBK,
	"x-gbk":        simplifiedchinese.GBK,
	"gb_2312-80":   simplifiedchinese.GBK,
	"big5_tw":      traditionalchinese.Big5,
	"big5-hkscs":   traditionalchinese.Big5,
	"x-x-big5":     traditionalchinese.Big5,
}

func init() {
	// go-message 解析正文时使用同一套查找规则；不修改传输编码的解码方式。
	message.CharsetReader = charsetReader
}

func WordDecoder() *mime.WordDecoder { return &mime.WordDecoder{CharsetReader: charsetReader} }

func charsetReader(label string, src io.Reader) (io.Reader, error) {
	label = strings.ToLower(strings.TrimSpace(label))
	if enc, err := ianaindex.MIME.Encoding(label); err == nil && enc != nil && enc != encoding.Replacement {
		return transform.NewReader(src, enc.NewDecoder()), nil
	}
	if enc, err := htmlindex.Get(label); err == nil && enc != nil && enc != encoding.Replacement {
		return transform.NewReader(src, enc.NewDecoder()), nil
	}
	if enc := charsetAliases[label]; enc != nil {
		return transform.NewReader(src, enc.NewDecoder()), nil
	}

	// 解码器会用替换字符处理非法字节；必须检测有损结果，否则不会尝试 UTF-8。
	raw, err := io.ReadAll(src)
	if err != nil {
		return nil, err
	}
	if decoded, err := simplifiedchinese.GB18030.NewDecoder().Bytes(raw); err == nil && !bytes.ContainsRune(decoded, utf8.RuneError) {
		slog.Warn("邮件声明了未知字符集，已回退解码", "encoding", "GB18030")
		return bytes.NewReader(decoded), nil
	}
	slog.Warn("邮件声明了未知字符集，已回退解码", "encoding", "UTF-8")
	return bytes.NewReader(bytes.ToValidUTF8(raw, []byte("�"))), nil
}

// DecodeCharset 解码已经完成 MIME 传输解码的有界预览字节。
func DecodeCharset(label string, raw []byte) string {
	if strings.TrimSpace(label) == "" && utf8.Valid(raw) {
		return string(raw)
	}
	reader, err := charsetReader(label, bytes.NewReader(raw))
	if err == nil {
		var decoded []byte
		decoded, err = io.ReadAll(reader)
		if err == nil {
			return strings.ToValidUTF8(string(decoded), "�")
		}
	}
	return strings.ToValidUTF8(string(raw), "�")
}
