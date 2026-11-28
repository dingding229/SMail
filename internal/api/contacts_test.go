package api

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestContactsRouteValidation(t *testing.T) {
	h := newTestAPI(t, t.TempDir())
	call := func(method, path, body string, cookie *http.Cookie, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s：期望 %d，实际 %d", path, want, w.Code)
		}
		return w
	}
	call("GET", "/contacts?q=test", "", nil, 401)
	cookie := call("POST", "/setup", fixtureSetup(`{"password":"fixture-test-password"}`), nil, 200).Result().Cookies()[0]
	for _, q := range []string{"", "?q=", "?q=x&q=y", "?q=%00", "?q=%ff", "?q=a&limit=0", "?q=a&limit=51", "?q=a&limit=x", "?q=" + url.QueryEscape(strings.Repeat("中", 101))} {
		call("GET", "/contacts"+q, "", cookie, 400)
	}
	w := call("GET", "/contacts?q="+url.QueryEscape("中文")+"&limit=1", "", cookie, 200)
	if strings.TrimSpace(w.Body.String()) != "[]" {
		t.Fatal("无命中时必须返回空数组")
	}
}
