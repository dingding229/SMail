package sync

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"mime"
	"net"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"golang.org/x/text/encoding/simplifiedchinese"

	mailimap "smail/internal/mail/imap"
	"smail/internal/mail/transport"
	"smail/internal/store"
	"smail/internal/store/sqlite"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func testDB(t *testing.T) *sqlite.DB {
	t.Helper()
	db, err := sqlite.New(context.Background(), filepath.Join(t.TempDir(), "sync.db"))
	must(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func testLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func fixtureServer(t *testing.T) (store.ServerConfig, Connector) {
	t.Helper()
	return instrumentedFixture(t, nil)
}

func instrumentedFixture(t *testing.T, wrap func(imapserver.Session) imapserver.Session) (store.ServerConfig, Connector) {
	t.Helper()
	mem := imapmemserver.New()
	mem.AddUser(imapmemserver.NewUser("fixture", "fixture-only"))
	server := imapserver.New(&imapserver.Options{
		InsecureAuth: true, Logger: log.New(io.Discard, "", 0),
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			session := imapserver.Session(mem.NewSession())
			if wrap != nil {
				session = wrap(session)
			}
			return session, nil, nil
		},
	})
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	must(t, err)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = listener.Close(); _ = server.Close() })
	config := store.ServerConfig{Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port, Security: "none"}
	return config, func(ctx context.Context, a store.Account, notify func()) (*imapclient.Client, error) {
		return mailimap.Open(ctx, transport.Dialer{AllowLoopback: true}, a.IMAP, transport.Credentials{Username: "fixture", Password: "fixture-only"}, mailimap.Options{OnUpdate: notify})
	}
}

func rawMail(id, subject, body, charset, extra string) string {
	return "From: Sender <sender@fixture.test>\r\nTo: Receiver <recv@fixture.test>\r\nDate: Tue, 1 Jan 2019 12:00:00 +0000\r\nMessage-ID: <" + id + ">\r\nSubject: " + subject + "\r\nContent-Type: text/plain; charset=" + charset + "\r\nContent-Transfer-Encoding: 8bit\r\n" + extra + "\r\n" + body + "\r\n"
}

func upload(t *testing.T, client *imapclient.Client, folder, raw string) imap.UID {
	t.Helper()
	cmd := client.Append(folder, int64(len(raw)), nil)
	_, err := io.WriteString(cmd, raw)
	must(t, err)
	must(t, cmd.Close())
	data, err := cmd.Wait()
	must(t, err)
	return data.UID
}

func sample(t *testing.T, repo store.MessageRepository, folder string) map[string]store.Message {
	t.Helper()
	items, err := repo.Messages(context.Background(), store.MessageFilter{FolderID: folder, Limit: 200})
	must(t, err)
	out := make(map[string]store.Message, len(items.Items))
	for _, item := range items.Items {
		out[item.MessageIDHeader] = item
	}
	return out
}

func chooseFolder(t *testing.T, repo store.FolderRepository, account, path string) store.Folder {
	t.Helper()
	folders, err := repo.Folders(context.Background(), account)
	must(t, err)
	for _, f := range folders {
		if f.Path == path {
			return f
		}
	}
	t.Fatalf("缺少文件夹 %s", path)
	return store.Folder{}
}

