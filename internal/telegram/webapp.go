package telegram

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var idShape = regexp.MustCompile(`^[A-Za-z0-9_-]{1,160}$`)
var initKeyShape = regexp.MustCompile(`^[a-z_]{1,64}$`)

func telegramUser(raw, token string, now time.Time) (int64, error) {
	if len(raw) < 16 || len(raw) > 16<<10 {
		return 0, ErrInitData
	}
	data, err := url.ParseQuery(raw)
	if err != nil || len(data) > 32 {
		return 0, ErrInitData
	}
	pairs := make([]string, 0, len(data))
	for k, fields := range data {
		if !initKeyShape.MatchString(k) || len(fields) != 1 || strings.ContainsAny(fields[0], "\r\n\x00") {
			return 0, ErrInitData
		}
		if k != "hash" {
			pairs = append(pairs, k+"="+fields[0])
		}
	}
	signed, err := hex.DecodeString(data.Get("hash"))
	if err != nil || len(signed) != sha256.Size {
		return 0, ErrInitData
	}
	sort.Strings(pairs)
	key := hmac.New(sha256.New, []byte("WebAppData"))
	key.Write([]byte(token))
	expected := hmac.New(sha256.New, key.Sum(nil))
	expected.Write([]byte(strings.Join(pairs, "\n")))
	if !hmac.Equal(signed, expected.Sum(nil)) {
		return 0, ErrInitData
	}
	authDate, err := strconv.ParseInt(data.Get("auth_date"), 10, 64)
	if err != nil || authDate < now.Add(-24*time.Hour).Unix() || authDate > now.Add(time.Minute).Unix() {
		return 0, ErrInitData
	}
	var user tgUser
	if json.Unmarshal([]byte(data.Get("user")), &user) != nil || user.ID <= 0 || user.Bot {
		return 0, ErrInitData
	}
	if kind := data.Get("chat_type"); kind != "" && kind != "private" && kind != "sender" {
		return 0, ErrInitData
	}
	return user.ID, nil
}

type Ticket struct {
	Token     string    `json:"ticket"`
	ExpiresAt time.Time `json:"expiresAt"`
}
type claims struct {
	ID      string `json:"messageId"`
	Binding string `json:"binding"`
	Expires int64  `json:"exp"`
}

const TicketLifetime = 15 * time.Minute

func (s *Service) Issue(ctx context.Context, initData, id string) (Ticket, error) {
	if !s.webApp() {
		return Ticket{}, ErrUnavailable
	}
	if !idShape.MatchString(id) {
		return Ticket{}, ErrInput
	}
	st, now := s.snapshot(), s.clock().UTC()
	if !st.Enabled || st.Binding == nil {
		return Ticket{}, ErrInitData
	}
	token, err := secret(s.cipher, st.Token, tokenPurpose)
	if err != nil {
		return Ticket{}, err
	}
	user, err := telegramUser(initData, token, now)
	if err != nil || strconv.FormatInt(user, 10) != st.Binding.ChatID {
		return Ticket{}, ErrInitData
	}
	if _, err = s.repo.TelegramMail(ctx, id); err != nil {
		return Ticket{}, err
	}
	latest := s.snapshot()
	if !latest.Enabled || latest.BindingID != st.BindingID || latest.TokenRevision != st.TokenRevision {
		return Ticket{}, ErrInitData
	}
	until := now.Add(TicketLifetime).Truncate(time.Second)
	raw, err := json.Marshal(claims{id, st.BindingID, until.Unix()})
	if err != nil {
		return Ticket{}, err
	}
	body := base64.RawURLEncoding.EncodeToString(raw)
	mac := base64.RawURLEncoding.EncodeToString(s.mac("readonly-ticket", []byte(body)))
	return Ticket{body + "." + mac, until}, nil
}

// Verify 只验证 TMA 能力；认证 Cookie 中间件不会接受该票据。
func (s *Service) Verify(id, ticket string) (time.Time, error) {
	until, _, err := s.verify(id, ticket)
	return until, err
}

// Scope 会在票据到期或绑定撤销时取消仍在进行的邮件读取和语言请求。
func (s *Service) Scope(parent context.Context, id, ticket string) (context.Context, time.Time, context.CancelFunc, error) {
	until, revoked, err := s.verify(id, ticket)
	if err != nil {
		return nil, time.Time{}, nil, err
	}
	ctx, cancel := context.WithDeadline(parent, until)
	go func() {
		select {
		case <-ctx.Done():
		case <-revoked:
			cancel()
		}
	}()
	return ctx, until, cancel, nil
}

func (s *Service) verify(id, ticket string) (time.Time, <-chan struct{}, error) {
	if !s.webApp() {
		return time.Time{}, nil, ErrUnavailable
	}
	if !idShape.MatchString(id) || len(ticket) > 1024 {
		return time.Time{}, nil, ErrTicket
	}
	data, mac, ok := strings.Cut(ticket, ".")
	if !ok || len(mac) != 43 {
		return time.Time{}, nil, ErrTicket
	}
	decoder := base64.RawURLEncoding.Strict()
	sig, err := decoder.DecodeString(mac)
	if err != nil || !hmac.Equal(sig, s.mac("readonly-ticket", []byte(data))) {
		return time.Time{}, nil, ErrTicket
	}
	content, err := decoder.DecodeString(data)
	if err != nil {
		return time.Time{}, nil, ErrTicket
	}
	s.mu.Lock()
	now, st, revoked := s.clock().UTC(), s.st, s.bindingDone
	s.mu.Unlock()
	var c claims
	if json.Unmarshal(content, &c) != nil || c.ID != id || !st.Enabled || st.Binding == nil || c.Binding != st.BindingID || c.Expires <= now.Unix() || c.Expires > now.Add(TicketLifetime).Unix() {
		return time.Time{}, nil, ErrTicket
	}
	return time.Unix(c.Expires, 0).UTC(), revoked, nil
}
