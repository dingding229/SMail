package api

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func staticFixture(t *testing.T) (staticHandler, map[string]string) {
	t.Helper()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "assets"), 0755); err != nil {
		t.Fatal(err)
	}
	original := strings.Repeat("console.info('fixture');\n", 120)
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	if _, err := zw.Write([]byte(original)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	// The server treats the encoded payload as opaque; end-to-end tests decode both formats.
	bodies := map[string]string{"identity": original, "br": "opaque brotli bytes", "gzip": gz.String()}
	for name, body := range map[string]string{
		"assets/app.js": original, "assets/app.js.br": bodies["br"], "assets/app.js.gz": bodies["gzip"],
		"index.html": "<p>首页</p>", "index.html.br": "opaque homepage bytes", "sw.js": "worker",
		"manifest.webmanifest": "{}", "raw": original, "raw.br": bodies["br"],
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return staticHandler{root}, bodies
}

func requestStatic(h http.Handler, method, path string, headers http.Header) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	if headers != nil {
		r.Header = headers.Clone()
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestStaticAcceptEncoding(t *testing.T) {
	h, bodies := staticFixture(t)
	tests := []struct {
		name   string
		accept []string
		want   string
		status int
	}{
		{"absent", nil, "identity", 200},
		{"empty", []string{""}, "identity", 200},
		{"case and tie", []string{"GZip, BR"}, "br", 200},
		{"multiple fields", []string{"br;q=0.2", "GZIP;Q=0.9"}, "gzip", 200},
		{"explicit refusal wins over wildcard", []string{"*;q=0.6, br;q=0"}, "gzip", 200},
		{"specific encoding overrides wildcard refusal", []string{"*;q=0, BR;q=0.1"}, "br", 200},
		{"wildcard tie", []string{"*"}, "br", 200},
		{"unacceptable", []string{"*;q=0"}, "identity", 406},
		{"identity over wildcard refusal", []string{"*;q=0, identity;q=0.5"}, "identity", 200},
		{"identity wins by weight", []string{"gzip;q=0.4, identity;q=0.8"}, "identity", 200},
		{"identity fallback", []string{"zstd, br;q=0, gzip;q=0"}, "identity", 200},
		{"invalid and duplicate", []string{"gzip;q=1.01, br;q=0, br;q=1"}, "identity", 200},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := requestStatic(h, http.MethodGet, "/assets/app.js", http.Header{"Accept-Encoding": tc.accept})
			if w.Code != tc.status || w.Header().Get("Vary") != "Accept-Encoding" {
				t.Fatalf("status=%d, Vary=%q", w.Code, w.Header().Get("Vary"))
			}
			if tc.status == 406 {
				return
			}
			encoding := w.Header().Get("Content-Encoding")
			if encoding == "" {
				encoding = "identity"
			}
			if encoding != tc.want || w.Body.String() != bodies[tc.want] {
				t.Fatalf("encoding=%q, length=%d", encoding, w.Body.Len())
			}
			if !strings.Contains(w.Header().Get("Content-Type"), "javascript") || w.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" {
				t.Fatalf("unexpected type/cache headers: %v", w.Header())
			}
		})
	}
}

