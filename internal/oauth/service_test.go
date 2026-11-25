package oauth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"smail/internal/config"
)

func TestProvidersAndState(t *testing.T) {
	base, _ := url.Parse("https://mail.fixture.test/")
	s := New(config.Config{BaseURL: base, Gmail: config.OAuth{ClientID: "id", ClientSecret: "secret"}, Outlook: config.OAuth{ClientID: "id", ClientSecret: "secret"}, OutlookTenant: "organizations"})
	now := time.Now()
	s.now = func() time.Time { return now }
	for _, name := range []string{"gmail", "outlook"} {
		destination, err := s.Start(name, "session", "account")
		if err != nil {
			t.Fatal(err)
		}
		u, err := url.Parse(destination)
		if err != nil {
			t.Fatal(err)
		}
		q := u.Query()
		if q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" || q.Get("nonce") == "" || q.Get("redirect_uri") != "https://mail.fixture.test/api/v1/oauth/"+name+"/callback" {
			t.Fatal("授权码、PKCE 或回调参数不正确")
		}
		if name == "gmail" && (q.Get("scope") != "https://mail.google.com/ openid email" || q.Get("access_type") != "offline" || q.Get("prompt") != "consent") {
			t.Fatal("Gmail 离线授权参数不正确")
		}
		if name == "outlook" && (q.Get("scope") != "https://outlook.office.com/IMAP.AccessAsUser.All https://outlook.office.com/SMTP.Send offline_access openid email" || u.Path != "/organizations/oauth2/v2.0/authorize") {
			t.Fatal("Outlook 租户或邮件权限不正确")
		}
		state := q.Get("state")
		if _, err := s.Consume(name, "other-session", state); !errors.Is(err, ErrState) {
			t.Fatal("其他会话通过了校验")
		}
		if _, err := s.Consume("other-provider", "session", state); !errors.Is(err, ErrState) {
			t.Fatal("其他服务商通过了校验")
		}
		flow, err := s.Consume(name, "session", state)
		if err != nil || flow.AccountID != "account" {
			t.Fatal("正确会话无法使用 state")
		}
		challenge := sha256.Sum256([]byte(flow.verifier))
		if len(flow.verifier) < 43 || q.Get("code_challenge") != base64.RawURLEncoding.EncodeToString(challenge[:]) || q.Has("code_verifier") {
			t.Fatal("PKCE challenge 或 verifier 不正确")
		}
		if _, err := s.Consume(name, "session", state); !errors.Is(err, ErrState) {
			t.Fatal("允许重放 state")
		}
	}
	dest, err := s.Start("gmail", "session", "")
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(dest)
	now = now.Add(10 * time.Minute)
	if _, err := s.Consume("gmail", "session", u.Query().Get("state")); !errors.Is(err, ErrState) {
		t.Fatal("过期 state 仍然有效")
	}
}

func TestExchangeVerifiesSignedIdentity(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	otherKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, provider, change string }{
		{"有效 Gmail", "gmail", ""}, {"有效 Outlook", "outlook", ""},
		{"错误签名", "gmail", "signature"}, {"错误 nonce", "gmail", "nonce"}, {"错误受众", "outlook", "audience"},
		{"过期令牌", "gmail", "expired"}, {"其他租户密钥", "outlook", "keyIssuer"}, {"其他签发租户", "outlook", "issuer"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const tid = "9188040d-6c67-4c5b-b112-36a304b66dad"
			const redirect = "https://mail.fixture.test/api/v1/oauth/callback"
			issuer, keyIssuer, tenant := "https://accounts.google.com", "", ""
			if tc.provider == "outlook" {
				issuer, keyIssuer, tenant = "https://login.microsoftonline.com/"+tid+"/v2.0", "https://login.microsoftonline.com/{tenantid}/v2.0", "common"
			}
			if tc.change == "keyIssuer" {
				keyIssuer = "https://login.microsoftonline.com/aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa/v2.0"
			}
			if tc.change == "issuer" {
				issuer = "https://login.microsoftonline.com/aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa/v2.0"
			}
			queries := make(chan url.Values, 1)
			serv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/authorize":
					w.WriteHeader(302)
				case "/keys":
					_ = json.NewEncoder(w).Encode(map[string]any{"keys": []signingKey{{ID: "fixture", Type: "RSA", Use: "sig", Alg: "RS256", Issuer: keyIssuer,
						N: base64.RawURLEncoding.EncodeToString(key.N.Bytes()), E: base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes())}}})
				case "/token":
					q := <-queries
					_ = r.ParseForm()
					challenge := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
					if r.Method != "POST" || r.Form.Get("code") != "fixture-code" || r.Form.Get("redirect_uri") != redirect || r.Form.Get("client_secret") != "fixture-secret" || q.Get("code_challenge") != base64.RawURLEncoding.EncodeToString(challenge[:]) {
						t.Error("换取令牌时的授权码、客户端密钥、回调地址或 PKCE 不正确")
						w.WriteHeader(400)
						return
					}
					c := claims{RegisteredClaims: jwt.RegisteredClaims{Issuer: issuer, Subject: "fixture-subject", Audience: jwt.ClaimStrings{"fixture-client"},
						ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)), IssuedAt: jwt.NewNumericDate(time.Now().Add(-time.Minute))},
						Nonce: q.Get("nonce"), Email: "alice@fixture.test", EmailVerified: true, Tenant: tid}
					if tc.change == "nonce" {
						c.Nonce = "wrong"
					}
					if tc.change == "audience" {
						c.Audience = jwt.ClaimStrings{"wrong"}
					}
					if tc.change == "expired" {
						c.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Second))
					}
					j := jwt.NewWithClaims(jwt.SigningMethodRS256, c)
					j.Header["kid"] = "fixture"
					signer := key
					if tc.change == "signature" {
						signer = otherKey
					}
					raw, err := j.SignedString(signer)
					if err != nil {
						t.Error("生成测试 ID token 失败")
						w.WriteHeader(500)
						return
					}
					_ = json.NewEncoder(w).Encode(map[string]any{"id_token": raw, "token_type": "Bearer", "expires_in": 3600, "access_token": "fixture-access", "refresh_token": "fixture-refresh"})
				default:
					w.WriteHeader(404)
				}
			}))
			defer serv.Close()
			s := NewService(map[string]Provider{tc.provider: {ClientID: "fixture-client", ClientSecret: "fixture-secret", RedirectURI: redirect, AuthorizeURL: serv.URL + "/authorize", TokenURL: serv.URL + "/token", KeysURL: serv.URL + "/keys", Tenant: tenant}}, nil)
			location, err := s.Start(tc.provider, "session", "")
			if err != nil {
				t.Fatal(err)
			}
			parsed, _ := url.Parse(location)
			q := parsed.Query()
			queries <- q
			flow, err := s.Consume(tc.provider, "session", q.Get("state"))
			if err != nil {
				t.Fatal(err)
			}
			tok, identity, err := s.Exchange(context.Background(), flow, "fixture-code")
			if tc.change != "" {
				if !errors.Is(err, ErrIdentity) || tok.Access != "" {
					t.Fatal("不可信的 ID token 被接受")
				}
				return
			}
			if err != nil || tok.Access != "fixture-access" || tok.Refresh != "fixture-refresh" || identity.Email != "alice@fixture.test" {
				t.Fatalf("模拟服务商授权失败：%v", err)
			}
		})
	}
}
