package account

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"smail/internal/mail/transport"
	"smail/internal/oauth"
	"smail/internal/store"
)

var (
	ErrOAuthMismatch   = errors.New("授权身份与原邮箱账户不一致")
	ErrOAuthConnection = errors.New("OAuth 邮箱连通性测试失败")
	ErrOAuthExists     = errors.New("该 OAuth 邮箱账户已存在，请对原账户重新授权")
)

// 同一账户的刷新、重新授权、编辑和删除串行执行；不同账户不共享网络等待。
type oauthLocks struct {
	mu   sync.Mutex
	keys map[string]*oauthLock
}
type oauthLock struct {
	busy chan struct{}
	refs int
}

func (l *oauthLocks) lock(ctx context.Context, id string) (func(), error) {
	l.mu.Lock()
	if l.keys == nil {
		l.keys = make(map[string]*oauthLock)
	}
	k := l.keys[id]
	if k == nil {
		k = &oauthLock{busy: make(chan struct{}, 1)}
		l.keys[id] = k
	}
	k.refs++
	l.mu.Unlock()
	release := func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		k.refs--
		if k.refs == 0 {
			delete(l.keys, id)
		}
	}
	select {
	case k.busy <- struct{}{}:
		if err := ctx.Err(); err != nil {
			<-k.busy
			release()
			return nil, err
		}
		return func() { <-k.busy; release() }, nil
	case <-ctx.Done():
		release()
		return nil, ctx.Err()
	}
}

type oauthCredentials struct {
	Token           oauth.Token
	Issuer, Subject string
}

func oauthPurpose(id string) string { return "account/" + id + "/oauth" }

func (s *Service) sealOAuth(id string, credentials oauthCredentials) ([]byte, error) {
	b, err := json.Marshal(credentials)
	if err != nil {
		return nil, err
	}
	defer clear(b)
	return s.cipher.Seal(b, oauthPurpose(id))
}

func (s *Service) openOAuth(a store.Account) (oauthCredentials, error) {
	var c oauthCredentials
	b, err := s.cipher.Open(a.SealedCredentials, oauthPurpose(a.ID))
	if err != nil {
		return c, err
	}
	defer clear(b)
	err = json.Unmarshal(b, &c)
	return c, err
}

// SetOAuth 在启动 HTTP 和同步服务之前安装 OAuth 配置及状态事件出口。
func (s *Service) SetOAuth(service *oauth.Service, status func(context.Context, store.Account)) {
	s.oauth, s.oauthStatus = service, status
}

func (s *Service) CheckReauthorization(ctx context.Context, provider, id string) error {
	a, err := s.repo.Account(ctx, id)
	if err != nil {
		return err
	}
	if a.AuthType != "oauth2" || a.ProviderID != provider {
		return ErrOAuthMismatch
	}
	return nil
}

func (s *Service) oauthPreset(provider string) (Provider, bool) {
	i, ok := s.catalog.byID[provider]
	if !ok {
		return Provider{}, false
	}
	p := s.catalog.providers[i]
	return p, p.OAuthProvider != nil && *p.OAuthProvider == provider
}

// OAuth bearer 只允许在校验证书的 TLS 连接中发送给预设主机。
func (s *Service) safeOAuthServers(a store.Account) bool {
	p, ok := s.oauthPreset(a.ProviderID)
	secure := func(cfg store.ServerConfig, expected string) bool {
		return cfg.Host == expected && !cfg.SkipTLSVerify && (cfg.Security == "tls" || cfg.Security == "starttls")
	}
	return ok && secure(a.IMAP, p.IMAP.Host) && secure(a.SMTP, p.SMTP.Host)
}

