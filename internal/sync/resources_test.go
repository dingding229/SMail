package sync

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2/imapclient"

	"smail/internal/mail/transport"
	"smail/internal/store"
)

func TestIMAPPoolLimitsAndReusesPerAccount(t *testing.T) {
	cfg, open := fixtureServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := store.Account{ID: "a", IMAP: cfg}
	var dials atomic.Int32
	m := New(ctx, nil, func(ctx context.Context, a store.Account, notify func()) (*imapclient.Client, error) {
		dials.Add(1)
		return open(ctx, a, notify)
	}, Config{}, testLogger())
	w := &worker{account: a, ctx: ctx, connections: newAccountConnections(m.cfg.WorkConnections)}
	t.Cleanup(func() { w.connections.clear(w) })
	m.workers[a.ID] = w
	first, putFirst, err := m.borrow(ctx, w, a)
	must(t, err)
	_, putSecond, err := m.borrow(ctx, w, a)
	must(t, err)
	_, putWatch, err := m.watch(w, a, func() {})
	must(t, err)
	short, stop := context.WithTimeout(ctx, 50*time.Millisecond)
	defer stop()
	if _, _, err := m.borrow(short, w, a); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("第三个工作连接没有等待限额")
	}
	if dials.Load() != 3 {
		t.Fatal("工作连接和 IDLE 合计不得超过三条")
	}
	var failure *transport.Failure
	err = m.WithIMAPProbe(ctx, a.ID, func(context.Context) error { t.Fatal("无可用槽位时不应发起连通性测试"); return nil })
	if !errors.As(err, &failure) || failure.Code != transport.ConnectFailed {
		t.Fatal("连通性测试绕过了连接上限")
	}
	putFirst()
	c, putAgain, err := m.borrow(ctx, w, a)
	must(t, err)
	if c != first || dials.Load() != 3 {
		t.Fatal("未复用已认证的工作连接")
	}
	putAgain()
	putSecond()
	putWatch()
	probe := false
	must(t, m.WithIMAPProbe(ctx, a.ID, func(context.Context) error { probe = true; return nil }))
	if !probe {
		t.Fatal("已释放槽位时应允许既有账户连通性测试")
	}
	w.connections.clear(w)
	if !clientClosed(first) {
		t.Fatal("账户配置失效后连接未关闭")
	}
}

func TestBodyFetchCoalescesAndSurvivesCallerCancellation(t *testing.T) {
	ctx := context.Background()
	db := testDB(t)
	a := store.Account{ID: "a", Enabled: true}
	must(t, db.SaveAccount(ctx, a))
	a, err := db.Account(ctx, a.ID)
	must(t, err)
	must(t, db.SaveFolder(ctx, store.Folder{ID: "f", AccountID: a.ID, Role: store.RoleInbox, Path: "INBOX"}))
	must(t, db.SaveMessage(ctx, store.Message{ID: "m", AccountID: a.ID, FolderID: "f", Date: time.Now(), UID: 1, UIDValidity: 1}))
	entered, unblock := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	upstreamErr := errors.New("测试上游不可用")
	m := New(ctx, db, func(ctx context.Context, _ store.Account, _ func()) (*imapclient.Client, error) {
		if calls.Add(1) == 1 {
			close(entered)
		}
		select {
		case <-unblock:
			return nil, upstreamErr
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}, Config{}, testLogger())
	wctx, cancelWorker := context.WithCancel(m.ctx)
	m.workers[a.ID] = &worker{account: a, ctx: wctx, cancel: cancelWorker, gate: make(chan struct{}, 1), connections: newAccountConnections(2)}
	t.Cleanup(func() { _ = m.Stop(context.Background()) })
	first, cancelFirst := context.WithCancel(ctx)
	defer cancelFirst()
	one, two := make(chan error, 1), make(chan error, 1)
	go func() { _, err := m.FetchBody(first, "m"); one <- err }()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("未开始加载正文")
	}
	go func() { _, err := m.FetchBody(ctx, "m"); two <- err }()
	waitUntil(t, 2*time.Second, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.bodyFlights["m"] != nil && m.bodyFlights["m"].waiters == 2
	})
	cancelFirst()
	if err := <-one; !errors.Is(err, context.Canceled) {
		t.Fatal("取消的请求应立即退出")
	}
	close(unblock)
	if err := <-two; !errors.Is(err, upstreamErr) || calls.Load() != 1 {
		t.Fatal("并发正文请求未复用上游结果")
	}
}

func TestPreviewYieldsToForegroundOnLastSlot(t *testing.T) {
	p := newAccountConnections(1)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	preview, interrupt := context.WithCancelCause(ctx)
	defer interrupt(nil)
	release, err := p.claimWork(preview, summaryWork, interrupt, false)
	must(t, err)
	opened := make(chan error, 1)
	go func() {
		free, err := p.claimWork(ctx, foregroundWork, nil, true)
		if err == nil {
			free()
		}
		opened <- err
	}()
	select {
	case <-preview.Done():
	case <-ctx.Done():
		t.Fatal("前台请求未抢占后台摘要")
	}
	if context.Cause(preview) != errPreviewYield {
		t.Fatal("摘要抢占原因不符")
	}
	release()
	must(t, <-opened)
}
