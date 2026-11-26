package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"smail/internal/config"
	"smail/internal/crypto"
	"smail/internal/store"
)

var (
	ErrClientInput = errors.New("OAuth 客户端配置无效；首次保存须填写 Client ID 和 Client Secret，租户仅适用于 Outlook")
	ErrClientEnv   = errors.New("该 OAuth 服务商由环境变量配置，不能在界面修改")
)

var providerNames = [2]string{"gmail", "outlook"}

type clientRepository interface {
	Setting(context.Context, string) (json.RawMessage, error)
	SetSetting(context.Context, string, json.RawMessage) error
	DeleteSetting(context.Context, string) error
}

type ClientConfig struct {
	Provider    string     `json:"provider"`
	Source      string     `json:"source"`
	Configured  bool       `json:"configured"`
	ClientID    string     `json:"clientId"`
	HasSecret   bool       `json:"hasSecret"`
	Tenant      string     `json:"tenant,omitempty"`
	RedirectURI string     `json:"redirectUri"`
	UpdatedAt   *time.Time `json:"updatedAt,omitempty"`
}

type ClientInput struct {
	ClientID     string  `json:"clientId"`
	ClientSecret string  `json:"clientSecret"`
	Tenant       *string `json:"tenant"`
}

type savedClient struct {
	ClientID  string    `json:"clientId"`
	Secret    []byte    `json:"sealedSecret"`
	Tenant    string    `json:"tenant,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func clientKey(name string) string     { return "oauth.client." + name }
func clientPurpose(name string) string { return "oauth/client/" + name + "/secret" }
func knownProvider(name string) bool   { return name == "gmail" || name == "outlook" }

// LoadClients 恢复数据库配置，环境变量仍优先。必须在启动 HTTP 和同步之前调用。
func (s *Service) LoadClients(ctx context.Context, repo clientRepository, cipher *crypto.Cipher) error {
	s.configMu.Lock()
	defer s.configMu.Unlock()
	s.repo, s.cipher = repo, cipher
	s.updated = make(map[string]time.Time)
	if s.providers == nil {
		s.providers = make(map[string]Provider)
	}
	for _, name := range providerNames {
		if s.env[name] {
			continue
		}
		raw, err := repo.Setting(ctx, clientKey(name))
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		var saved savedClient
		if err := json.Unmarshal(raw, &saved); err != nil {
			return errors.New("无法读取 OAuth 客户端配置")
		}
		secret, err := cipher.Open(saved.Secret, clientPurpose(name))
		if err != nil {
			return errors.New("无法解密 OAuth 客户端配置")
		}
		p := providerConfig(name, s.base, saved.ClientID, string(secret), saved.Tenant)
		clear(secret)
		s.providers[name], s.updated[name] = p, saved.UpdatedAt
	}
	return nil
}

func (s *Service) Clients() []ClientConfig {
	if s == nil {
		return []ClientConfig{}
	}
	s.configMu.RLock()
	defer s.configMu.RUnlock()
	out := make([]ClientConfig, 0, len(providerNames))
	for _, name := range providerNames {
		out = append(out, s.clientLocked(name))
	}
	return out
}

func (s *Service) clientLocked(name string) ClientConfig {
	p, ok := s.providers[name]
	out := ClientConfig{Provider: name, Source: "none", Configured: ok, ClientID: p.ClientID, HasSecret: p.ClientSecret != "", Tenant: p.Tenant, RedirectURI: p.RedirectURI}
	if out.RedirectURI == "" {
		out.RedirectURI = s.base + "/api/v1/oauth/" + name + "/callback"
	}
	if name == "outlook" && out.Tenant == "" {
		out.Tenant = "common"
	}
	if s.env[name] {
		out.Source = "env"
	} else if ok {
		out.Source = "settings"
	}
	if updated, ok := s.updated[name]; ok {
		out.UpdatedAt = &updated
	}
	return out
}

func (s *Service) Origin() string {
	if s == nil {
		return ""
	}
	return s.origin
}

func (s *Service) SaveClient(ctx context.Context, name string, in ClientInput) (ClientConfig, error) {
	if s == nil {
		return ClientConfig{}, ErrUnavailable
	}
	if !knownProvider(name) {
		return ClientConfig{}, ErrClientInput
	}
	s.configMu.Lock()
	defer s.configMu.Unlock()
	if s.env[name] {
		return ClientConfig{}, ErrClientEnv
	}
	if s.repo == nil {
		return ClientConfig{}, ErrUnavailable
	}
	id := strings.TrimSpace(in.ClientID)
	if id == "" || !validClientText(id, 256) || !validClientText(in.ClientSecret, 1024) || (name == "gmail" && in.Tenant != nil) {
		return ClientConfig{}, ErrClientInput
	}
	var tenant string
	if name == "outlook" {
		if in.Tenant != nil {
			tenant = *in.Tenant
		}
		var err error
		if len(tenant) > 64 {
			return ClientConfig{}, ErrClientInput
		}
		tenant, err = config.NormalizeOutlookTenant(tenant)
		if err != nil {
			return ClientConfig{}, ErrClientInput
		}
	}
	secret := in.ClientSecret
	if secret == "" {
		secret = s.providers[name].ClientSecret
	}
	if secret == "" {
		return ClientConfig{}, ErrClientInput
	}
	plain := []byte(secret)
	sealed, err := s.cipher.Seal(plain, clientPurpose(name))
	clear(plain)
	if err != nil {
		return ClientConfig{}, err
	}
	now := s.now().UTC()
	raw, err := json.Marshal(savedClient{id, sealed, tenant, now})
	if err != nil {
		return ClientConfig{}, err
	}
	if err = s.repo.SetSetting(ctx, clientKey(name), raw); err != nil {
		return ClientConfig{}, err
	}
	s.providers[name] = providerConfig(name, s.base, id, secret, tenant)
	s.updated[name] = now
	return s.clientLocked(name), nil
}

func (s *Service) DeleteClient(ctx context.Context, name string) error {
	if s == nil {
		return ErrUnavailable
	}
	if !knownProvider(name) {
		return ErrClientInput
	}
	s.configMu.Lock()
	defer s.configMu.Unlock()
	if s.env[name] {
		return ErrClientEnv
	}
	if s.repo == nil {
		return ErrUnavailable
	}
	if err := s.repo.DeleteSetting(ctx, clientKey(name)); err != nil {
		return err
	}
	delete(s.providers, name)
	delete(s.updated, name)
	return nil
}

func validClientText(raw string, limit int) bool {
	return len(raw) <= limit && utf8.ValidString(raw) && strings.IndexFunc(raw, unicode.IsControl) == -1
}

func canonicalOrigin(u *url.URL) string {
	if u == nil {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if (u.Scheme == "https" && port == "443") || (u.Scheme == "http" && port == "80") {
		port = ""
	}
	if port != "" {
		host = net.JoinHostPort(host, port)
	} else if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	return u.Scheme + "://" + host
}
