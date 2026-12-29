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
	"strconv"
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

func sequence(t *testing.T, frame sseFrame) uint64 {
	t.Helper()
	id, err := strconv.ParseUint(frame.id, 10, 64)
	mustMail(t, err)
	return id
}

func TestSSEMailIntegration(t *testing.T) {
	host := os.Getenv("SMAIL_MAIL_INTEGRATION_HOST")
	if host == "" {
		t.Skip("需要 smail-test-net 上的测试邮局")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	t.Cleanup(cancel)
	var random [12]byte
	_, err := rand.Read(random[:])
	mustMail(t, err)
	tag := "smail-t40-" + hex.EncodeToString(random[:])
	mid := "<" + tag + "@test.local>"
	server := store.ServerConfig{Host: host, Port: 993, Security: "tls", SkipTLSVerify: true}
	attempted := false
	t.Cleanup(func() {
		cleanupSSEFixture(t, server, mid, tag, attempted)
	})
	db := testMailDB(t)
	dep := composeDependencies(t, db)
	bus := events.New()
	t.Cleanup(bus.Close)
	m := mailsync.New(ctx, db, dep.accounts.OpenIMAP, mailsync.Config{InboxInterval: 5 * time.Minute, Notifier: events.NewNotifier(bus, db)}, dep.logger)
	mustMail(t, m.Start())
	t.Cleanup(func() {
		done, end := context.WithTimeout(context.Background(), 5*time.Second)
		defer end()
		if err := m.Stop(done); err != nil {
			t.Error(err)
		}
	})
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
	t.Cleanup(h.Close)
	eventCtx, stopEvents := context.WithTimeout(ctx, 12*time.Second)
	t.Cleanup(stopEvents)
	response, stream := openSSE(t, eventCtx, h.Client(), h.URL, f.cookie, "")
	t.Cleanup(func() { _ = response.Body.Close() })
	attempted = true // SMTP 返回前也可能已经接受 DATA。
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

func cleanupSSEFixture(t *testing.T, server store.ServerConfig, mid, tag string, attempted bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 18*time.Second)
	defer cancel()
	c, err := mailimap.Open(ctx, transport.Dialer{}, server, transport.Credentials{Username: "alice@test.local", Password: "testpass"}, mailimap.Options{Timeout: 4 * time.Second})
	mustMail(t, err)
	defer c.Close()
	if !c.Caps().Has(imap.CapUIDPlus) {
		t.Fatal("共享邮局必须支持 UIDPLUS")
	}
	_, err = c.Select("INBOX", nil).Wait() // 明确用可写的新连接，不依赖测试中已有的选中状态。
	mustMail(t, err)
	if attempted {
		deadline := time.Now().Add(8 * time.Second)
		for {
			// 部分服务器将 Message-ID 的尖括号规范化；同时以唯一主题和信封精确核对应删的邮件。
			found, err := c.UIDSearch(&imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: "Subject", Value: tag}}}, nil).Wait()
			mustMail(t, err)
			var uids []imap.UID
			if all := found.AllUIDs(); len(all) > 0 {
				items, err := c.Fetch(imap.UIDSetNum(all...), &imap.FetchOptions{UID: true, Envelope: true}).Collect()
				mustMail(t, err)
				for _, item := range items {
					if item.Envelope != nil && item.Envelope.Subject == tag && strings.Trim(item.Envelope.MessageID, "<>") == strings.Trim(mid, "<>") {
						uids = append(uids, item.UID)
					}
				}
			}
			if len(uids) > 0 {
				set := imap.UIDSetNum(uids...)
				mustMail(t, c.Store(set, &imap.StoreFlags{Op: imap.StoreFlagsAdd, Silent: true, Flags: []imap.Flag{imap.FlagDeleted}}, nil).Close())
				mustMail(t, c.UIDExpunge(set).Close())
				break
			}
			if time.Now().After(deadline) {
				t.Error("SMTP 投递已尝试，但清理窗口内未找到本次邮件")
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	assertComposeSamples(t, c)
	all, err := c.UIDSearch(&imap.SearchCriteria{}, nil).Wait()
	mustMail(t, err)
	if n := len(all.AllUIDs()); n != 12 {
		t.Fatalf("SSE 清理后 Alice INBOX 有 %d 封，预期 12 封", n)
	}
	t.Log("SSE 清理后 Alice INBOX=12（12 封共享样例均在）")
}
