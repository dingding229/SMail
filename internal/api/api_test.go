package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"smail/internal/account"
	"smail/internal/auth"
	"smail/internal/crypto"
	"smail/internal/mail/transport"
	"smail/internal/oauth"
	"smail/internal/store/sqlite"
)

func newTestAPI(t *testing.T, root string) http.Handler {
	t.Helper()
	return newTestAPIWithOAuth(t, root, nil)
}

func newTestAPIWithOAuth(t *testing.T, root string, oauthService *oauth.Service) http.Handler {
	t.Helper()
	db, err := sqlite.New(context.Background(), filepath.Join(t.TempDir(), "api.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	key := [32]byte{1}
	cipher, err := crypto.New(key)
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := account.LoadProviders()
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(fixtureAuth(t, db, cipher, key), catalog, logger, Options{SecureCookie: true, WebDir: root, OAuth: oauthService, Contacts: db,
		Accounts: account.NewService(db, cipher, catalog, transport.Dialer{}, Version, logger)})
}

func TestAPIAuthFlow(t *testing.T) {
	h := newTestAPI(t, filepath.Join(t.TempDir(), "missing-web"))
	var cookie *http.Cookie
	var csrf string
	call := func(method, path, body, token string, status int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		if token != "" {
			r.Header.Set("X-CSRF-Token", token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s：状态 %d，期望 %d", method, path, w.Code, status)
		}
		return w
	}
	getSession := func(w *httptest.ResponseRecorder) {
		t.Helper()
		var sess auth.Session
		if err := json.Unmarshal(w.Body.Bytes(), &sess); err != nil || sess.CSRFToken == "" || sess.ExpiresAt.IsZero() {
			t.Fatalf("会话响应无效：%v", err)
		}
		csrf = sess.CSRFToken
		cookies := w.Result().Cookies()
		if len(cookies) != 1 || cookies[0].Name != sessionName || !cookies[0].Secure || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteLaxMode {
			t.Fatal("未返回安全会话 Cookie")
		}
		cookie = cookies[0]
	}
	const password = `{"password":"test-password-1"}`
	call("GET", "/setup", "", "", 200)
	call("GET", "/providers", "", "", 401)
	getSession(call("POST", "/setup", fixtureSetup(password), "", 200))
	call("POST", "/setup", fixtureSetup(password), "", 409)
	getSession(call("POST", "/auth/login", fixtureLogin(password), "", 200))
	original := csrf
	getSession(call("GET", "/auth/session", "", "", 200))
	if csrf != original {
		t.Fatal("会话 CSRF 令牌发生变化")
	}
	call("POST", "/auth/logout", "", "", 403)
	call("POST", "/auth/logout", "", "wrong-csrf-token", 403)
	w := call("GET", "/providers/detect?email=a@163.com", "", "", 200)
	var result account.Detection
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Provider == nil || result.Provider.ID != "netease163" || result.IMAP.Host != "imap.163.com" {
		t.Fatalf("163 服务商未正确识别：%v", err)
	}
	call("GET", "/providers/detect?email=bad", "", "", 400)
	call("GET", "/missing", "", "", 404)
	call("PATCH", "/setup", "", "", 405)
	w = call("POST", "/auth/logout", "", csrf, 204)
	if got := w.Result().Cookies(); len(got) != 1 || got[0].MaxAge >= 0 {
		t.Fatal("退出未清除 Cookie")
	}
	call("GET", "/auth/session", "", "", 401)
	for i := 0; i < loginFailures; i++ {
		call("POST", "/auth/login", fixtureLogin(`{"password":"wrong"}`), "", 401)
	}
	w = call("POST", "/auth/login", fixtureLogin(`{"password":"wrong"}`), "", 429)
	if w.Header().Get("Retry-After") == "" {
		t.Fatal("限流未返回重试时间")
	}
}

func TestStaticAndBodyLimits(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "assets"), 0700); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"index.html": "SMail SPA", "sw.js": "SW", "assets/foo.js": "JS"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	outside := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outside, []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "escape.txt")); err != nil {
		t.Fatal(err)
	}
	h := newTestAPI(t, root)
	for _, tc := range []struct{ path, body, cache string }{
		{"/", "SMail SPA", "no-store"}, {"/some/spa/path", "SMail SPA", "no-store"}, {"/escape.txt", "SMail SPA", "no-store"},
		{"/index.html", "SMail SPA", "no-store"}, {"/sw.js", "SW", "no-store"}, {"/assets/foo.js", "JS", "public, max-age=31536000, immutable"},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
		if w.Code != 200 || w.Body.String() != tc.body || w.Header().Get("Cache-Control") != tc.cache {
			t.Errorf("静态响应错误：%s %d %q %q", tc.path, w.Code, w.Body.String(), w.Header().Get("Cache-Control"))
		}
	}
	for _, path := range []string{"/api", "/api/missing"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 404 || !strings.Contains(w.Body.String(), `"code":"not_found"`) {
			t.Errorf("未知 API 路径没有返回 JSON 404：%s %d", path, w.Code)
		}
	}
	for _, knownLength := range []bool{true, false} {
		r := httptest.NewRequest("POST", "/api/v1/setup", strings.NewReader(`{"password":"`+strings.Repeat("x", maxBody)+`"}`))
		r.Header.Set("Content-Type", "application/json")
		if !knownLength {
			r.ContentLength = -1
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusRequestEntityTooLarge || !strings.Contains(w.Body.String(), `"code":"invalid_input"`) {
			t.Errorf("大请求未被拒绝：长度是否已知 %v，状态 %d", knownLength, w.Code)
		}
	}
}

