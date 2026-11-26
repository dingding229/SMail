// Package mailintel 实现翻译和 AI 邮件分析，不记录上游正文、凭据或错误详情。
package mailintel

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"smail/internal/netguard"
	"smail/internal/settings"
	"smail/internal/store"
)

type Failure struct {
	Code, Message string
	Status        int
}

func (f *Failure) Error() string { return f.Message }

var (
	ErrTranslationDisabled = &Failure{"translation_disabled", "此翻译引擎未启用", 403}
	ErrAIUnavailable       = &Failure{"ai_disabled", "AI 未启用或未配置", 403}
	ErrQuota               = &Failure{"translation_quota_exceeded", "已达到每日翻译字符上限", 429}
	ErrBusy                = &Failure{"ai_busy", "已有 AI 请求正在运行，请稍后再试", 429}
	ErrRate                = &Failure{"upstream_rate_limited", "上游服务限流或额度不足", 429}
	ErrAuth                = &Failure{"upstream_auth_failed", "上游鉴权失败，请检查配置", 502}
	ErrConnect             = &Failure{"upstream_connection_failed", "无法连接上游服务或上游暂不可用", 502}
	ErrFormat              = &Failure{"upstream_format_error", "上游响应格式不符合约定", 502}
	ErrTimeout             = &Failure{"upstream_timeout", "上游请求超时", 504}
	ErrBlocked             = &Failure{"upstream_blocked", "目标地址或跳转不允许访问", 400}
)

type Service struct {
	prefs           *settings.LanguageService
	repo            store.LanguageRepository
	aiGate          chan struct{}
	publicEndpoints endpoints
}

func New(prefs *settings.LanguageService, repo store.LanguageRepository) *Service {
	return &Service{prefs: prefs, repo: repo, aiGate: make(chan struct{}, 1), publicEndpoints: productionEndpoints}
}
func (s *Service) Settings() *settings.LanguageService { return s.prefs }

func (s *Service) takeAI() (func(), error) {
	select {
	case s.aiGate <- struct{}{}:
		return func() { <-s.aiGate }, nil
	default:
		return nil, ErrBusy
	}
}
func hash(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		_, _ = io.WriteString(h, strconv.Itoa(len(p)))
		_, _ = io.WriteString(h, ":")
		_, _ = io.WriteString(h, p)
	}
	return hex.EncodeToString(h.Sum(nil))
}
func cacheKey(m store.Message, operation, engine, lang string, config ...string) store.LanguageCacheKey {
	return store.LanguageCacheKey{MessageID: m.ID, Operation: operation, Engine: engine, Target: lang, BodyHash: hash(append([]string{"v1", m.Subject, m.Text, m.HTML}, config...)...)}
}
func (s *Service) cached(ctx context.Context, k store.LanguageCacheKey, dst any) (bool, error) {
	raw, err := s.repo.LoadLanguageResult(ctx, k)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return json.Unmarshal(raw, dst) == nil, nil
}
func (s *Service) cache(ctx context.Context, k store.LanguageCacheKey, out any) error {
	b, err := json.Marshal(out)
	if err != nil {
		return err
	}
	if len(b) > 512<<10 {
		return nil
	}
	return s.repo.SaveLanguageResult(ctx, k, b)
}

func client(private bool) *http.Client { return guardedClient(private, false) }

func aiClient(cfg settings.AI) *http.Client {
	return guardedClient(cfg.AllowPrivateNetwork, strings.HasPrefix(cfg.BaseURL, "http://"))
}

func guardedClient(private, requirePrivate bool) *http.Client {
	t := &http.Transport{DialContext: (netguard.Dialer{AllowPrivate: private, RequirePrivate: requirePrivate}).DialContext, TLSHandshakeTimeout: 5 * time.Second, MaxResponseHeaderBytes: 32 << 10, DisableKeepAlives: true}
	return &http.Client{Transport: t, CheckRedirect: func(*http.Request, []*http.Request) error { return netguard.ErrBlocked }}
}

const maxUpstreamBody = 1 << 20

func exchange(ctx context.Context, c *http.Client, method, endpoint, contentType, key string, body io.Reader) ([]byte, error) {
	r, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, ErrConnect
	}
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
	}
	if key != "" {
		r.Header.Set("Authorization", key)
	}
	r.Header.Set("User-Agent", "Mozilla/5.0 SMail/1.0")
	resp, err := c.Do(r)
	if err != nil {
		return nil, httpFailure(ctx, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, statusFailure(resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxUpstreamBody+1))
	if err != nil {
		return nil, httpFailure(ctx, err)
	}
	if len(raw) > maxUpstreamBody {
		return nil, ErrFormat
	}
	return raw, nil
}
func httpFailure(ctx context.Context, err error) error {
	if errors.Is(err, netguard.ErrBlocked) {
		return ErrBlocked
	}
	var timeout interface{ Timeout() bool }
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) || errors.As(err, &timeout) && timeout.Timeout() {
		return ErrTimeout
	}
	return ErrConnect
}
func statusFailure(n int) error {
	switch {
	case n == 401 || n == 403 || n == 205:
		return ErrAuth
	case n == 429 || n == 456:
		return ErrRate
	case n == 408 || n == 504:
		return ErrTimeout
	case n >= 300 && n < 400:
		return ErrBlocked
	case n >= 500:
		return ErrConnect
	default:
		return ErrFormat
	}
}

func langOr(raw, fallback string) (string, error) {
	if raw == "" || raw == "auto" {
		raw = fallback
	}
	if raw == "" {
		raw = "zh-CN"
	}
	return settings.Lang(raw)
}
func asJSON(v any) io.Reader { b, _ := json.Marshal(v); return strings.NewReader(string(b)) }
