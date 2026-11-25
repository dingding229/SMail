// Package oauth 处理邮箱授权流程，不负责持久化账户或令牌。
package oauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"smail/internal/config"
)

var (
	ErrUnavailable  = errors.New("邮箱服务商未配置 OAuth")
	ErrState        = errors.New("OAuth 状态无效或已过期")
	ErrExchange     = errors.New("OAuth 令牌请求失败")
	ErrInvalidGrant = errors.New("授权已失效，请重新授权")
	ErrIdentity     = errors.New("无法验证邮箱身份")
)

const maxPending = 4096

type Provider struct {
	ClientID, ClientSecret, AuthorizeURL, TokenURL, KeysURL, RedirectURI, Scope, Tenant string
}

type Service struct {
	providers map[string]Provider
	client    *http.Client
	now       func() time.Time
	mu        sync.Mutex
	pending   map[[32]byte]Flow
}

type Flow struct {
	AccountID, verifier, nonce, provider string
	session                              [32]byte
	expiry                               time.Time
}

type Token struct {
	Access, Refresh string
	Expiry          time.Time
}

type Identity struct{ Email, Issuer, Subject string }

func New(cfg config.Config) *Service {
	providers := make(map[string]Provider)
	if cfg.BaseURL != nil {
		base := strings.TrimRight(cfg.BaseURL.String(), "/") + "/api/v1/oauth/"
		if cfg.Gmail.ClientID != "" && cfg.Gmail.ClientSecret != "" {
			providers["gmail"] = Provider{ClientID: cfg.Gmail.ClientID, ClientSecret: cfg.Gmail.ClientSecret,
				AuthorizeURL: "https://accounts.google.com/o/oauth2/v2/auth", TokenURL: "https://oauth2.googleapis.com/token",
				KeysURL: "https://www.googleapis.com/oauth2/v3/certs", RedirectURI: base + "gmail/callback", Scope: "https://mail.google.com/ openid email"}
		}
		if cfg.Outlook.ClientID != "" && cfg.Outlook.ClientSecret != "" {
			tenant := cfg.OutlookTenant
			if tenant == "" {
				tenant = "common"
			}
			root := "https://login.microsoftonline.com/" + url.PathEscape(tenant)
			providers["outlook"] = Provider{ClientID: cfg.Outlook.ClientID, ClientSecret: cfg.Outlook.ClientSecret, Tenant: tenant,
				AuthorizeURL: root + "/oauth2/v2.0/authorize", TokenURL: root + "/oauth2/v2.0/token", KeysURL: root + "/discovery/v2.0/keys",
				RedirectURI: base + "outlook/callback", Scope: "https://outlook.office.com/IMAP.AccessAsUser.All https://outlook.office.com/SMTP.Send offline_access openid email"}
		}
	}
	return NewService(providers, nil)
}