func TestMemorySyncIncrementalAndMIME(t *testing.T) {
	ctx := context.Background()
	db := testDB(t)
	config, connect := fixtureServer(t)
	rec := &eventRecorder{}
	a := store.Account{ID: "memory", Enabled: true, IMAP: config}
	must(t, db.SaveAccount(ctx, a))
	a, err := db.Account(ctx, a.ID)
	must(t, err)
	writer, err := connect(ctx, a, nil)
	must(t, err)
	defer writer.Close()
	must(t, writer.Create("INBOX", nil).Wait())
	must(t, writer.Create("已发送邮件", nil).Wait())
	const inbox = "INBOX"
	for i := 1; i <= 3; i++ {
		upload(t, writer, inbox, rawMail(fmt.Sprintf("demo-%d@fixture.test", i), "Quarterly report", "Plain body detail", "utf-8", ""))
	}
	m := New(ctx, db, connect, Config{InitialLimit: 2, Notifier: rec}, testLogger())
	t.Cleanup(func() { _ = m.Stop(ctx) })
	scan, err := connect(ctx, a, nil)
	must(t, err)
	defer scan.Close()
	folders, err := m.listFolders(ctx, a, scan)
	must(t, err)
	if len(folders) != 2 {
		t.Fatalf("LIST 结果数量不正确：%d", len(folders))
	}
	if f := chooseFolder(t, db, a.ID, "已发送邮件"); f.Role != store.RoleSent {
		t.Fatalf("modified UTF-7 文件夹没有识别为已发送：%s", f.Role)
	}
	f := chooseFolder(t, db, a.ID, inbox)
	_, err = m.syncFolder(ctx, scan, &f)
	must(t, err)
	initial := sample(t, db, f.ID)
	if len(initial) != 2 || initial["demo-2@fixture.test"].ID == "" || initial["demo-3@fixture.test"].ID == "" || initial["demo-3@fixture.test"].BodyFetched {
		t.Fatal("首次同步未正确限制为最近两封头部")
	}
	// 过大的补充头部视为坏邮件，不能挡住本批其余 UID。
	upload(t, writer, inbox, rawMail("bad@fixture.test", "bad", "unused", "utf-8", "References: "+strings.Repeat("x", 132<<10)+"\r\n"))
	body, err := simplifiedchinese.GBK.NewEncoder().String("项目进度更新，已经确认交付时间。")
	must(t, err)
	sub, err := simplifiedchinese.GBK.NewEncoder().String("项目进度更新")
	must(t, err)
	upload(t, writer, inbox, rawMail("gbk@fixture.test", mime.BEncoding.Encode("gbk", sub), body, "gbk", "References: <demo-2@fixture.test>\r\n"))
	_, err = writer.Select(inbox, nil).Wait()
	must(t, err)
	must(t, storeFlags(writer, imap.UIDSetNum(imap.UID(initial["demo-2@fixture.test"].UID)), imap.StoreFlagsAdd, imap.FlagSeen))
	deleteUID := imap.UID(initial["demo-3@fixture.test"].UID)
	must(t, deleteRemote(writer, imap.UIDSetNum(deleteUID), deleteUID))
	_, err = m.syncFolder(ctx, scan, &f)
	must(t, err)
	increment := sample(t, db, f.ID)
	gbk := increment["gbk@fixture.test"]
	if len(increment) != 2 || gbk.Subject != "项目进度更新" || !increment["demo-2@fixture.test"].Flags.Seen || gbk.Flags.Seen || gbk.ThreadID != initial["demo-2@fixture.test"].ThreadID {
		t.Fatal("增量、旗标、坏邮件跳过、编码、主题串或删除结果不正确")
	}
	m.AccountChanged(a.ID)
	gbk, err = m.FetchBody(ctx, gbk.ID)
	must(t, err)
	if !gbk.BodyFetched || !strings.Contains(gbk.Text, "项目进度更新") || gbk.Snippet == "" || gbk.Flags.Seen {
		t.Fatal("GBK 正文或 PEEK 行为不正确")
	}
	for _, q := range []string{"进度更新", "进度", "交付时间", "quarterly report"} {
		matches, err := db.Search(ctx, q, store.MessageFilter{FolderID: f.ID})
		must(t, err)
		if len(matches.Items) != 1 {
			t.Fatalf("检索 %q 返回 %d 条", q, len(matches.Items))
		}
		if q == "quarterly report" && matches.Items[0].ID != initial["demo-2@fixture.test"].ID {
			t.Fatal("英文索引命中不符")
		}
		if q != "quarterly report" && matches.Items[0].ID != gbk.ID {
			t.Fatal("中文索引命中不符")
		}
	}
	must(t, m.Stop(ctx))
	old := f
	// 模拟远端重建后水位不同：原 UID 数据和 FTS 一起清除，并按新一代重取。
	f.UIDValidity++
	must(t, db.SaveFolder(ctx, f))
	_, err = m.syncFolder(ctx, scan, &f)
	must(t, err)
	if f.UIDValidity != old.UIDValidity || f.TotalCount != 1 || sample(t, db, f.ID)["gbk@fixture.test"].BodyFetched {
		t.Fatal("UIDVALIDITY 变化未重置该文件夹")
	}
	// 真实重建非 INBOX 文件夹时，远端可重用 UID，但 UIDVALIDITY 必须隔离两代邮件。
	previous := chooseFolder(t, db, a.ID, "已发送邮件")
	upload(t, writer, previous.Path, rawMail("before-recreate@fixture.test", "old generation", "old body", "utf-8", ""))
	_, err = m.syncFolder(ctx, scan, &previous)
	must(t, err)
	must(t, writer.Delete(previous.Path).Wait())
	must(t, writer.Create(previous.Path, nil).Wait())
	upload(t, writer, previous.Path, rawMail("after-recreate@fixture.test", "new generation", "new body", "utf-8", ""))
	recreated := previous
	_, err = m.syncFolder(ctx, scan, &recreated)
	must(t, err)
	rebuilt := sample(t, db, recreated.ID)
	if recreated.UIDValidity == previous.UIDValidity || len(rebuilt) != 1 || rebuilt["after-recreate@fixture.test"].ID == "" {
		t.Fatal("远端重建后没有隔离新旧 UIDVALIDITY")
	}
	must(t, writer.Rename("已发送邮件", "归档", nil).Wait())
	_, err = m.listFolders(ctx, a, scan)
	must(t, err)
	if f := chooseFolder(t, db, a.ID, "归档"); f.Role != store.RoleArchive {
		t.Fatal("文件夹改名没有重新识别角色")
	}
	must(t, writer.Delete("归档").Wait())
	folders, err = m.listFolders(ctx, a, scan)
	must(t, err)
	if len(folders) != 1 {
		t.Fatal("已删除文件夹未从本地清除")
	}
	if len(rec.Snapshot()) < 8 {
		t.Fatal("未发送同步事件")
	}
}

