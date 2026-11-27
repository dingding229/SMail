package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	"smail/internal/netguard"
)

const botAPI = "https://api.telegram.org"

type botClient struct {
	url     string
	http    *http.Client
	mu      sync.Mutex
	backoff time.Time
}

func (s *Service) bot(st state) (*botClient, error) {
	token, err := secret(s.cipher, st.Token, tokenPurpose)
	if err != nil {
		return nil, err
	}
	if token == "" {
		return nil, ErrUnconfigured
	}
	raw, err := secret(s.cipher, st.Proxy, proxyPurpose)
	if err != nil {
		return nil, err
	}
	var proxy *url.URL
	if raw != "" {
		proxy, err = normalizeProxy(raw)
		if err != nil {
			return nil, err
		}
	}
	// 目标固定；代理显式配置时，仅允许拨号到已校验的代理 IP。TLS 始终验证 Telegram 主机名。
	transport := &http.Transport{DialContext: (netguard.Dialer{AllowPrivate: proxy != nil || s.apiBase != botAPI}).DialContext, TLSHandshakeTimeout: 8 * time.Second, MaxResponseHeaderBytes: 32 << 10, IdleConnTimeout: 45 * time.Second, MaxIdleConnsPerHost: 4}
	if proxy != nil {
		transport.Proxy = http.ProxyURL(proxy)
	}
	c := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return netguard.ErrBlocked }}
	return &botClient{url: s.apiBase + "/bot" + token + "/", http: c}, nil
}
func wait(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
func (b *botClient) pause(ctx context.Context) bool {
	for {
		b.mu.Lock()
		until := b.backoff
		b.mu.Unlock()
		d := time.Until(until)
		if d <= 0 {
			return ctx.Err() == nil
		}
		if !wait(ctx, d) {
			return false
		}
	}
}
func (b *botClient) call(parent context.Context, method string, body any, out any) error {
	// 不在 API 探测请求或回调应答上等待不可预测的长期退避。
	b.mu.Lock()
	remaining := time.Until(b.backoff)
	b.mu.Unlock()
	if remaining > 0 && method != "answerCallbackQuery" {
		return rateProblem(int((remaining + time.Second - 1) / time.Second))
	}
	timeout, limit := 8*time.Second, int64(256<<10)
	if method == "getUpdates" {
		timeout = 35 * time.Second
		limit = 2 << 20
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	raw, err := json.Marshal(body)
	if err != nil {
		return ErrBotFormat
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.url+method, bytes.NewReader(raw))
	if err != nil {
		return ErrBotConnect
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.http.Do(req)
	if err != nil {
		if parent.Err() != nil {
			return parent.Err()
		}
		if errors.Is(err, netguard.ErrBlocked) {
			return ErrBlocked
		}
		if errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
			return ErrBotTimeout
		}
		return ErrBotConnect
	}
	defer resp.Body.Close()
	raw, err = io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		if ctx.Err() != nil {
			return ErrBotTimeout
		}
		return ErrBotConnect
	}
	if int64(len(raw)) > limit {
		return ErrBotFormat
	}
	var reply struct {
		OK         bool            `json:"ok"`
		Result     json.RawMessage `json:"result"`
		Code       int             `json:"error_code"`
		Parameters struct {
			Retry int `json:"retry_after"`
		} `json:"parameters"`
	}
	valid := json.Unmarshal(raw, &reply) == nil
	code := resp.StatusCode
	if code == 200 && valid && !reply.OK {
		code = reply.Code
	}
	if code == 429 || reply.Code == 429 {
		p := rateProblem(reply.Parameters.Retry)
		b.mu.Lock()
		if t := time.Now().Add(time.Duration(p.RetryAfter) * time.Second); t.After(b.backoff) {
			b.backoff = t
		}
		b.mu.Unlock()
		return p
	}
	switch code {
	case 401, 403, 407:
		return ErrBotAuth
	case 409:
		return errPollConflict
	case 408, 504:
		return ErrBotTimeout
	case 400, 404:
		return ErrBotRejected
	}
	if code >= 500 {
		return ErrBotConnect
	}
	if code != 200 || !valid || !reply.OK || len(reply.Result) == 0 || bytes.Equal(reply.Result, []byte("null")) {
		return ErrBotFormat
	}
	if out != nil && json.Unmarshal(reply.Result, out) != nil {
		return ErrBotFormat
	}
	return nil
}
func rateProblem(seconds int) *Problem {
	if seconds < 1 {
		seconds = 1
	}
	seconds = min(seconds, 86400)
	return &Problem{Code: "telegram_rate_limited", Message: "Telegram 限流，请稍后重试", Status: 429, RetryAfter: seconds}
}
func (s *Service) getName(ctx context.Context, st state) (string, error) {
	bot, err := s.bot(st)
	if err != nil {
		return "", err
	}
	defer bot.http.CloseIdleConnections()
	var me tgUser
	if err = bot.call(ctx, "getMe", struct{}{}, &me); err != nil {
		return "", err
	}
	if !me.Bot || !usernameShape.MatchString(me.Username) {
		return "", ErrBotFormat
	}
	return me.Username, nil
}

type tgUser struct {
	ID       int64  `json:"id"`
	Bot      bool   `json:"is_bot"`
	Username string `json:"username"`
}
type tgChat struct {
	ID       int64  `json:"id"`
	Kind     string `json:"type"`
	Username string `json:"username"`
	First    string `json:"first_name"`
	Last     string `json:"last_name"`
	Title    string `json:"title"`
}
type tgMessage struct {
	ID   int64  `json:"message_id"`
	Chat tgChat `json:"chat"`
	From tgUser `json:"from"`
	Text string `json:"text"`
}
type tgCallback struct {
	ID      string     `json:"id"`
	From    tgUser     `json:"from"`
	Message *tgMessage `json:"message"`
	Data    string     `json:"data"`
}
type tgUpdate struct {
	ID       int64       `json:"update_id"`
	Message  *tgMessage  `json:"message"`
	Callback *tgCallback `json:"callback_query"`
}
type button struct {
	Text     string      `json:"text"`
	Callback string      `json:"callback_data,omitempty"`
	Copy     *buttonCopy `json:"copy_text,omitempty"`
	WebApp   *buttonURL  `json:"web_app,omitempty"`
}
type buttonCopy struct {
	Text string `json:"text"`
}
type buttonURL struct {
	URL string `json:"url"`
}
type keyboard struct {
	Rows [][]button `json:"inline_keyboard"`
}
type replyTo struct {
	ID int64 `json:"message_id"`
}
type outgoing struct {
	ChatID      int64           `json:"chat_id"`
	Text        string          `json:"text"`
	ParseMode   string          `json:"parse_mode,omitempty"`
	Keyboard    *keyboard       `json:"reply_markup,omitempty"`
	Reply       *replyTo        `json:"reply_parameters,omitempty"`
	LinkPreview map[string]bool `json:"link_preview_options"`
}