// NewService 接受明确配置的可信端点，便于使用模拟服务商测试协议。
func NewService(providers map[string]Provider, transport http.RoundTripper) *Service {
	return &Service{providers: providers, now: time.Now, pending: make(map[[32]byte]Flow), client: &http.Client{
		Timeout: 5 * time.Second, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (s *Service) Configured(provider string) bool {
	if s == nil {
		return false
	}
	_, ok := s.providers[provider]
	return ok
}

func randomString() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

func (s *Service) Start(provider, session, accountID string) (string, error) {
	if !s.Configured(provider) {
		return "", ErrUnavailable
	}
	if session == "" {
		return "", ErrState
	}
	p := s.providers[provider]
	state, err := randomString()
	if err != nil {
		return "", err
	}
	verifier, err := randomString()
	if err != nil {
		return "", err
	}
	nonce, err := randomString()
	if err != nil {
		return "", err
	}
	challenge := sha256.Sum256([]byte(verifier))
	q := url.Values{"response_type": {"code"}, "client_id": {p.ClientID}, "redirect_uri": {p.RedirectURI}, "scope": {p.Scope},
		"state": {state}, "nonce": {nonce}, "code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(challenge[:])}}
	if provider == "gmail" {
		q.Set("access_type", "offline")
		q.Set("prompt", "consent")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for key, flow := range s.pending {
		if !now.Before(flow.expiry) {
			delete(s.pending, key)
		}
	}
	if len(s.pending) >= maxPending {
		return "", ErrUnavailable
	}
	s.pending[sha256.Sum256([]byte(state))] = Flow{AccountID: accountID, provider: provider, verifier: verifier, nonce: nonce,
		session: sha256.Sum256([]byte(session)), expiry: now.Add(10 * time.Minute)}
	return p.AuthorizeURL + "?" + q.Encode(), nil
}

func (s *Service) Consume(provider, session, state string) (Flow, error) {
	if s == nil || len(state) != 43 || session == "" {
		return Flow{}, ErrState
	}
	digest := sha256.Sum256([]byte(session))
	key := sha256.Sum256([]byte(state))
	s.mu.Lock()
	defer s.mu.Unlock()
	flow, ok := s.pending[key]
	if !ok {
		return Flow{}, ErrState
	}
	if !s.now().Before(flow.expiry) {
		delete(s.pending, key)
		return Flow{}, ErrState
	}
	if provider != flow.provider || subtle.ConstantTimeCompare(flow.session[:], digest[:]) != 1 {
		return Flow{}, ErrState
	}
	delete(s.pending, key)
	return flow, nil
}

func (s *Service) Exchange(ctx context.Context, flow Flow, code string) (Token, Identity, error) {
	p := s.providers[flow.provider]
	if code == "" || len(code) > 8192 || flow.verifier == "" {
		return Token{}, Identity{}, ErrExchange
	}
	token, idToken, err := s.requestToken(ctx, p, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {p.RedirectURI}, "code_verifier": {flow.verifier}})
	if err != nil || token.Refresh == "" {
		return Token{}, Identity{}, ErrExchange
	}
	identity, err := s.verifyIdentity(ctx, p, flow, idToken)
	if err != nil {
		return Token{}, Identity{}, err
	}
	return token, identity, nil
}

func (s *Service) Refresh(ctx context.Context, provider, refresh string) (Token, error) {
	if !s.Configured(provider) {
		return Token{}, ErrUnavailable
	}
	token, _, err := s.requestToken(ctx, s.providers[provider], url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}})
	if token.Refresh == "" {
		token.Refresh = refresh
	}
	return token, err
}

func (s *Service) requestToken(ctx context.Context, p Provider, form url.Values) (Token, string, error) {
	form.Set("client_id", p.ClientID)
	form.Set("client_secret", p.ClientSecret)
	if p.Tenant != "" {
		form.Set("scope", p.Scope)
	}
	res, err := s.post(ctx, p.TokenURL, form)
	if err != nil {
		return Token{}, "", ErrExchange
	}
	defer res.Body.Close()
	var body struct {
		Access  string      `json:"access_token"`
		Refresh string      `json:"refresh_token"`
		ID      string      `json:"id_token"`
		Type    string      `json:"token_type"`
		Expires json.Number `json:"expires_in"`
		Error   string      `json:"error"`
	}
	if err := readJSON(res.Body, &body); err != nil {
		return Token{}, "", ErrExchange
	}
	if res.StatusCode == http.StatusBadRequest && body.Error == "invalid_grant" {
		return Token{}, "", ErrInvalidGrant
	}
	seconds, err := strconv.ParseInt(string(body.Expires), 10, 32)
	if res.StatusCode != http.StatusOK || body.Error != "" || err != nil || seconds < 1 || !strings.EqualFold(body.Type, "Bearer") || !validToken(body.Access) || (body.Refresh != "" && !validToken(body.Refresh)) {
		return Token{}, "", ErrExchange
	}
	return Token{Access: body.Access, Refresh: body.Refresh, Expiry: s.now().Add(time.Duration(seconds) * time.Second)}, body.ID, nil
}

func validToken(v string) bool {
	return v != "" && len(v) <= 64<<10 && strings.IndexFunc(v, func(r rune) bool { return r <= ' ' || r >= 127 }) == -1
}

func (s *Service) post(ctx context.Context, endpoint string, form url.Values) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return s.client.Do(req)
}

func (s *Service) RevokeGoogle(ctx context.Context, refresh string) error {
	res, err := s.post(ctx, "https://oauth2.googleapis.com/revoke", url.Values{"token": {refresh}})
	if err != nil {
		return ErrExchange
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return ErrExchange
	}
	return nil
}

func readJSON(r io.Reader, v any) error {
	const max = 256 << 10
	body, err := io.ReadAll(io.LimitReader(r, max+1))
	if err != nil || len(body) > max {
		return ErrExchange
	}
	return json.Unmarshal(body, v)
}
