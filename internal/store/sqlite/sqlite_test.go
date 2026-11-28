package sqlite

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"smail/internal/store"
)

func openTestDB(t *testing.T, filename string) *DB {
	t.Helper()
	d, err := New(context.Background(), filename)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

func requireOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestMigrationsAndPragmas(t *testing.T) {
	ctx := context.Background()
	filename := filepath.Join(t.TempDir(), "含空格 ?#", "smail.db")
	d := openTestDB(t, filename)
	var mode string
	requireOK(t, d.db.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&mode))
	if mode != "wal" {
		t.Fatalf("未启用 WAL：%s", mode)
	}
	for query, want := range map[string]int{"PRAGMA foreign_keys": 1, "PRAGMA busy_timeout": 5000, "PRAGMA synchronous": 1, "PRAGMA wal_autocheckpoint": 1000, "PRAGMA journal_size_limit": 8388608, "PRAGMA user_version": 13} {
		var got int
		requireOK(t, d.db.QueryRowContext(ctx, query).Scan(&got))
		if got != want {
			t.Errorf("%s = %d，期望 %d", query, got, want)
		}
	}
	requireOK(t, d.SetSetting(ctx, "language", json.RawMessage(`"zh-CN"`)))
	requireOK(t, d.Close())
	d = openTestDB(t, filename)
	v, err := d.Setting(ctx, "language")
	requireOK(t, err)
	if string(v) != `"zh-CN"` {
		t.Fatal("重新打开数据库后设置丢失")
	}
}

func TestMessageFiltersCursorAndFTS(t *testing.T) {
	ctx := context.Background()
	d := openTestDB(t, filepath.Join(t.TempDir(), "mail.db"))
	for _, id := range []string{"a", "b"} {
		requireOK(t, d.SaveAccount(ctx, store.Account{ID: id, Email: id + "@example.test", SealedCredentials: []byte{1, 2}}))
	}
	for _, f := range []store.Folder{
		{ID: "a-in", AccountID: "a", Path: "INBOX", Role: store.RoleInbox},
		{ID: "a-out", AccountID: "a", Path: "Sent", Role: store.RoleSent},
		{ID: "b-in", AccountID: "b", Path: "INBOX", Role: store.RoleInbox},
	} {
		requireOK(t, d.SaveFolder(ctx, f))
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	m := store.Message{ID: "m2", AccountID: "a", FolderID: "a-in", UIDValidity: 4, UID: 1, Date: now,
		Subject: "Quarterly report", Text: "budget discussion", From: store.Address{Name: "Sally"}, To: []store.Address{{Name: "Blair"}},
		Flags: store.Flags{Flagged: true}, HasAttachments: true}
	requireOK(t, d.SaveMessage(ctx, m))
	dup := m
	dup.ID = "duplicate"
	if err := d.SaveMessage(ctx, dup); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("重复 UID 没有触发冲突：%v", err)
	}
	dup.AccountID = "b"
	if err := d.SaveMessage(ctx, dup); !errors.Is(err, store.ErrInvalid) {
		t.Fatalf("跨账户的文件夹没有被拒绝：%v", err)
	}
	for _, item := range []store.Message{
		{ID: "m1", AccountID: "a", FolderID: "a-in", UIDValidity: 5, UID: 1, Date: now, Flags: store.Flags{Seen: true}},
		{ID: "m3", AccountID: "b", FolderID: "b-in", UIDValidity: 4, UID: 1, Date: now},
		{ID: "m4", AccountID: "a", FolderID: "a-out", UIDValidity: 4, UID: 1, Date: now.Add(-time.Second)},
	} {
		requireOK(t, d.SaveMessage(ctx, item))
	}
	assertIDs := func(page store.MessagePage, err error, want ...string) {
		t.Helper()
		requireOK(t, err)
		var got []string
		for _, item := range page.Items {
			got = append(got, item.ID)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("邮件 ID = %v，期望 %v", got, want)
		}
	}
	p, err := d.Messages(ctx, store.MessageFilter{Role: store.RoleInbox, Limit: 2})
	assertIDs(p, err, "m3", "m2")
	if p.NextCursor == "" {
		t.Fatal("缺少下一页游标")
	}
	p, err = d.Messages(ctx, store.MessageFilter{Role: store.RoleInbox, Limit: 2, Cursor: p.NextCursor})
	assertIDs(p, err, "m1")
	if p.NextCursor != "" {
		t.Fatal("最后一页不应有游标")
	}
	if _, err = d.Messages(ctx, store.MessageFilter{Cursor: "???"}); !errors.Is(err, store.ErrInvalid) {
		t.Fatalf("错误游标未被拒绝：%v", err)
	}
	yes, no := true, false
	p, err = d.Messages(ctx, store.MessageFilter{AccountID: "a", FolderID: "a-in", Unread: &yes, Starred: &yes, HasAttachments: &yes})
	assertIDs(p, err, "m2")
	p, err = d.Messages(ctx, store.MessageFilter{AccountID: "a", FolderID: "a-in", Unread: &no, Starred: &no, HasAttachments: &no})
	assertIDs(p, err, "m1")
	p, err = d.Search(ctx, "report sally blair budget", store.MessageFilter{Role: store.RoleInbox})
	assertIDs(p, err, "m2")
	p, err = d.Search(ctx, `sally OR "`, store.MessageFilter{})
	assertIDs(p, err)
	m.Text = "replacement content"
	requireOK(t, d.SaveMessage(ctx, m))
	p, err = d.Search(ctx, "budget", store.MessageFilter{})
	assertIDs(p, err)
	p, err = d.Search(ctx, "replacement", store.MessageFilter{})
	assertIDs(p, err, "m2")
	attachment := store.Attachment{ID: "file", MessageID: m.ID, Filename: "file.txt"}
	requireOK(t, d.SaveAttachment(ctx, attachment))
	if a, err := d.Attachment(ctx, m.ID, "file"); err != nil || a != attachment {
		t.Fatalf("附件元数据不正确：%v", err)
	}
	requireOK(t, d.DeleteAccount(ctx, "a"))
	if _, err = d.Attachment(ctx, m.ID, "file"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("未级联删除附件：%v", err)
	}
	p, err = d.Search(ctx, "replacement", store.MessageFilter{})
	assertIDs(p, err)
}

