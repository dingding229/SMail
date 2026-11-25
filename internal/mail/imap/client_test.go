package imap

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/textproto"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"

	"smail/internal/mail/transport"
	"smail/internal/store"
)

type recordedSession struct {
	imapserver.Session
	record       func(string)
	loginBarrier <-chan struct{}
}

func (s *recordedSession) Login(username, password string) error {
	s.record("LOGIN")
	if s.loginBarrier != nil {
		<-s.loginBarrier
	}
	return s.Session.Login(username, password)
}

func memoryServer(t *testing.T, record func(string), barrier <-chan struct{}) store.ServerConfig {
	t.Helper()
	mem := imapmemserver.New()
	mem.AddUser(imapmemserver.NewUser("fixture", "fixture-pass"))
	server := imapserver.New(&imapserver.Options{
		NewSession: func(_ *imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return &recordedSession{Session: mem.NewSession(), record: record, loginBarrier: barrier}, nil, nil
		},
		InsecureAuth: true,
		Logger:       log.New(io.Discard, "", 0),
	})
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { defer close(done); _ = server.Serve(ln) }()
	t.Cleanup(func() { _ = ln.Close(); _ = server.Close(); <-done })
	return store.ServerConfig{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, Security: "none"}
}

func TestIDBeforeAndAfterLogin(t *testing.T) {
	// go-imap 的内存服务端未实现 ID；用脚本式服务端检查线上命令顺序。
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	trace := make(chan error, 1)
	go func() {
		raw, err := ln.Accept()
		if err != nil {
			trace <- err
			return
		}
		defer raw.Close()
		_ = raw.SetDeadline(time.Now().Add(4 * time.Second))
		trace <- serveID(raw)
	}()
	server := store.ServerConfig{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, Security: "none"}
	cred := transport.Credentials{Username: "fixture", Password: "fixture-pass"}
	client, err := Open(context.Background(), transport.Dialer{AllowLoopback: true}, server, cred, Options{SendID: true, Version: "fixture-version", Timeout: 2 * time.Second})
	if err != nil {
		t.Fatalf("连接测试邮局失败：%v；脚本结果：%v", err, <-trace)
	}
	_ = client.Close()
	if err := <-trace; err != nil {
		t.Fatal(err)
	}
}

func serveID(raw net.Conn) error {
	conn := textproto.NewConn(raw)
	if err := conn.PrintfLine("* OK [CAPABILITY IMAP4rev1 ID] fixture ready"); err != nil {
		return err
	}
	for _, want := range []string{"ID", "LOGIN", "ID"} {
		for {
			line, err := conn.ReadLine()
			if err != nil {
				return fmt.Errorf("等候 %s 命令：%w", want, err)
			}
			tag, command, ok := strings.Cut(line, " ")
			if !ok {
				return errors.New("收到无效的 IMAP 命令")
			}
			if command == "CAPABILITY" {
				if err := conn.PrintfLine("* CAPABILITY IMAP4rev1 ID"); err != nil {
					return err
				}
				if err := conn.PrintfLine("%s OK CAPABILITY", tag); err != nil {
					return err
				}
				continue
			}
			got, args, _ := strings.Cut(command, " ")
			if got != want {
				return fmt.Errorf("IMAP ID/LOGIN 顺序错误：期望 %s", want)
			}
			if want == "ID" {
				if args != `("name" "SMail" "version" "fixture-version")` {
					return errors.New("IMAP ID 参数错误")
				}
				if err := conn.PrintfLine(`* ID ("name" "Fixture")`); err != nil {
					return err
				}
			}
			if err := conn.PrintfLine("%s OK %s", tag, want); err != nil {
				return err
			}
			break
		}
	}
	return nil
}

func TestLoginHasIndependentTimeout(t *testing.T) {
	barrier := make(chan struct{})
	entered := make(chan struct{}, 1)
	server := memoryServer(t, func(step string) {
		if step == "LOGIN" {
			entered <- struct{}{}
		}
	}, barrier)
	defer close(barrier)
	cred := transport.Credentials{Username: "fixture", Password: "fixture-pass"}
	client, err := Open(context.Background(), transport.Dialer{AllowLoopback: true}, server, cred, Options{Timeout: 250 * time.Millisecond})
	var failure *transport.Failure
	if client != nil || !errors.As(err, &failure) || failure.Code != transport.TimedOut || len(entered) != 1 {
		t.Fatalf("登录阶段没有被超时中止：%v", err)
	}
}
