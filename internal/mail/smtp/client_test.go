package smtp

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/textproto"
	"strings"
	"testing"
	"time"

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
