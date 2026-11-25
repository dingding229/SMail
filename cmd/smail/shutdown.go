package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"time"
)

const shutdownLimit = 30 * time.Second

// 停止监听，再取消 SSE 与后台任务，最后关闭数据库。关闭阶段共用同一截止时间。
func drainServer(ctx context.Context, srv *http.Server, ln net.Listener, stopStreams func(), stopWorkers func(context.Context) error, closeDB func() error, cancelRequests func()) error {
	_ = ln.Close()
	srv.SetKeepAlivesEnabled(false)
	stopStreams()
	workers := make(chan error, 1)
	workerCtx := ctx
	if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) > 2*time.Second {
		var cancel context.CancelFunc
		workerCtx, cancel = context.WithDeadline(ctx, deadline.Add(-2*time.Second))
		defer cancel()
	}
	go func() { workers <- stopWorkers(workerCtx) }()
	end := time.Now().Add(24 * time.Second)
	if deadline, ok := ctx.Deadline(); ok && end.After(deadline) {
		end = deadline
	}
	httpCtx, cancelHTTP := context.WithDeadline(ctx, end)
	errHTTP := srv.Shutdown(httpCtx)
	cancelHTTP()
	// Serve 可能还没注销刚刚关闭的监听器；重复 Close 不代表排空失败。
	if errors.Is(errHTTP, net.ErrClosed) {
		errHTTP = nil
	}
	if errHTTP != nil {
		cancelRequests()
		_ = srv.Close()
	}
	cancelRequests()
	errWorkers := awaitShutdown(workerCtx, workers)
	db := make(chan error, 1)
	go func() { db <- closeDB() }()
	return errors.Join(errHTTP, errWorkers, awaitShutdown(ctx, db))
}

func awaitShutdown(ctx context.Context, ch <-chan error) error {
	select {
	case err := <-ch:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// net/http 可能把协议错误或 panic 的原始文本交给 ErrorLog；不转储输入。
func privateHTTPLog(logger *slog.Logger) io.Writer { return httpLog{logger} }

type httpLog struct{ logger *slog.Logger }

func (w httpLog) Write(p []byte) (int, error) {
	w.logger.Error("HTTP 连接或协议处理异常")
	return len(p), nil
}
