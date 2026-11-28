package sqlite

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"smail/internal/store"
)

func TestMaterializedContacts(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "contacts.db")
	db, err := New(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(db.SaveAccount(ctx, store.Account{ID: "a", Email: "PERSONAL@fixture.test"}))
	must(db.SaveAccount(ctx, store.Account{ID: "b", Email: "work@fixture.test"}))
	for _, f := range []store.Folder{{ID: "in", AccountID: "a", Role: store.RoleInbox, Path: "INBOX"}, {ID: "sent", AccountID: "a", Role: store.RoleSent, Path: "Sent"}, {ID: "draft", AccountID: "a", Role: store.RoleDrafts, Path: "Drafts"}, {ID: "other", AccountID: "b", Role: store.RoleInbox, Path: "INBOX"}} {
		must(db.SaveFolder(ctx, f))
	}
	now := time.Unix(1800000000, 0).UTC()
	m := store.Message{ID: "m1", AccountID: "a", FolderID: "in", UIDValidity: 1, UID: 1, Date: now, From: store.Address{Name: "张小明", Address: "Xiaoming@friends.test"}, To: []store.Address{{Address: "personal@fixture.test"}}, CC: []store.Address{{Name: "测试同事", Address: "cc@friends.test"}}}
	must(db.SaveMessage(ctx, m))
	must(db.SaveMessage(ctx, m))
	out := store.Message{AccountID: "a", MessageIDHeader: "send@fixture.test", Date: now, To: []store.Address{{Name: "Äda", Address: "Ada@friends.test"}, {Address: "WORK@FIXTURE.TEST"}}}
	must(db.RecordSentContacts(ctx, out))
	out.ID, out.FolderID, out.UIDValidity, out.UID = "m2", "sent", 1, 1
	out.MessageIDHeader = "<send@fixture.test>"
	must(db.SaveMessage(ctx, out))
	draft := store.Message{ID: "d", AccountID: "a", FolderID: "draft", UID: 1, UIDValidity: 1, Date: now, To: []store.Address{{Address: "draft-only@friends.test"}}}
	must(db.SaveMessage(ctx, draft))
	query := func(q string, limit int) []store.Contact {
		t.Helper()
		got, err := db.Contacts(ctx, q, limit)
		must(err)
		return got
	}
	for _, q := range []string{"张", "小明", "xiAOm", "OMING@FRIE"} {
		got := query(q, 10)
		if len(got) != 1 || got[0].Name != "张小明" || got[0].Count != 1 || !got[0].LastSeenAt.Equal(now) {
			t.Fatalf("查询 %q 未命中联系人或计数不正确：%v", q, got)
		}
	}
	if got := query("ÄD", 10); len(got) != 1 || got[0].Address != "Ada@friends.test" || got[0].Count != 1 {
		t.Fatal("Unicode 折叠或发信/同步去重失败")
	}
	if got := query("friends.test", 2); len(got) != 2 || got[0].Address != "Ada@friends.test" {
		t.Fatal("相同日期下发件收件人未获更高权重")
	}
	for _, q := range []string{"personal", "work", "draft-only", "%", "_"} {
		if len(query(q, 20)) != 0 {
			t.Fatalf("不应命中 %q", q)
		}
	}
	second := store.Message{ID: "m3", AccountID: "b", FolderID: "other", UID: 1, UIDValidity: 1, Date: now.Add(time.Minute), From: store.Address{Name: "新名称", Address: "xiaoming@friends.test"}}
	must(db.SaveMessage(ctx, second))
	if got := query("friends", 10); len(got) != 3 || got[0].Count != 2 || got[0].Name != "新名称" {
		t.Fatal("跨账户聚合或最近时间排序失败")
	}
	rows, err := db.db.QueryContext(ctx, "EXPLAIN QUERY PLAN "+contactQuery, "fri", "fri", "fri", "[]", 10)
	must(err)
	var usesIndex bool
	for rows.Next() {
		var a, b, c int
		var text string
		must(rows.Scan(&a, &b, &c, &text))
		usesIndex = usesIndex || strings.Contains(text, "SEARCH g USING PRIMARY KEY (gram=?)")
	}
	must(rows.Err())
	must(rows.Close())
	if !usesIndex {
		t.Fatal("联系人查询没有使用词条索引")
	}
	must(db.DeleteAccount(ctx, "a"))
	if got := query("friends", 10); len(got) != 1 || got[0].Count != 1 || got[0].Name != "新名称" {
		t.Fatal("删除账户未正确清除专属联系人或误删共有联系人")
	}
	if len(query("小明", 10)) != 0 {
		t.Fatal("已删除账户的姓名索引残留")
	}
}

func TestContactsMigrationBackfillsExistingHeaders(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "upgrade.db")
	db, err := New(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.SaveAccount(ctx, store.Account{ID: "a"}); err != nil {
		t.Fatal(err)
	}
	if err = db.SaveFolder(ctx, store.Folder{ID: "f", AccountID: "a", Path: "INBOX", Role: store.RoleInbox}); err != nil {
		t.Fatal(err)
	}
	if err = db.SaveMessage(ctx, store.Message{ID: "m", AccountID: "a", FolderID: "f", UID: 1, UIDValidity: 1, Date: time.Now(), From: store.Address{Name: "历史联系人", Address: "history@fixture.test"}}); err != nil {
		t.Fatal(err)
	}
	if _, err = db.db.ExecContext(ctx, `DROP TABLE password_reset; DROP TABLE install_key; ALTER TABLE auth_state DROP COLUMN notify_account_id; ALTER TABLE auth_state DROP COLUMN email; ALTER TABLE auth_state DROP COLUMN username; DROP TABLE telegram_callbacks; DROP TABLE telegram_queue; DROP TABLE telegram_state; DROP TABLE message_language_cache; DROP TABLE translation_usage; DROP INDEX messages_otp_backfill; ALTER TABLE messages DROP COLUMN otp_confidence; DROP INDEX messages_folder_receipt; DROP INDEX messages_otp_active; DROP INDEX messages_preview_recent; ALTER TABLE messages DROP COLUMN otp_expires_at; ALTER TABLE messages DROP COLUMN otp_code; ALTER TABLE messages DROP COLUMN snippet_ready; ALTER TABLE messages DROP COLUMN received_at; DROP TRIGGER message_folder_role_update; DROP INDEX messages_role_date; DROP INDEX messages_starred_date; DROP INDEX messages_folder_seen; DROP INDEX messages_account_thread_date; ALTER TABLE messages DROP COLUMN folder_role; DROP TABLE contact_observations; DROP TABLE contact_grams; DROP TABLE contacts; PRAGMA user_version=5`); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = New(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	got, err := db.Contacts(ctx, "历史联系", 10)
	if err != nil || len(got) != 1 || got[0].Address != "history@fixture.test" {
		t.Fatalf("已有邮件头部没有回填：%v", err)
	}
}
