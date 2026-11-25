// Package account 提供内置邮箱服务商预设。
package account

import (
	"bytes"
	_ "embed"
	"errors"
	"net/mail"
	"strings"

	"go.yaml.in/yaml/v3"

	"smail/internal/store"
)

//go:embed providers.yaml
var presets []byte

var ErrEmail = errors.New("请输入有效的邮箱地址")

type Provider struct {
	ID            string             `json:"id" yaml:"id"`
	Name          string             `json:"name" yaml:"name"`
	Domains       []string           `json:"domains" yaml:"domains"`
	MX            []string           `json:"-" yaml:"mx"`
	IMAP          store.ServerConfig `json:"imap" yaml:"imap"`
	SMTP          store.ServerConfig `json:"smtp" yaml:"smtp"`
	AuthTypes     []string           `json:"authTypes" yaml:"authTypes"`
	OAuthProvider *string            `json:"oauthProvider" yaml:"oauthProvider"`
	Quirks        []string           `json:"-" yaml:"quirks"`
	HelpURL       string             `json:"helpUrl,omitempty" yaml:"helpUrl"`
	HelpText      string             `json:"helpText,omitempty" yaml:"helpText"`
}

type Detection struct {
	Provider *Provider          `json:"provider"`
	IMAP     store.ServerConfig `json:"imap"`
	SMTP     store.ServerConfig `json:"smtp"`
}

type Catalog struct {
	providers []Provider
	byDomain  map[string]int
}

func LoadProviders() (*Catalog, error) {
	var cfg struct {
		Providers []Provider `yaml:"providers"`
	}
	d := yaml.NewDecoder(bytes.NewReader(presets))
	d.KnownFields(true)
	if err := d.Decode(&cfg); err != nil {
		return nil, err
	}
	if len(cfg.Providers) == 0 {
		return nil, errors.New("内置服务商预设为空")
	}
	c := &Catalog{providers: cfg.Providers, byDomain: make(map[string]int)}
	for i, p := range c.providers {
		for _, domain := range p.Domains {
			domain = strings.ToLower(domain)
			if _, exists := c.byDomain[domain]; exists {
				return nil, errors.New("内置服务商预设包含重复域名")
			}
			c.byDomain[domain] = i
		}
	}
	return c, nil
}

func (c *Catalog) List() []Provider {
	result := make([]Provider, 0, len(c.providers))
	for _, p := range c.providers {
		result = append(result, copyProvider(p))
	}
	return result
}

func copyProvider(p Provider) Provider {
	p.Domains = append([]string{}, p.Domains...)
	p.AuthTypes = append([]string{}, p.AuthTypes...)
	p.Quirks = append([]string(nil), p.Quirks...)
	p.MX = append([]string(nil), p.MX...)
	if p.OAuthProvider != nil {
		provider := *p.OAuthProvider
		p.OAuthProvider = &provider
	}
	return p
}

func (c *Catalog) Detect(email string) (Detection, error) {
	email = strings.TrimSpace(email)
	a, err := mail.ParseAddress(email)
	if err != nil || a.Name != "" || a.Address != email || len(email) > 254 {
		return Detection{}, ErrEmail
	}
	domain := strings.ToLower(a.Address[strings.LastIndexByte(a.Address, '@')+1:])
	if !validDomain(domain) {
		return Detection{}, ErrEmail
	}
	if i, ok := c.byDomain[domain]; ok {
		p := copyProvider(c.providers[i])
		return Detection{&p, p.IMAP, p.SMTP}, nil
	}
	// TODO(T-11)：基于 MX 记录推断企业邮箱服务商。
	return Detection{
		IMAP: store.ServerConfig{Host: "imap." + domain, Port: 993, Security: "tls"},
		SMTP: store.ServerConfig{Host: "smtp." + domain, Port: 465, Security: "tls"},
	}, nil
}

func validDomain(domain string) bool {
	if len(domain) > 248 {
		return false
	}
	for _, label := range strings.Split(domain, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}
