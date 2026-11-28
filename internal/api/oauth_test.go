package api

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"smail/internal/account"
	"strings"
	"sync/atomic"
	"testing"

	"smail/internal/oauth"
)

func TestOAuthHTTPFlow(t *testing.T) {
	var requests atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		_ = r.ParseForm()
		if r.Form.Get("code") == "bad-identity" {
			_, _ = io.WriteString(w, `{"access_token":"fixture-access","refresh_token":"fixture-refresh","token_type":"Bearer","expires_in":3600,"id_token":"bad"}`)
			return
		}
		w.WriteHeader(400)
		_, _ = io.WriteString(w, `{"error":"invalid_grant","error_description":"fixture-private-token"}`)
	}))
	defer upstream.Close()
	provider := oauth.NewService(map[string]oauth.Provider{"gmail": {AuthorizeURL: upstream.URL + "/authorize", TokenURL: upstream.URL + "/token"}}, nil)
	call := func(h http.Handler, method, path, jsonBody, fetchSite string, cookie *http.Cookie, status int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(jsonBody))
		if jsonBody != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		r.Header.Set("Sec-Fetch-Site", fetchSite)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("OAuth 测试步骤状态为 %d，预期 %d", w.Code, status)
		}
		if strings.Contains(w.Body.String()+w.Header().Get("Location"), "fixture-private-token") {
			t.Fatal("泄露了上游错误原文")
		}
		return w
	}
	const password = `{"password":"fixture-test-password"}`
	h := newTestAPIWithOAuth(t, t.TempDir(), provider)
	call(h, "POST", "/setup", fixtureSetup(password), "cross-site", nil, 403)
	cookie := call(h, "POST", "/setup", fixtureSetup(password), "same-origin", nil, 200).Result().Cookies()[0]
	call(h, "POST", "/auth/login", fixtureLogin(password), "cross-site", nil, 403)
	other := call(h, "POST", "/auth/login", fixtureLogin(password), "same-origin", nil, 200).Result().Cookies()[0]
	call(h, "GET", "/oauth/gmail/start", "", "same-origin", nil, 401)
	call(h, "GET", "/oauth/gmail/start", "", "cross-site", cookie, 403)
	call(h, "GET", "/oauth/outlook/start", "", "same-origin", cookie, 400)
	if got := strings.TrimSpace(call(h, "GET", "/oauth/config", "", "same-origin", cookie, 200).Body.String()); got != `{"gmail":true,"outlook":false}` {
		t.Fatal("未报告正确的启用状态")
	}
	newState := func() string {
		w := call(h, "GET", "/oauth/gmail/start", "", "same-origin", cookie, 302)
		u, err := url.Parse(w.Header().Get("Location"))
		if err != nil || u.Query().Get("state") == "" {
			t.Fatal("授权请求缺少 state")
		}
		return u.Query().Get("state")
	}
	assertCallback := func(q string, cookie *http.Cookie, reason string) {
		t.Helper()
		w := call(h, "GET", "/oauth/gmail/callback?"+q, "", "cross-site", cookie, 302)
		if w.Header().Get("Location") != "/accounts?oauth=error&reason="+reason || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Referrer-Policy") != "no-referrer" {
			t.Fatal("回调未返回固定代码及防缓存、引用来源保护")
		}
	}
	state := newState()
	assertCallback("state="+state+"&code=fake", other, "invalid_state")
	assertCallback("state="+state+"&code=fake", nil, "invalid_state")
	assertCallback("state="+state+"&code=fake", cookie, "exchange_failed")
	assertCallback("state="+state+"&code=fake", cookie, "invalid_state")
	assertCallback("state="+newState()+"&error=fixture-private-token", cookie, "access_denied")
	assertCallback("state="+newState()+"&code=bad-identity", cookie, "identity_failed")
	if requests.Load() != 2 {
		t.Fatal("无效 state 或重放触发了令牌请求")
	}

	unconfigured := newTestAPI(t, t.TempDir())
	cookie = call(unconfigured, "POST", "/setup", fixtureSetup(password), "same-origin", nil, 200).Result().Cookies()[0]
	if got := strings.TrimSpace(call(unconfigured, "GET", "/oauth/config", "", "same-origin", cookie, 200).Body.String()); got != `{"gmail":false,"outlook":false}` {
		t.Fatal("未配置服务商时应返回两个 false")
	}
	w := call(unconfigured, "GET", "/oauth/gmail/callback?error=fixture-private-token", "", "cross-site", cookie, 302)
	if w.Header().Get("Location") != "/accounts?oauth=error&reason=unavailable" {
		t.Fatal("未配置服务商返回错误原因不符")
	}

}

func TestOAuthAccountFailureReasons(t *testing.T) {
	for _, tc := range []struct {
		err    error
		reason string
	}{
		{account.ErrOAuthMismatch, "email_mismatch"}, {account.ErrOAuthConnection, "connection_failed"},
		{oauth.ErrIdentity, "identity_failed"}, {account.ErrOAuthExists, "unavailable"}, {errors.New("upstream fixture"), "unavailable"}, {nil, ""},
	} {
		if got := oauthAccountFailure(tc.err); got != tc.reason {
			t.Errorf("回调账户错误应映射为 %q，实际 %q", tc.reason, got)
		}
	}
}
