//go:build integration

package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"smail/internal/events"
	mailimap "smail/internal/mail/imap"
	mailsmtp "smail/internal/mail/smtp"
	"smail/internal/mail/transport"
	"smail/internal/mailview"
	"smail/internal/settings"
	"smail/internal/store"
	mailsync "smail/internal/sync"
)

func TestSSEMailIntegration(t *testing.T) {
	host := os.Getenv("SMAIL_MAIL_INTEGRATION_HOST")
	if host == "" {
		t.Skip("需要 smail-test-net 上的测试邮局")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	var random [12]byte
	_, err := rand.Read(random[:])
	mustMail(t, err)
	tag := "smail-t40-" + hex.EncodeToString(random[:])
	mid := "<" + tag + "@test.local>"
	server := store.ServerConfig{Host: host, Port: 993, Security: "tls", SkipTLSVerify: true}
	remote, err := mailimap.Open(ctx, transport.Dialer{}, server, transport.Credentials{Username: "alice@test.local", Password: "testpass"}, mailimap.Options{})
	mustMail(t, err)
	defer remote.Close()
	if !remote.Caps().Has(imap.CapUIDPlus) {
		t.Fatal("共享邮局必须支持 UIDPLUS")
	}
	_, err = remote.Select("INBOX", nil).Wait()
	mustMail(t, err)
	defer func() {
		uids, err := findComposeRemote(remote, mid)
		if err != nil {
			t.Error("查找本次测试邮件失败")
			return
		}
		if len(uids) > 0 {
			uidSet := imap.UIDSetNum(uids...)
			if err := remote.Store(uidSet, &imap.StoreFlags{Op: imap.StoreFlagsAdd, Silent: true, Flags: []imap.Flag{imap.FlagDeleted}}, nil).Close(); err != nil {
				t.Error("未能标记本次邮件用于清理")
				return
			}
			if err := remote.UIDExpunge(uidSet).Close(); err != nil {
				t.Error("未能清理本次测试邮件")
				return
			}
		}
		assertComposeSamples(t, remote)
		t.Log("清理本次唯一 Message-ID；12 封共享样例仍在")
	}()
	db := testMailDB(t)
	dep := composeDependencies(t, db)
	bus := events.New()
	defer bus.Close()
	m := mailsync.New(ctx, db, dep.accounts.OpenIMAP, mailsync.Config{InboxInterval: 5 * time.Minute, Notifier: events.NewNotifier(bus, db)}, dep.logger)
	mustMail(t, m.Start())
	defer func() {
		done, end := context.WithTimeout(context.Background(), 5*time.Second)
		defer end()
		if err := m.Stop(done); err != nil {
			t.Error(err)
		}
	}()
	dep.accounts.SetSyncControl(m)
	cache, err := mailview.NewCache(t.TempDir(), 1<<20)
	mustMail(t, err)
	f := newRealtimeFixture(t, db, dep, &RealtimeOptions{Bus: bus, Settings: settings.New(db, nil)}, &MailOptions{Repo: db, Search: db, Sync: m, Cache: cache, Signer: mailview.NewSigner(dep.key)})
	accountID := createComposeAccount(t, f, "alice@test.local", "SSE 测试账户", host)
	pollMail(t, 10*time.Second, func() bool {
		account, err := db.Account(ctx, accountID)
		return err == nil && account.Status == "ok" && account.LastSyncAt != nil
	})
	folders, err := db.Folders(ctx, accountID)
	mustMail(t, err)
	var inbox store.Folder
	for _, f := range folders {
		if f.Role == store.RoleInbox {
			inbox = f
			break
		}
	}
	if inbox.ID == "" || inbox.TotalCount < 12 {
		t.Fatal("初始同步未找到共享样例")
	}
	h := httptest.NewServer(f)
	defer h.Close()
	eventCtx, stopEvents := context.WithTimeout(ctx, 12*time.Second)
	defer stopEvents()
	response, stream := openSSE(t, eventCtx, h.Client(), h.URL, f.cookie, "")
	defer response.Body.Close()
	mustMail(t, deliverSSEFixture(ctx, host, mid, tag))
	accepted := time.Now()
	var incoming messageSummary
	newFrame := waitSSE(t, stream, "message.new", func(frame sseFrame) bool {
		mustMail(t, json.Unmarshal([]byte(frame.data), &incoming))
		return incoming.Subject == tag
	})
	delay := time.Since(accepted)
	if delay > 10*time.Second || incoming.ID == "" || incoming.FolderID != inbox.ID || incoming.Flags.Seen {
		t.Fatal("超过延迟要求或新邮件事件数据不符")
	}
	t.Logf("Bob SMTP 确认投递 → message.new：%s", delay.Round(time.Millisecond))
	folderFrame := waitSSE(t, stream, "folder.updated", func(frame sseFrame) bool {
		var folder folderResponse
		mustMail(t, json.Unmarshal([]byte(frame.data), &folder))
		return folder.ID == inbox.ID && folder.UnreadCount == inbox.UnreadCount+1 && folder.TotalCount == inbox.TotalCount+1
	})
	if sequence(t, folderFrame) <= sequence(t, newFrame) {
		t.Fatal("文件夹更新没有排在新邮件之后")
	}
	t.Logf("随后收到 folder.updated：未读数 %d → %d", inbox.UnreadCount, inbox.UnreadCount+1)
	f.call(t, "PATCH", "/api/v1/messages/"+incoming.ID, `{"seen":true}`, true, 204)
	waitSSE(t, stream, "message.updated", func(frame sseFrame) bool {
		var data struct {
			ID    string       `json:"id"`
			Flags messageFlags `json:"flags"`
		}
		mustMail(t, json.Unmarshal([]byte(frame.data), &data))
		return data.ID == incoming.ID && data.Flags.Seen
	})
	t.Log("PATCH 已读 → message.updated(flags.seen=true)")
}

func deliverSSEFixture(ctx context.Context, host, mid, subject string) error {
	c, err := mailsmtp.Open(ctx, transport.Dialer{}, store.ServerConfig{Host: host, Port: 465, Security: "tls", SkipTLSVerify: true}, transport.Credentials{Username: "bob@test.local", Password: "testpass"}, 0)
	if err != nil {
		return err
	}
	defer c.Close()
	if err = c.Mail("bob@test.local", nil); err != nil {
		return err
	}
	if err = c.Rcpt("alice@test.local", nil); err != nil {
		return err
	}
	out, err := c.Data()
	if err != nil {
		return err
	}
	body := fmt.Sprintf("From: bob@test.local\r\nTo: alice@test.local\r\nDate: %s\r\nMessage-ID: %s\r\nSubject: %s\r\n\r\nSMail SSE fixture.\r\n", time.Now().Format(time.RFC1123Z), mid, subject)
	if _, err = io.Copy(out, strings.NewReader(body)); err != nil {
		return err
	}
	return out.Close()
}
