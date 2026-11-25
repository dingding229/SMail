package smtp

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/textproto"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-sasl"
	protocol "github.com/emersion/go-smtp"

	"smail/internal/mail/transport"
	"smail/internal/store"
)

func TestPlainSMTPLoginAndSanitizedFailure(t *testing.T) {
	for _, correct := range []bool{true, false} {
		name := "认证成功"
		if !correct {
			name = "密码错误"
		}
		t.Run(name, func(t *testing.T) {
			ln, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer ln.Close()
			fixture := make(chan error, 1)
			go func() {
				raw, err := ln.Accept()
				if err != nil {
					fixture <- err
					return
				}
				defer raw.Close()
				_ = raw.SetDeadline(time.Now().Add(3 * time.Second))
				fixture <- serveLogin(raw, correct)
			}()
			server := store.ServerConfig{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, Security: "none"}
			password := "fixture-pass"
			if !correct {
				password = "fixture-wrong-pass"
			}
			client, err := Open(context.Background(), transport.Dialer{AllowLoopback: true}, server, transport.Credentials{Username: "fixture", Password: password}, 2*time.Second)
			if fixtureErr := <-fixture; fixtureErr != nil {
				t.Fatal(fixtureErr)
			}
			if correct {
				if err != nil {
					t.Fatal(err)
				}
				_ = client.Close()
			} else {
				var failure *transport.Failure
				if !errors.As(err, &failure) || failure.Code != transport.AuthFailed || strings.Contains(err.Error(), password) {
					t.Fatal("未正确归类或脱敏上游 SMTP 认证失败")
				}
			}
		})
	}
}

func serveLogin(raw net.Conn, correct bool) error {
	conn := textproto.NewConn(raw)
	send := func(text string) error { return conn.PrintfLine("%s", text) }
	check := func(stage, want string) error {
		got, err := conn.ReadLine()
		if err != nil || got != want {
			return fmt.Errorf("SMTP 客户端未完成 %s 步骤", stage)
		}
		return nil
	}
	if err := send("220 fixture.test SMTP"); err != nil {
		return err
	}
	if err := check("EHLO", "EHLO localhost"); err != nil {
		return err
	}
	if err := send("250-fixture.test\r\n250 AUTH LOGIN"); err != nil {
		return err
	}
	initial, err := conn.ReadLine()
	if err != nil {
		return errors.New("无法读取 SMTP AUTH 命令")
	}
	const username = "Zml4dHVyZQ=="
	switch initial {
	case "AUTH LOGIN", "AUTH LOGIN =":
		if err := send("334 VXNlcm5hbWU6"); err != nil {
			return err
		}
		if err := check("用户名", username); err != nil {
			return err
		}
	case "AUTH LOGIN " + username:
	default:
		return errors.New("SMTP 客户端没有选择 AUTH LOGIN")
	}
	if err := send("334 UGFzc3dvcmQ6"); err != nil {
		return err
	}
	password := "fixture-pass"
	if !correct {
		password = "fixture-wrong-pass"
	}
	if err := check("密码", base64.StdEncoding.EncodeToString([]byte(password))); err != nil {
		return err
	}
	if correct {
		return send("235 2.7.0 OK")
	}
	return send(fmt.Sprintf("535 5.7.8 rejected secret %s", password))
}

type oauthSMTPSession struct{}

func (*oauthSMTPSession) Reset()                                   {}
func (*oauthSMTPSession) Logout() error                            { return nil }
func (*oauthSMTPSession) Mail(string, *protocol.MailOptions) error { return nil }
func (*oauthSMTPSession) Rcpt(string, *protocol.RcptOptions) error { return nil }
func (*oauthSMTPSession) Data(r io.Reader) error                   { _, err := io.Copy(io.Discard, r); return err }
func (*oauthSMTPSession) AuthMechanisms() []string                 { return []string{"XOAUTH2"} }
func (*oauthSMTPSession) Auth(mech string) (sasl.Server, error) {
	if mech != "XOAUTH2" {
		return nil, errors.New("未使用 XOAUTH2")
	}
	return &oauthSMTPSASL{}, nil
}

type oauthSMTPSASL struct{ challenged bool }

func (s *oauthSMTPSASL) Next(response []byte) ([]byte, bool, error) {
	if response == nil && !s.challenged {
		return []byte{}, false, nil
	}
	if string(response) == "user=fixture@fixture.test\x01auth=Bearer fixture-token\x01\x01" {
		return nil, true, nil
	}
	if !s.challenged {
		s.challenged = true
		return []byte(`{"status":"401"}`), false, nil
	}
	if len(response) != 0 {
		return nil, false, errors.New("XOAUTH2 失败挑战必须收到空响应")
	}
	return nil, false, &protocol.SMTPError{Code: 535, Message: "模拟 SMTP 认证拒绝 fixture-wrong-token"}
}

func TestXOAUTH2SMTP(t *testing.T) {
	server := protocol.NewServer(protocol.BackendFunc(func(*protocol.Conn) (protocol.Session, error) { return &oauthSMTPSession{}, nil }))
	server.Domain, server.AllowInsecureAuth = "fixture.test", true
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { defer close(done); _ = server.Serve(ln) }()
	t.Cleanup(func() { _ = ln.Close(); _ = server.Close(); <-done })
	cfg := store.ServerConfig{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, Security: "none"}
	for _, token := range []string{"fixture-token", "fixture-wrong-token"} {
		client, err := Open(context.Background(), transport.Dialer{AllowLoopback: true}, cfg, transport.Credentials{Username: "fixture@fixture.test", AccessToken: token}, 2*time.Second)
		if token == "fixture-token" {
			if err != nil {
				t.Fatal(err)
			}
			_ = client.Close()
		} else {
			var fail *transport.Failure
			if client != nil || !errors.As(err, &fail) || fail.Code != transport.AuthFailed || strings.Contains(err.Error(), token) {
				t.Fatal("SMTP XOAUTH2 失败未脱敏或归类")
			}
		}
	}
}
