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
			cfg.OutlookTenant != "common" || cfg.WebDir != "/app/web" || cfg.SessionTTL != 720*time.Hour || cfg.LogLevel != slog.LevelInfo || cfg.SecureCookie() {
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
		{"SMAIL_OUTLOOK_TENANT", "other/tenant", "SMAIL_OUTLOOK_TENANT"},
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

func TestNetworkOptions(t *testing.T) {
	env := map[string]string{
		"SMAIL_SECRET_KEY":          strings.Repeat("ab", 32),
		"SMAIL_TRUSTED_PROXIES":     " 192.0.2.7/24, ::ffff:10.0.0.2/128, 2001:db8::1/48 ",
		"SMAIL_ALLOW_LOOPBACK_MAIL": "true",
	}
	loadEnv := func(key string) string { return env[key] }
	cfg, err := load(loadEnv)
	if err != nil || !cfg.AllowLoopbackMail || len(cfg.TrustedProxies) != 3 || cfg.TrustedProxies[0].String() != "192.0.2.0/24" || cfg.TrustedProxies[1].String() != "10.0.0.2/32" || cfg.TrustedProxies[2].String() != "2001:db8::/48" {
		t.Fatalf("网络配置读取失败：%v", err)
	}
	env["SMAIL_TRUSTED_PROXIES"] = "192.0.2.1"
	if _, err := load(loadEnv); err == nil || !strings.Contains(err.Error(), "SMAIL_TRUSTED_PROXIES") {
		t.Fatal("应拒绝非 CIDR 可信代理")
	}
	delete(env, "SMAIL_TRUSTED_PROXIES")
	env["SMAIL_ALLOW_LOOPBACK_MAIL"] = "yes"
	if _, err := load(loadEnv); err == nil || !strings.Contains(err.Error(), "SMAIL_ALLOW_LOOPBACK_MAIL") {
		t.Fatal("应拒绝无效的环回开关")
	}
}

func TestOutlookTenant(t *testing.T) {
	for _, tenant := range []string{"common", "organizations", "consumers", "12345678-1234-1234-1234-123456789abc"} {
		cfg, err := load(func(name string) string {
			if name == "SMAIL_OUTLOOK_TENANT" {
				return strings.ToUpper(tenant)
			}
			if name == "SMAIL_SECRET_KEY" {
				return strings.Repeat("ab", 32)
			}
			return ""
		})
		if err != nil || cfg.OutlookTenant != tenant {
			t.Fatalf("Outlook 租户配置错误：%v", err)
		}
	}
}

func TestBodyPrefetchConfig(t *testing.T) {
	for _, c := range []struct {
		raw      string
		off, bad bool
	}{{"", false, false}, {"1", false, false}, {"0", true, false}, {"true", false, true}} {
		cfg, err := load(func(key string) string {
			switch key {
			case "SMAIL_SECRET_KEY":
				return strings.Repeat("01", 32)
			case "SMAIL_BODY_PREFETCH":
				return c.raw
			}
			return ""
		})
		if (err != nil) != c.bad || !c.bad && cfg.DisableBodyPrefetch != c.off {
			t.Fatalf("配置 %q：预取开关解析错误", c.raw)
		}
	}
}
