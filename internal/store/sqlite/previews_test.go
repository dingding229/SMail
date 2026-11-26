package sqlite

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"smail/internal/otp"
	"smail/internal/store"
)

func TestPreviewUnionStorageAndLatestOTP(t *testing.T) {
	ctx := context.Background()
	d := openTestDB(t, filepath.Join(t.TempDir(), "preview.db"))
	now := time.Unix(1800000000, 0).UTC()
	for _, id := range []string{"a", "b"} {
		requireOK(t, d.SaveAccount(ctx, store.Account{ID: id, Enabled: true}))
	}
	for _, f := range []store.Folder{{ID: "in", AccountID: "a", Path: "INBOX", Role: store.RoleInbox}, {ID: "other", AccountID: "b", Path: "INBOX", Role: store.RoleInbox}, {ID: "spam", AccountID: "a", Path: "Spam", Role: store.RoleSpam}} {
		requireOK(t, d.SaveFolder(ctx, f))
	}
	var messages []store.Message
	for i := 1; i <= 202; i++ {
		date := now.AddDate(0, 0, -50).Add(time.Duration(i) * time.Second)
		received := date
		if i == 1 {
			received = now.Add(-time.Minute)
		}
		messages = append(messages, store.Message{ID: fmt.Sprintf("m-%03d", i), AccountID: "a", FolderID: "in", Date: date, ReceivedAt: received, UIDValidity: 1, UID: uint32(i)})
	}
	requireOK(t, d.SaveMessages(ctx, messages))
	add := func(id, account, folder string, receipt time.Time, expiry time.Time) {
		requireOK(t, d.SaveMessage(ctx, store.Message{ID: id, AccountID: account, FolderID: folder, Date: now.Add(time.Hour), ReceivedAt: receipt, UID: 500, UIDValidity: 1, OTP: &otp.Otp{Code: "638517", ExpiresAt: expiry}}))
	}
	add("other-code", "b", "other", now.Add(-2*time.Minute), now.Add(time.Minute))
	add("spam-code", "a", "spam", now, now.Add(time.Hour))
	items, err := d.PendingPreviews(ctx, "in", now.AddDate(0, 0, -30), 50)
	requireOK(t, err)
	if len(items) != 50 || items[0].ID != "m-001" {
		t.Fatal("未把近期收信时间与按列表日期取前 200 封合并")
	}
	old, err := d.Message(ctx, "m-002")
	requireOK(t, err)
	if old.SnippetReady {
		t.Fatal("未补的旧邮件被标记完成")
	}
	for _, item := range items {
		item.Snippet = "统一索引片段 validation phrase"
		if item.ID == "m-001" {
			requireOK(t, d.SetMessageFlags(ctx, item.ID, store.Flags{Seen: true}))
			item.OTP = &otp.Otp{Code: "482913", ExpiresAt: now.Add(2 * time.Minute)}
		}
		saved, err := d.SavePreview(ctx, item)
		requireOK(t, err)
		if !saved {
			t.Fatal("未提交摘要")
		}
	}
	result, err := d.LatestOTP(ctx, now)
	requireOK(t, err)
	if result.ID != "m-001" || result.OTP == nil || !result.Flags.Seen || !result.SnippetReady {
		t.Fatal("最新验证码、摘要或同期旗标错误")
	}
	if _, err = d.LatestOTP(ctx, now.Add(2*time.Minute)); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("过期验证码或垃圾箱验证码进入最新接口")
	}
	page, err := d.Search(ctx, "validation phrase", store.MessageFilter{})
	requireOK(t, err)
	if len(page.Items) != 50 {
		t.Fatal("摘要写入后未更新 FTS")
	}
	checkQueryPlan(t, d, "messages_otp_active", latestOTPSQL, now.UnixMicro())
	checkQueryPlan(t, d, "messages_preview_recent", pendingPreviewsSQL, "in", now.UnixMicro(), 50, "in", 50)
}

func TestPreviewDoesNotOverwriteFetchedBody(t *testing.T) {
	ctx := context.Background()
	d := openTestDB(t, filepath.Join(t.TempDir(), "race.db"))
	requireOK(t, d.SaveAccount(ctx, store.Account{ID: "a"}))
	requireOK(t, d.SaveFolder(ctx, store.Folder{ID: "f", AccountID: "a", Role: store.RoleInbox, Path: "INBOX"}))
	m := store.Message{ID: "m", AccountID: "a", FolderID: "f", UID: 1, UIDValidity: 1, Date: time.Now()}
	requireOK(t, d.SaveMessage(ctx, m))
	stale, err := d.Message(ctx, "m")
	requireOK(t, err)
	m.BodyFetched = true
	m.Text = "完整正文"
	m.Snippet = m.Text
	_, _, err = d.SaveMessageBody(ctx, m, nil)
	requireOK(t, err)
	stale.Snippet = "过期摘要"
	saved, err := d.SavePreview(ctx, stale)
	requireOK(t, err)
	if saved {
		t.Fatal("后台摘要覆盖了已提交的完整正文")
	}
}
