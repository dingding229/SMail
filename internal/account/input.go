package account

import (
	"errors"
	"net/netip"
	"strings"

	"smail/internal/store"
)

var ErrOAuth = errors.New("请通过 /oauth/{provider}/start 添加 OAuth 账户")

type InputError string

func (e InputError) Error() string { return string(e) }

type Input struct {
	Email       string             `json:"email"`
	DisplayName string             `json:"displayName"`
	Label       string             `json:"label"`
	Color       *string            `json:"color"`
	ProviderID  *string            `json:"providerId"`
	AuthType    string             `json:"authType"`
	Username    string             `json:"username"`
	Password    string             `json:"password"`
	IMAP        store.ServerConfig `json:"imap"`
	SMTP        store.ServerConfig `json:"smtp"`
}

type Patch struct {
	DisplayName *string             `json:"displayName"`
	Label       *string             `json:"label"`
	Color       *string             `json:"color"`
	Signature   *string             `json:"signature"`
	Enabled     *bool               `json:"enabled"`
	Username    *string             `json:"username"`
	Password    *string             `json:"password"`
	IMAP        *store.ServerConfig `json:"imap"`
	SMTP        *store.ServerConfig `json:"smtp"`
}

func validateColor(color string) error {
	if len(color) == 7 && color[0] == '#' && strings.Trim(color[1:], "0123456789abcdefABCDEF") == "" {
		return nil
	}
	return InputError("颜色必须使用 #RRGGBB 格式")
}

func validateCredential(value string, maxLen int) bool {
	if value == "" || len(value) > maxLen {
		return false
	}
	for _, ch := range value {
		if ch < ' ' || ch == 127 {
			return false
		}
	}
	return true
}

func validateServer(name string, s *store.ServerConfig, preset bool) error {
	s.Host = strings.TrimSpace(s.Host)
	if ip, err := netip.ParseAddr(s.Host); err == nil && ip.Zone() == "" {
		s.Host = ip.Unmap().String()
	} else {
		s.Host = strings.ToLower(strings.TrimSuffix(s.Host, "."))
		if !validDomain(s.Host) {
			return InputError(name + " 主机必须是有效的域名或 IP 地址")
		}
	}
	if s.Port < 1 || s.Port > 65535 {
		return InputError(name + " 端口必须在 1–65535 之间")
	}
	if s.Security != "tls" && s.Security != "starttls" && s.Security != "none" {
		return InputError(name + " 安全模式必须为 tls、starttls 或 none")
	}
	if s.SkipTLSVerify && preset {
		return InputError("仅自建邮局可以跳过 TLS 证书校验")
	}
	return nil
}

func (s *Service) prepareInput(in Input) (store.Account, error) {
	if in.AuthType == "oauth2" {
		return store.Account{}, ErrOAuth
	}
	if in.AuthType != "password" {
		return store.Account{}, InputError("认证类型必须为 password 或 oauth2")
	}
	in.Email = strings.TrimSpace(in.Email)
	if _, err := emailDomain(in.Email); err != nil {
		return store.Account{}, err
	}
	if in.Username == "" {
		in.Username = in.Email
	}
	if !validateCredential(in.Username, 1024) {
		return store.Account{}, InputError("请输入有效的邮箱用户名")
	}
	if !validateCredential(in.Password, 4096) {
		return store.Account{}, InputError("请输入有效的邮箱密码或授权码")
	}
	if in.Label == "" {
		in.Label = in.Email
	}
	a := store.Account{Email: in.Email, DisplayName: in.DisplayName, Label: in.Label, AuthType: in.AuthType,
		Username: in.Username, IMAP: in.IMAP, SMTP: in.SMTP, Enabled: true, Status: "ok"}
	if in.ProviderID != nil {
		if _, ok := s.catalog.byID[*in.ProviderID]; !ok {
			return store.Account{}, InputError("邮箱服务商预设不存在")
		}
		a.ProviderID = *in.ProviderID
	}
	if in.Color != nil {
		if err := validateColor(*in.Color); err != nil {
			return store.Account{}, err
		}
		a.Color = *in.Color
	}
	if err := validateServer("IMAP", &a.IMAP, a.ProviderID != ""); err != nil {
		return store.Account{}, err
	}
	if err := validateServer("SMTP", &a.SMTP, a.ProviderID != ""); err != nil {
		return store.Account{}, err
	}
	return a, nil
}
