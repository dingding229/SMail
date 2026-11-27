// Package telegram 提供单管理员的 Telegram 推送、绑定与有限的邮件查看能力。
package telegram

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // 镜像缺少系统时区时仍支持 IANA 免打扰时区。

	"smail/internal/crypto"
	"smail/internal/mailintel"
	"smail/internal/netguard"
	"smail/internal/settings"
	"smail/internal/store"
)

type Problem struct {
	Code       string `json:"code"`
	Message    string `json:"message"`
	Status     int    `json:"-"`
	RetryAfter int    `json:"retryAfter,omitempty"`
}

func (p *Problem) Error() string { return p.Message }

var (
	ErrInput        = &Problem{Code: "invalid_input", Message: "Telegram 设置或参数无效", Status: 400}
	ErrUnconfigured = &Problem{Code: "telegram_unconfigured", Message: "请先设置 Telegram Bot Token", Status: 409}
	ErrDisabled     = &Problem{Code: "telegram_disabled", Message: "请先启用 Telegram", Status: 409}
	ErrChanged      = &Problem{Code: "telegram_changed", Message: "Telegram 设置已变更，请重试", Status: 409}
	ErrBlocked      = &Problem{Code: "telegram_blocked", Message: "Telegram 代理目标或请求跳转不允许访问", Status: 400}
	ErrUnavailable  = &Problem{Code: "telegram_unavailable", Message: "此实例未开放 Telegram 小程序", Status: 403}
	ErrInitData     = &Problem{Code: "telegram_init_invalid", Message: "Telegram 身份无效、已过期或未绑定", Status: 403}
	ErrTicket       = &Problem{Code: "telegram_ticket_invalid", Message: "邮件票据无效或已过期", Status: 403}
	ErrBotAuth      = &Problem{Code: "telegram_auth_failed", Message: "Telegram Bot 鉴权失败，请检查 Token 或代理", Status: 502}
	ErrBotConnect   = &Problem{Code: "telegram_connection_failed", Message: "无法连接 Telegram Bot API", Status: 502}
	ErrBotTimeout   = &Problem{Code: "telegram_timeout", Message: "Telegram Bot API 请求超时", Status: 504}
	ErrBotFormat    = &Problem{Code: "telegram_format_error", Message: "Telegram Bot API 返回了无效数据", Status: 502}
	ErrBotRejected  = &Problem{Code: "telegram_rejected", Message: "Telegram 拒绝了操作，请检查 Bot 与私聊状态", Status: 502}
	errPollConflict = &Problem{Code: "telegram_poll_conflict", Message: "Bot 正在被其他进程或 webhook 使用", Status: 502}
)

const (
	tokenPurpose = "telegram/bot-token/v1"
	proxyPurpose = "telegram/proxy-url/v1"
)

var tokenShape = regexp.MustCompile(`^[0-9]{5,20}:[A-Za-z0-9_-]{20,100}$`)
var usernameShape = regexp.MustCompile(`^[A-Za-z0-9_]{5,32}$`)
var clockShape = regexp.MustCompile(`^(?:[01][0-9]|2[0-3]):[0-5][0-9]$`)

type AccountPolicy struct {
	AccountID string `json:"accountId"`
	Enabled   bool   `json:"enabled"`
}
type QuietHours struct {
	Start    string `json:"start"`
	End      string `json:"end"`
	Timezone string `json:"timezone"`
}
type Binding struct {
	ChatID  string    `json:"chatId"`
	Title   string    `json:"title"`
	BoundAt time.Time `json:"boundAt"`
}
type Config struct {
	Enabled         bool            `json:"enabled"`
	BotTokenSet     bool            `json:"botTokenSet"`
	BotUsername     string          `json:"botUsername,omitempty"`
	ProxyURL        string          `json:"proxyUrl,omitempty"`
	ProxySet        bool            `json:"proxySet"`
	Accounts        []AccountPolicy `json:"accounts"`
	QuietHours      *QuietHours     `json:"quietHours,omitempty"`
	Binding         *Binding        `json:"binding,omitempty"`
	WebAppAvailable bool            `json:"webAppAvailable"`
}
type Update struct {
	Enabled    *bool            `json:"enabled"`
	BotToken   *string          `json:"botToken"`
	ProxyURL   *string          `json:"proxyUrl"`
	Accounts   *[]AccountPolicy `json:"accounts"`
	QuietHours json.RawMessage  `json:"quietHours"`
}
type state struct {
	Enabled                                          bool
	BotUsername, ProxyHost, TokenRevision, BindingID string
	Token, Proxy, CodeHash                           []byte
	Binding                                          *Binding
	Quiet                                            *QuietHours
	Accounts                                         map[string]bool
	CodeExpires, NextSend, OffsetAt                  time.Time
	Offset                                           int64
}