func waitUntil(t *testing.T, timeout time.Duration, test func() bool) {
	t.Helper()
	end := time.Now().Add(timeout)
	for !test() {
		if time.Now().After(end) {
			t.Fatal("等待同步结果超时")
		}
		time.Sleep(15 * time.Millisecond)
	}
}

func TestAuthFailureStopsUntilAccountChanges(t *testing.T) {
	ctx := context.Background()
	db := testDB(t)
	a := store.Account{ID: "locked", Enabled: true, Status: "ok"}
	must(t, db.SaveAccount(ctx, a))
	var attempts atomic.Int32
	connector := func(context.Context, store.Account, func()) (*imapclient.Client, error) {
		attempts.Add(1)
		return nil, &transport.Failure{Code: transport.AuthFailed, Message: "测试认证失败"}
	}
	m := New(ctx, db, connector, Config{}, testLogger())
	must(t, m.Start())
	t.Cleanup(func() { _ = m.Stop(ctx) })
	waitUntil(t, time.Second, func() bool {
		state, err := db.Account(ctx, a.ID)
		return err == nil && state.Status == "auth_error" && state.SyncAuthBlocked && state.LastError != ""
	})
	m.Request(a.ID)
	fresh, err := db.Account(ctx, a.ID)
	must(t, err)
	fresh.Label = "只改备注"
	must(t, db.UpdateAccount(ctx, fresh))
	m.AccountChanged(a.ID)
	time.Sleep(30 * time.Millisecond)
	if attempts.Load() != 1 {
		t.Fatal("认证失败后意外重试")
	}
	fresh, err = db.Account(ctx, a.ID)
	must(t, err)
	fresh.SyncAuthBlocked = false
	fresh.Status = "ok"
	must(t, db.UpdateAccount(ctx, fresh))
	m.AccountChanged(a.ID)
	waitUntil(t, time.Second, func() bool { return attempts.Load() == 2 })
}

