//go:build integration

package account

import (
	"context"
	"io"
	"log/slog"
	"net"
	"os"
	"strconv"
	"testing"
	"time"

	"smail/internal/mail/transport"
	"smail/internal/store"
)

// TestMailIntegration 直连 smail-test-net 内的 Dovecot 与 Postfix，不发布宿主机端口。
func TestMailIntegration(t *testing.T) {
	host := os.Getenv("SMAIL_MAIL_INTEGRATION_HOST")
	if host == "" {
		t.Skip("请在测试邮局网络内设置 SMAIL_MAIL_INTEGRATION_HOST")
	}
	catalog, err := LoadProviders()
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(nil, nil, catalog, transport.Dialer{}, "test", slog.New(slog.NewTextHandler(io.Discard, nil)))
	for _, mode := range []struct {
		security   string
		imap, smtp int
	}{{"tls", 993, 465}, {"starttls", 143, 587}} {
		t.Run(mode.security, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
			t.Cleanup(cancel)
			input := Input{Email: "alice@test.local", AuthType: "password", Password: "testpass",
				IMAP: store.ServerConfig{Host: host, Port: mode.imap, Security: mode.security, SkipTLSVerify: true},
				SMTP: store.ServerConfig{Host: host, Port: mode.smtp, Security: mode.security, SkipTLSVerify: true}}
			result, err := svc.Test(ctx, input)
			if err != nil || !result.OK {
				t.Fatalf("测试邮局连接失败：IMAP=%v，SMTP=%v，错误=%v", result.IMAP, result.SMTP, err)
			}
			input.IMAP.SkipTLSVerify, input.SMTP.SkipTLSVerify = false, false
			result, err = svc.Test(ctx, input)
			assertCode(t, result, err, transport.TLSFailed)
			input.IMAP.SkipTLSVerify, input.SMTP.SkipTLSVerify = true, true
			input.Password = "wrong-fixture-password"
			result, err = svc.Test(ctx, input)
			assertCode(t, result, err, transport.AuthFailed)
		})
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, portText, _ := net.SplitHostPort(ln.Addr().String())
	_ = ln.Close()
	port, _ := strconv.Atoi(portText)
	svc = NewService(nil, nil, catalog, transport.Dialer{AllowLoopback: true}, "test", slog.New(slog.NewTextHandler(io.Discard, nil)))
	server := store.ServerConfig{Host: "127.0.0.1", Port: port, Security: "none"}
	result, err := svc.Test(context.Background(), Input{Email: "alice@test.local", AuthType: "password", Password: "testpass", IMAP: server, SMTP: server})
	assertCode(t, result, err, transport.ConnectFailed)
}

func assertCode(t *testing.T, result TestResult, err error, code transport.Code) {
	t.Helper()
	if err != nil || result.OK || result.IMAP.Code == nil || result.SMTP.Code == nil || *result.IMAP.Code != code || *result.SMTP.Code != code {
		show := func(r ProtocolResult) string {
			if r.Code == nil {
				return "无"
			}
			return string(*r.Code)
		}
		t.Fatalf("期望错误分类 %s：IMAP=%s，SMTP=%s，错误=%v", code, show(result.IMAP), show(result.SMTP), err)
	}
}