func (s *Service) AuthorizeOAuth(ctx context.Context, provider, id string, identity oauth.Identity, token oauth.Token) (string, error) {
	p, ok := s.oauthPreset(provider)
	if !ok {
		return "", oauth.ErrUnavailable
	}
	if _, err := emailDomain(identity.Email); err != nil || !validateCredential(identity.Email, 1024) {
		return "", oauth.ErrIdentity
	}
	newAccount := id == ""
	key := id
	if newAccount {
		key = "new:" + provider + ":" + strings.ToLower(identity.Email)
	}
	unlock, err := s.oauthLocks.lock(ctx, key)
	if err != nil {
		return "", err
	}
	defer unlock()
	var a store.Account
	if newAccount {
		existing, err := s.repo.Accounts(ctx)
		if err != nil {
			return "", err
		}
		for _, other := range existing {
			if other.AuthType == "oauth2" && other.ProviderID == provider && strings.EqualFold(other.Email, identity.Email) {
				return "", ErrOAuthExists
			}
		}
		var rawID [16]byte
		if _, err := rand.Read(rawID[:]); err != nil {
			return "", err
		}
		a = store.Account{ID: hex.EncodeToString(rawID[:]), Email: identity.Email, Username: identity.Email, Label: identity.Email,
			ProviderID: provider, AuthType: "oauth2", Enabled: true, IMAP: p.IMAP, SMTP: p.SMTP, CreatedAt: time.Now().UTC()}
	} else {
		a, err = s.repo.Account(ctx, id)
		if err != nil {
			return "", err
		}
		if a.AuthType != "oauth2" || a.ProviderID != provider || !strings.EqualFold(a.Email, identity.Email) {
			return "", ErrOAuthMismatch
		}
		previous, err := s.openOAuth(a)
		if err != nil {
			return "", err
		}
		if previous.Issuer != identity.Issuer || previous.Subject != identity.Subject {
			return "", ErrOAuthMismatch
		}
	}
	if !s.safeOAuthServers(a) || !s.check(ctx, a, transport.Credentials{Username: a.Username, AccessToken: token.Access}).OK {
		return "", ErrOAuthConnection
	}
	a.SealedCredentials, err = s.sealOAuth(a.ID, oauthCredentials{Token: token, Issuer: identity.Issuer, Subject: identity.Subject})
	if err != nil {
		return "", err
	}
	a.Status, a.LastError, a.SyncAuthBlocked = "ok", "", false
	if !a.Enabled {
		a.Status = "disabled"
	}
	if newAccount {
		err = s.repo.SaveAccount(ctx, a)
	} else {
		err = s.repo.UpdateAccount(ctx, a)
	}
	if err != nil {
		return "", err
	}
	if s.oauthStatus != nil && !newAccount {
		s.oauthStatus(ctx, a)
	}
	s.changed(a.ID)
	return a.ID, nil
}

func (s *Service) credentials(ctx context.Context, a store.Account) (transport.Credentials, error) {
	if a.AuthType == "password" {
		plain, err := s.cipher.Open(a.SealedCredentials, credentialPurpose(a.ID))
		if err != nil {
			return transport.Credentials{}, &transport.Failure{Code: transport.AuthFailed, Message: "无法解密邮箱凭据，请重新保存凭据"}
		}
		defer clear(plain)
		return transport.Credentials{Username: a.Username, Password: string(plain)}, nil
	}
	if a.AuthType != "oauth2" || !s.safeOAuthServers(a) {
		return transport.Credentials{}, oauthAuthFailure("不安全的 OAuth 邮件服务器配置")
	}
	unlock, err := s.oauthLocks.lock(ctx, a.ID)
	if err != nil {
		return transport.Credentials{}, err
	}
	defer unlock()
	fresh, err := s.repo.Account(ctx, a.ID)
	if err != nil {
		return transport.Credentials{}, err
	}
	if fresh.Revision != a.Revision {
		return transport.Credentials{}, &transport.Failure{Code: transport.ConnectFailed, Message: "邮箱账户配置已更新，请重试"}
	}
	return s.oauthCredentialsLocked(ctx, fresh)
}

func oauthAuthFailure(message string) error {
	return &transport.Failure{Code: transport.AuthFailed, Message: message}
}

func (s *Service) oauthCredentialsLocked(ctx context.Context, a store.Account) (transport.Credentials, error) {
	if a.SyncAuthBlocked {
		return transport.Credentials{}, oauthAuthFailure(oauth.ErrInvalidGrant.Error())
	}
	c, err := s.openOAuth(a)
	if err != nil || c.Token.Access == "" || c.Token.Refresh == "" {
		return transport.Credentials{}, oauthAuthFailure("无法解密 OAuth 凭据，请重新授权")
	}
	if !c.Token.Expiry.After(time.Now().Add(5 * time.Minute)) {
		c.Token, err = s.oauth.Refresh(ctx, a.ProviderID, c.Token.Refresh)
		if errors.Is(err, oauth.ErrInvalidGrant) || errors.Is(err, oauth.ErrUnavailable) {
			// 授权失效或客户端配置已删除；即使来访请求刚断开也要保存结果。
			saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
			defer cancel()
			message := oauth.ErrInvalidGrant.Error()
			if errors.Is(err, oauth.ErrUnavailable) {
				message = "OAuth 客户端未配置，请配置后重新授权"
			}
			if err := s.repo.BlockOAuth(saveCtx, a, message); err != nil {
				return transport.Credentials{}, err
			}
			a.Status, a.LastError, a.SyncAuthBlocked = "auth_error", message, true
			if s.oauthStatus != nil {
				s.oauthStatus(saveCtx, a)
			}
			s.changed(a.ID)
			return transport.Credentials{}, oauthAuthFailure(a.LastError)
		}
		if err != nil {
			return transport.Credentials{}, &transport.Failure{Code: transport.ConnectFailed, Message: "刷新 OAuth 授权失败，请稍后重试"}
		}
		// 刷新令牌可能已轮换。即使来访连接断开，也尽力持久化新令牌。
		saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		sealed, err := s.sealOAuth(a.ID, c)
		if err != nil {
			return transport.Credentials{}, err
		}
		if err := s.repo.UpdateOAuthCredentials(saveCtx, a, sealed); err != nil {
			return transport.Credentials{}, err
		}
	}
	return transport.Credentials{Username: a.Username, AccessToken: c.Token.Access}, nil
}
