package api

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"smail/internal/auth"
	"smail/internal/config"
	"smail/internal/oauth"
)

func TestOAuthClientsAPI(t *testing.T) {
	db := testMailDB(t)
	dep := composeDependencies(t, db)
	base, _ := url.Parse("https://mail.fixture.test")
	svc := oauth.New(config.Config{BaseURL: base, Gmail: config.OAuth{ClientID: "env-gmail", ClientSecret: "env-fixture-secret"}})
	mustMail(t, svc.LoadClients(context.Background(), db, dep.cipher))
	var logs bytes.Buffer
	h := New(fixtureAuth(t, db, dep.cipher, dep.key), dep.catalog, slog.New(slog.NewJSONHandler(&logs, nil)), Options{OAuth: svc, Accounts: dep.accounts})
	const secret = "oauth-client-log-private"
	var cookie *http.Cookie
	var csrf string
	call := func(method, path, body, origin, site string, sendCSRF bool, status int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
		if cookie != nil {
			r.AddCookie(cookie)
		}
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if site != "" {
			r.Header.Set("Sec-Fetch-Site", site)
		}
		if sendCSRF {
			r.Header.Set("X-CSRF-Token", csrf)
		}
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s 期望 %d 实际 %d", method, path, status, w.Code)
		}
		if strings.Contains(w.Body.String(), secret) || strings.Contains(w.Body.String(), "env-fixture-secret") || strings.Contains(w.Body.String(), `"clientSecret"`) {
			t.Fatal("响应泄露 Client Secret")
		}
		return w
	}
	call("GET", "/oauth/clients", "", "", "", false, 401)
	w := call("POST", "/setup", fixtureSetup(`{"password":"fixture-test-password"}`), "", "", false, 200)
	cookie = w.Result().Cookies()[0]
	var sess auth.Session
	mustMail(t, json.Unmarshal(w.Body.Bytes(), &sess))
	csrf = sess.CSRFToken
	path := "/oauth/clients/outlook"
	in := `{"clientId":"fixture-outlook","clientSecret":"` + secret + `","tenant":"organizations"}`
	call("PUT", path, in, base.String(), "same-origin", false, 403)
	call("PUT", path, in, "https://other.fixture.test", "cross-site", true, 403)
	call("PUT", path, in, "https://other.fixture.test", "same-origin", true, 403)
	call("PUT", path, `{"clientId":"outlook"}`, base.String(), "same-origin", true, 400)
	call("PUT", path, strings.ReplaceAll(in, "organizations", "bad/tenant"), base.String(), "same-origin", true, 400)
	call("PUT", "/oauth/clients/gmail", in, base.String(), "same-origin", true, 409)
	call("DELETE", "/oauth/clients/gmail", "", base.String(), "same-origin", true, 409)
	w = call("PUT", path, in, base.String(), "same-origin", true, 200)
	var saved oauth.ClientConfig
	mustMail(t, json.Unmarshal(w.Body.Bytes(), &saved))
	if !saved.HasSecret || saved.Source != "settings" || saved.Tenant != "organizations" {
		t.Fatal("客户端配置响应不符合契约")
	}
	w = call("GET", "/oauth/config", "", "", "", false, 200)
	if !strings.Contains(w.Body.String(), `"outlook":true`) {
		t.Fatal("配置没有热更新")
	}
	w = call("GET", "/oauth/outlook/start", "", "", "same-origin", false, 302)
	dest, err := url.Parse(w.Header().Get("Location"))
	mustMail(t, err)
	if dest.Query().Get("redirect_uri") != saved.RedirectURI {
		t.Fatal("公开回调与 Start 不一致")
	}
	call("PUT", path, `{"clientId":"fixture-outlook","clientSecret":""}`, base.String(), "same-origin", true, 200)
	call("DELETE", path, "", base.String(), "same-site", true, 403)
	call("DELETE", path, "", base.String(), "same-origin", true, 204)
	// 删除客户端后，已经启动的 state 仍可使用；本例模拟用户取消，避免连接真实服务商。
	w = call("GET", "/oauth/outlook/callback?error=access_denied&state="+url.QueryEscape(dest.Query().Get("state")), "", "", "cross-site", false, 302)
	if !strings.Contains(w.Header().Get("Location"), "reason=access_denied") {
		t.Fatal("删除时错误地作废了在途授权")
	}
	w = call("GET", "/oauth/clients", "", "", "", false, 200)
	var items []oauth.ClientConfig
	mustMail(t, json.Unmarshal(w.Body.Bytes(), &items))
	if len(items) != 2 || items[1].Source != "none" || items[1].Configured {
		t.Fatal("删除后配置仍然可用")
	}
	if strings.Contains(logs.String(), secret) || strings.Contains(logs.String(), "env-fixture-secret") {
		t.Fatal("日志泄露 Client Secret")
	}
}
