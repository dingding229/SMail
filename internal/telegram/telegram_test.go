package telegram

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf16"

	"smail/internal/crypto"
	"smail/internal/otp"
	"smail/internal/store"
	"smail/internal/store/sqlite"
	mailsync "smail/internal/sync"
)

const testToken = "123456789:abcdefghijklmnoop-0123456789"
const otherToken = "123456789:zzzzzzzzzzzzzzzzzzzzzzzzz"
const testChat = 12345

type fixture struct {
	s      *Service
	db     *sqlite.DB
	cipher *crypto.Cipher
	root   [32]byte
	base   *url.URL
	tick   atomic.Int64
	ctx    context.Context
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{ctx: context.Background(), root: [32]byte{2, 1}}
	f.tick.Store(time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC).Unix())
	var err error
	f.cipher, err = crypto.New(f.root)
	must(t, err)
	f.db, err = sqlite.New(f.ctx, filepath.Join(t.TempDir(), "telegram.db"))
	must(t, err)
	t.Cleanup(func() { _ = f.db.Close() })
	f.base, _ = url.Parse("https://example.invalid/")
	f.s, err = New(f.ctx, f.db, f.cipher, f.root, f.base, nil)
	must(t, err)
	f.s.clock = f.now
	for _, id := range []string{"enabled", "muted"} {
		must(t, f.db.SaveAccount(f.ctx, store.Account{ID: id, Enabled: true}))
	}
	for _, v := range []struct {
		id, account string
		role        store.FolderRole
	}{{"in", "enabled", store.RoleInbox}, {"spam", "enabled", store.RoleSpam}, {"off", "muted", store.RoleInbox}} {
		must(t, f.db.SaveFolder(f.ctx, store.Folder{ID: v.id, AccountID: v.account, Path: v.id, Role: v.role}))
	}
	enabled := true
	token := testToken
	_, err = f.s.Update(f.ctx, Update{Enabled: &enabled, BotToken: &token})
	must(t, err)
	f.s.mu.Lock()
	st := f.s.st
	st.BotUsername = "fixture_bot"
	must(t, f.s.save(f.ctx, st, false, false, false))
	f.s.mu.Unlock()
	return f
}
func (f *fixture) now() time.Time { return time.Unix(f.tick.Load(), 0).UTC() }
func (f *fixture) bind(t *testing.T) string {
	t.Helper()
	code, err := f.s.BindCode(f.ctx)
	must(t, err)
	if _, ok := f.s.acceptCode(f.ctx, tgMessage{Chat: tgChat{ID: testChat, Kind: "private", First: "测试"}, From: tgUser{ID: testChat}}, code.Code, f.s.changed); !ok {
		t.Fatal("合成私聊未绑定")
	}
	return code.Code
}
func (f *fixture) message(t *testing.T, id, folder string, uid uint32) store.Message {
	t.Helper()
	role, err := f.db.Folder(f.ctx, folder)
	must(t, err)
	m := store.Message{ID: id, AccountID: role.AccountID, FolderID: folder, FolderRole: role.Role, Date: f.now(), ReceivedAt: f.now(), UID: uid, UIDValidity: 1, Subject: "<b>测试</b> & 文本", From: store.Address{Name: "A & B", Address: "a@example.invalid"}, Snippet: "<script>摘要", SnippetReady: true, BodyFetched: true, OTP: &otp.Otp{Code: "462983", Confidence: .9, ExpiresAt: f.now().Add(10 * time.Minute)}}
	must(t, f.db.SaveMessage(f.ctx, m))
	return m
}
func (f *fixture) event(m store.Message) {
	f.s.Notify(f.ctx, mailsync.Event{Kind: mailsync.NewMail, LiveInbox: true, MessageID: m.ID, AccountID: m.AccountID, ReceivedAt: m.ReceiptTime()})
}
func signedInit(at time.Time, id int64, token string) string {
	fields := url.Values{"auth_date": {strconv.FormatInt(at.Unix(), 10)}, "query_id": {"synthetic"}, "signature": {"telegram-signature-fixture"}, "user": {`{"id":` + strconv.FormatInt(id, 10) + `}`}}
	var parts []string
	for k := range fields {
		parts = append(parts, k+"="+fields.Get(k))
	}
	sort.Strings(parts)
	key := hmac.New(sha256.New, []byte("WebAppData"))
	key.Write([]byte(token))
	sum := hmac.New(sha256.New, key.Sum(nil))
	sum.Write([]byte(strings.Join(parts, "\n")))
	fields.Set("hash", hex.EncodeToString(sum.Sum(nil)))
	return fields.Encode()
}

