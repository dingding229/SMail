package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"smail/internal/auth"
)

func TestAccountRoutesValidationAndCSRF(t *testing.T) {
	h := newTestAPI(t, t.TempDir())
	var cookie *http.Cookie
	var csrf string
	call := func(method, path, body, token string, expected int) string {
		t.Helper()
		request := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("X-CSRF-Token", token)
		if cookie != nil {
			request.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, request)
		if w.Code != expected {
			t.Fatalf("%s %s 应返回 %d，实际 %d", method, path, expected, w.Code)
		}
		if path == "/setup" {
			cookie = w.Result().Cookies()[0]
			var sess auth.Session
			if err := json.Unmarshal(w.Body.Bytes(), &sess); err != nil {
				t.Fatal(err)
			}
			csrf = sess.CSRFToken
		}
		return strings.TrimSpace(w.Body.String())
	}
	const body = `{"email":"fixture@test.local","authType":"password","password":"dummy-fixture-only","imap":{"host":"127.1.2.3","port":993,"security":"tls"},"smtp":{"host":"169.254.169.254","port":465,"security":"tls"}}`
	call("GET", "/accounts", "", "", 401)
	call("POST", "/setup", fixtureSetup(`{"password":"fixture-admin-password"}`), "", 200)
	call("POST", "/accounts/test", body, "", 403)
	result := call("POST", "/accounts/test", body, csrf, 200)
	if strings.Count(result, `"code":"connect_failed"`) != 2 || strings.Contains(result, "dummy-fixture-only") {
		t.Fatal("受限地址未按 TestResult 拒绝，或响应泄露凭据")
	}
	call("POST", "/accounts", body, csrf, 422)
	if got := call("GET", "/accounts", "", "", 200); got != "[]" {
		t.Fatal("连通性测试失败的账户被保存")
	}
	result = call("POST", "/accounts", `{"authType":"oauth2"}`, csrf, 422)
	if !strings.Contains(result, `"code":"invalid_input"`) || !strings.Contains(result, "请通过 /oauth/{provider}/start 添加 OAuth 账户") {
		t.Fatal("OAuth 预留错误与约定不一致")
	}
	for _, invalid := range []string{
		"null", strings.Replace(body, `"port":993`, `"port":65536`, 1),
		strings.Replace(body, "127.1.2.3", "", 1), strings.Replace(body, "fixture@test.local", "bad-address", 1),
		strings.Replace(body, `"authType":`, `"color":"#1234","authType":`, 1),
	} {
		call("POST", "/accounts/test", invalid, csrf, 400)
	}
	call("GET", "/accounts/unknown", "", "", 404)
	call("PATCH", "/accounts/unknown", "{}", csrf, 404)
	call("DELETE", "/accounts/unknown", "", csrf, 404)
	call("POST", "/accounts/unknown/sync", "", csrf, 404)
}