type Repository interface {
	store.TelegramRepository
	store.AccountRepository
	store.MessageRepository
	store.SettingsRepository
}
type Service struct {
	repo          Repository
	cipher        *crypto.Cipher
	lang          *mailintel.Service
	base          *url.URL
	root          [32]byte
	clock         func() time.Time
	fetch         func(context.Context, string) (store.Message, error)
	mu            sync.Mutex
	st            state
	changed, wake chan struct{}
	bindingDone   chan struct{}
	jobs          map[actionKey]struct{}
	actionGroup   sync.WaitGroup
	apiBase       string
}

func New(ctx context.Context, repo Repository, cipher *crypto.Cipher, root [32]byte, base *url.URL, lang *mailintel.Service) (*Service, error) {
	s := &Service{repo: repo, cipher: cipher, root: root, base: base, lang: lang, clock: time.Now, changed: make(chan struct{}), wake: make(chan struct{}, 1), bindingDone: make(chan struct{}), jobs: make(map[actionKey]struct{}), apiBase: botAPI}
	raw, err := repo.TelegramState(ctx)
	if errors.Is(err, store.ErrNotFound) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(raw, &s.st); err != nil {
		return nil, errors.New("无法读取 Telegram 设置")
	}
	return s, nil
}

// SetBodyFetcher 在启动工作循环前注入按需读取，避免推送队列占用 IMAP。
func (s *Service) SetBodyFetcher(fetch func(context.Context, string) (store.Message, error)) {
	s.fetch = fetch
}
func (s *Service) webApp() bool {
	return s.base != nil && s.base.Scheme == "https" && s.base.Host != ""
}
func (s *Service) public(st state, accounts []store.Account) Config {
	result := Config{Enabled: st.Enabled, BotTokenSet: len(st.Token) > 0, BotUsername: st.BotUsername, ProxyURL: st.ProxyHost, ProxySet: len(st.Proxy) > 0, QuietHours: st.Quiet, Binding: st.Binding, WebAppAvailable: s.webApp(), Accounts: make([]AccountPolicy, 0, len(accounts))}
	for _, a := range accounts {
		result.Accounts = append(result.Accounts, AccountPolicy{a.ID, st.permits(a.ID)})
	}
	return result
}
func (s *Service) snapshot() state      { s.mu.Lock(); defer s.mu.Unlock(); return s.st }
func (st state) permits(id string) bool { enabled, ok := st.Accounts[id]; return !ok || enabled }
func (s *Service) Config(ctx context.Context) (Config, error) {
	accounts, err := s.repo.Accounts(ctx)
	if err != nil {
		return Config{}, err
	}
	return s.public(s.snapshot(), accounts), nil
}

func (s *Service) save(ctx context.Context, next state, clearQueue, clearCallbacks, restart bool) error {
	raw, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if err = s.repo.SaveTelegramState(ctx, raw, clearQueue, clearCallbacks); err != nil {
		return err
	}
	if s.st.BindingID != next.BindingID || s.st.Enabled && !next.Enabled {
		close(s.bindingDone)
		s.bindingDone = make(chan struct{})
	}
	if restart {
		close(s.changed)
		s.changed = make(chan struct{})
	}
	s.st = next
	s.signal()
	return nil
}
func (s *Service) signal() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}
func newNonce() (string, error) {
	var b [18]byte
	_, err := rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:]), err
}
func secret(c *crypto.Cipher, b []byte, purpose string) (string, error) {
	if len(b) == 0 {
		return "", nil
	}
	raw, err := c.Open(b, purpose)
	return string(raw), err
}
func seal(c *crypto.Cipher, plain, purpose string) ([]byte, error) {
	if plain == "" {
		return nil, nil
	}
	return c.Seal([]byte(plain), purpose)
}

