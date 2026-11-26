package account

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"smail/internal/crypto"
	"smail/internal/mail/transport"
	"smail/internal/oauth"
	"smail/internal/store"
	"smail/internal/store/sqlite"
)

func TestOAuthAccountTokenLifecycle(t *testing.T) {
	ctx := context.Background()
	db, err := sqlite.New(ctx, filepath.Join(t.TempDir(), "oauth.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	cipher, err := crypto.New([32]byte{3})
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := LoadProviders()
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(db, cipher, catalog, transport.Dialer{}, "test", slog.New(slog.NewTextHandler(io.Discard, nil)))
	var checks atomic.Int32
	check := func(_ context.Context, _ store.ServerConfig, cred transport.Credentials) error {
		checks.Add(1)
		if cred.Password != "" || cred.Username != "alice@fixture.test" || cred.AccessToken == "" {
			t.Error("未使用 XOAUTH2 凭据检测连通性")
		}
		return nil
	}
	svc.checkSMTP = check
	svc.checkIMAP = func(ctx context.Context, cfg store.ServerConfig, cred transport.Credentials, _ bool) error {
		return check(ctx, cfg, cred)
	}
	var requests atomic.Int32
	var invalid atomic.Bool
	var omitRotation atomic.Bool
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		_ = r.ParseForm()
		want := "fixture-refresh"
		if invalid.Load() || omitRotation.Load() {
			want = "fixture-rotated"
		}
		if r.Form.Get("grant_type") != "refresh_token" || r.Form.Get("refresh_token") != want {
			t.Error("未提交预期的 refresh token")
		}
		if invalid.Load() {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":"invalid_grant","error_description":"fixture-private-detail"}`)
			return
		}
		body := map[string]any{"access_token": "fixture-new-access", "expires_in": 3600, "token_type": "Bearer"}
		if !omitRotation.Load() {
			body["refresh_token"] = "fixture-rotated"
		}
		_ = json.NewEncoder(w).Encode(body)
	}))
	defer mock.Close()
	var statuses []store.Account
	svc.SetOAuth(oauth.NewService(map[string]oauth.Provider{"gmail": {TokenURL: mock.URL}}, nil), func(_ context.Context, a store.Account) { statuses = append(statuses, a) })
	identity := oauth.Identity{Email: "alice@fixture.test", Issuer: "fixture-issuer", Subject: "fixture-subject"}
	original := oauth.Token{Access: "fixture-access", Refresh: "fixture-refresh", Expiry: time.Now().Add(6 * time.Minute)}
	id, err := svc.AuthorizeOAuth(ctx, "gmail", "", identity, original)
	if err != nil {
		t.Fatal(err)
	}
	mustGet := func() store.Account {
		t.Helper()
		a, err := svc.Get(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	stored := mustGet()
	if checks.Load() != 2 || stored.AuthType != "oauth2" || stored.IMAP.Host != "imap.gmail.com" || stored.SMTP.Host != "smtp.gmail.com" {
		t.Fatal("未检测双协议或未使用服务商预设")
	}
	if bytes.Contains(stored.SealedCredentials, []byte(original.Access)) || bytes.Contains(stored.SealedCredentials, []byte(original.Refresh)) {
		t.Fatal("凭据以明文保存")
	}
	if _, err := cipher.Open(stored.SealedCredentials, oauthPurpose("other")); !errors.Is(err, crypto.ErrCiphertext) {
		t.Fatal("凭据未绑定到对应账户")
	}
	if cred, err := svc.credentials(ctx, stored); err != nil || cred.AccessToken != original.Access || requests.Load() != 0 {
		t.Fatal("提前刷新了未到 5 分钟窗口的令牌")
	}
	expireWithinWindow := func() store.Account {
		t.Helper()
		a := mustGet()
		c, err := svc.openOAuth(a)
		if err != nil {
			t.Fatal(err)
		}
		c.Token.Expiry = time.Now().Add(4 * time.Minute)
		sealed, err := svc.sealOAuth(id, c)
		if err != nil {
			t.Fatal(err)
		}
		if err := db.UpdateOAuthCredentials(ctx, a, sealed); err != nil {
			t.Fatal(err)
		}
		return mustGet()
	}
	stored = expireWithinWindow()
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			cred, err := svc.credentials(ctx, stored)
			if err != nil || cred.AccessToken != "fixture-new-access" {
				t.Error("并发连接未得到刷新后的令牌")
			}
		}()
	}
	close(start)
	wg.Wait()
	fresh := mustGet()
	rotated, err := svc.openOAuth(fresh)
	if err != nil || rotated.Token.Refresh != "fixture-rotated" || fresh.Revision != stored.Revision || requests.Load() != 1 {
		t.Fatal("刷新重复执行、未轮换令牌或重启了同步版本")
	}
	omitRotation.Store(true)
	stored = expireWithinWindow()
	if _, err := svc.credentials(ctx, stored); err != nil {
		t.Fatal(err)
	}
	if saved, err := svc.openOAuth(mustGet()); err != nil || saved.Token.Refresh != "fixture-rotated" {
		t.Fatal("未保留未轮换的 refresh token")
	}
	invalid.Store(true)
	stored = expireWithinWindow()
	_, err = svc.credentials(ctx, stored)
	var fail *transport.Failure
	if !errors.As(err, &fail) || fail.Code != transport.AuthFailed || fail.Message != "授权已失效，请重新授权" {
		t.Fatal("invalid_grant 没有转换为脱敏认证错误")
	}
	blocked := mustGet()
	if !blocked.SyncAuthBlocked || blocked.Status != "auth_error" || blocked.LastError != fail.Message || len(statuses) != 1 || statuses[0].Status != "auth_error" {
		t.Fatal("没有保存阻塞状态并发布一次状态事件")
	}
	if _, err := svc.credentials(ctx, blocked); !errors.As(err, &fail) || requests.Load() != 3 {
		t.Fatal("已失效授权仍然发起刷新")
	}
	wrong := identity
	wrong.Email = "bob@fixture.test"
	if _, err := svc.AuthorizeOAuth(ctx, "gmail", id, wrong, original); !errors.Is(err, ErrOAuthMismatch) || checks.Load() != 2 {
		t.Fatal("允许不同邮箱重新授权，或发出了不应发生的连接")
	}
	if got, err := svc.AuthorizeOAuth(ctx, "gmail", id, identity, original); err != nil || got != id {
		t.Fatalf("原账户重新授权失败：%v", err)
	}
	if a := mustGet(); a.SyncAuthBlocked || a.Status != "ok" || a.LastError != "" || len(statuses) != 2 {
		t.Fatal("重新授权未解除同步阻塞")
	}
	if _, _, err := svc.Update(ctx, id, Patch{Password: infoString("fixture-password")}); err == nil {
		t.Fatal("允许将 OAuth 账户改成密码认证")
	}
	imap := mustGet().IMAP
	imap.Host = "imap.untrusted.test"
	if _, _, err := svc.Update(ctx, id, Patch{IMAP: &imap}); err == nil {
		t.Fatal("允许把令牌发送给任意主机")
	}
	imap = mustGet().IMAP
	imap.Port++
	if a, test, err := svc.Update(ctx, id, Patch{IMAP: &imap}); err != nil || test != nil || a.IMAP.Port != imap.Port {
		t.Fatal("合法服务器变更没有经 XOAUTH2 重测并保存")
	}
	// 删除客户端不应撤销未到刷新的 access token；需要刷新时才阻塞账户。
	svc.SetOAuth(oauth.NewService(map[string]oauth.Provider{}, nil), svc.oauthStatus)
	if cred, err := svc.credentials(ctx, mustGet()); err != nil || cred.AccessToken != original.Access {
		t.Fatal("客户端移除过早阻塞了尚有效的 OAuth 账户")
	}
	_, err = svc.credentials(ctx, expireWithinWindow())
	if a := mustGet(); !errors.As(err, &fail) || fail.Code != transport.AuthFailed || a.Status != "auth_error" || !a.SyncAuthBlocked || a.LastError == "" || len(statuses) != 3 {
		t.Fatal("客户端移除后刷新失败没有保留账户并标记 auth_error")
	}

}

