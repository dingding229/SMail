package oauth

import (
	"context"
	"crypto/rsa"
	"crypto/subtle"
	"encoding/base64"
	"math/big"
	"net/http"
	"strings"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

type claims struct {
	jwt.RegisteredClaims
	Nonce           string `json:"nonce"`
	Email           string `json:"email"`
	EmailVerified   bool   `json:"email_verified"`
	Tenant          string `json:"tid"`
	AuthorizedParty string `json:"azp"`
}

type signingKey struct {
	ID     string `json:"kid"`
	Type   string `json:"kty"`
	Use    string `json:"use"`
	Alg    string `json:"alg"`
	N      string `json:"n"`
	E      string `json:"e"`
	Issuer string `json:"issuer"`
}

func (s *Service) verifyIdentity(ctx context.Context, p Provider, flow Flow, raw string) (Identity, error) {
	if raw == "" || len(raw) > 64<<10 {
		return Identity{}, ErrIdentity
	}
	var c claims
	parsed, err := jwt.ParseWithClaims(raw, &c, func(t *jwt.Token) (any, error) {
		kid, _ := t.Header["kid"].(string)
		if kid == "" || !validIssuer(p, flow.provider, &c) {
			return nil, ErrIdentity
		}
		return s.signingKey(ctx, p, flow.provider, &c, kid)
	}, jwt.WithValidMethods([]string{"RS256"}), jwt.WithAudience(p.ClientID), jwt.WithExpirationRequired(), jwt.WithIssuedAt(), jwt.WithTimeFunc(s.now))
	if err != nil || !parsed.Valid || c.Subject == "" || c.IssuedAt == nil || c.Email == "" ||
		subtle.ConstantTimeCompare([]byte(c.Nonce), []byte(flow.nonce)) != 1 ||
		(c.AuthorizedParty != "" && c.AuthorizedParty != p.ClientID) || (len(c.Audience) > 1 && c.AuthorizedParty != p.ClientID) ||
		(flow.provider == "gmail" && !c.EmailVerified) {
		return Identity{}, ErrIdentity
	}
	issuer := c.Issuer
	if flow.provider == "gmail" {
		issuer = "https://accounts.google.com"
	}
	return Identity{Email: c.Email, Issuer: issuer, Subject: c.Subject}, nil
}

func validIssuer(p Provider, provider string, c *claims) bool {
	switch provider {
	case "gmail":
		return c.Issuer == "https://accounts.google.com" || c.Issuer == "accounts.google.com"
	case "outlook":
		tid, err := uuid.Parse(c.Tenant)
		if err != nil || tid.String() != c.Tenant || c.Issuer != "https://login.microsoftonline.com/"+c.Tenant+"/v2.0" {
			return false
		}
		const consumers = "9188040d-6c67-4c5b-b112-36a304b66dad"
		switch p.Tenant {
		case "common":
			return true
		case "organizations":
			return c.Tenant != consumers
		case "consumers":
			return c.Tenant == consumers
		default:
			return c.Tenant == strings.ToLower(p.Tenant)
		}
	}
	return false
}

func (s *Service) signingKey(ctx context.Context, p Provider, provider string, c *claims, kid string) (*rsa.PublicKey, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.KeysURL, nil)
	if err != nil {
		return nil, ErrIdentity
	}
	res, err := s.client.Do(req)
	if err != nil {
		return nil, ErrIdentity
	}
	defer res.Body.Close()
	var jwks struct {
		Keys []signingKey `json:"keys"`
	}
	if res.StatusCode != http.StatusOK || readJSON(res.Body, &jwks) != nil {
		return nil, ErrIdentity
	}
	for _, k := range jwks.Keys {
		if k.ID != kid || k.Type != "RSA" || (k.Use != "" && k.Use != "sig") || (k.Alg != "" && k.Alg != "RS256") {
			continue
		}
		// 微软多租户密钥必须同时匹配签发者；不能接受其他租户专属密钥。
		if provider == "outlook" && strings.ReplaceAll(k.Issuer, "{tenantid}", c.Tenant) != c.Issuer {
			continue
		}
		nBytes, nErr := base64.RawURLEncoding.DecodeString(k.N)
		eBytes, eErr := base64.RawURLEncoding.DecodeString(k.E)
		if nErr != nil || eErr != nil || len(eBytes) == 0 || len(eBytes) > 4 || len(nBytes) > 1024 {
			continue
		}
		n := new(big.Int).SetBytes(nBytes)
		e := new(big.Int).SetBytes(eBytes).Int64()
		if n.BitLen() < 2048 || e < 3 || e > 1<<31-1 || e%2 == 0 {
			continue
		}
		return &rsa.PublicKey{N: n, E: int(e)}, nil
	}
	return nil, ErrIdentity
}
