package account

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/emersion/go-imap/v2/imapclient"
	smtpprotocol "github.com/emersion/go-smtp"

	"smail/internal/crypto"
	"smail/internal/mail/imap"
	"smail/internal/mail/smtp"
	"smail/internal/mail/transport"
	"smail/internal/oauth"
	"smail/internal/store"
)

type ProtocolResult struct {
	OK    bool            `json:"ok"`
	Error *string         `json:"error"`
	Code  *transport.Code `json:"code"`
}

type TestResult struct {
	OK   bool           `json:"ok"`
	IMAP ProtocolResult `json:"imap"`
	SMTP ProtocolResult `json:"smtp"`
}

type SyncControl interface {
	AccountChanged(string)
	Request(string)
}

type Service struct {
	imapTrace   *slog.Logger
	oauth       *oauth.Service
	oauthLocks  oauthLocks
	oauthStatus func(context.Context, store.Account)
	sync        SyncControl
	dialer      transport.Dialer
	version     string
	repo        store.AccountRepository
	cipher      *crypto.Cipher
	catalog     *Catalog
	logger      *slog.Logger
	checkIMAP   func(context.Context, store.ServerConfig, transport.Credentials, bool) error
	checkSMTP   func(context.Context, store.ServerConfig, transport.Credentials) error
}

// SetIMAPTrace 仅在启动接线阶段启用经过脱敏的协议追踪。
func (s *Service) SetIMAPTrace(log *slog.Logger) { s.imapTrace = log }

func NewService(repo store.AccountRepository, cipher *crypto.Cipher, catalog *Catalog, dialer transport.Dialer, version string, logger *slog.Logger) *Service {
	svc := &Service{repo: repo, cipher: cipher, catalog: catalog, logger: logger, dialer: dialer, version: version}
	svc.checkIMAP = func(ctx context.Context, server store.ServerConfig, cred transport.Credentials, id bool) error {
		client, err := imap.Open(ctx, dialer, server, cred, imap.Options{SendID: id, Version: version, Trace: svc.imapTrace})
		if err == nil {
			_ = client.Close()
		}
		return err
	}
	svc.checkSMTP = func(ctx context.Context, server store.ServerConfig, cred transport.Credentials) error {
		client, err := smtp.Open(ctx, dialer, server, cred, 0)
		if err == nil {
			_ = client.Close()
		}
		return err
	}
	return svc
}

func (s *Service) Test(ctx context.Context, input Input) (TestResult, error) {
	a, err := s.prepareInput(input)
	if err != nil {
		return TestResult{}, err
	}
	return s.check(ctx, a, transport.Credentials{Username: a.Username, Password: input.Password}), nil
}

func (s *Service) Create(ctx context.Context, input Input) (store.Account, *TestResult, error) {
	a, err := s.prepareInput(input)
	if err != nil {
		return a, nil, err
	}
	if result := s.check(ctx, a, transport.Credentials{Username: a.Username, Password: input.Password}); !result.OK {
		return store.Account{}, &result, nil
	}
	var id [16]byte
	if _, err = rand.Read(id[:]); err != nil {
		return store.Account{}, nil, err
	}
	a.ID = hex.EncodeToString(id[:])
	a.CreatedAt = time.Now().UTC()
	a.SealedCredentials, err = s.cipher.Seal([]byte(input.Password), credentialPurpose(a.ID))
	if err != nil {
		return store.Account{}, nil, err
	}
	if err := s.repo.SaveAccount(ctx, a); err != nil {
		return store.Account{}, nil, err
	}
	s.changed(a.ID)
	return a, nil, nil
}

func credentialPurpose(id string) string { return "account/" + id + "/credentials" }

func (s *Service) Get(ctx context.Context, id string) (store.Account, error) {
	return s.repo.Account(ctx, id)
}

func (s *Service) List(ctx context.Context) ([]store.Account, error) {
	return s.repo.Accounts(ctx)
}

func (s *Service) Delete(ctx context.Context, id string) error {
	unlock, err := s.oauthLocks.lock(ctx, id)
	if err != nil {
		return err
	}
	defer unlock()
	a, err := s.repo.Account(ctx, id)
	if err != nil {
		return err
	}
	var refresh string
	if a.AuthType == "oauth2" && a.ProviderID == "gmail" && s.oauth != nil {
		if saved, err := s.openOAuth(a); err == nil {
			refresh = saved.Token.Refresh
		}
	}
	if err := s.repo.DeleteAccount(ctx, id); err != nil {
		return err
	}
	s.changed(id)
	if refresh != "" {
		revokeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		if err := s.oauth.RevokeGoogle(revokeCtx, refresh); err != nil {
			s.logger.Warn("邮箱账户已删除，但未能撤销 Google 授权", "account_id", id)
		}
	}
	return nil
}

