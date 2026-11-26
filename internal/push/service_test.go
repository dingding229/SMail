package push

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"smail/internal/crypto"
	"smail/internal/netguard"
	"smail/internal/otp"
	"smail/internal/settings"
	"smail/internal/store"
	"smail/internal/store/sqlite"
	mailsync "smail/internal/sync"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func pushFixture(t *testing.T) (*Service, *sqlite.DB, *crypto.Cipher) {
	t.Helper()
	ctx := context.Background()
	db, err := sqlite.New(ctx, filepath.Join(t.TempDir(), "push.db"))
	must(t, err)
	t.Cleanup(func() { _ = db.Close() })
	cipher, err := crypto.New([32]byte{4, 1})
	must(t, err)
	s, err := New(ctx, db, cipher, "mailto:admin@test.local", nil)
	must(t, err)
	return s, db, cipher
}

func TestVAPIDEncryptedAndReused(t *testing.T) {
	s, db, cipher := pushFixture(t)
	ctx := context.Background()
	raw, err := db.Setting(ctx, vapidSetting)
	must(t, err)
	if bytes.Contains(raw, []byte(s.keys.Private)) || bytes.Contains(raw, []byte(s.keys.Public)) {
		t.Fatal("VAPID 密钥以明文保存")
	}
	again, err := New(ctx, db, cipher, "admin@test.local", nil)
	must(t, err)
	if s.keys != again.keys || s.PublicKey() == "" {
		t.Fatal("重启没有复用 VAPID 密钥")
	}
}

func TestPushMergesAndCleansExpiredSubscriptions(t *testing.T) {
	s, db, _ := pushFixture(t)
	ctx := context.Background()
	must(t, db.SaveAccount(ctx, store.Account{ID: "acct", Label: "工作邮箱", Enabled: true}))
	must(t, db.SaveFolder(ctx, store.Folder{ID: "inbox", AccountID: "acct", Path: "INBOX", Role: store.RoleInbox}))
	must(t, db.SaveMessage(ctx, store.Message{ID: "last", AccountID: "acct", FolderID: "inbox", UID: 1, UIDValidity: 1, Date: time.Now(), Subject: strings.Repeat("中", 100), From: store.Address{Name: "测试发件人"}}))
	var expired, retry, good atomic.Int32
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.Header.Get("Content-Encoding") != "aes128gcm" || !strings.Contains(r.Header.Get("Authorization"), "vapid") {
			t.Error("推送请求缺少加密或 VAPID")
		}
		body, err := io.ReadAll(r.Body)
		if err != nil || len(body) < 100 || bytes.Contains(body, []byte("工作邮箱")) {
			t.Error("推送请求不是加密负载")
		}
		switch r.URL.Path {
		case "/expired":
			expired.Add(1)
			w.WriteHeader(http.StatusGone)
		case "/retry":
			if retry.Add(1)%2 == 1 {
				w.WriteHeader(http.StatusTooManyRequests)
			} else {
				w.WriteHeader(http.StatusServiceUnavailable)
			}
		default:
			good.Add(1)
			w.WriteHeader(http.StatusCreated)
		}
	}))
	defer upstream.Close()
	// 生产的公网拨号规则不变；测试输送到隔离的 TLS 回环服务。
	s.client = upstream.Client()
	s.retryBase = time.Millisecond
	p256, err := ecdh.P256().GenerateKey(rand.Reader)
	must(t, err)
	p := base64.RawURLEncoding.EncodeToString(p256.PublicKey().Bytes())
	auth := base64.RawURLEncoding.EncodeToString(make([]byte, 16))
	for _, path := range []string{"expired", "retry", "good"} {
		sub := store.PushSubscription{Endpoint: "https://fixture.example/" + path, P256DH: p, Auth: auth, CreatedAt: time.Now().UTC()}
		must(t, db.SavePushSubscription(ctx, sub))
	}
	// 保留测试服务器 TLS 主机名，但让 service 看到语法有效的公网 endpoint。
	s.client.Transport = redirectTestTransport{upstream.Client().Transport, strings.TrimPrefix(upstream.URL, "https://")}
	now := time.Now()
	jobs := make(chan group, 2)
	s.Notify(ctx, mailsync.Event{Kind: mailsync.NewMail, AccountID: "acct", MessageID: "history"})
	s.Notify(ctx, mailsync.Event{Kind: mailsync.FlagsChanged, AccountID: "acct", MessageID: "changed", LiveInbox: true})
	if len(s.pending) != 0 {
		t.Fatal("历史或非新邮件事件进入推送队列")
	}
	s.queue(mailsync.Event{AccountID: "acct", MessageID: "first"}, now)
	s.queue(mailsync.Event{AccountID: "acct", MessageID: "last"}, now.Add(29*time.Second))
	s.dispatch(now.Add(29*time.Second), jobs)
	if len(jobs) != 0 {
		t.Fatal("窗口结束前提前发送")
	}
	s.dispatch(now.Add(30*time.Second), jobs)
	if len(jobs) != 1 {
		t.Fatal("两封邮件未合并成一条")
	}
	g := <-jobs
	if g.count != 2 || g.message != "last" {
		t.Fatal("合并摘要错误")
	}
	s.deliver(ctx, g)
	if expired.Load() != 1 || retry.Load() != 4 || good.Load() != 1 {
		t.Fatalf("清理或重试计数错误：%d/%d/%d", expired.Load(), retry.Load(), good.Load())
	}
	subs, err := db.PushSubscriptions(ctx)
	must(t, err)
	if len(subs) != 2 || strings.HasSuffix(subs[0].Endpoint, "/expired") {
		t.Fatal("已失效订阅未清理")
	}
	_, err = settings.New(db, nil).Update(ctx, map[string]json.RawMessage{"notifications": json.RawMessage(`false`)})
	must(t, err)
	s.deliver(ctx, g)
	if good.Load() != 1 {
		t.Fatal("关闭通知后仍发送推送")
	}
}