func TestTelegramBindingCodeLifecycleAndKeyEncryption(t *testing.T) {
	f := newFixture(t)
	s := f.s
	code, err := s.BindCode(f.ctx)
	must(t, err)
	if code.ExpiresAt.Sub(f.now()) != 10*time.Minute || !strings.HasSuffix(code.DeepLink, "?start="+code.Code) {
		t.Fatal("绑定码格式或时效错误")
	}
	raw, err := f.db.TelegramState(f.ctx)
	must(t, err)
	if bytes.Contains(raw, []byte(code.Code)) || bytes.Contains(raw, []byte(testToken)) {
		t.Fatal("持久层包含绑定码或 Token 明文")
	}
	chat := tgMessage{Chat: tgChat{ID: testChat, Kind: "group"}, From: tgUser{ID: testChat}}
	if _, ok := s.acceptCode(f.ctx, chat, code.Code, s.changed); ok {
		t.Fatal("群聊错误绑定")
	}
	chat.Chat.Kind = "private"
	f.tick.Add(600)
	if _, ok := s.acceptCode(f.ctx, chat, code.Code, s.changed); ok {
		t.Fatal("过期绑定码被采用")
	}
	code, err = s.BindCode(f.ctx)
	must(t, err)
	if _, ok := s.acceptCode(f.ctx, chat, code.Code, s.changed); !ok {
		t.Fatal("有效私聊未绑定")
	}
	if _, ok := s.acceptCode(f.ctx, chat, code.Code, s.changed); ok {
		t.Fatal("同一个码被重复使用")
	}
	m := f.message(t, "mail", "in", 1)
	f.event(m)
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"ok":true,"result":true}`)) }))
	defer fake.Close()
	s.apiBase = fake.URL
	b, err := s.bot(s.snapshot())
	must(t, err)
	defer b.http.CloseIdleConnections()
	ctx, stop := context.WithCancel(f.ctx)
	defer stop()
	bad := chat
	bad.Chat.ID++
	bad.From.ID++
	bad.Text = "/stop"
	s.handle(ctx, b, tgUpdate{Message: &bad}, s.changed)
	if s.snapshot().Binding == nil {
		t.Fatal("未绑定私聊清除了绑定")
	}
	chat.Text = "/stop"
	s.handle(ctx, b, tgUpdate{Message: &chat}, s.changed)
	s.actionGroup.Wait()
	if s.snapshot().Binding != nil {
		t.Fatal("/stop 未解绑")
	}
	if _, err = f.db.NextTelegram(f.ctx, f.now()); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("解绑未清队列")
	}
	f.bind(t)
	f.event(m)
	proxy := "socks5://private-user:private-pass@127.0.0.1:8888"
	replacement := otherToken
	out, err := s.Update(f.ctx, Update{BotToken: &replacement, ProxyURL: &proxy})
	must(t, err)
	if out.Binding != nil || out.ProxyURL != "127.0.0.1:8888" || !out.ProxySet {
		t.Fatal("换 Token 未撤销旧绑定或代理披露凭据")
	}
	raw, err = f.db.TelegramState(f.ctx)
	must(t, err)
	for _, v := range []string{otherToken, "private-user", "private-pass"} {
		if bytes.Contains(raw, []byte(v)) {
			t.Fatal("凭据未加密")
		}
	}
	if _, err = f.db.NextTelegram(f.ctx, f.now()); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("换 Token 后旧队列仍可读")
	}
}

func TestTelegramOutboxFiltersAndRestartAfter429(t *testing.T) {
	f := newFixture(t)
	f.bind(t)
	m := f.message(t, "in-good", "in", 1)
	spam := f.message(t, "spam-mail", "spam", 1)
	disabled := f.message(t, "disabled-mail", "off", 1)
	rules := []AccountPolicy{{"muted", false}}
	_, err := f.s.Update(f.ctx, Update{Accounts: &rules, QuietHours: json.RawMessage(`{"start":"22:00","end":"06:00","timezone":"UTC"}`)})
	must(t, err)
	f.event(spam)
	f.event(disabled)
	f.tick.Add(12 * 3600)
	quiet := f.message(t, "quiet-mail", "in", 2)
	f.event(quiet)
	f.tick.Add(-12 * 3600)
	f.event(quiet) // 延迟同步到免打扰结束也不补发。
	if _, err = f.db.NextTelegram(f.ctx, f.now()); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("静默策略、垃圾邮件或逐邮箱开关失效")
	}
	var calls atomic.Int32
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/sendMessage") {
			t.Error("未调用 sendMessage")
		}
		var out outgoing
		_ = json.NewDecoder(r.Body).Decode(&out)
		if out.ParseMode != "HTML" || strings.Contains(out.Text, "<script>") || strings.Contains(out.Text, "<b>测试") || !strings.Contains(out.Text, "&amp;") {
			t.Error("推送未正确转义")
		}
		if calls.Add(1) == 1 {
			w.WriteHeader(429)
			_, _ = w.Write([]byte(`{"ok":false,"error_code":429,"parameters":{"retry_after":5}}`))
			return
		}
		_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":56}}`))
	}))
	defer fake.Close()
	f.event(m)
	f.s.apiBase = fake.URL
	b, err := f.s.bot(f.s.snapshot())
	must(t, err)
	defer b.http.CloseIdleConnections()
	if !f.s.deliverOne(f.ctx, b, f.s.changed) {
		t.Fatal("没有处理队列任务")
	}
	if _, err = f.db.NextTelegram(f.ctx, f.now().Add(4*time.Second)); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("429 后过早调度")
	}
	j, err := f.db.NextTelegram(f.ctx, f.now().Add(5*time.Second))
	must(t, err)
	if j.Attempts != 1 || j.MessageID != m.ID || f.s.snapshot().NextSend.Sub(f.now()) < 5*time.Second {
		t.Fatal("未保存退避和尝试次数")
	}
	second, err := New(f.ctx, f.db, f.cipher, f.root, f.base, nil)
	must(t, err)
	f.tick.Add(5)
	second.clock = f.now
	second.apiBase = fake.URL
	bot, err := second.bot(second.snapshot())
	must(t, err)
	defer bot.http.CloseIdleConnections()
	if !second.deliverOne(f.ctx, bot, second.changed) || calls.Load() != 2 {
		t.Fatal("重启后未继续发送 SQLite 待发队列")
	}
	if _, err = f.db.NextTelegram(f.ctx, f.now()); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("发送成功未删除任务")
	}
	f.event(m)
	f.tick.Add(24 * 3600)
	if _, err = f.db.NextTelegram(f.ctx, f.now()); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("24 小时后未清理任务")
	}
}

