// Package config 加载并校验 SMail 的运行配置。
package config

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

type OAuth struct{ ClientID, ClientSecret string }
type Config struct {
	Listen, DataDir, WebDir, DBDriver, DBDSN string
	SecretKey                                [32]byte
	SecretFromEnv, BaseURLExplicit           bool
	UpdateRepo                               string
	UpdateCheck                              bool
	BackupUploadBytes                        int64
	BaseURL                                  *url.URL
	SessionTTL                               time.Duration
	LogLevel                                 slog.Level
	Gmail, Outlook                           OAuth
	OutlookTenant                            string
	TrustedProxies                           []netip.Prefix
	AllowLoopbackMail                        bool
	SyncInterval                             time.Duration
	SyncInitialLimit                         int
	IMAPWorkConnections                      int
	DisableBodyPrefetch                      bool
	IMAPTrace                                bool
	AttachmentCacheBytes                     int64
	UploadMaxBytes, SendMaxBytes             int64
	SendMaxRecipients, SendPerMinute         int
	PushSubject                              string
}

func Load() (Config, error) { return load(os.Getenv) }

func load(env func(string) string) (Config, error) {
	get := func(key, fallback string) string {
		if s := env(key); s != "" {
			return s
		}
		return fallback
	}
	c := Config{
		Listen: get("SMAIL_LISTEN", ":8080"), DataDir: get("SMAIL_DATA_DIR", "/data"), WebDir: get("SMAIL_WEB_DIR", "/app/web"),
		DBDriver: get("SMAIL_DB_DRIVER", "sqlite"), DBDSN: env("SMAIL_DB_DSN"),
		Gmail:   OAuth{env("SMAIL_GMAIL_CLIENT_ID"), env("SMAIL_GMAIL_CLIENT_SECRET")},
		Outlook: OAuth{env("SMAIL_OUTLOOK_CLIENT_ID"), env("SMAIL_OUTLOOK_CLIENT_SECRET")},
	}
	tenant, tenantErr := NormalizeOutlookTenant(get("SMAIL_OUTLOOK_TENANT", "common"))
	if tenantErr != nil {
		return c, fmt.Errorf("SMAIL_OUTLOOK_TENANT: %w", tenantErr)
	}
	c.OutlookTenant = tenant
	_, port, err := net.SplitHostPort(c.Listen)
	if n, e := strconv.Atoi(port); err != nil || e != nil || n < 0 || n > 65535 {
		return c, errors.New("SMAIL_LISTEN 必须是有效的主机:端口")
	}
	if raw := env("SMAIL_SECRET_KEY"); raw != "" {
		key, err := DecodeKey(raw)
		if err != nil {
			return c, err
		}
		c.SecretKey = key
		c.SecretFromEnv = true
	}
	c.BaseURLExplicit = env("SMAIL_BASE_URL") != ""
	c.UpdateRepo = get("SMAIL_UPDATE_REPO", "dingding229/SMail")
	c.UpdateCheck, err = strconv.ParseBool(get("SMAIL_UPDATE_CHECK", "true"))
	if err != nil {
		return c, errors.New("SMAIL_UPDATE_CHECK 必须是布尔值")
	}
	limit, err := strconv.ParseInt(get("SMAIL_BACKUP_MAX_MIB", "2048"), 10, 64)
	if err != nil || limit < 1 || limit > 16384 {
		return c, errors.New("SMAIL_BACKUP_MAX_MIB 必须在 1–16384 之间")
	}
	c.BackupUploadBytes = limit << 20

	switch c.DBDriver {
	case "sqlite":
		if c.DBDSN == "" {
			c.DBDSN = filepath.Join(c.DataDir, "smail.db")
		}
	case "postgres":
		if strings.TrimSpace(c.DBDSN) == "" {
			return c, errors.New("使用 PostgreSQL 时必须设置 SMAIL_DB_DSN")
		}
	default:
		return c, errors.New("SMAIL_DB_DRIVER 必须是 sqlite 或 postgres")
	}
	c.BaseURL, err = url.Parse(get("SMAIL_BASE_URL", "http://localhost:8080"))
	if err != nil || c.BaseURL.Hostname() == "" || c.BaseURL.User != nil || (c.BaseURL.Scheme != "http" && c.BaseURL.Scheme != "https") || (c.BaseURL.Path != "" && c.BaseURL.Path != "/") || c.BaseURL.RawQuery != "" || c.BaseURL.ForceQuery || c.BaseURL.Fragment != "" {
		return c, errors.New("SMAIL_BASE_URL 必须是没有子路径、查询参数或凭据的 HTTP(S) 源地址")
	}
	c.SessionTTL, err = time.ParseDuration(get("SMAIL_SESSION_TTL", "720h"))
	if err != nil || c.SessionTTL < time.Second {
		return c, errors.New("SMAIL_SESSION_TTL 必须是至少 1s 的 Go 时长，例如 720h")
	}
	switch strings.ToLower(get("SMAIL_LOG_LEVEL", "info")) {
	case "debug":
		c.LogLevel = slog.LevelDebug
	case "info":
		c.LogLevel = slog.LevelInfo
	case "warn":
		c.LogLevel = slog.LevelWarn
	case "error":
		c.LogLevel = slog.LevelError
	default:
		return c, errors.New("SMAIL_LOG_LEVEL 必须是 debug、info、warn 或 error")
	}
	if raw := strings.TrimSpace(env("SMAIL_TRUSTED_PROXIES")); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			prefix, e := netip.ParsePrefix(strings.TrimSpace(part))
			if e != nil {
				return c, errors.New("SMAIL_TRUSTED_PROXIES 必须是以逗号分隔的 CIDR")
			}
			if prefix.Addr().Is4In6() && prefix.Bits() >= 96 {
				prefix = netip.PrefixFrom(prefix.Addr().Unmap(), prefix.Bits()-96)
			}
			c.TrustedProxies = append(c.TrustedProxies, prefix.Masked())
		}
	}
	switch env("SMAIL_ALLOW_LOOPBACK_MAIL") {
	case "", "false":
	case "true":
		c.AllowLoopbackMail = true
	default:
		return c, errors.New("SMAIL_ALLOW_LOOPBACK_MAIL 必须是 true 或 false")
	}
	switch env("SMAIL_IMAP_TRACE") {
	case "", "0":
	case "1":
		c.IMAPTrace = true
	default:
		return c, errors.New("SMAIL_IMAP_TRACE 必须为 0 或 1")
	}
	c.SyncInterval, err = time.ParseDuration(get("SMAIL_SYNC_INTERVAL", "2m"))
	if err != nil || c.SyncInterval < time.Second {
		return c, errors.New("SMAIL_SYNC_INTERVAL 必须是至少 1s 的 Go 时长，例如 2m")
	}
	c.IMAPWorkConnections, err = strconv.Atoi(get("SMAIL_IMAP_WORK_CONNECTIONS", "2"))
	if err != nil || c.IMAPWorkConnections < 1 || c.IMAPWorkConnections > 2 {
		return c, errors.New("SMAIL_IMAP_WORK_CONNECTIONS 必须为 1 或 2")
	}
	switch env("SMAIL_BODY_PREFETCH") {
	case "", "1":
	case "0":
		c.DisableBodyPrefetch = true
	default:
		return c, errors.New("SMAIL_BODY_PREFETCH 必须为 0 或 1")
	}
	c.SyncInitialLimit, err = strconv.Atoi(get("SMAIL_SYNC_INITIAL_LIMIT", "500"))
	if err != nil || c.SyncInitialLimit < 1 || c.SyncInitialLimit > 100000 {
		return c, errors.New("SMAIL_SYNC_INITIAL_LIMIT 必须在 1–100000 之间")
	}
	cacheMiB, err := strconv.ParseInt(get("SMAIL_ATTACHMENT_CACHE_MIB", "256"), 10, 64)
	if err != nil || cacheMiB < 1 || cacheMiB > 16384 {
		return c, errors.New("SMAIL_ATTACHMENT_CACHE_MIB 必须在 1–16384 之间")
	}
	c.AttachmentCacheBytes = cacheMiB << 20
	for _, setting := range []struct {
		key, def string
		max      int64
		dst      *int64
	}{
		{"SMAIL_UPLOAD_MAX_MIB", "25", 256, &c.UploadMaxBytes}, {"SMAIL_SEND_MAX_MIB", "25", 256, &c.SendMaxBytes},
	} {
		n, e := strconv.ParseInt(get(setting.key, setting.def), 10, 64)
		if e != nil || n < 1 || n > setting.max {
			return c, fmt.Errorf("%s 必须在 1–%d 之间", setting.key, setting.max)
		}
		*setting.dst = n << 20
	}
	for _, setting := range []struct {
		key, def string
		max      int
		dst      *int
	}{
		{"SMAIL_SEND_MAX_RECIPIENTS", "100", 1000, &c.SendMaxRecipients}, {"SMAIL_SEND_PER_MINUTE", "30", 1000, &c.SendPerMinute},
	} {
		n, e := strconv.Atoi(get(setting.key, setting.def))
		if e != nil || n < 1 || n > setting.max {
			return c, fmt.Errorf("%s 必须在 1–%d 之间", setting.key, setting.max)
		}
		*setting.dst = n
	}
	c.PushSubject = get("SMAIL_PUSH_SUBJECT", "mailto:admin@localhost")
	for _, o := range []struct {
		name  string
		value OAuth
	}{{"GMAIL", c.Gmail}, {"OUTLOOK", c.Outlook}} {
		if (o.value.ClientID == "") != (o.value.ClientSecret == "") {
			return c, fmt.Errorf("SMAIL_%s_CLIENT_ID 和 CLIENT_SECRET 必须同时设置", o.name)
		}
	}
	return c, nil
}

func DecodeKey(raw string) ([32]byte, error) {
	var key [32]byte
	if len(raw) == 64 {
		if b, err := hex.DecodeString(raw); err == nil && len(b) == len(key) {
			copy(key[:], b)
			return key, nil
		}
	}
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if b, err := enc.Strict().DecodeString(raw); err == nil && len(b) == len(key) {
			copy(key[:], b)
			return key, nil
		}
	}
	return key, errors.New("SMAIL_SECRET_KEY 必须是 32 字节的 Base64 或十六进制密钥；可用 openssl rand -hex 32 生成")
}

func (c Config) SecureCookie() bool { return c.BaseURL != nil && c.BaseURL.Scheme == "https" }

func NormalizeOutlookTenant(raw string) (string, error) {
	tenant := strings.ToLower(strings.TrimSpace(raw))
	switch tenant {
	case "":
		return "common", nil
	case "common", "organizations", "consumers":
		return tenant, nil
	}
	id, err := uuid.Parse(tenant)
	if err != nil || id.String() != tenant {
		return "", errors.New("租户必须是 common、organizations、consumers 或租户 UUID")
	}
	return tenant, nil
}
