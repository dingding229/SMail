package main

import (
	"bytes"
	"context"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestDrainStopsListenerBeforeStreamsAndDatabaseLast(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	serve := make(chan error, 1)
	streams, workers := make(chan struct{}), make(chan struct{})
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		<-streams
	})}
	go func() { serve <- srv.Serve(ln) }()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", "http://"+ln.Addr().String(), nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if err := drainServer(ctx, srv, ln, func() {
		if c, err := net.DialTimeout("tcp4", ln.Addr().String(), 100*time.Millisecond); err == nil {
			_ = c.Close()
			t.Error("关闭 SSE 前监听器仍在接受连接")
		}
		close(streams)
	}, func(context.Context) error { <-streams; close(workers); return nil }, func() error {
		select {
		case <-workers:
		default:
			t.Error("关闭数据库早于后台任务")
		}
		return nil
	}, func() {}); err != nil {
		t.Fatal(err)
	}
	<-serve
}

func TestServerErrorLogRedactsBytes(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	_, _ = privateHTTPLog(logger).Write([]byte("Cookie: fixture-secret\nAuthorization: Bearer fixture-token"))
	if strings.Contains(logs.String(), "fixture-") || !strings.Contains(logs.String(), "HTTP 连接或协议处理异常") {
		t.Fatal("底层 HTTP 日志未脱敏")
	}
}
