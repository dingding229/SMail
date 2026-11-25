package config

import (
	"encoding/base64"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoad(t *testing.T) {
	key := [32]byte{1}
	for _, raw := range []string{"01" + strings.Repeat("00", 31), base64.StdEncoding.EncodeToString(key[:])} {
		cfg, err := load(func(name string) string {
			if name == "SMAIL_SECRET_KEY" {
				return raw
			}
			return ""
		})
		if err != nil {
			t.Fatal(err)
		}
		if cfg.SecretKey != key || cfg.Listen != ":8080" || cfg.DBDriver != "sqlite" || cfg.DBDSN != filepath.Join("/data", "smail.db") ||
			cfg.WebDir != "/app/web" || cfg.SessionTTL != 720*time.Hour || cfg.LogLevel != slog.LevelInfo || cfg.SecureCookie() {
			t.Fatal("默认配置不正确")
		}
	}
}

func TestValidation(t *testing.T) {
	for _, tc := range []struct{ key, value, want string }{
		{"SMAIL_SECRET_KEY", "", "openssl rand -hex 32"},
		{"SMAIL_SECRET_KEY", "wrong", "SMAIL_SECRET_KEY"},
		{"SMAIL_LISTEN", "8080", "SMAIL_LISTEN"},
		{"SMAIL_DB_DRIVER", "postgres", "SMAIL_DB_DSN"},
		{"SMAIL_DB_DRIVER", "invalid", "SMAIL_DB_DRIVER"},
		{"SMAIL_BASE_URL", "https://mail.example.test/api", "SMAIL_BASE_URL"},
		{"SMAIL_SESSION_TTL", "0s", "SMAIL_SESSION_TTL"},
		{"SMAIL_LOG_LEVEL", "trace", "SMAIL_LOG_LEVEL"},
		{"SMAIL_GMAIL_CLIENT_ID", "fake-id", "SMAIL_GMAIL_CLIENT_ID"},
	} {
		t.Run(tc.key+"="+tc.value, func(t *testing.T) {
			_, err := load(func(name string) string {
				if name == tc.key {
					return tc.value
				}
				if name == "SMAIL_SECRET_KEY" {
					return strings.Repeat("ab", 32)
				}
				return ""
			})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("配置校验结果：%v，期望包含 %q", err, tc.want)
			}
		})
	}
	cfg, err := load(func(name string) string {
		return map[string]string{"SMAIL_SECRET_KEY": strings.Repeat("ab", 32), "SMAIL_BASE_URL": "https://mail.example.test"}[name]
	})
	if err != nil || !cfg.SecureCookie() {
		t.Fatalf("HTTPS 配置未启用 Secure：%v", err)
	}
}
