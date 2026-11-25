package compose

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	smtp "github.com/emersion/go-smtp"

	"smail/internal/store"
	mailsync "smail/internal/sync"
)

type fakeAccounts struct{ saveSent bool }

func (f fakeAccounts) OpenSMTP(context.Context, store.Account) (*smtp.Client, error) {
	return nil, errors.New("unexpected SMTP")
}
func (f fakeAccounts) HasQuirk(_ store.Account, key string) bool {
	return f.saveSent && key == "server_saves_sent"
}
func (f fakeAccounts) MessageLimit(_ store.Account, n int64) int64 { return n }

type fakeIMAP struct {
	IMAP
	appends, requests, marked, deleted int
	appendError, deleteError           error
}

func (m *fakeIMAP) Append(_ context.Context, _ string, _ mailsync.AppendRequest) (store.Message, error) {
	m.appends++
	return store.Message{}, m.appendError
}
func (m *fakeIMAP) DeleteDraft(context.Context, string) error  { m.deleted++; return m.deleteError }
func (m *fakeIMAP) MarkAnswered(context.Context, string) error { m.marked++; return nil }
func (m *fakeIMAP) Request(string)                             { m.requests++ }

func TestAcceptedSMTPWithWarningAndRateLimit(t *testing.T) {
	ctx := context.Background()
	db := testRepo(t)
	require(t, db.SaveAccount(ctx, store.Account{ID: "a", Email: "alice@example.test", Enabled: true}))
	require(t, db.SaveFolder(ctx, store.Folder{ID: "drafts", AccountID: "a", Path: "Drafts", Role: store.RoleDrafts}))
	require(t, db.SaveMessage(ctx, store.Message{ID: "draft", AccountID: "a", FolderID: "drafts", UID: 1, UIDValidity: 1, Date: time.Now(), Flags: store.Flags{Draft: true}}))
	secret := errors.New("IMAP debug password fixture-super-secret")
	imap := &fakeIMAP{appendError: secret, deleteError: secret}
	s, err := NewService(db, fakeAccounts{}, imap, nil, nil, Options{SpoolDir: t.TempDir(), PerMinute: 1}, nil)
	require(t, err)
	attempts := 0
	s.deliver = func(_ context.Context, _ store.Account, m Mail, src io.Reader, size int64) error {
		attempts++
		b, err := io.ReadAll(src)
		if err != nil {
			return err
		}
		if len(b) != int(size) || len(m.EnvelopeRecipients()) != 2 || strings.Contains(string(b), "blind@example.test") {
			t.Fatal("SMTP 提交数据或 Bcc envelope 错误")
		}
		return nil
	}
	now := time.Unix(1800000000, 0)
	s.now = func() time.Time { return now }
	input := Input{AccountID: "a", DraftID: "draft", To: []Address{{Address: "bob@example.test"}}, BCC: []Address{{Address: "blind@example.test"}}, Subject: "测试发信"}
	out, err := s.Send(ctx, input)
	require(t, err)
	if !strings.HasSuffix(out.MessageID, "@example.test>") || !strings.Contains(out.Warning, "已发送文件夹") || !strings.Contains(out.Warning, "原草稿") || strings.Contains(out.Warning, "super-secret") || imap.requests != 1 {
		t.Fatal("成功发送后的警告、同步触发或日志脱敏错误")
	}
	contacts, err := db.Contacts(ctx, "bob", 10)
	require(t, err)
	if len(contacts) != 1 || contacts[0].Address != "bob@example.test" {
		t.Fatal("Sent APPEND 失败时仍应记录成功发信的联系人")
	}

	var rate *RateError
	if _, err := s.Send(ctx, input); !errors.As(err, &rate) || rate.RetryAfter != time.Minute || attempts != 1 {
		t.Fatalf("未限制同账户每分钟发件数：%v", err)
	}
	now = now.Add(time.Minute)
	s.accounts = fakeAccounts{saveSent: true}
	input.DraftID = ""
	out, err = s.Send(ctx, input)
	require(t, err)
	if out.Warning != "" || imap.appends != 1 || attempts != 2 {
		t.Fatal("server_saves_sent 未跳过 IMAP APPEND")
	}
}

