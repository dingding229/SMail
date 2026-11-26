package sqlite

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"smail/internal/store"
)

func TestPendingBodiesWindowAndSize(t *testing.T) {
	ctx := context.Background()
	d := openTestDB(t, filepath.Join(t.TempDir(), "prefetch.db"))
	requireOK(t, d.SaveAccount(ctx, store.Account{ID: "a", Enabled: true}))
	for _, f := range []store.Folder{{ID: "in", AccountID: "a", Path: "INBOX", Role: store.RoleInbox}, {ID: "sent", AccountID: "a", Path: "Sent", Role: store.RoleSent}, {ID: "old", AccountID: "a", Path: "INBOX2", Role: store.RoleInbox}} {
		requireOK(t, d.SaveFolder(ctx, f))
	}
	now := time.Now().UTC()
	var batch []store.Message
	for i := 1; i <= 55; i++ {
		m := store.Message{ID: fmt.Sprintf("m-%d", i), AccountID: "a", FolderID: "in", UID: uint32(i), UIDValidity: 1, Date: now.Add(-time.Duration(i) * time.Minute), ReceivedAt: now.Add(-time.Duration(i) * time.Minute), SnippetReady: true, Size: 2 << 20}
		switch i {
		case 1:
			m.Size++
		case 2:
			m.BodyFetched = true
		case 3:
			m.SnippetReady = false
		}
		batch = append(batch, m)
	}
	batch = append(batch, store.Message{ID: "sent", AccountID: "a", FolderID: "sent", UID: 1, UIDValidity: 1, Date: now, SnippetReady: true}, store.Message{ID: "old", AccountID: "a", FolderID: "old", UID: 1, UIDValidity: 1, Date: now, ReceivedAt: now.Add(-8 * 24 * time.Hour), SnippetReady: true})
	requireOK(t, d.SaveMessages(ctx, batch))
	cutoff := now.Add(-7 * 24 * time.Hour)
	items, err := d.PendingBodies(ctx, "in", cutoff)
	requireOK(t, err)
	if len(items) != 47 || items[0].ID != "m-4" || items[len(items)-1].ID != "m-50" {
		t.Fatalf("前 50 封、已补摘要、已缓存与 2 MiB 边界错误，返回 %d 封", len(items))
	}
	for _, folder := range []string{"sent", "old"} {
		items, err := d.PendingBodies(ctx, folder, cutoff)
		requireOK(t, err)
		if len(items) > 0 {
			t.Fatalf("%s 不应该进入预取范围", folder)
		}
	}
	checkQueryPlan(t, d, "messages_folder_receipt", pendingBodiesSQL, "in", cutoff.UnixMicro())
}

func TestSaveBodyPreservesFlagsAndRejectsStaleUID(t *testing.T) {
	ctx := context.Background()
	d := openTestDB(t, filepath.Join(t.TempDir(), "body-race.db"))
	requireOK(t, d.SaveAccount(ctx, store.Account{ID: "a"}))
	folder := store.Folder{ID: "f", AccountID: "a", Path: "INBOX", Role: store.RoleInbox, UIDValidity: 1}
	requireOK(t, d.SaveFolder(ctx, folder))
	item := store.Message{ID: "m", AccountID: "a", FolderID: "f", UID: 1, UIDValidity: 1, Date: time.Now(), Subject: "别覆盖"}
	requireOK(t, d.SaveMessage(ctx, item))
	requireOK(t, d.SetMessageFlags(ctx, item.ID, store.Flags{Seen: true, Flagged: true}))
	item.BodyFetched, item.Text = true, "正文"
	part := store.Attachment{ID: "part", MessageID: item.ID, Filename: "data.txt"}
	saved, _, err := d.SaveMessageBody(ctx, item, []store.Attachment{part})
	requireOK(t, err)
	if !saved {
		t.Fatal("未提交正文")
	}
	got, err := d.Message(ctx, item.ID)
	requireOK(t, err)
	if !got.Flags.Seen || !got.Flags.Flagged || !got.BodyFetched || got.Subject != "别覆盖" {
		t.Fatal("正文更新覆盖了同步元数据")
	}
	saved, _, err = d.SaveMessageBody(ctx, item, nil)
	requireOK(t, err)
	if saved {
		t.Fatal("重复填充覆盖了已缓存的正文与附件")
	}
	if _, err := d.Attachment(ctx, item.ID, part.ID); err != nil {
		t.Fatal(err)
	}
	folder.UIDValidity++
	requireOK(t, d.ResetFolder(ctx, folder))
	replacement := item
	replacement.UIDValidity = folder.UIDValidity
	replacement.BodyFetched = false
	requireOK(t, d.SaveMessage(ctx, replacement))
	if _, _, err = d.SaveMessageBody(ctx, item, nil); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("旧 UIDVALIDITY 不得写入新邮箱")
	}
	requireOK(t, d.DeleteMessage(ctx, item.ID))
	if _, _, err = d.SaveMessageBody(ctx, replacement, nil); !errors.Is(err, store.ErrInvalid) {
		t.Fatal("拒绝无效正文写入")
	}
	replacement.BodyFetched = true
	if _, _, err = d.SaveMessageBody(ctx, replacement, nil); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("后台正文写入重新插入了已删除邮件")
	}
}
