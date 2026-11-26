// Package push 管理加密的 Web Push 密钥、浏览器订阅和合并发送。
package push

import (
	"context"
	"crypto/ecdh"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	webpush "github.com/SherClockHolmes/webpush-go"

	"smail/internal/crypto"
	"smail/internal/netguard"
	"smail/internal/otp"
	"smail/internal/settings"
	"smail/internal/store"
	mailsync "smail/internal/sync"
)

const (
	vapidSetting = "pushVAPID.v1"
	vapidPurpose = "push/vapid/v1"
	groupWindow  = 30 * time.Second
)

var ErrSubscription = errors.New("推送订阅无效：请提供公网 HTTPS 地址和有效的浏览器密钥")

type Repository interface {
	store.SettingsRepository
	store.PushSubscriptionRepository
	Account(context.Context, string) (store.Account, error)
	Message(context.Context, string) (store.Message, error)
}

type Keys struct {
	Public  string `json:"public"`
	Private string `json:"private"`
}

func loadKeys(ctx context.Context, repo store.SettingsRepository, cipher *crypto.Cipher) (Keys, error) {
	var keys Keys
	raw, err := repo.Setting(ctx, vapidSetting)
	if errors.Is(err, store.ErrNotFound) {
		private, public, err := webpush.GenerateVAPIDKeys()
		if err != nil {
			return keys, err
		}
		plain, err := json.Marshal(Keys{public, private})
		if err != nil {
			return keys, err
		}
		sealed, err := cipher.Seal(plain, vapidPurpose)
		clear(plain)
		if err != nil {
			return keys, err
		}
		value, err := json.Marshal(sealed)
		if err != nil {
			return keys, err
		}
		if err := repo.SetSettingIfAbsent(ctx, vapidSetting, value); err != nil {
			return keys, err
		}
		raw, err = repo.Setting(ctx, vapidSetting)
		if err != nil {
			return keys, err
		}
	} else if err != nil {
		return keys, err
	}
	var sealed []byte
	if err := json.Unmarshal(raw, &sealed); err != nil {
		return keys, errors.New("持久化的推送密钥格式无效")
	}
	plain, err := cipher.Open(sealed, vapidPurpose)
	if err != nil {
		return keys, errors.New("无法解密推送密钥，请检查 SMAIL_SECRET_KEY")
	}
	defer clear(plain)
	if json.Unmarshal(plain, &keys) != nil || keys.Private == "" || keys.Public == "" {
		return Keys{}, errors.New("持久化的推送密钥无效")
	}
	return keys, nil
}

type Service struct {
	repo       Repository
	keys       Keys
	guard      netguard.Dialer
	client     *http.Client
	logger     *slog.Logger
	subject    string
	window     time.Duration
	retryBase  time.Duration
	mu         sync.Mutex
	pending    map[string]group
	generation uint64
}

type group struct {
	account, message string
	recent           []string
	count            int
	due              time.Time
	generation       uint64
}

func New(ctx context.Context, repo Repository, cipher *crypto.Cipher, subject string, logger *slog.Logger) (*Service, error) {
	keys, err := loadKeys(ctx, repo, cipher)
	if err != nil {
		return nil, err
	}
	if logger == nil {
		logger = slog.Default()
	}
	guard := netguard.Dialer{}
	return &Service{repo: repo, keys: keys, guard: guard, client: pushClient(guard), logger: logger,
		subject: strings.TrimPrefix(subject, "mailto:"), window: groupWindow, retryBase: time.Second, pending: make(map[string]group)}, nil
}

