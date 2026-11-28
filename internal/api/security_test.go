package api

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/go-chi/chi/v5"

	"smail/internal/mailview"
)

func TestSecurityHeadersForStaticAPIAndMedia(t *testing.T) {
	dir := t.TempDir()
	mustMail(t, os.Mkdir(filepath.Join(dir, "assets"), 0700))
	for name, value := range map[string]string{"index.html": `<script type="module" src="/assets/main.js"></script>`, "sw.js": "// worker", "assets/main.js": "// bundle"} {
		mustMail(t, os.WriteFile(filepath.Join(dir, name), []byte(value), 0600))
	}
	for _, secure := range []bool{false, true} {
		h := New(nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)), Options{WebDir: dir, SecureCookie: secure})
		for _, row := range []struct {
			path, cache, policy string
			status              int
		}{
			{"/", "no-store", spaCSP, 200}, {"/spa/deep", "no-store", spaCSP, 200}, {"/sw.js", "no-store", spaCSP, 200},
			{"/assets/main.js", "public, max-age=31536000, immutable", spaCSP, 200},
			{"/api", "no-store", apiCSP, 404}, {"/api/v1/health", "no-store", apiCSP, 200}, {"/api/v1/unknown", "no-store", apiCSP, 404},
		} {
			w := httptest.NewRecorder()
			r := httptest.NewRequest("GET", row.path, nil)
			r.Header.Set("X-Forwarded-Proto", "https") // 不凭来访头决定是否启用 HSTS。
			h.ServeHTTP(w, r)
			head := w.Header()
			if w.Code != row.status || head.Get("Content-Security-Policy") != row.policy || head.Get("Cache-Control") != row.cache || head.Get("X-Content-Type-Options") != "nosniff" || head.Get("Referrer-Policy") != "no-referrer" || !strings.Contains(head.Get("Permissions-Policy"), "camera=()") {
				t.Fatalf("%s 的状态或响应头错误：%d %v", row.path, w.Code, head)
			}
			if hsts := head.Get("Strict-Transport-Security"); (secure && hsts != "max-age=31536000") || (!secure && hsts != "") {
				t.Fatal("HSTS 必须由外部 HTTPS 配置决定")
			}
		}
	}
	for _, directive := range []string{"script-src 'self'", "style-src 'self' 'unsafe-inline'", "object-src 'none'", "frame-src 'self'", "frame-ancestors 'none'", "base-uri 'none'"} {
		if !strings.Contains(spaCSP, directive+";") && !strings.HasSuffix(spaCSP, directive) {
			t.Fatalf("缺少 CSP 指令 %s", directive)
		}
	}
	clock := time.Now()
	signer := mailview.NewSigner([32]byte{11})
	s := &server{mail: &mailEndpoints{MailOptions: MailOptions{Signer: signer}, proxy: staticImageProxy{}, now: func() time.Time { return clock }}}
	h := s.securityHeaders(http.HandlerFunc(s.proxyImage))
	for _, signed := range []bool{false, true} {
		path := mailview.ProxyPath + "?sig=invalid"
		if signed {
			path = signer.Proxy("https://fixture.test/image.png", clock)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if signed && (w.Code != 200 || w.Header().Get("Cache-Control") != "private, max-age=86400" || w.Header().Get("Content-Security-Policy") != "sandbox; default-src 'none'") {
			t.Fatal("已签名的代理响应未保留媒体策略")
		}
		if !signed && (w.Code != 403 || w.Header().Get("Cache-Control") != "no-store") {
			t.Fatal("禁止缓存媒体错误")
		}
	}
}

type staticImageProxy struct{}

func (staticImageProxy) Fetch(context.Context, string) ([]byte, string, error) {
	return []byte("fixture"), "image/png", nil
}

func TestLogsDoNotExposeRequestAndUpstreamSecrets(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	db := testMailDB(t)
	dep := composeDependencies(t, db)
	service := fixtureAuth(t, db, dep.cipher, dep.key)
	h := New(service, dep.catalog, logger, Options{Mail: &MailOptions{Signer: mailview.NewSigner(dep.key)}})
	const pass = "fixture-private-password"
	const token = "fixture-private-token"
	const cookie = "fixture-private-cookie"
	const sig = "fixture-private-signature"
	const body = "fixture-private-mail-body"
	const key = "fixture-private-secret-key"
	const fixtureOTP = "482913"
	const clientSecret = "fixture-private-client-secret"
	call := func(h http.Handler, method, path, text string, status int) {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(text))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Cookie", sessionName+"="+cookie)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("状态为 %d，预期 %d", w.Code, status)
		}
	}
	call(h, "POST", "/api/v1/setup", fixtureSetup(`{"password":"fixture-initial-password"}`), 200)
	call(h, "POST", "/api/v1/auth/login", fixtureLogin(`{"password":"`+pass+`"}`), 401)
	call(h, "GET", mailview.ProxyPath+"?sig="+sig, "", 403)
	call(h, "GET", "/api/v1/oauth/gmail/callback?code="+token, "", 302)
	call(h, token, "/assets/"+body, "", 405)
	s := &server{logger: logger}
	r := chi.NewRouter()
	r.Use(s.securityHeaders, s.observe)
	r.Post("/api/v1/test/{id}", func(w http.ResponseWriter, r *http.Request) {
		s.fail(w, r, errors.New("上游错误："+pass+token+cookie+sig+body+key))
	})
	r.Post("/api/v1/panic/{id}", func(http.ResponseWriter, *http.Request) { panic(body + key) })
	call(r, "POST", "/api/v1/test/"+key+"?sig="+sig, body, 500)
	call(r, "POST", "/api/v1/panic/"+token, body, 500)
	r.Post("/api/v1/upstream/{id}", func(w http.ResponseWriter, r *http.Request) {
		s.mailError(w, r, &imap.Error{Type: imap.StatusResponseTypeNo, Code: imap.ResponseCode("AUTHENTICATIONFAILED"), Text: pass + token + cookie + sig + body + key + clientSecret + fixtureOTP})
	})
	call(r, "POST", "/api/v1/upstream/"+token, body, 502)
	if !strings.Contains(logs.String(), "AUTHENTICATIONFAILED") {
		t.Fatal("需要记录脱敏的上游状态码")
	}
	for _, secret := range []string{pass, token, cookie, sig, body, key, clientSecret, fixtureOTP} {
		if strings.Contains(logs.String(), secret) {
			t.Fatal("日志输出了请求或上游敏感信息")
		}
	}
	if !strings.Contains(logs.String(), "/api/v1/test/{id}") || !strings.Contains(logs.String(), "请求处理异常") {
		t.Fatal("应保留路由模板和脱敏异常分类")
	}
}