func TestStaticEncodedValidatorsAndRanges(t *testing.T) {
	h, bodies := staticFixture(t)
	etags := map[string]bool{}
	for _, encoding := range []string{"br", "gzip", "identity"} {
		headers := http.Header{"Accept-Encoding": {encoding}}
		w := requestStatic(h, http.MethodGet, "/assets/app.js", headers)
		tag := w.Header().Get("Etag")
		if tag == "" || strings.HasPrefix(tag, "W/") || etags[tag] {
			t.Fatalf("缺少独立强 ETag：%s", encoding)
		}
		etags[tag] = true
		headers.Set("If-None-Match", tag)
		w = requestStatic(h, http.MethodGet, "/assets/app.js", headers)
		if w.Code != 304 || w.Body.Len() != 0 || w.Header().Get("Vary") != "Accept-Encoding" || w.Header().Get("Etag") != tag {
			t.Fatalf("304 %s: %d %v", encoding, w.Code, w.Header())
		}
		headers.Del("If-None-Match")
		headers.Set("Range", "bytes=1-4")
		w = requestStatic(h, http.MethodHead, "/assets/app.js", headers)
		if w.Code != 200 || w.Body.Len() != 0 || w.Header().Get("Content-Length") != strconv.Itoa(len(bodies[encoding])) {
			t.Fatalf("HEAD %s: %d %v", encoding, w.Code, w.Header())
		}
		headers.Set("If-Range", tag)
		w = requestStatic(h, http.MethodGet, "/assets/app.js", headers)
		if w.Code != 206 || w.Header().Get("Content-Range") != fmt.Sprintf("bytes 1-4/%d", len(bodies[encoding])) || w.Body.String() != bodies[encoding][1:5] {
			t.Fatalf("range %s: %d %v", encoding, w.Code, w.Header())
		}
		if encoding != "identity" && w.Header().Get("Content-Encoding") != encoding {
			t.Fatalf("range %s lost Content-Encoding", encoding)
		}
		headers.Set("If-Range", `"not-this-representation"`)
		w = requestStatic(h, http.MethodGet, "/assets/app.js", headers)
		if w.Code != 200 || w.Body.String() != bodies[encoding] {
			t.Fatalf("If-Range %s: %d", encoding, w.Code)
		}
	}
	headers := http.Header{"Accept-Encoding": {"br"}, "Range": {"bytes=0-1,5-6"}}
	w := requestStatic(h, http.MethodGet, "/assets/app.js", headers)
	if w.Code != 200 || w.Body.String() != bodies["br"] || w.Header().Get("Content-Encoding") != "br" {
		t.Fatalf("encoded multi-range: %d %v", w.Code, w.Header())
	}
	headers.Set("Range", "bytes=100000-")
	w = requestStatic(h, http.MethodGet, "/assets/app.js", headers)
	if w.Code != 416 || w.Header().Get("Vary") != "Accept-Encoding" {
		t.Fatalf("unsatisfiable range: %d %v", w.Code, w.Header())
	}
}

func TestStaticSidecarsCannotBeRequestedOrEscapeRoot(t *testing.T) {
	h, _ := staticFixture(t)
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(outside, []byte("outside"), 0644); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{
		"sw.js.br": outside,
		"alias":    filepath.Join(h.root, "assets", "app.js.br"),
	} {
		if err := os.Symlink(target, filepath.Join(h.root, name)); err != nil {
			t.Fatal(err)
		}
	}
	headers := http.Header{"Accept-Encoding": {"br, gzip"}}
	for _, name := range []string{"/assets/app.js.br", "/assets/app.js.gz", "/missing.GZ"} {
		w := requestStatic(h, http.MethodGet, name, headers)
		if w.Code != 404 || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Content-Encoding") != "" {
			t.Fatalf("直接访问 sidecar %s: %d %v", name, w.Code, w.Header())
		}
	}
	for _, tc := range []struct{ name, body, encoding, cache string }{
		{"/sw.js", "worker", "", "no-store"},
		{"/manifest.webmanifest", "{}", "", "no-cache"},
		{"/alias", "opaque homepage bytes", "br", "no-store"},
		{"/login", "opaque homepage bytes", "br", "no-store"},
	} {
		w := requestStatic(h, http.MethodGet, tc.name, headers)
		if w.Code != 200 || w.Body.String() != tc.body || w.Header().Get("Content-Encoding") != tc.encoding || w.Header().Get("Cache-Control") != tc.cache {
			t.Fatalf("%s: %d %v", tc.name, w.Code, w.Header())
		}
	}
	w := requestStatic(h, http.MethodGet, "/raw", headers)
	if w.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Fatalf("应由原始内容推断类型: %v", w.Header())
	}
	w = requestStatic(h, http.MethodGet, "/api/health", headers)
	if w.Code != 404 || w.Header().Get("Content-Encoding") != "" {
		t.Fatalf("API 不应走静态压缩: %d %v", w.Code, w.Header())
	}
}