func pushClient(guard netguard.Dialer) *http.Client {
	return &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{
		DialContext: guard.DialContext, DisableKeepAlives: true, DisableCompression: true,
		TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: 8 * time.Second, MaxResponseHeaderBytes: 32 << 10,
	}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func (s *Service) PublicKey() string { return s.keys.Public }

func endpoint(raw string) (*url.URL, error) {
	if len(raw) == 0 || len(raw) > 2048 || strings.ContainsAny(raw, "\\\r\n\t #") {
		return nil, ErrSubscription
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Opaque != "" || strings.Contains(u.Hostname(), "%") {
		return nil, ErrSubscription
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return nil, ErrSubscription
		}
	}
	if ip, err := netip.ParseAddr(u.Hostname()); err == nil && !netguard.PublicIP(ip) {
		return nil, ErrSubscription
	}
	return u, nil
}

func keyBytes(raw string, n int) []byte {
	if len(raw) > base64.URLEncoding.EncodedLen(n) || strings.ContainsAny(raw, "\r\n") {
		return nil
	}
	for _, enc := range []*base64.Encoding{base64.RawURLEncoding, base64.URLEncoding, base64.RawStdEncoding, base64.StdEncoding} {
		if bytes, err := enc.Strict().DecodeString(raw); err == nil && len(bytes) == n {
			return bytes
		}
	}
	return nil
}

func (s *Service) Register(ctx context.Context, item store.PushSubscription) error {
	u, err := endpoint(item.Endpoint)
	if err != nil {
		return err
	}
	public := keyBytes(item.P256DH, 65)
	auth := keyBytes(item.Auth, 16)
	if _, err := ecdh.P256().NewPublicKey(public); err != nil || len(auth) != 16 || len(item.DeviceName) > 256 || !utf8.ValidString(item.DeviceName) || strings.ContainsFunc(item.DeviceName, unicode.IsControl) {
		return ErrSubscription
	}
	check, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if _, err := s.guard.Resolve(check, u.Hostname()); err != nil {
		return ErrSubscription
	}
	item.P256DH = base64.RawURLEncoding.EncodeToString(public)
	item.Auth = base64.RawURLEncoding.EncodeToString(auth)
	item.CreatedAt = time.Now().UTC()
	return s.repo.SavePushSubscription(ctx, item)
}

func (s *Service) Unregister(ctx context.Context, raw string) error {
	// 注销只删除记录，不做 DNS 请求；也允许移除此前保存的旧 endpoint。
	if raw == "" || len(raw) > 2048 {
		return ErrSubscription
	}
	err := s.repo.DeletePushSubscription(ctx, raw)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	return err
}

func (s *Service) Notify(_ context.Context, event mailsync.Event) {
	if event.Kind == mailsync.AccountRemoved {
		s.mu.Lock()
		delete(s.pending, event.AccountID)
		s.mu.Unlock()
		return
	}
	if event.Kind != mailsync.NewMail || !event.LiveInbox {
		return
	}
	s.queue(event, time.Now())
}

func (s *Service) queue(event mailsync.Event, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.pending[event.AccountID]
	if g.count == 0 {
		g = group{account: event.AccountID, due: now.Add(s.window), generation: s.generation}
	}
	g.count++
	g.message = event.MessageID
	// 只保留合并窗口末尾有界的候选，防止邮件突发耗尽内存。
	const keep = 32
	if len(g.recent) == keep {
		copy(g.recent, g.recent[1:])
		g.recent = g.recent[:keep-1]
	}
	g.recent = append(g.recent, event.MessageID)
	s.pending[event.AccountID] = g
}

func (s *Service) dispatch(now time.Time, jobs chan<- group) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for account, g := range s.pending {
		if now.Before(g.due) {
			continue
		}
		select {
		case jobs <- g:
			delete(s.pending, account)
		default:
			return
		}
	}
}

func (s *Service) Run(ctx context.Context) {
	jobs := make(chan group, 32)
	var workers sync.WaitGroup
	for i := 0; i < 4; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for ctx.Err() == nil {
				select {
				case <-ctx.Done():
					return
				case g := <-jobs:
					s.deliver(ctx, g)
				}
			}
		}()
	}
	defer workers.Wait()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			s.dispatch(now, jobs)
		}
	}
}

func (s *Service) enabled(ctx context.Context) bool {
	v, err := settings.Read(ctx, s.repo)
	return err == nil && v.Notifications
}

// DiscardPending 清空尚未进入发送阶段的合并窗口。
func (s *Service) DiscardPending() { s.mu.Lock(); s.generation++; clear(s.pending); s.mu.Unlock() }

func (s *Service) current(g group) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.generation == g.generation
}

func clipped(value string, n int) string {
	for i := range value {
		if n == 0 {
			return value[:i]
		}
		n--
	}
	return value
}

type payload struct {
	Title        string       `json:"title"`
	Body         string       `json:"body"`
	AccountLabel string       `json:"accountLabel"`
	From         string       `json:"from"`
	Subject      string       `json:"subject"`
	MessageID    string       `json:"messageId"`
	Count        int          `json:"count"`
	Data         *payloadData `json:"data,omitempty"`
}

type payloadData struct {
	OTP *otp.Otp `json:"otp"`
}

func notificationPayload(a store.Account, m store.Message, count int, displayOTP bool, now time.Time) payload {
	label := a.Label
	if label == "" {
		label = a.Email
	}
	from := m.From.Name
	if from == "" {
		from = m.From.Address
	}
	subject := m.Subject
	// 外发元数据总是遮盖类似验证码的片段。只在显式授权时走正文和 data.otp 的例外。
	p := payload{AccountLabel: clipped(otp.Redact(label), 80), From: clipped(otp.Redact(from), 120), Subject: clipped(otp.Redact(subject), 80), MessageID: m.ID, Count: count}
	p.Title = p.AccountLabel
	p.Body = p.From + "：" + p.Subject
	if count > 1 {
		p.Body = strconv.Itoa(count) + " 封新邮件"
	}
	if displayOTP && m.FolderRole == store.RoleInbox && m.OTP != nil && m.OTP.ExpiresAt.After(now) {
		p.Body = "验证码 " + m.OTP.Code + " · " + p.From
		p.Data = &payloadData{OTP: m.OTP}
	}
	return p
}

