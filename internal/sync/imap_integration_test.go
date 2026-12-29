//go:build integration

package sync

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	mailimap "smail/internal/mail/imap"
	mailsmtp "smail/internal/mail/smtp"
	"smail/internal/mail/transport"
	"smail/internal/store"
)

func TestIMAPSyncIntegration(t *testing.T) {
	host := os.Getenv("SMAIL_MAIL_INTEGRATION_HOST")
	if host == "" {
		t.Skip("请在 smail-test-net 内设置 SMAIL_MAIL_INTEGRATION_HOST")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)
	var nonce [8]byte
	_, err := rand.Read(nonce[:])
	must(t, err)
	tag := hex.EncodeToString(nonce[:])
	ownedFolder := "SMail-T12-" + tag
	firstID := "t12-idle-" + tag + "@test.local"
	secondID := "t12-write-" + tag + "@test.local"
	a := store.Account{ID: "fixture-alice", Email: "alice@test.local", Enabled: true,
		IMAP: store.ServerConfig{Host: host, Port: 993, Security: "tls", SkipTLSVerify: true}}
	connect := func(ctx context.Context, a store.Account, notify func()) (*imapclient.Client, error) {
		return mailimap.Open(ctx, transport.Dialer{}, a.IMAP, transport.Credentials{Username: a.Email, Password: "testpass"}, mailimap.Options{OnUpdate: notify})
	}
	remote, err := connect(ctx, a, nil)
	must(t, err)
	t.Cleanup(func() { _ = remote.Close() })
	if !remote.Caps().Has(imap.CapIdle) || !remote.Caps().Has(imap.CapUIDPlus) {
		t.Fatal("测试邮局必须支持 IDLE 与 UIDPLUS")
	}
	db := testDB(t)
	must(t, db.SaveAccount(ctx, a))
	record := &eventRecorder{}
	m := New(ctx, db, connect, Config{DisableBodyPrefetch: true, InitialLimit: 500, InboxInterval: 5 * time.Minute, Notifier: record}, testLogger())
	trashPath := ""
	ownTrash := false
	t.Cleanup(func() {
		end, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if err := m.Stop(end); err != nil {
			t.Error("同步停止失败：", err)
		}
		cleanup, err := connect(end, a, nil)
		if err != nil {
			t.Error("无法连接测试邮局清理本次邮件")
			return
		}
		defer cleanup.Close()
		for _, path := range []string{"INBOX", ownedFolder, trashPath} {
			if path == "" {
				continue
			}
			if _, err := cleanup.Select(path, nil).Wait(); err != nil {
				continue
			}
			for _, id := range []string{firstID, secondID} {
				uids, err := uidsByID(cleanup, id)
				if err != nil {
					t.Error("定位本次测试邮件失败：", err)
					continue
				}
				for _, uid := range uids {
					if err := deleteRemote(cleanup, imap.UIDSetNum(uid), uid); err != nil {
						t.Error("清理本次测试邮件失败：", err)
					}
				}
			}
		}
		if ownTrash {
			_ = cleanup.Delete(trashPath).Wait()
		}
		_ = cleanup.Delete(ownedFolder).Wait()
	})
	start := time.Now()
	must(t, m.Start())
	waitUntil(t, 12*time.Second, func() bool {
		a, err := db.Account(ctx, a.ID)
		return err == nil && a.Status == "ok" && a.LastSyncAt != nil
	})
	inbox := chooseFolder(t, db, a.ID, "INBOX")
	mail := sample(t, db, inbox.ID)
	names := []string{"attachments", "big5", "cid", "gb2312", "gbk", "html", "long", "malicious", "plain", "thread-reply", "thread-root", "unsubscribe"}
	for _, name := range names {
		item := mail["smail-"+name+"@test.local"]
		if item.ID == "" || item.BodyFetched {
			t.Fatalf("未同步到样例头部：%s", name)
		}
	}
	if item := mail["smail-gb2312@test.local"]; item.Subject != "简体中文测试" {
		t.Fatalf("GB2312 样例主题未正确解码：%q", item.Subject)
	}
	t.Log("GB2312 样例主题（eucgb2312_cn）：简体中文测试")
	if mail["smail-thread-root@test.local"].ThreadID != mail["smail-thread-reply@test.local"].ThreadID {
		t.Fatal("样例线程归并失败")
	}
	t.Logf("首次同步：12/12 封样例头部，耗时 %s（INBOX 缓存 %d 封）", time.Since(start).Round(time.Millisecond), len(mail))
	result, err := db.Search(ctx, "纯文本测试", store.MessageFilter{FolderID: inbox.ID})
	must(t, err)
	if len(result.Items) != 1 || result.Items[0].MessageIDHeader != "smail-plain@test.local" {
		t.Fatalf("中文 FTS：返回 %d 条，不符合样例", len(result.Items))
	}
	t.Logf("中文 FTS「纯文本测试」→ %d 条：%s", len(result.Items), result.Items[0].Subject)
	cid, err := m.FetchBody(ctx, mail["smail-cid@test.local"].ID)
	must(t, err)
	parts, err := db.Attachments(ctx, cid.ID)
	must(t, err)
	inline := false
	for _, part := range parts {
		inline = inline || part.Inline && part.ContentID != ""
	}
	if !inline || cid.HTML == "" || cid.Flags.Seen != mail["smail-cid@test.local"].Flags.Seen {
		t.Fatal("CID / HTML 或 PEEK 行为不正确")
	}
	// 非 IDLE 轮询设为五分钟；无手动触发的下列到达必须由服务器通知驱动。
	time.Sleep(150 * time.Millisecond)
	must(t, sendByBob(ctx, host, firstID, "SMail synthetic quarterly report "+tag))
	arrived := time.Now()
	var fresh store.Message
	waitUntil(t, 10*time.Second, func() bool { fresh = sample(t, db, inbox.ID)[firstID]; return fresh.ID != "" })
	t.Logf("Bob SMTP 投递后 IDLE 延迟：%s", time.Since(arrived).Round(time.Millisecond))
	result, err = db.Search(ctx, "synthetic quarterly report "+tag, store.MessageFilter{FolderID: inbox.ID})
	must(t, err)
	if len(result.Items) != 1 || result.Items[0].ID != fresh.ID {
		t.Fatal("英文 FTS 没有唯一命中测试邮件")
	}
	t.Logf("英文 FTS「synthetic quarterly report + 本次测试标识」→ %d 条", len(result.Items))
	uid := requireRemoteUID(t, remote, "INBOX", firstID)
	must(t, storeFlags(remote, imap.UIDSetNum(uid), imap.StoreFlagsAdd, imap.FlagSeen))
	m.Request(a.ID)
	waitUntil(t, 5*time.Second, func() bool { stored, err := db.Message(ctx, fresh.ID); return err == nil && stored.Flags.Seen })
	must(t, deleteRemote(remote, imap.UIDSetNum(uid), uid))
	m.Request(a.ID)
	waitUntil(t, 5*time.Second, func() bool { return sample(t, db, inbox.ID)[firstID].ID == "" })
	result, err = db.Search(ctx, "synthetic quarterly report "+tag, store.MessageFilter{})
	must(t, err)
	if len(result.Items) != 0 {
		t.Fatal("邮件删除后 FTS 仍可命中")
	}
	t.Log("服务器端标记、删除及 FTS 清除：通过")
	must(t, remote.Create(ownedFolder, nil).Wait())
	folders, err := db.Folders(ctx, a.ID)
	must(t, err)
	for _, f := range folders {
		if f.Role == store.RoleTrash && f.Selectable {
			trashPath = f.Path
			break
		}
	}
	if trashPath == "" {
		trashPath = ownedFolder + "/Trash"
		must(t, remote.Create(trashPath, nil).Wait())
		ownTrash = true
	}
	m.Request(a.ID)
	waitUntil(t, 6*time.Second, func() bool {
		folders, err := db.Folders(ctx, a.ID)
		if err != nil {
			return false
		}
		found, trash := false, false
		for _, f := range folders {
			found = found || f.Path == ownedFolder
			trash = trash || f.Path == trashPath && f.Role == store.RoleTrash
		}
		return found && trash
	})
	dest := chooseFolder(t, db, a.ID, ownedFolder)
	trash := chooseFolder(t, db, a.ID, trashPath)
	must(t, sendByBob(ctx, host, secondID, "SMail writeback test "+tag))
	m.Request(a.ID)
	waitUntil(t, 10*time.Second, func() bool { fresh = sample(t, db, inbox.ID)[secondID]; return fresh.ID != "" })
	yes, no := true, false
	must(t, m.SetFlags(ctx, fresh.ID, &yes, &yes))
	assertRemoteFlags(t, remote, "INBOX", secondID, true)
	must(t, m.SetFlags(ctx, fresh.ID, &no, &no))
	assertRemoteFlags(t, remote, "INBOX", secondID, false)
	must(t, m.Move(ctx, fresh.ID, dest.ID))
	requireRemoteUID(t, remote, dest.Path, secondID)
	assertRemoteAbsent(t, remote, "INBOX", secondID)
	fresh = sample(t, db, dest.ID)[secondID]
	if fresh.ID == "" {
		t.Fatal("目标文件夹未同步到刚移动的邮件")
	}
	must(t, m.Delete(ctx, fresh.ID))
	requireRemoteUID(t, remote, trashPath, secondID)
	assertRemoteAbsent(t, remote, dest.Path, secondID)
	fresh = sample(t, db, trash.ID)[secondID]
	if fresh.ID == "" {
		t.Fatal("回收站未同步到刚移动的邮件")
	}
	must(t, m.Delete(ctx, fresh.ID))
	assertRemoteAbsent(t, remote, trashPath, secondID)
	_, err = remote.Select("INBOX", &imap.SelectOptions{ReadOnly: true}).Wait()
	must(t, err)
	for _, name := range names {
		ids, err := uidsByID(remote, "smail-"+name+"@test.local")
		must(t, err)
		if len(ids) != 1 {
			t.Fatalf("共享样例完整性校验失败：%s", name)
		}
	}
	t.Log("写回设置/清除 Seen、Flagged、MOVE、移入回收站、彻底删除：通过；12 封共享样例仍在")
}