func TestTelegramKeyboardCallbackAndWebAppTicket(t *testing.T) {
	f := newFixture(t)
	f.bind(t)
	s := f.s
	m := f.message(t, "mail-one", "in", 1)
	other := f.message(t, "mail-two", "in", 2)
	ref, err := newNonce()
	must(t, err)
	binding := s.snapshot().BindingID
	for mask := 0; mask < 16; mask++ {
		otpEnabled, tr, ai, web := mask&1 != 0, mask&2 != 0, mask&4 != 0, mask&8 != 0
		if web {
			s.base = f.base
		} else {
			s.base, _ = url.Parse("http://example.invalid")
		}
		out := s.preview(m, testChat, ref, binding, otpEnabled, tr, ai, f.now())
		buttons := map[string]bool{}
		if out.Keyboard != nil {
			for _, row := range out.Keyboard.Rows {
				for _, v := range row {
					if v.Copy != nil {
						buttons["otp"] = v.Copy.Text == m.OTP.Code
					}
					if v.WebApp != nil {
						buttons["web"] = v.WebApp.URL == "https://example.invalid/tma/mail/mail-one"
					}
					if v.Callback != "" {
						kind, r, ok := s.readCallback(v.Callback, binding)
						if !ok || r != ref || len(v.Callback) > 64 {
							t.Fatal("callback 数据格式或长度错误")
						}
						buttons[kind] = true
						if _, _, ok = s.readCallback("x"+v.Callback[1:], binding); ok {
							t.Fatal("伪造按钮被接受")
						}
						if _, _, ok = s.readCallback(v.Callback, "different-binding"); ok {
							t.Fatal("按钮跨绑定有效")
						}
					}
				}
			}
		}
		if buttons["otp"] != otpEnabled || buttons["web"] != web || buttons["t"] != tr || buttons["s"] != ai {
			t.Fatalf("按钮组合 %d 错误", mask)
		}
	}
	if n := len(utf16.Encode([]rune(limitReply(strings.Repeat("😀", 3000), false)))); n > 4096 {
		t.Fatal("回复超出 Telegram 消息长度")
	}
	s.base = f.base
	data := signedInit(f.now(), testChat, testToken)
	for _, v := range []string{data + "&user=bad", strings.Replace(data, "synthetic", "tampered", 1), signedInit(f.now().Add(-25*time.Hour), testChat, testToken), signedInit(f.now().Add(time.Hour), testChat, testToken), signedInit(f.now(), testChat+1, testToken)} {
		if _, err = s.Issue(f.ctx, v, m.ID); !errors.Is(err, ErrInitData) {
			t.Fatal("错误、过期或非绑定的 initData 得到票据")
		}
	}
	ticket, err := s.Issue(f.ctx, data, m.ID)
	must(t, err)
	if _, _, err = s.verify(m.ID, ticket.Token); err != nil {
		t.Fatal("正确票据未通过")
	}
	if _, _, err = s.verify(other.ID, ticket.Token); !errors.Is(err, ErrTicket) {
		t.Fatal("票据可跨邮件使用")
	}
	if _, _, err = s.verify(m.ID, "x"+ticket.Token); !errors.Is(err, ErrTicket) {
		t.Fatal("篡改票据有效")
	}
	f.tick.Add(900)
	if _, _, err = s.verify(m.ID, ticket.Token); !errors.Is(err, ErrTicket) {
		t.Fatal("过期票据有效")
	}
	ticket, err = s.Issue(f.ctx, signedInit(f.now(), testChat, testToken), m.ID)
	must(t, err)
	must(t, s.Unbind(f.ctx))
	if _, _, err = s.verify(m.ID, ticket.Token); !errors.Is(err, ErrTicket) {
		t.Fatal("解绑未撤销票据")
	}
}