func TestLimitsBeforeSMTPAndDraftOwnership(t *testing.T) {
	ctx := context.Background()
	db := testRepo(t)
	require(t, db.SaveAccount(ctx, store.Account{ID: "sender", Email: "alice@example.test", Enabled: true}))
	require(t, db.SaveAccount(ctx, store.Account{ID: "other", Email: "other@example.test", Enabled: true}))
	require(t, db.SaveFolder(ctx, store.Folder{ID: "drafts", AccountID: "other", Path: "Drafts", Role: store.RoleDrafts}))
	require(t, db.SaveMessage(ctx, store.Message{ID: "wrong-owner", AccountID: "other", FolderID: "drafts", UID: 1, UIDValidity: 1, Date: time.Now(), Flags: store.Flags{Draft: true}}))
	root := t.TempDir()
	uploads, err := NewUploads(db, root, 1<<20)
	require(t, err)
	m, err := NewService(db, fakeAccounts{}, &fakeIMAP{}, uploads, nil, Options{SpoolDir: root, MaxRecipients: 1, MaxMessageBytes: 1200}, nil)
	require(t, err)
	m.deliver = func(context.Context, store.Account, Mail, io.Reader, int64) error {
		t.Fatal("输入无效时不能调用 SMTP")
		return nil
	}
	input := Input{AccountID: "sender", To: []Address{{Address: "bob@example.test"}, {Address: "carol@example.test"}}, Subject: "限制测试"}
	if _, err := m.Send(ctx, input); !errors.Is(err, ErrRecipients) {
		t.Fatalf("未限制收件人：%v", err)
	}
	input.To = input.To[:1]
	input.DraftID = "wrong-owner"
	if _, err := m.Send(ctx, input); !errors.Is(err, ErrDraft) {
		t.Fatalf("不应接受其他账户草稿：%v", err)
	}
	input.DraftID = ""
	input.UploadIDs = []string{strings.Repeat("0", 32)}
	if _, err := m.Send(ctx, input); !errors.Is(err, ErrUpload) {
		t.Fatalf("未验证上传 ID：%v", err)
	}
	x, err := uploads.Save(ctx, "big.txt", "text/plain", strings.NewReader(strings.Repeat("a", 800)))
	require(t, err)
	input.UploadIDs = []string{x.ID}
	if _, err := m.Send(ctx, input); !errors.Is(err, ErrSize) {
		t.Fatalf("未按编码后总大小拒绝发送：%v", err)
	}
}

func TestExplicitInlineImages(t *testing.T) {
	ctx := context.Background()
	db := testRepo(t)
	require(t, db.SaveAccount(ctx, store.Account{ID: "sender", Email: "alice@fixture.test", Enabled: true}))
	root := t.TempDir()
	uploads, err := NewUploads(db, root, 1<<20)
	require(t, err)
	svc, err := NewService(db, fakeAccounts{}, &fakeIMAP{}, uploads, nil, Options{SpoolDir: root}, nil)
	require(t, err)
	pixel, err := base64.StdEncoding.DecodeString("R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7")
	require(t, err)
	pic, err := uploads.Save(ctx, "pixel.gif", "application/octet-stream", strings.NewReader(string(pixel)))
	require(t, err)
	plain, err := uploads.Save(ctx, "fake.gif", "image/gif", strings.NewReader("not an image"))
	require(t, err)
	disguised, err := uploads.Save(ctx, "fake.bin", "image/gif", strings.NewReader("\x00\x00\xff"))
	require(t, err)
	in := Input{AccountID: "sender", To: []Address{{Address: "bob@fixture.test"}}, Subject: "内联测试", HTML: `<img src="cid:Picture@Fixture">`, InlineImages: []InlineImage{{pic.ID, "Picture@Fixture"}}, UploadIDs: []string{pic.ID}}
	p, err := svc.prepare(ctx, in)
	require(t, err)
	defer p.close()
	if len(p.mail.Parts) != 1 || !p.mail.Parts[0].Inline || p.mail.Parts[0].ContentID != "Picture@Fixture" || !strings.Contains(p.mail.HTML, "cid:Picture@Fixture") {
		t.Fatal("未按声明的 CID 保存内联图片或重复保存附件")
	}
	in.HTML = `<p>无内联引用</p>`
	p, err = svc.prepare(ctx, in)
	require(t, err)
	defer p.close()
	if len(p.mail.Parts) != 1 || p.mail.Parts[0].Inline {
		t.Fatal("未引用的内联图片应作为普通附件")
	}
	for _, bad := range [][]InlineImage{{{plain.ID, "p"}}, {{disguised.ID, "p"}}, {{pic.ID, "x><x"}}, {{pic.ID, "x"}, {pic.ID, "x"}}} {
		in.InlineImages = bad
		if _, err := svc.prepare(ctx, in); !errors.Is(err, ErrInlineImage) {
			t.Fatalf("无效内联图片未被拒绝：%v", err)
		}
	}
}