func TestAuthTransactions(t *testing.T) {
	ctx := context.Background()
	d := openTestDB(t, filepath.Join(t.TempDir(), "auth.db"))
	now := time.Now().UTC().Truncate(time.Microsecond)
	session := func(i byte) store.Session {
		return store.Session{TokenHash: [32]byte{i}, CreatedAt: now, ExpiresAt: now.Add(time.Hour)}
	}
	first := session(1)
	invalid := session(9)
	invalid.ExpiresAt = now
	installHash := make([]byte, 32)
	requireOK(t, d.SaveInstallHash(ctx, installHash))
	if err := d.Initialize(ctx, store.AuthState{Username: "admin", PasswordHash: "mock-hash"}, invalid, installHash); !errors.Is(err, store.ErrInvalid) {
		t.Fatalf("无效会话未被拒绝：%v", err)
	}
	st, err := d.AuthState(ctx)
	requireOK(t, err)
	if st.Revision != 0 {
		t.Fatal("会话创建失败时未回滚初始化")
	}
	requireOK(t, d.Initialize(ctx, store.AuthState{Username: "admin", PasswordHash: "mock-hash"}, first, installHash))
	if err := d.Initialize(ctx, store.AuthState{Username: "admin", PasswordHash: "another-mock-hash"}, session(2), installHash); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("重复初始化未被拒绝：%v", err)
	}
	st, err = d.AuthState(ctx)
	requireOK(t, err)
	st.TOTP = []byte{1, 2}
	requireOK(t, d.SaveAuth(ctx, st, first, now, store.KeepCurrentSession))
	if err := d.CreateSession(ctx, session(3), st.Revision, nil); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("旧认证版本仍可创建会话：%v", err)
	}
	st, err = d.AuthState(ctx)
	requireOK(t, err)
	step := int64(1234)
	if err := d.CreateSession(ctx, invalid, st.Revision, &step); !errors.Is(err, store.ErrInvalid) {
		t.Fatalf("无效会话未被拒绝：%v", err)
	}
	requireOK(t, d.CreateSession(ctx, session(3), st.Revision, &step))
	st, err = d.AuthState(ctx)
	requireOK(t, err)
	if err := d.CreateSession(ctx, session(4), st.Revision, &step); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("TOTP 步没有被原子消费：%v", err)
	}
	requireOK(t, d.DeleteSession(ctx, first.TokenHash))
	if err := d.SaveAuth(ctx, st, first, now, store.KeepSessions); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("已撤销会话仍可写入认证状态：%v", err)
	}
}

func TestMetadataRepositories(t *testing.T) {
	ctx := context.Background()
	d := openTestDB(t, filepath.Join(t.TempDir(), "metadata.db"))
	a := store.Account{ID: "a", Email: "a@example.test", SealedCredentials: []byte{1, 2, 3}}
	requireOK(t, d.SaveAccount(ctx, a))
	accounts, err := d.Accounts(ctx)
	requireOK(t, err)
	a.Revision = 1
	if !reflect.DeepEqual(accounts, []store.Account{a}) {
		t.Fatal("账户或加密凭据未正确保存")
	}
	f := store.Folder{ID: "inbox", AccountID: a.ID, Path: "INBOX", Role: store.RoleInbox}
	requireOK(t, d.SaveFolder(ctx, f))
	folders, err := d.Folders(ctx, a.ID)
	requireOK(t, err)
	if !reflect.DeepEqual(folders, []store.Folder{f}) {
		t.Fatal("文件夹未正确保存")
	}
	requireOK(t, d.DeleteFolder(ctx, f.ID))
	p := store.PushSubscription{Endpoint: "https://example.test/push", Auth: "dummy", CreatedAt: time.Now().UTC().Truncate(time.Second)}
	requireOK(t, d.SavePushSubscription(ctx, p))
	ps, err := d.PushSubscriptions(ctx)
	requireOK(t, err)
	if !reflect.DeepEqual(ps, []store.PushSubscription{p}) {
		t.Fatal("推送订阅未正确保存")
	}
	requireOK(t, d.DeletePushSubscription(ctx, p.Endpoint))
	u := store.Upload{ID: "u", Filename: "foo.txt", ExpiresAt: time.Now().UTC().Add(time.Hour).Truncate(time.Microsecond)}
	requireOK(t, d.SaveUpload(ctx, u))
	if got, err := d.Upload(ctx, u.ID, u.ExpiresAt.Add(-time.Second)); err != nil || got != u {
		t.Fatalf("上传元数据未正确保存：%v", err)
	}
	if _, err := d.Upload(ctx, u.ID, u.ExpiresAt); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("过期上传未被隐藏：%v", err)
	}
	requireOK(t, d.DeleteUpload(ctx, u.ID))
}