// 模拟 Google 撤销请求，不向真实 Google 发请求。
type revokeTransport func(*http.Request) (*http.Response, error)

func (f revokeTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestOAuthDeleteBestEffortRevoke(t *testing.T) {
	ctx := context.Background()
	db, err := sqlite.New(ctx, filepath.Join(t.TempDir(), "revoke.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	cipher, err := crypto.New([32]byte{4})
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := LoadProviders()
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(db, cipher, catalog, transport.Dialer{}, "test", slog.New(slog.NewTextHandler(io.Discard, nil)))
	var revoked int
	svc.SetOAuth(oauth.NewService(nil, revokeTransport(func(r *http.Request) (*http.Response, error) {
		revoked++
		_ = r.ParseForm()
		if r.Method != http.MethodPost || r.URL.String() != "https://oauth2.googleapis.com/revoke" || r.Form.Get("token") != "fixture-refresh" {
			t.Error("未正确请求 Google 撤销")
		}
		return nil, errors.New("fixture upstream failure")
	})), nil)
	for _, provider := range []string{"gmail", "outlook"} {
		a := store.Account{ID: provider, ProviderID: provider, AuthType: "oauth2"}
		a.SealedCredentials, err = svc.sealOAuth(a.ID, oauthCredentials{Token: oauth.Token{Refresh: "fixture-refresh"}})
		if err != nil {
			t.Fatal(err)
		}
		if err := db.SaveAccount(ctx, a); err != nil {
			t.Fatal(err)
		}
		if err := svc.Delete(ctx, a.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Get(ctx, a.ID); !errors.Is(err, store.ErrNotFound) {
			t.Fatal("撤销失败意外阻止了本地删除")
		}
	}
	if revoked != 1 {
		t.Fatal("只应撤销 Google 授权")
	}
}
