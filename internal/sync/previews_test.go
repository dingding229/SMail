package sync

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"golang.org/x/text/encoding/simplifiedchinese"

	"smail/internal/store"
)

func TestPreviewSelectsPlainAndDecodesPartialTransfer(t *testing.T) {
	body := &imap.BodyStructureMultiPart{Subtype: "mixed", Children: []imap.BodyStructure{
		&imap.BodyStructureSinglePart{Type: "text", Subtype: "html"},
		&imap.BodyStructureSinglePart{Type: "text", Subtype: "plain", Params: map[string]string{"name": "ignore.txt"}},
		&imap.BodyStructureMultiPart{Subtype: "alternative", Children: []imap.BodyStructure{&imap.BodyStructureSinglePart{Type: "text", Subtype: "plain", Encoding: "BASE64", Params: map[string]string{"charset": "eucgb2312_cn"}}}},
	}}
	part := previewPart(body)
	if part == nil || part.HTML || len(part.Part) != 2 || part.Part[0] != 3 || part.Part[1] != 1 {
		t.Fatal("第一段可用的纯文本选择错误")
	}
	gb, err := simplifiedchinese.GBK.NewEncoder().String("验证码：482913。\r\n 请勿泄露。")
	must(t, err)
	signed := base64.StdEncoding.EncodeToString([]byte(gb))
	text := decodePreview(part, []byte(signed[:len(signed)-1]))
	if !strings.Contains(text, "验证码：482913") {
		t.Fatal("截断 Base64 的完整 GBK 前缀未解码")
	}
	h := &store.PreviewPart{HTML: true, Encoding: "quoted-printable", Charset: "UTF-8"}
	htmlText := decodePreview(h, []byte(`<p>Security code: <b>965431</b></p><script>Bad</script>=`))
	if strings.Contains(htmlText, "Bad") || !strings.Contains(htmlText, "965431") {
		t.Fatal("HTML 和 QP 摘要净化失败")
	}
	m := store.Message{FolderRole: store.RoleSpam, ReceivedAt: time.Now(), Subject: "验证"}
	setPreview(&m, htmlText, true)
	if m.OTP == nil || m.OTP.Code != "965431" {
		t.Fatal("垃圾箱 OTP 未提取")
	}
	m.FolderRole = store.RoleSent
	setPreview(&m, htmlText, true)
	if m.OTP != nil {
		t.Fatal("非收件箱/垃圾箱错误提取验证码")
	}
	m.FolderRole = store.RoleInbox
	setPreview(&m, htmlText, false)
	if m.OTP != nil || m.Snippet == "" {
		t.Fatal("关闭提取不应影响摘要")
	}
	setPreview(&m, strings.Repeat("中", 205)+"\r\n ", false)
	if len([]rune(m.Snippet)) != 200 {
		t.Fatal("摘要须限制 200 个 Unicode 字符")
	}
}