func TestLoginLimiterWindow(t *testing.T) {
	now := time.Unix(1234, 0)
	l := loginLimiter{ips: make(map[string]*loginBucket), now: func() time.Time { return now }}
	var finishes []func(bool)
	for i := 0; i < loginFailures; i++ {
		finish, _ := l.begin("test-ip")
		if finish == nil {
			t.Fatal("过早限流")
		}
		finishes = append(finishes, finish)
	}
	if finish, _ := l.begin("test-ip"); finish != nil {
		t.Fatal("并发请求绕过限制")
	}
	for _, finish := range finishes {
		finish(true)
	}
	if finish, retry := l.begin("test-ip"); finish != nil || retry != time.Minute {
		t.Fatal("五次失败后未限流一分钟")
	}
	if finish, _ := l.begin("other-ip"); finish == nil {
		t.Fatal("另一个 IP 不应被限流")
	} else {
		finish(false)
	}
	now = now.Add(time.Minute)
	if finish, _ := l.begin("test-ip"); finish == nil {
		t.Fatal("窗口到期后仍被限流")
	} else {
		finish(false)
	}
}

const fixtureInstallKey = "synthetic-install-key-for-tests"

func fixtureAuth(t *testing.T, db *sqlite.DB, cipher *crypto.Cipher, key [32]byte) *auth.Service {
	t.Helper()
	if err := db.SaveInstallHash(context.Background(), auth.InstallDigest(fixtureInstallKey)); err != nil {
		t.Fatal(err)
	}
	return auth.New(db, cipher, key, time.Hour)
}
func fixtureSetup(body string) string {
	return `{"installKey":"` + fixtureInstallKey + `","username":"admin","email":"admin@example.invalid",` + strings.TrimPrefix(body, "{")
}
func fixtureLogin(body string) string { return `{"username":"admin",` + strings.TrimPrefix(body, "{") }

func TestReadJSONObjectPolicies(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		strict, ok bool
		message    string
	}{
		{"允许未知字段", `{"name":"示例","extra":true}`, false, true, ""},
		{"严格模式拒绝未知字段", `{"name":"示例","extra":true}`, true, false, "请求体不是有效的单个 JSON 对象"},
		{"严格模式接收已知字段", `{"name":"示例"}`, true, true, ""},
		{"宽松模式拒绝 null", `null`, false, false, "请求体必须是一个 JSON 对象"},
		{"严格模式拒绝 null", `null`, true, false, "请求体必须是一个 JSON 对象"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var target *struct {
				Name string `json:"name"`
			}
			r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			if ok := readJSONObject(w, r, &target, tc.strict); ok != tc.ok {
				t.Fatal("JSON 对象校验结果不符")
			}
			if tc.ok {
				if target == nil || target.Name != "示例" {
					t.Fatal("未解码预期对象")
				}
				return
			}
			if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), tc.message) {
				t.Fatal("原有状态码或错误文本发生变化")
			}
		})
	}
}