func TestOptimisticRollback(t *testing.T) {
	ctx := context.Background()
	db := testDB(t)
	must(t, db.SaveAccount(ctx, store.Account{ID: "rollback", Enabled: true, SyncAuthBlocked: true, Status: "auth_error"}))
	source := store.Folder{ID: "source", AccountID: "rollback", Path: "INBOX", Selectable: true, Role: store.RoleInbox}
	trash := store.Folder{ID: "trash", AccountID: "rollback", Path: "Trash", Selectable: true, Role: store.RoleTrash}
	must(t, db.SaveFolder(ctx, source))
	must(t, db.SaveFolder(ctx, trash))
	item := store.Message{ID: "item", FolderID: source.ID, AccountID: source.AccountID, UID: 1, UIDValidity: 1, Date: time.Now(), Text: "rollback search term", BodyFetched: true}
	must(t, db.SaveMessage(ctx, item))
	must(t, db.SaveAttachment(ctx, store.Attachment{ID: "part", MessageID: item.ID, Filename: "fixture.txt"}))
	recorder := &eventRecorder{}
	network := errors.New("测试断开连接")
	m := New(ctx, db, func(context.Context, store.Account, func()) (*imapclient.Client, error) { return nil, network }, Config{Notifier: recorder}, testLogger())
	must(t, m.Start())
	defer m.Stop(ctx)
	yes := true
	if err := m.SetFlags(ctx, item.ID, &yes, &yes); !errors.Is(err, network) {
		t.Fatalf("未暴露写回失败：%v", err)
	}
	if err := m.Delete(ctx, item.ID); !errors.Is(err, network) {
		t.Fatalf("未暴露移动失败：%v", err)
	}
	current, err := db.Message(ctx, item.ID)
	must(t, err)
	parts, err := db.Attachments(ctx, item.ID)
	must(t, err)
	matches, err := db.Search(ctx, "rollback", store.MessageFilter{})
	must(t, err)
	if current.Flags.Seen || current.Flags.Flagged || len(parts) != 1 || len(matches.Items) != 1 {
		t.Fatal("乐观更新失败后未恢复旗标、附件或索引")
	}
	var changed, restored bool
	for _, event := range recorder.Snapshot() {
		changed = changed || event.Kind == FlagsChanged
		restored = restored || event.Kind == MessageRestored
	}
	if !changed || !restored {
		t.Fatal("未通知客户端回滚结果")
	}
}

