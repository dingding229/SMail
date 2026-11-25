package compose

import (
	"bytes"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-message"
	messagemail "github.com/emersion/go-message/mail"

	"smail/internal/store"
)

func readOpen(value string) func() (io.ReadCloser, error) {
	return func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(value)), nil }
}
func require(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestMIMEWithRelatedAndEncodedHeaders(t *testing.T) {
	id := "fixture@example.test"
	parts := []Part{
		{Ref: "file", Filename: "资料清单.txt", ContentType: "text/plain", Open: readOpen("原始附件\n")},
		{Ref: "pixel", Filename: "内联图.png", ContentType: "image/png", Open: readOpen("fixture image bytes")},
	}
	markup := cleanOutgoing(`<p style="color: red" onclick="bad()">选择 <a href="https://example.test/link">链接</a></p><ol><li>第一项</li><li>第二项</li></ol><blockquote>旧话<blockquote>旧中旧</blockquote></blockquote><img src="cid:pixel"><img src="cid:missing"><script>alert(1)</script>`, id, "", parts)
	if strings.Contains(markup, "onclick") || strings.Contains(markup, "script") || strings.Contains(markup, "cid:missing") || !strings.Contains(markup, "color: red") || !strings.Contains(markup, "cid:part-2.fixture@example.test") {
		t.Fatalf("发信 HTML 清洗或 CID 改写不正确：%s", markup)
	}
	text := htmlText(markup)
	for _, want := range []string{"链接 (https://example.test/link)", "1. 第一项", "2. 第二项", "> 旧话", "> > 旧中旧"} {
		if !strings.Contains(text, want) {
			t.Fatalf("纯文本缺少 %q：%q", want, text)
		}
	}
	m := Mail{From: Address{"中文发件人", "alice@example.test"}, To: []Address{{"中文收件人", "bob@example.test"}}, BCC: []Address{{"密送", "secret@example.test"}},
		Subject: "中文邮件主题", Text: text, HTML: markup, ID: id, Date: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), Parts: parts, InReplyTo: "parent@example.test", References: []string{"root@example.test", "parent@example.test"}}
	var buf bytes.Buffer
	require(t, WriteMIME(&buf, m))
	raw := buf.String()
	if !strings.Contains(strings.ToLower(raw), "=?utf-8?") || !strings.Contains(strings.ToLower(raw), "filename*=utf-8''") || strings.Contains(raw, "secret@example.test") {
		t.Fatal("RFC 2047/2231 编码或 Bcc 隐藏不正确")
	}
	if len(m.EnvelopeRecipients()) != 2 || m.EnvelopeRecipients()[1] != "secret@example.test" {
		t.Fatal("SMTP envelope 遗失 Bcc")
	}
	entity, err := message.Read(bytes.NewReader(buf.Bytes()))
	require(t, err)
	header := messagemail.Header{Header: entity.Header}
	sub, err := header.Subject()
	require(t, err)
	from, err := header.AddressList("From")
	require(t, err)
	to, err := header.AddressList("To")
	require(t, err)
	mid, err := header.MessageID()
	require(t, err)
	date, err := header.Date()
	require(t, err)
	refs, err := header.MsgIDList("References")
	require(t, err)
	if sub != m.Subject || len(from) != 1 || from[0].Name != m.From.Name || len(to) != 1 || to[0].Name != m.To[0].Name || mid != id || !date.Equal(m.Date) || len(refs) != 2 || refs[0] != "root@example.test" || header.Has("Bcc") {
		t.Fatal("解析后的邮件头不匹配")
	}
	var tree []string
	var bodies []string
	var fileNames []string
	require(t, entity.Walk(func(_ []int, part *message.Entity, err error) error {
		if err != nil {
			return err
		}
		kind, _, err := part.Header.ContentType()
		if err != nil {
			return err
		}
		tree = append(tree, kind)
		if strings.HasPrefix(kind, "multipart/") {
			return nil
		}
		_, params, _ := part.Header.ContentDisposition()
		fileNames = append(fileNames, params["filename"])
		b, err := io.ReadAll(part.Body)
		bodies = append(bodies, string(b))
		if kind == "image/png" && part.Header.Get("Content-ID") != "<part-2.fixture@example.test>" {
			t.Fatal("CID 与 HTML 不一致")
		}
		return err
	}))
	if strings.Join(tree, ",") != "multipart/mixed,multipart/related,multipart/alternative,text/plain,text/html,image/png,text/plain" {
		t.Fatalf("MIME 结构不匹配：%v", tree)
	}
	if len(bodies) != 4 || strings.ReplaceAll(bodies[0], "\r\n", "\n") != text || bodies[1] != markup || bodies[2] != "fixture image bytes" || bodies[3] != "原始附件\n" || fileNames[2] != "内联图.png" || fileNames[3] != "资料清单.txt" {
		t.Fatalf("MIME 内容或文件名不正确：文件=%v，正文=%q", fileNames, bodies)
	}
}

func TestReplyAllAndPrefixes(t *testing.T) {
	accounts := []store.Account{{Email: "me@example.test"}, {Email: "my-alias@example.test", Enabled: false}}
	original := store.Message{From: store.Address{Address: "sender@example.test"}, ReplyTo: []store.Address{{Address: "reply@example.test"}},
		To: []store.Address{{Address: "ME@example.test"}, {Address: "collab@example.test"}}, CC: []store.Address{{Address: "COLLAB@example.test"}, {Address: "my-alias@example.test"}, {Address: "copy@example.test"}},
		MessageIDHeader: "parent@example.test", References: []string{"root@example.test", "parent@example.test", "\r\nBad"}}
	groups, err := recipients(Input{Mode: "replyAll", BCC: []Address{{Address: "COPY@example.test"}, {Address: "blind@example.test"}}}, &original, accounts, 4)
	require(t, err)
	if len(groups[0]) != 2 || groups[0][0].Address != "reply@example.test" || groups[0][1].Address != "collab@example.test" || len(groups[1]) != 1 || groups[1][0].Address != "copy@example.test" || len(groups[2]) != 1 || groups[2][0].Address != "blind@example.test" {
		t.Fatalf("全部回复地址不匹配：%v", groups)
	}
	if _, err := recipients(Input{Mode: "replyAll"}, &original, accounts, 1); err != ErrRecipients {
		t.Fatal("未执行有效收件人数上限")
	}
	if _, err := recipients(Input{Mode: "new", To: []Address{{Name: "bad\r\nBcc:", Address: "x@example.test"}}}, nil, nil, 5); err != ErrRecipients {
		t.Fatal("未拒绝邮件头注入")
	}
	if normalizedSubject("replyAll", "回复： Re: 议题") != "Re: 议题" || normalizedSubject("forward", "转发：Fwd: RE: 议题") != "Fwd: 议题" || normalizedSubject("new", "Re: 议题") != "Re: 议题" {
		t.Fatal("邮件主题前缀不正确")
	}
	id, refs := replyHeaders(&original)
	if id != "parent@example.test" || strings.Join(refs, ",") != "root@example.test,parent@example.test" {
		t.Fatal("引用祖先没有正确去重和校验")
	}
}