func normalizeProxy(raw string) (*url.URL, error) {
	if len(raw) > 2048 || strings.ContainsAny(raw, "\r\n\t\\") {
		return nil, ErrInput
	}
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.Host == "" || u.RawQuery != "" || u.ForceQuery || strings.Contains(raw, "#") || u.Path != "" && u.Path != "/" ||
		u.Scheme != "http" && u.Scheme != "socks5" && u.Scheme != "socks5h" {
		return nil, ErrInput
	}
	host, port := u.Hostname(), u.Port()
	if !netguard.AllowedHost(host, true) {
		return nil, ErrBlocked
	}
	if port == "" {
		port = "1080"
		if u.Scheme == "http" {
			port = "80"
		}
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return nil, ErrInput
	}
	if u.User != nil {
		a := u.User.Username()
		b, _ := u.User.Password()
		if a == "" || len(a) > 255 || len(b) > 255 || strings.ContainsAny(a+b, "\r\n\x00") {
			return nil, ErrInput
		}
	}
	u.Host = net.JoinHostPort(host, port)
	u.Path = ""
	return u, nil
}
func parseQuiet(raw json.RawMessage) (*QuietHours, error) {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, nil
	}
	var q QuietHours
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&q) != nil || !clockShape.MatchString(q.Start) || !clockShape.MatchString(q.End) || q.Start == q.End || q.Timezone == "" || q.Timezone == "Local" || len(q.Timezone) > 128 {
		return nil, ErrInput
	}
	if _, err := time.LoadLocation(q.Timezone); err != nil {
		return nil, ErrInput
	}
	return &q, nil
}
func (q *QuietHours) active(at time.Time) bool {
	if q == nil {
		return false
	}
	loc, err := time.LoadLocation(q.Timezone)
	if err != nil {
		return false
	}
	hm := at.In(loc).Format("15:04")
	if q.Start < q.End {
		return hm >= q.Start && hm < q.End
	}
	return hm >= q.Start || hm < q.End
}
func (s *Service) Update(ctx context.Context, u Update) (Config, error) {
	accounts, err := s.repo.Accounts(ctx)
	if err != nil {
		return Config{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.st
	if u.Enabled != nil {
		next.Enabled = *u.Enabled
	}
	if u.QuietHours != nil {
		next.Quiet, err = parseQuiet(u.QuietHours)
		if err != nil {
			return Config{}, err
		}
	}
	if u.Accounts != nil {
		known := map[string]bool{}
		for _, a := range accounts {
			known[a.ID] = true
		}
		next.Accounts = make(map[string]bool, len(*u.Accounts))
		for _, p := range *u.Accounts {
			if _, ok := next.Accounts[p.AccountID]; !known[p.AccountID] || ok {
				return Config{}, ErrInput
			}
			next.Accounts[p.AccountID] = p.Enabled
		}
	}
	tokenChanged, proxyChanged := false, false
	if u.BotToken != nil {
		value := strings.TrimSpace(*u.BotToken)
		if value != "" && !tokenShape.MatchString(value) {
			return Config{}, ErrInput
		}
		old, e := secret(s.cipher, s.st.Token, tokenPurpose)
		if e != nil {
			return Config{}, e
		}
		if value != old {
			tokenChanged = true
			next.Token, err = seal(s.cipher, value, tokenPurpose)
			if err != nil {
				return Config{}, err
			}
			next.TokenRevision, err = newNonce()
			if err != nil {
				return Config{}, err
			}
			next.BotUsername = ""
			next.Binding = nil
			next.BindingID = ""
			next.CodeHash = nil
			next.CodeExpires = time.Time{}
			next.NextSend = time.Time{}
			next.Offset = 0
			next.OffsetAt = time.Time{}
		}
	}
	if u.ProxyURL != nil {
		value := strings.TrimSpace(*u.ProxyURL)
		host := ""
		if value != "" {
			proxy, e := normalizeProxy(value)
			if e != nil {
				return Config{}, e
			}
			value, host = proxy.String(), proxy.Host
		}
		old, e := secret(s.cipher, s.st.Proxy, proxyPurpose)
		if e != nil {
			return Config{}, e
		}
		if old != value {
			proxyChanged = true
			next.Proxy, err = seal(s.cipher, value, proxyPurpose)
			if err != nil {
				return Config{}, err
			}
			next.ProxyHost = host
		}
	}
	disabled := s.st.Enabled && !next.Enabled
	if disabled {
		next.CodeHash = nil
		next.CodeExpires = time.Time{}
		if next.Binding != nil {
			next.BindingID, err = newNonce()
			if err != nil {
				return Config{}, err
			}
		}
	}
	if err = s.save(ctx, next, tokenChanged || disabled, tokenChanged || disabled, s.st.Enabled != next.Enabled || tokenChanged || proxyChanged); err != nil {
		return Config{}, err
	}
	return s.public(next, accounts), nil
}
func (s *Service) clearBinding(ctx context.Context, expected string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if expected != "" && s.st.BindingID != expected {
		return nil
	}
	next := s.st
	next.Binding = nil
	next.BindingID = ""
	next.CodeHash = nil
	next.CodeExpires = time.Time{}
	return s.save(ctx, next, true, true, false)
}
func (s *Service) Unbind(ctx context.Context) error { return s.clearBinding(ctx, "") }

type TestResult struct {
	OK          bool     `json:"ok"`
	BotUsername string   `json:"botUsername"`
	LatencyMS   int64    `json:"latencyMs"`
	Error       *Problem `json:"error,omitempty"`
}
type BindCode struct {
	Code      string    `json:"code"`
	DeepLink  string    `json:"deepLink"`
	ExpiresAt time.Time `json:"expiresAt"`
}

func (s *Service) Test(ctx context.Context) (TestResult, error) {
	start := time.Now()
	st := s.snapshot()
	name, err := s.getName(ctx, st)
	out := TestResult{OK: err == nil, BotUsername: name, LatencyMS: time.Since(start).Milliseconds()}
	if err != nil {
		if errors.As(err, &out.Error) {
			return out, nil
		}
		return out, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.st.TokenRevision != st.TokenRevision {
		return TestResult{}, ErrChanged
	}
	if s.st.BotUsername != name {
		next := s.st
		next.BotUsername = name
		err = s.save(ctx, next, false, false, false)
	}
	return out, err
}
func (s *Service) BindCode(ctx context.Context) (BindCode, error) {
	st := s.snapshot()
	if len(st.Token) == 0 {
		return BindCode{}, ErrUnconfigured
	}
	if !st.Enabled {
		return BindCode{}, ErrDisabled
	}
	name := st.BotUsername
	if name == "" {
		var err error
		name, err = s.getName(ctx, st)
		if err != nil {
			return BindCode{}, err
		}
	}
	plain, err := newNonce()
	if err != nil {
		return BindCode{}, err
	}
	hashed := sha256.Sum256([]byte(plain))
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.st.TokenRevision != st.TokenRevision || !s.st.Enabled {
		return BindCode{}, ErrChanged
	}
	next := s.st
	next.CodeHash = hashed[:]
	next.CodeExpires = s.clock().UTC().Add(10 * time.Minute)
	next.BotUsername = name
	if err = s.save(ctx, next, false, false, false); err != nil {
		return BindCode{}, err
	}
	return BindCode{plain, fmt.Sprintf("https://t.me/%s?start=%s", name, plain), next.CodeExpires}, nil
}
func currentLanguage(ctx context.Context, repo store.SettingsRepository) (string, error) {
	p, err := settings.Read(ctx, repo)
	return p.Language, err
}
