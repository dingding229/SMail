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
	sync      SyncControl
	dialer    transport.Dialer
	version   string
	repo      store.AccountRepository
	cipher    *crypto.Cipher
	catalog   *Catalog
	logger    *slog.Logger
	checkIMAP func(context.Context, store.ServerConfig, transport.Credentials, bool) error
	checkSMTP func(context.Context, store.ServerConfig, transport.Credentials) error
}

func NewService(repo store.AccountRepository, cipher *crypto.Cipher, catalog *Catalog, dialer transport.Dialer, version string, logger *slog.Logger) *Service {
	return &Service{repo: repo, cipher: cipher, catalog: catalog, logger: logger, dialer: dialer, version: version,
		checkIMAP: func(ctx context.Context, server store.ServerConfig, cred transport.Credentials, id bool) error {
			client, err := imap.Open(ctx, dialer, server, cred, imap.Options{SendID: id, Version: version})
			if err == nil {
				_ = client.Close()
			}
			return err
		},
		checkSMTP: func(ctx context.Context, server store.ServerConfig, cred transport.Credentials) error {
			client, err := smtp.Open(ctx, dialer, server, cred, 0)
			if err == nil {
				_ = client.Close()
			}
			return err
		},
	}
}

func (s *Service) Test(ctx context.Context, input Input) (TestResult, error) {
	a, err := s.prepareInput(input)
	if err != nil {
		return TestResult{}, err
	}
	return s.check(ctx, a, input.Password), nil
}

func (s *Service) Create(ctx context.Context, input Input) (store.Account, *TestResult, error) {
	a, err := s.prepareInput(input)
	if err != nil {
		return a, nil, err
	}
	if result := s.check(ctx, a, input.Password); !result.OK {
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
	if err := s.repo.DeleteAccount(ctx, id); err != nil {
		return err
	}
	s.changed(id)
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
			return store.Account{}, nil, ErrOAuth
		}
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
		if result := s.check(ctx, a, password); !result.OK {
			return store.Account{}, &result, nil
		}
		if newPassword {
			a.SealedCredentials, err = s.cipher.Seal([]byte(password), credentialPurpose(a.ID))
			if err != nil {
				return store.Account{}, nil, err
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

func (s *Service) check(ctx context.Context, a store.Account, password string) TestResult {
	cred := transport.Credentials{Username: a.Username, Password: password}
	quirk := s.imapID(a)
	imapResult := make(chan ProtocolResult, 1)
	go func() { imapResult <- protocolResult(s.checkIMAP(ctx, a.IMAP, cred, quirk)) }()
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
	if a.AuthType != "password" {
		return nil, &transport.Failure{Code: transport.AuthFailed, Message: "邮箱账户需要重新授权"}
	}
	plain, err := s.cipher.Open(a.SealedCredentials, credentialPurpose(a.ID))
	if err != nil {
		return nil, &transport.Failure{Code: transport.AuthFailed, Message: "无法解密邮箱凭据，请重新保存凭据"}
	}
	defer clear(plain)
	return imap.Open(ctx, s.dialer, a.IMAP, transport.Credentials{Username: a.Username, Password: string(plain)},
		imap.Options{SendID: s.imapID(a), Version: s.version, OnUpdate: update})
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
	if a.AuthType != "password" {
		return nil, &transport.Failure{Code: transport.AuthFailed, Message: "邮箱账户需要重新授权"}
	}
	plain, err := s.cipher.Open(a.SealedCredentials, credentialPurpose(a.ID))
	if err != nil {
		return nil, &transport.Failure{Code: transport.AuthFailed, Message: "无法解密发信凭据，请重新保存凭据"}
	}
	defer clear(plain)
	return smtp.Open(ctx, s.dialer, a.SMTP, transport.Credentials{Username: a.Username, Password: string(plain)}, 0)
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