func (s *Service) RequestSync(ctx context.Context, id string) error {
	a, err := s.repo.Account(ctx, id)
	if err != nil {
		return err
	}
	if s.sync != nil && a.Enabled {
		s.sync.Request(a.ID)
	}
	s.logger.InfoContext(ctx, "已收到邮箱同步请求", "account_id", a.ID)
	return nil
}

func (s *Service) Update(ctx context.Context, id string, patch Patch) (store.Account, *TestResult, error) {
	unlock, err := s.oauthLocks.lock(ctx, id)
	if err != nil {
		return store.Account{}, nil, err
	}
	defer unlock()
	a, err := s.repo.Account(ctx, id)
	if err != nil {
		return store.Account{}, nil, err
	}
	before := a
	if patch.DisplayName != nil {
		a.DisplayName = *patch.DisplayName
	}
	if patch.Label != nil {
		a.Label = *patch.Label
		if a.Label == "" {
			a.Label = a.Email
		}
	}
	if patch.Signature != nil {
		a.Signature = *patch.Signature
	}
	if patch.Color != nil {
		if err := validateColor(*patch.Color); err != nil {
			return store.Account{}, nil, err
		}
		a.Color = *patch.Color
	}
	if patch.Enabled != nil {
		a.Enabled = *patch.Enabled
	}
	if patch.Username != nil && *patch.Username != "" {
		if !validateCredential(*patch.Username, 1024) {
			return store.Account{}, nil, InputError("请输入有效的邮箱用户名")
		}
		a.Username = *patch.Username
	}
	for _, change := range []struct {
		name   string
		input  *store.ServerConfig
		target *store.ServerConfig
	}{{"IMAP", patch.IMAP, &a.IMAP}, {"SMTP", patch.SMTP, &a.SMTP}} {
		if change.input != nil {
			*change.target = *change.input
			if err := validateServer(change.name, change.target, a.ProviderID != ""); err != nil {
				return store.Account{}, nil, err
			}
		}
	}
	newPassword := patch.Password != nil && *patch.Password != ""
	retest := newPassword || a.IMAP != before.IMAP || a.SMTP != before.SMTP || a.Username != before.Username
	if retest {
		if a.AuthType == "oauth2" {
			if newPassword || a.Username != before.Username {
				return store.Account{}, nil, InputError("OAuth 账户不能修改用户名或切换为密码认证，请重新授权")
			}
			if !s.safeOAuthServers(a) {
				return store.Account{}, nil, InputError("OAuth 账户只能使用服务商预设主机和校验证书的 TLS 或 STARTTLS")
			}
			cred, err := s.oauthCredentialsLocked(ctx, before)
			if err != nil {
				p := protocolResult(err)
				return store.Account{}, &TestResult{IMAP: p, SMTP: p}, nil
			}
			if result := s.check(ctx, a, cred); !result.OK {
				return store.Account{}, &result, nil
			}
			fresh, err := s.repo.Account(ctx, id)
			if err != nil {
				return store.Account{}, nil, err
			}
			if fresh.Revision != before.Revision {
				return store.Account{}, nil, store.ErrConflict
			}
			a.SealedCredentials, a.LastSyncAt = fresh.SealedCredentials, fresh.LastSyncAt
		} else {
			var password string
			if newPassword {
				password = *patch.Password
				if !validateCredential(password, 4096) {
					return store.Account{}, nil, InputError("请输入有效的邮箱密码或授权码")
				}
			} else {
				plain, err := s.cipher.Open(a.SealedCredentials, credentialPurpose(a.ID))
				if err != nil {
					return store.Account{}, nil, err
				}
				password = string(plain)
				clear(plain)
			}
			if result := s.check(ctx, a, transport.Credentials{Username: a.Username, Password: password}); !result.OK {
				return store.Account{}, &result, nil
			}
			if newPassword {
				a.SealedCredentials, err = s.cipher.Seal([]byte(password), credentialPurpose(a.ID))
				if err != nil {
					return store.Account{}, nil, err
				}
			}
		}
		a.LastError = ""
		a.SyncAuthBlocked = false
	}
	if !a.Enabled {
		a.Status = "disabled"
	} else if a.SyncAuthBlocked {
		a.Status = "auth_error"
	} else if retest || !before.Enabled {
		a.Status = "ok"
	}
	if err := s.repo.UpdateAccount(ctx, a); err != nil {
		return store.Account{}, nil, err
	}
	s.changed(a.ID)
	return a, nil, nil
}

