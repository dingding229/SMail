package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHealthURL(t *testing.T) {
	for _, test := range []struct{ listen, want string }{
		{"", "http://127.0.0.1:8080/api/v1/health"},
		{"0.0.0.0:9090", "http://127.0.0.1:9090/api/v1/health"},
		{"[::]:9090", "http://[::1]:9090/api/v1/health"},
		{"127.0.0.2:9090", "http://127.0.0.2:9090/api/v1/health"},
		{"localhost:9090", "http://localhost:9090/api/v1/health"},
	} {
		got, err := healthURL(test.listen)
		if err != nil || got != test.want {
			t.Errorf("监听地址 %q 对应 %q，期望 %q，错误：%v", test.listen, got, test.want, err)
		}
	}
	for _, invalid := range []string{"8080", ":0", ":65536", "localhost:http"} {
		if _, err := healthURL(invalid); err == nil {
			t.Errorf("未拒绝无效监听地址：%q", invalid)
		}
	}
}

func TestHealthcheck(t *testing.T) {
	for _, test := range []struct {
		name, body string
		code       int
		ok         bool
	}{
		{"正常", `{"status":"ok","version":"fixture"}`, 200, true},
		{"非正常状态", `{"status":"degraded"}`, 200, false},
		{"非JSON", `<html>代理默认页</html>`, 200, false},
		{"不可用", "", 503, false},
		{"禁止重定向", "", 302, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/api/v1/health" {
					t.Error("健康探针请求不正确")
				}
				if test.code == 302 {
					w.Header().Set("Location", r.URL.Path)
				}
				w.WriteHeader(test.code)
				_, _ = fmt.Fprint(w, test.body)
			}))
			defer s.Close()
			if err := healthcheck(s.Listener.Addr().String()); (err == nil) != test.ok {
				t.Fatalf("健康探针返回 %v，期望成功=%v", err, test.ok)
			}
		})
	}
}

func TestDataDirProbe(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data")
	if err := checkDataDir(path); err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(path)
	if err != nil || len(files) != 0 {
		t.Fatalf("探针没有清除临时文件：%v", err)
	}
	blocked := filepath.Join(path, "regular-file")
	if err := os.WriteFile(blocked, nil, 0600); err != nil {
		t.Fatal(err)
	}
	err = checkDataDir(blocked)
	if err == nil || !strings.Contains(err.Error(), blocked) || !strings.Contains(err.Error(), "chown") || !strings.Contains(err.Error(), "UID") {
		t.Fatalf("不可写目录缺少 UID 和修复提示：%v", err)
	}
}