type redirectTestTransport struct {
	transport http.RoundTripper
	host      string
}

func (t redirectTestTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.URL.Host = t.host
	r.Host = t.host
	return t.transport.RoundTrip(r)
}

type resolveFunc func(context.Context, string, string) ([]netip.Addr, error)

func (f resolveFunc) LookupNetIP(c context.Context, network, host string) ([]netip.Addr, error) {
	return f(c, network, host)
}

func TestPushRejectsPrivateAndRebinding(t *testing.T) {
	s, _, _ := pushFixture(t)
	for _, raw := range []string{"http://host.example/push", "https://127.0.0.1/push", "https://[::ffff:127.0.0.1]/push", "https://169.254.169.254/push", "https://168.63.129.16/push", "https://[fd00:ec2::254]/push", "https://user@host.example/push", "https://example.org/" + strings.Repeat("x", 2050)} {
		if _, err := endpoint(raw); !errors.Is(err, ErrSubscription) {
			t.Errorf("错误地允许了 %s", raw)
		}
	}
	ctx := context.Background()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	must(t, err)
	sub := store.PushSubscription{Endpoint: "https://fixture.example/push", P256DH: base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()), Auth: base64.RawURLEncoding.EncodeToString(make([]byte, 16))}
	count := 0
	guard := netguard.Dialer{Resolver: resolveFunc(func(_ context.Context, _ string, _ string) ([]netip.Addr, error) {
		count++
		if count == 1 {
			return []netip.Addr{netip.MustParseAddr("93.184.216.34")}, nil
		}
		return []netip.Addr{netip.MustParseAddr("93.184.216.34"), netip.MustParseAddr("10.0.0.3")}, nil
	}), Dial: func(context.Context, string, string) (net.Conn, error) {
		t.Error("重绑定后仍拨号")
		return nil, errors.New("invalid")
	}}
	s.guard = guard
	must(t, s.Register(ctx, sub))
	request, err := http.NewRequest(http.MethodPost, sub.Endpoint, nil)
	must(t, err)
	if _, err := pushClient(guard).Do(request); !errors.Is(err, netguard.ErrBlocked) || count != 2 {
		t.Fatal("发送前没有重新校验并拒绝混合 DNS 结果")
	}
	if err := s.Register(ctx, sub); !errors.Is(err, ErrSubscription) {
		t.Fatal("注册没有拒绝私网 DNS")
	}
}

func TestOTPPushPayloadPrivacy(t *testing.T) {
	now := time.Now()
	a := store.Account{ID: "a", Label: "Work 482913"}
	m := store.Message{ID: "m", AccountID: "a", FolderRole: store.RoleInbox, From: store.Address{Name: "Notifier"}, Subject: "Verification code 482913 / G-862159", OTP: &otp.Otp{Code: "482913", ExpiresAt: now.Add(time.Minute)}}
	raw, err := json.Marshal(notificationPayload(a, m, 1, false, now))
	if err != nil || bytes.Contains(raw, []byte("482913")) || bytes.Contains(raw, []byte("862159")) || bytes.Contains(raw, []byte(`"otp"`)) || !bytes.Contains(raw, []byte("Notifier")) {
		t.Fatal("关闭后推送正文或其他字段带有验证码，或丢失普通通知")
	}
	enabled := notificationPayload(a, m, 2, true, now)
	if enabled.Body != "验证码 482913 · Notifier" || enabled.Data == nil || enabled.Data.OTP != m.OTP {
		t.Fatal("启用后未生成验证码通知正文和 data.otp")
	}
	if notificationPayload(a, m, 1, true, m.OTP.ExpiresAt).Data != nil {
		t.Fatal("已过期验证码不能显示在通知")
	}
	m.FolderRole = store.RoleSpam
	if notificationPayload(a, m, 1, true, now).Data != nil {
		t.Fatal("不为垃圾箱邮件显示验证码推送")
	}
	m.OTP = nil
	if strings.Contains(notificationPayload(a, m, 1, false, now).Subject, "482913") {
		t.Fatal("关闭提取后也不能从主题泄露数字码")
	}
}