func (s *Service) deliver(ctx context.Context, g group) {
	if !s.current(g) {
		return
	}
	a, err := s.repo.Account(ctx, g.account)
	if err != nil || !a.Enabled {
		return
	}
	m, err := s.repo.Message(ctx, g.message)
	if err != nil || m.AccountID != g.account {
		return
	}
	subs, err := s.repo.PushSubscriptions(ctx)
	if err != nil {
		s.logger.Warn("读取推送订阅失败")
		return
	}
	for _, sub := range subs {
		if ctx.Err() != nil {
			return
		}
		s.send(ctx, g, sub, a, m)
	}
}

func (s *Service) send(ctx context.Context, g group, sub store.PushSubscription, a store.Account, m store.Message) {
	if _, err := endpoint(sub.Endpoint); err != nil {
		return
	}
	if _, err := ecdh.P256().NewPublicKey(keyBytes(sub.P256DH, 65)); err != nil || len(keyBytes(sub.Auth, 16)) != 16 {
		return
	}
	request := webpush.Subscription{Endpoint: sub.Endpoint, Keys: webpush.Keys{P256dh: sub.P256DH, Auth: sub.Auth}}
	for attempt := 0; attempt <= 3; attempt++ {
		prefs, err := settings.Read(ctx, s.repo)
		if err != nil || !prefs.Notifications || !s.current(g) {
			return
		}
		displayOTP := prefs.OTPExtraction && prefs.OTPInNotifications
		now := time.Now()
		candidate := m
		if displayOTP {
			candidate = s.notificationMessage(ctx, g, m, now)
		}
		raw, err := json.Marshal(notificationPayload(a, candidate, g.count, displayOTP, now))
		if err != nil {
			return
		}
		response, err := webpush.SendNotificationWithContext(ctx, raw, &request, &webpush.Options{HTTPClient: s.client, Subscriber: s.subject,
			VAPIDPublicKey: s.keys.Public, VAPIDPrivateKey: s.keys.Private, TTL: 300, Urgency: webpush.UrgencyNormal})
		if err != nil {
			if ctx.Err() == nil {
				s.logger.Debug("推送连接失败")
			}
			return
		}
		response.Body.Close()
		code := response.StatusCode
		switch {
		case code >= 200 && code < 300:
			return
		case code == 404 || code == 410:
			if err := s.repo.DeletePushSubscriptionIfCurrent(ctx, sub); err != nil {
				s.logger.Warn("清理失效推送订阅失败")
			}
			return
		case code != 429 && (code < 500 || code > 599):
			return
		case attempt == 3:
			s.logger.Debug("推送重试次数已达上限", "status", code)
			return
		}
		delay := s.retryBase << attempt
		if value := response.Header.Get("Retry-After"); value != "" {
			if seconds, e := strconv.ParseInt(value, 10, 32); e == nil && seconds >= 0 {
				delay = max(delay, min(time.Duration(seconds)*time.Second, time.Minute))
			} else if at, e := http.ParseTime(value); e == nil {
				delay = max(delay, min(time.Until(at), time.Minute))
			}
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

// ValidateSubject 区分 VAPID 允许的 HTTPS 联系地址和邮件地址。
func ValidateSubject(value string) bool {
	if strings.HasPrefix(value, "https://") {
		u, err := url.Parse(value)
		return err == nil && u.Hostname() != "" && u.User == nil && !strings.ContainsAny(value, " \r\n\t")
	}
	value = strings.TrimPrefix(value, "mailto:")
	before, after, ok := strings.Cut(value, "@")
	return ok && before != "" && after != "" && !strings.ContainsAny(value, " <>\r\n\t,/?#:") && !strings.Contains(after, "@") && net.ParseIP(after) == nil
}

func (s *Service) notificationMessage(ctx context.Context, g group, last store.Message, now time.Time) store.Message {
	valid := func(m store.Message) bool {
		return m.AccountID == g.account && m.FolderRole == store.RoleInbox && m.OTP != nil && m.OTP.ExpiresAt.After(now)
	}
	if valid(last) {
		return last
	}
	for i := len(g.recent) - 1; i >= 0; i-- {
		id := g.recent[i]
		if id == last.ID {
			continue
		}
		item, err := s.repo.Message(ctx, id)
		if err == nil && valid(item) {
			return item
		}
	}
	return last
}
