// Package imap 建立经过认证的 IMAP 会话。
package imap

import (
	"context"
	"crypto/tls"
	"errors"
	"time"

	protocol "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-sasl"

	"smail/internal/mail/transport"
	"smail/internal/store"
)

type Options struct {
	SendID  bool
	Version string
	// Timeout 为每个阶段的期限；零值使用 15 秒。
	Timeout  time.Duration
	OnUpdate func()
}

func Open(ctx context.Context, dialer transport.Dialer, server store.ServerConfig, cred transport.Credentials, opts Options) (*imapclient.Client, error) {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = transport.Timeout
	}
	connection, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	raw, err := dialer.Dial(connection, server)
	if err != nil {
		return nil, err
	}
	var client *imapclient.Client
	code := transport.ConnectFailed
	err = transport.Interruptible(connection, raw, func() error {
		config := transport.TLSConfig(server)
		options := &imapclient.Options{TLSConfig: config, WordDecoder: WordDecoder()}
		if notify := opts.OnUpdate; notify != nil {
			options.UnilateralDataHandler = &imapclient.UnilateralDataHandler{
				Expunge: func(uint32) { notify() },
				Mailbox: func(data *imapclient.UnilateralDataMailbox) {
					if data.NumMessages != nil {
						notify()
					}
				},
				Fetch: func(data *imapclient.FetchMessageData) {
					for data.Next() != nil {
					}
					notify()
				},
			}
		}
		switch server.Security {
		case "tls":
			conn := tls.Client(raw, config)
			if err := conn.HandshakeContext(connection); err != nil {
				code = transport.TLSFailed
				return err
			}
			client = imapclient.New(conn, options)
		case "starttls":
			client, err = imapclient.NewStartTLS(raw, options)
			if err != nil {
				code = transport.StartTLSFailure(err)
				return err
			}
			if err := client.Noop().Wait(); err != nil {
				code = transport.StartTLSFailure(err)
				return err
			}
		case "none":
			client = imapclient.New(raw, options)
		default:
			return errors.New("未知的加密模式")
		}
		return client.WaitGreeting()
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
		if opts.SendID {
			if err := sendID(client, opts.Version); err != nil {
				return err
			}
		}
		if err := authenticate(client, cred); err != nil {
			var response *protocol.Error
			if errors.As(err, &response) && response.Type != protocol.StatusResponseTypeBye {
				code = transport.AuthFailed
			}
			return err
		}
		if opts.SendID {
			return sendID(client, opts.Version)
		}
		return nil
	})
	if err != nil {
		_ = raw.Close()
		return nil, transport.Classify(err, code)
	}
	return client, nil
}

func authenticate(client *imapclient.Client, cred transport.Credentials) error {
	if cred.AccessToken != "" {
		return client.Authenticate(cred.XOAUTH2())
	}
	caps := client.Caps()
	switch {
	case caps.Has(protocol.Cap("AUTH=PLAIN")):
		return client.Authenticate(sasl.NewPlainClient("", cred.Username, cred.Password))
	case caps.Has(protocol.Cap("AUTH=LOGIN")):
		return client.Authenticate(sasl.NewLoginClient(cred.Username, cred.Password))
	default:
		return client.Login(cred.Username, cred.Password).Wait()
	}
}

func sendID(client *imapclient.Client, version string) error {
	_, err := client.ID(&protocol.IDData{Name: "SMail", Version: version}).Wait()
	var reply *protocol.Error
	// 部分服务端在认证前或认证后不允许 ID；不把可选命令的拒绝当作密码错误。
	if errors.As(err, &reply) && reply.Type != protocol.StatusResponseTypeBye {
		return nil
	}
	return err
}
