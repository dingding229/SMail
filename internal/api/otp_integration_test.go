//go:build integration

package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"smail/internal/events"
	mailimap "smail/internal/mail/imap"
	mailsmtp "smail/internal/mail/smtp"
	"smail/internal/mail/transport"
	"smail/internal/mailview"
	"smail/internal/otp"
	"smail/internal/settings"
	"smail/internal/store"
	mailsync "smail/internal/sync"
)

func TestOTPPreviewIntegration(t *testing.T) {
	host := os.Getenv("SMAIL_MAIL_INTEGRATION_HOST")
	if host == "" {
		t.Skip("需要共享测试邮局")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	t.Cleanup(cancel)
	var nonce [10]byte
	_, err := rand.Read(nonce[:])
	mustMail(t, err)
	tag := "smail-t17-" + hex.EncodeToString(nonce[:])
	srv := store.ServerConfig{Host: host, Port: 993, Security: "tls", SkipTLSVerify: true}
	remote, err := mailimap.Open(ctx, transport.Dialer{}, srv, transport.Credentials{Username: "alice@test.local", Password: "testpass"}, mailimap.Options{})
	mustMail(t, err)
	t.Cleanup(func() { _ = remote.Close() })
	if !remote.Caps().Has(imap.CapUIDPlus) {
		t.Fatal("共享邮局必须支持 UIDPLUS")
	}
	t.Cleanup(func() {
		cleanComposeMail(t, []*imapclient.Client{remote}, tag)
		assertComposeSamples(t, remote)
		all, err := remote.UIDSearch(&imap.SearchCriteria{}, nil).Wait()
		mustMail(t, err)
		if n := len(all.AllUIDs()); n != 12 {
			t.Fatalf("Alice INBOX 清理后存在 %d 封，预期 12", n)
		}
		t.Log("清理后 Alice INBOX=12（共享样例均在）")
	})
	db := testMailDB(t)
	dep := composeDependencies(t, db)
	bus := events.New()
	t.Cleanup(bus.Close)
	manager := mailsync.New(ctx, db, dep.accounts.OpenIMAP, mailsync.Config{Notifier: events.NewNotifier(bus, db), DisableBodyPrefetch: true}, dep.logger)
	mustMail(t, manager.Start())
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		mustMail(t, manager.Stop(ctx))
	})
	dep.accounts.SetSyncControl(manager)
	cache, err := mailview.NewCache(t.TempDir(), 1<<20)
	mustMail(t, err)
	var future atomic.Bool
	clock := func() time.Time {
		if future.Load() {
			return time.Now().Add(time.Hour)
		}
		return time.Now()
	}
	f := newRealtimeFixture(t, db, dep, &RealtimeOptions{Bus: bus, Settings: settings.New(db, nil)}, &MailOptions{Repo: db, Search: db, Sync: manager, Signer: mailview.NewSigner(dep.key), Cache: cache, Now: clock})
	accountID := createComposeAccount(t, f, "alice@test.local", "OTP 测试", host)
	pollMail(t, 8*time.Second, func() bool {
		a, err := db.Account(ctx, accountID)
		return err == nil && a.Status == "ok" && a.LastSyncAt != nil
	})
	httpServer := httptest.NewServer(f)
	t.Cleanup(httpServer.Close)
	res, stream := openSSE(t, ctx, httpServer.Client(), httpServer.URL, f.cookie, "")
	t.Cleanup(func() { _ = res.Body.Close() })
	type sample struct {
		kind, subject, body, code string
		html                      bool
	}
	fixtures := []sample{
		{"en", "你的临时 ChatGPT 登录代码", "<p>输入此临时验证码以继续：</p><p><b>635819</b></p><p>5 分钟内有效。</p>", "635819", true},
		{"order", "订单通知", "您有一笔订单，订单号 795618。", "", false},
		{"zh", "设备验证", "您的登录验证码为 482913，6 分钟内有效。", "482913", false},
	}
	var chinese store.Message
	var english store.Message
	var lastEventID string
	for i, item := range fixtures {
		if i == 2 {
			time.Sleep(1100 * time.Millisecond)
		} // Dovecot INTERNALDATE 精度为秒。
		id := tag + "-" + item.kind + "@test.local"
		mustMail(t, deliverOTPFixture(ctx, host, id, item.subject+" "+tag, item.body, item.html, time.Now().Add(-time.Duration(i)*time.Hour)))
		var found store.Message
		pollMail(t, 6*time.Second, func() bool {
			page, err := db.Messages(ctx, store.MessageFilter{AccountID: accountID, Role: store.RoleInbox, Limit: 50})
			if err != nil {
				return false
			}
			for _, m := range page.Items {
				if m.MessageIDHeader == id && m.SnippetReady {
					found = m
					return true
				}
			}
			return false
		})
		if found.BodyFetched || found.Snippet == "" || found.Flags.Seen || (item.code == "" && found.OTP != nil) || (item.code != "" && (found.OTP == nil || found.OTP.Code != item.code)) {
			t.Fatalf("%s 摘要、提取或 PEEK 行为不正确", item.kind)
		}
		frame := waitSSE(t, stream, "message.updated", func(frame sseFrame) bool {
			var update struct {
				ID, Snippet string
				OTP         *otp.Otp
			}
			mustMail(t, json.Unmarshal([]byte(frame.data), &update))
			if update.ID != found.ID || update.Snippet == "" {
				return false
			}
			if (found.OTP == nil) != (update.OTP == nil) || found.OTP != nil && update.OTP.Code != found.OTP.Code {
				t.Fatal("SSE 摘要与验证码不一致")
			}
			return true
		})
		if i == 0 {
			lastEventID = frame.id
			english = found
		}
		if i == 2 {
			chinese = found
		}
	}
	if chinese.OTP == nil || !chinese.OTP.ExpiresAt.Equal(chinese.ReceiptTime().Add(6*time.Minute)) {
		t.Fatal("中文验证码有效期未按收信时间计算")
	}
	latest := func(status int) *httptest.ResponseRecorder {
		return f.call(t, "GET", "/api/v1/messages/otp/latest", "", true, status)
	}
	var result struct {
		MessageID  string
		ReceivedAt time.Time
		OTP        *otp.Otp
	}
	mustMail(t, json.Unmarshal(latest(200).Body.Bytes(), &result))
	if result.MessageID != chinese.ID || result.OTP == nil || !result.ReceivedAt.Equal(chinese.ReceiptTime()) {
		t.Fatal("最新验证码应按收信时间返回中文邮件，而非 Date 头")
	}
	query := "/api/v1/messages?accountId=" + accountID + "&role=inbox"
	var listed messagePageResponse
	mustMail(t, json.Unmarshal(f.call(t, "GET", query, "", true, 200).Body.Bytes(), &listed))
	listOK := false
	for _, item := range listed.Items {
		if item.ID == chinese.ID {
			listOK = item.OTP != nil && item.Snippet != ""
		}
	}
	if !listOK {
		t.Fatal("消息列表未展示后台预取结果")
	}
	detailWithOTP := f.call(t, "GET", "/api/v1/messages/"+english.ID, "", true, 200)
	var loaded messageDetail
	mustMail(t, json.Unmarshal(detailWithOTP.Body.Bytes(), &loaded))
	cached, err := db.Message(ctx, english.ID)
	mustMail(t, err)
	if !cached.BodyFetched || loaded.OTP == nil || loaded.OTP.Code != "635819" || !loaded.OTP.ExpiresAt.Equal(english.OTP.ExpiresAt) {
		t.Fatal("拉取正文后没有保留正确的验证码和有效期")
	}

	future.Store(true)
	latest(204)
	expired := f.call(t, "GET", "/api/v1/messages/"+english.ID, "", true, 200)
	if !strings.Contains(expired.Body.String(), `"code":"635819"`) {
		t.Fatal("过期验证码必须继续出现在详情中")
	}
	expiredList := f.call(t, "GET", "/api/v1/messages?role=inbox", "", true, 200)
	if !strings.Contains(expiredList.Body.String(), `"code":"635819"`) {
		t.Fatal("过期验证码必须继续出现在列表中")
	}
	future.Store(false)
	f.call(t, "PUT", "/api/v1/settings", `{"otpExtraction":false}`, true, 200)
	latest(204)
	detail := f.call(t, "GET", "/api/v1/messages/"+chinese.ID, "", true, 200)
	if !strings.Contains(detail.Body.String(), `"otp":null`) {
		t.Fatal("关闭提取后详情仍返回 OTP")
	}
	replayRes, replay := openSSE(t, ctx, httpServer.Client(), httpServer.URL, f.cookie, lastEventID)
	t.Cleanup(func() { _ = replayRes.Body.Close() })
	waitSSE(t, replay, "message.updated", func(frame sseFrame) bool {
		var update struct {
			ID, Snippet string
			OTP         *otp.Otp
		}
		mustMail(t, json.Unmarshal([]byte(frame.data), &update))
		if update.ID == chinese.ID && update.Snippet != "" {
			if update.OTP != nil || !strings.Contains(frame.data, `"otp":null`) {
				t.Fatal("关闭提取后 SSE 重放泄露了 OTP")
			}
			return true
		}
		return false
	})
	_, err = remote.Select("INBOX", &imap.SelectOptions{ReadOnly: true}).Wait()
	mustMail(t, err)
	for _, item := range fixtures {
		ids, err := findComposeRemote(remote, "<"+tag+"-"+item.kind+"@test.local>")
		mustMail(t, err)
		if len(ids) != 1 || hasComposeFlag(t, remote, ids[0], imap.FlagSeen) {
			t.Fatal("服务器上测试邮件丢失或设置了 Seen")
		}
	}
	t.Log("3 封摘要非空：中英验证码识别、订单号拒绝；收信时间最新为中文邮件，过期/关闭均返回 204，SSE 更新和重放通过")
	t.Log("服务器端 3 封测试邮件均无 Seen（包括详情读取过的中文邮件）")
}

func deliverOTPFixture(ctx context.Context, host, id, title, text string, html bool, headerDate time.Time) error {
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
	w, err := c.Data()
	if err != nil {
		return err
	}
	kind := "text/plain"
	if html {
		kind = "text/html"
	}
	raw := fmt.Sprintf("From: Bob <bob@test.local>\r\nTo: Alice <alice@test.local>\r\nDate: %s\r\nMessage-ID: <%s>\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: %s; charset=UTF-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n%s\r\n", headerDate.Format(time.RFC1123Z), id, mime.BEncoding.Encode("UTF-8", title), kind, text)
	if _, err := io.WriteString(w, raw); err != nil {
		return err
	}
	return w.Close()
}