func (s *Service) check(ctx context.Context, a store.Account, cred transport.Credentials) TestResult {
	quirk := s.imapID(a)
	imapResult := make(chan ProtocolResult, 1)
	go func() {
		probe := func(ctx context.Context) error { return s.checkIMAP(ctx, a.IMAP, cred, quirk) }
		if gate, ok := s.sync.(interface {
			WithIMAPProbe(context.Context, string, func(context.Context) error) error
		}); ok && a.ID != "" {
			imapResult <- protocolResult(gate.WithIMAPProbe(ctx, a.ID, probe))
		} else {
			imapResult <- protocolResult(probe(ctx))
		}
	}()
	smtpResult := protocolResult(s.checkSMTP(ctx, a.SMTP, cred))
	incoming := <-imapResult
	return TestResult{OK: incoming.OK && smtpResult.OK, IMAP: incoming, SMTP: smtpResult}
}

// SetSyncControl 在启动 HTTP 服务前绑定同步生命周期。
func (s *Service) SetSyncControl(control SyncControl) { s.sync = control }

func (s *Service) changed(id string) {
	if s.sync != nil {
		s.sync.AccountChanged(id)
	}
}

func (s *Service) OpenIMAP(ctx context.Context, a store.Account, update func()) (*imapclient.Client, error) {
	cred, err := s.credentials(ctx, a)
	if err != nil {
		return nil, err
	}
	return imap.Open(ctx, s.dialer, a.IMAP, cred, imap.Options{SendID: s.imapID(a), Version: s.version, OnUpdate: update, Trace: s.imapTrace})
}

func (s *Service) imapID(a store.Account) bool { return s.HasQuirk(a, "imap_id") }

func (s *Service) HasQuirk(a store.Account, quirk string) bool {
	if i, ok := s.catalog.byID[a.ProviderID]; ok {
		return slices.Contains(s.catalog.providers[i].Quirks, quirk)
	}
	domain, _ := emailDomain(a.Email)
	if i, ok := s.catalog.byDomain[domain]; ok && slices.Contains(s.catalog.providers[i].Quirks, quirk) {
		return true
	}
	for _, p := range s.catalog.providers {
		if a.IMAP.Host == p.IMAP.Host && slices.Contains(p.Quirks, quirk) {
			return true
		}
	}
	return false
}

func protocolResult(err error) ProtocolResult {
	if err == nil {
		return ProtocolResult{OK: true}
	}
	var failure *transport.Failure
	if !errors.As(transport.Classify(err, transport.ConnectFailed), &failure) {
		code, message := transport.ConnectFailed, "无法连接邮件服务器"
		return ProtocolResult{Error: &message, Code: &code}
	}
	return ProtocolResult{Error: &failure.Message, Code: &failure.Code}
}

// OpenSMTP 复用已保存凭据和 T-11 的传输限制。
func (s *Service) OpenSMTP(ctx context.Context, a store.Account) (*smtpprotocol.Client, error) {
	cred, err := s.credentials(ctx, a)
	if err != nil {
		return nil, err
	}
	return smtp.Open(ctx, s.dialer, a.SMTP, cred, 0)
}

// MessageLimit 取部署上限与服务商预设上限中较严格的值。
func (s *Service) MessageLimit(a store.Account, fallback int64) int64 {
	if i, ok := s.catalog.byID[a.ProviderID]; ok {
		if limit := s.catalog.providers[i].MaxMessageBytes; limit > 0 {
			return min(fallback, limit)
		}
	} else if domain, err := emailDomain(a.Email); err == nil {
		if i, ok := s.catalog.byDomain[domain]; ok {
			if limit := s.catalog.providers[i].MaxMessageBytes; limit > 0 {
				return min(fallback, limit)
			}
		}
	}
	return fallback
}

// ProviderID 只返回内置预设 ID；自建账户不会把地址写入诊断日志。
func (s *Service) ProviderID(a store.Account) string {
	if _, ok := s.catalog.byID[a.ProviderID]; ok {
		return a.ProviderID
	}
	for _, p := range s.catalog.providers {
		if a.IMAP.Host == p.IMAP.Host {
			return p.ID
		}
	}
	return "custom"
}