func sendByBob(ctx context.Context, host, id, subject string) error {
	client, err := mailsmtp.Open(ctx, transport.Dialer{}, store.ServerConfig{Host: host, Port: 465, Security: "tls", SkipTLSVerify: true},
		transport.Credentials{Username: "bob@test.local", Password: "testpass"}, 0)
	if err != nil {
		return err
	}
	defer client.Close()
	if err := client.Mail("bob@test.local", nil); err != nil {
		return err
	}
	if err := client.Rcpt("alice@test.local", nil); err != nil {
		return err
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	raw := fmt.Sprintf("From: bob@test.local\r\nTo: alice@test.local\r\nDate: %s\r\nMessage-ID: <%s>\r\nSubject: %s\r\n\r\nSMail integration fixture.\r\n", time.Now().Format(time.RFC1123Z), id, subject)
	if _, err := io.Copy(w, strings.NewReader(raw)); err != nil {
		return err
	}
	return w.Close()
}

func uidsByID(c *imapclient.Client, id string) ([]imap.UID, error) {
	found, err := c.UIDSearch(&imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: "Message-ID", Value: "<" + id + ">"}}}, nil).Wait()
	if err != nil {
		return nil, err
	}
	return found.AllUIDs(), nil
}

func requireRemoteUID(t *testing.T, c *imapclient.Client, path, id string) imap.UID {
	t.Helper()
	_, err := c.Select(path, nil).Wait()
	must(t, err)
	uids, err := uidsByID(c, id)
	must(t, err)
	if len(uids) != 1 {
		t.Fatalf("%s 中本次测试邮件数为 %d，期望 1", path, len(uids))
	}
	return uids[0]
}

func assertRemoteAbsent(t *testing.T, c *imapclient.Client, path, id string) {
	t.Helper()
	_, err := c.Select(path, &imap.SelectOptions{ReadOnly: true}).Wait()
	must(t, err)
	uids, err := uidsByID(c, id)
	must(t, err)
	if len(uids) != 0 {
		t.Fatalf("本次邮件仍存在于 %s", path)
	}
}

func assertRemoteFlags(t *testing.T, c *imapclient.Client, path, id string, want bool) {
	t.Helper()
	uid := requireRemoteUID(t, c, path, id)
	items, err := c.Fetch(imap.UIDSetNum(uid), &imap.FetchOptions{UID: true, Flags: true}).Collect()
	must(t, err)
	if len(items) != 1 {
		t.Fatal("服务器未返回测试邮件旗标")
	}
	f := flags(items[0].Flags)
	if f.Seen != want || f.Flagged != want {
		t.Fatalf("服务器旗标未更新为 %v", want)
	}
}