func TestWorkerLifecycleAndManualSync(t *testing.T) {
	ctx := context.Background()
	db := testDB(t)
	config, connect := fixtureServer(t)
	a := store.Account{ID: "lifecycle", Enabled: true, IMAP: config}
	writer, err := connect(ctx, a, nil)
	must(t, err)
	defer writer.Close()
	must(t, writer.Create("INBOX", nil).Wait())
	must(t, writer.Create("Archive", nil).Wait())
	var connects atomic.Int32
	rec := &eventRecorder{}
	m := New(ctx, db, func(ctx context.Context, a store.Account, notify func()) (*imapclient.Client, error) {
		connects.Add(1)
		return connect(ctx, a, notify)
	}, Config{InboxInterval: 5 * time.Minute, Notifier: rec}, testLogger())
	must(t, m.Start())
	defer m.Stop(ctx)
	must(t, db.SaveAccount(ctx, a))
	m.AccountChanged(a.ID)
	waitUntil(t, 2*time.Second, func() bool { state, err := db.Account(ctx, a.ID); return err == nil && state.Status == "ok" })
	folder := chooseFolder(t, db, a.ID, "Archive")
	upload(t, writer, folder.Path, rawMail("manual@fixture.test", "manual trigger", "content", "utf-8", ""))
	m.Request(a.ID)
	waitUntil(t, 2*time.Second, func() bool { return sample(t, db, folder.ID)["manual@fixture.test"].ID != "" })
	change := func(enabled bool) {
		fresh, err := db.Account(ctx, a.ID)
		must(t, err)
		fresh.Enabled = enabled
		if !enabled {
			fresh.Status = "disabled"
		}
		must(t, db.UpdateAccount(ctx, fresh))
		m.AccountChanged(a.ID)
	}
	stamp := func() time.Time {
		a, err := db.Account(ctx, a.ID)
		must(t, err)
		if a.LastSyncAt != nil {
			return *a.LastSyncAt
		}
		return time.Time{}
	}
	before := stamp()
	change(true)
	waitUntil(t, 2*time.Second, func() bool { return stamp().After(before) })
	change(false)
	disabledCount := connects.Load()
	m.Request(a.ID)
	var disabled bool
	for _, e := range rec.Snapshot() {
		disabled = disabled || e.Kind == AccountStatusChanged && e.Status == "disabled"
	}
	if connects.Load() != disabledCount || !disabled {
		t.Fatal("停用账户后未取消重试或通知状态")
	}
	before = stamp()
	change(true)
	waitUntil(t, 2*time.Second, func() bool { return stamp().After(before) && connects.Load() > disabledCount })
	must(t, db.DeleteAccount(ctx, a.ID))
	m.AccountChanged(a.ID)
	stop, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	must(t, m.Stop(stop))
	if _, err := db.Folder(ctx, folder.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("删除账户后 worker 重新写入文件夹")
	}
}

func TestSyncRepairsStoredEncodedSubject(t *testing.T) {
	ctx := context.Background()
	db := testDB(t)
	config, connect := fixtureServer(t)
	a := store.Account{ID: "charset-repair", Enabled: true, IMAP: config}
	must(t, db.SaveAccount(ctx, a))
	c, err := connect(ctx, a, nil)
	must(t, err)
	defer c.Close()
	must(t, c.Create("INBOX", nil).Wait())
	const encoded = "=?eucgb2312_cn?b?vPLM5dbQzsSy4srU?="
	const subject = "简体中文测试"
	const mid = "charset-repair@fixture.test"
	upload(t, c, "INBOX", rawMail(mid, encoded, "fixture body", "utf-8", ""))
	m := New(ctx, db, connect, Config{}, testLogger())
	t.Cleanup(func() { _ = m.Stop(ctx) })
	_, err = m.listFolders(ctx, a, c)
	must(t, err)
	f := chooseFolder(t, db, a.ID, "INBOX")
	_, err = m.syncFolder(ctx, c, &f)
	must(t, err)
	first := sample(t, db, f.ID)[mid]
	if first.Subject != subject {
		t.Fatalf("首次同步主题为 %q，期望 %q", first.Subject, subject)
	}
	// 模拟升级前的缓存，包括已拉取的正文和附件。
	first.Subject, first.Text, first.BodyFetched = encoded, "cached body", true
	must(t, db.RestoreMessage(ctx, first, []store.Attachment{{ID: "cached-part", MessageID: first.ID, Filename: "fixture.txt"}}))
	_, err = m.syncFolder(ctx, c, &f)
	must(t, err)
	repaired, err := db.Message(ctx, first.ID)
	must(t, err)
	parts, err := db.Attachments(ctx, first.ID)
	must(t, err)
	if repaired.Subject != subject || !repaired.BodyFetched || repaired.Text != first.Text || len(parts) != 1 || parts[0].ID != "cached-part" {
		t.Fatal("增量同步没有修复主题，或改动了已缓存的正文和附件")
	}
	page, err := db.Search(ctx, subject, store.MessageFilter{FolderID: f.ID})
	must(t, err)
	if len(page.Items) != 1 || page.Items[0].ID != first.ID {
		t.Fatal("已修复主题没有重新进入全文索引")
	}
}
