package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"smail/internal/config"
	"smail/internal/crypto"
	"smail/internal/store"
	"smail/internal/store/sqlite"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestClientSettingsSnapshotsAndEncryptedPersistence(t *testing.T) {
	ctx := context.Background()
	db, err := sqlite.New(ctx, filepath.Join(t.TempDir(), "settings.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	cipher, err := crypto.New([32]byte{4})
	if err != nil {
		t.Fatal(err)
	}
	base, _ := url.Parse("https://mail.fixture.test/")
	cfg := config.Config{BaseURL: base}
	s := New(cfg)
	if err := s.LoadClients(ctx, db, cipher); err != nil {
		t.Fatal(err)
	}
	const secret = "fixture-client-previous-secret"
	result, err := s.SaveClient(ctx, "outlook", ClientInput{ClientID: "initial-client", ClientSecret: secret})
	if err != nil || !result.Configured || result.Source != "settings" || result.Tenant != "common" || result.UpdatedAt == nil {
		t.Fatalf("在线保存失败：%v", err)
	}
	raw, err := db.Setting(ctx, clientKey("outlook"))
	if err != nil || strings.Contains(string(raw), secret) || !strings.Contains(string(raw), "initial-client") {
		t.Fatal("Client ID 或加密 Secret 存储错误")
	}
	var saved savedClient
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	if _, err := cipher.Open(saved.Secret, clientPurpose("gmail")); !errors.Is(err, crypto.ErrCiphertext) {
		t.Fatal("Secret 密文没有绑定服务商")
	}
	location, err := s.Start("outlook", "browser-session", "")
	if err != nil {
		t.Fatal(err)
	}
	start, _ := url.Parse(location)
	if start.Query().Get("redirect_uri") != result.RedirectURI {
		t.Fatal("配置回调与授权不一致")
	}
	tenant := "organizations"
	if _, err := s.SaveClient(ctx, "outlook", ClientInput{ClientID: "initial-client", Tenant: &tenant}); err != nil {
		t.Fatal(err)
	}
	updated, _ := s.provider("outlook")
	if updated.ClientSecret != secret || updated.Tenant != tenant {
		t.Fatal("空 Secret 未保留原值")
	}
	if _, err := s.SaveClient(ctx, "outlook", ClientInput{ClientID: "new-client", ClientSecret: "new-secret"}); err != nil {
		t.Fatal(err)
	}
	restored := New(cfg)
	if err := restored.LoadClients(ctx, db, cipher); err != nil {
		t.Fatal(err)
	}
	restoredProvider, _ := restored.provider("outlook")
	if restoredProvider.ClientID != "new-client" || restoredProvider.ClientSecret != "new-secret" {
		t.Fatal("重启没有恢复已配置客户端")
	}
	envCfg := cfg
	envCfg.Outlook = config.OAuth{ClientID: "env-client", ClientSecret: "env-secret"}
	env := New(envCfg)
	if err := env.LoadClients(ctx, db, cipher); err != nil {
		t.Fatal(err)
	}
	if env.Clients()[1].Source != "env" || env.Clients()[1].ClientID != "env-client" {
		t.Fatal("环境变量未优先")
	}
	if _, err := env.SaveClient(ctx, "outlook", ClientInput{}); !errors.Is(err, ErrClientEnv) {
		t.Fatal("环境变量配置可被覆盖")
	}
	if err := env.DeleteClient(ctx, "outlook"); !errors.Is(err, ErrClientEnv) {
		t.Fatal("环境变量配置可被删除")
	}
	if err := s.DeleteClient(ctx, "outlook"); err != nil || s.Configured("outlook") {
		t.Fatal("删除没有即时生效")
	}
	if _, err := db.Setting(ctx, clientKey("outlook")); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("删除后数据库仍留有配置")
	}
	if _, err := s.Refresh(ctx, "outlook", "fixture"); !errors.Is(err, ErrUnavailable) {
		t.Fatal("删除后刷新仍可用")
	}
	flow, err := s.Consume("outlook", "browser-session", start.Query().Get("state"))
	if err != nil {
		t.Fatal(err)
	}
	called := false
	s.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		called = true
		_ = req.ParseForm()
		if req.Form.Get("client_id") != "initial-client" || req.Form.Get("client_secret") != secret || !strings.Contains(req.URL.Path, "/common/") {
			t.Error("在途授权没有沿用原客户端快照")
		}
		return &http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader(`{"error":"invalid_grant"}`)), Header: make(http.Header)}, nil
	})
	_, _, err = s.Exchange(ctx, flow, "test-code")
	if !called || !errors.Is(err, ErrExchange) {
		t.Fatal("在途授权未能提交旧客户端的换码请求")
	}
}
