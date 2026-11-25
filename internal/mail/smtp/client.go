// Package smtp 建立经过认证的 SMTP 会话。
package smtp

import (
	"context"
	"crypto/tls"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/emersion/go-sasl"
	protocol "github.com/emersion/go-smtp"

	"smail/internal/mail/transport"
	"smail/internal/store"
)

func Open(ctx context.Context, dialer transport.Dialer, server store.ServerConfig, cred transport.Credentials, timeout time.Duration) (*protocol.Client, error) {
	if timeout <= 0 {
		timeout = transport.Timeout
	}
	connection, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	raw, err := dialer.Dial(connection, server)
	if err != nil {
		return nil, err
	}
	var client *protocol.Client
	code := transport.ConnectFailed
	err = transport.Interruptible(connection, raw, func() error {
		config := transport.TLSConfig(server)
		switch server.Security {
		case "tls":
			conn := tls.Client(raw, config)
			if err := conn.HandshakeContext(connection); err != nil {
				code = transport.TLSFailed
				return err
			}
			client = protocol.NewClient(conn)
		case "starttls":
			client, err = protocol.NewClientStartTLS(raw, config)
			if err == nil {
				// 升级后重新 EHLO，确保 TLS 握手仍在连接阶段完成。
				err = client.Hello("localhost")
			}
			if err != nil {
				code = transport.StartTLSFailure(err)
				var response *protocol.SMTPError
				if errors.As(err, &response) && response.Code == 421 {
					code = transport.ConnectFailed
				}
			}
			return err
		case "none":
			client = protocol.NewClient(raw)
		default:
			return errors.New("未知的加密模式")
		}
		return client.Hello("localhost")
	})
	cancel()
	if err != nil {
		_ = raw.Close()
		return nil, transport.Classify(err, code)
	}

	login, cancelLogin := context.WithTimeout(ctx, timeout)
	defer cancelLogin()
	code = transport.ConnectFailed
	err = transport.Interruptible(login, raw, func() error {
		var auth sasl.Client
		_, advertised := client.Extension("AUTH")
		methods := strings.Fields(strings.ToUpper(advertised))
		if cred.AccessToken != "" {
			if !slices.Contains(methods, "XOAUTH2") {
				code = transport.AuthFailed
				return errors.New("服务器未提供 XOAUTH2 认证")
			}
			auth = cred.XOAUTH2()
		} else {
			for _, method := range methods {
				switch method {
				case "PLAIN":
					auth = sasl.NewPlainClient("", cred.Username, cred.Password)
				case "LOGIN":
					if auth == nil {
						auth = sasl.NewLoginClient(cred.Username, cred.Password)
					}
				}
			}
		}
		if auth == nil {
			code = transport.AuthFailed
			return errors.New("服务器未提供支持的认证机制")
		}
		err := client.Auth(auth)
		var response *protocol.SMTPError
		if errors.As(err, &response) && response.Code != 421 {
			code = transport.AuthFailed
			if response.Code == 538 || response.EnhancedCode == (protocol.EnhancedCode{5, 7, 11}) {
				code = transport.TLSFailed
			}
		}
		return err
	})
	if err != nil {
		_ = raw.Close()
		return nil, transport.Classify(err, code)
	}
	return client, nil
}
