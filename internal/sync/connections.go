package sync

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/emersion/go-imap/v2/imapclient"

	"smail/internal/mail/transport"
	"smail/internal/store"
)

const connectionIdleTTL = 2 * time.Minute

type accountConnections struct {
	idleWatcher chan struct{}
	mu          sync.Mutex
	available   []*pooledIMAP
	slotsMu     sync.Mutex
	capacity    int
	active      map[*workLease]struct{}
	waiting     [4]int
	changed     chan struct{}
}
type pooledIMAP struct {
	client *imapclient.Client
	owner  *worker
	timer  *time.Timer
}
type workerKey struct{}

func newAccountConnections(limit int) *accountConnections {
	return &accountConnections{capacity: limit, active: make(map[*workLease]struct{}), changed: make(chan struct{}), idleWatcher: make(chan struct{}, 1)}
}

func (p *accountConnections) removeIdle(entry *pooledIMAP) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i, candidate := range p.available {
		if candidate == entry {
			p.available = append(p.available[:i], p.available[i+1:]...)
			_ = entry.client.Close()
			return
		}
	}
}

func (p *accountConnections) clear(owner *worker) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := len(p.available) - 1; i >= 0; i-- {
		entry := p.available[i]
		if entry.owner == owner {
			entry.timer.Stop()
			_ = entry.client.Close()
			p.available = append(p.available[:i], p.available[i+1:]...)
		}
	}
}

type workPriority uint8

const (
	foregroundWork workPriority = iota
	syncWork
	summaryWork
	prefetchWork
)

type workLease struct {
	priority workPriority
	cancel   context.CancelCauseFunc
	yielding bool
}

var errSyncYield = errors.New("为前台请求让出同步连接")

func (p *accountConnections) notifySlotsLocked() {
	close(p.changed)
	p.changed = make(chan struct{})
}

// claimWork 按优先级授予槽位。前台可取消最低优先级的后台连接；绝不打断另一前台或写回。
func (p *accountConnections) claimWork(ctx context.Context, priority workPriority, cancel context.CancelCauseFunc, wait bool) (func(), error) {
	p.slotsMu.Lock()
	if wait {
		p.waiting[priority]++
	}
	defer func() {
		if wait {
			p.waiting[priority]--
			p.notifySlotsLocked()
		}
		p.slotsMu.Unlock()
	}()
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		higherWaiting := false
		for i := workPriority(0); i < priority; i++ {
			higherWaiting = higherWaiting || p.waiting[i] > 0
		}
		if !higherWaiting && len(p.active) < p.capacity {
			lease := &workLease{priority: priority, cancel: cancel}
			p.active[lease] = struct{}{}
			return func() { p.slotsMu.Lock(); delete(p.active, lease); p.notifySlotsLocked(); p.slotsMu.Unlock() }, nil
		}
		if !wait {
			return nil, errPreviewYield
		}
		if !higherWaiting {
			var victim *workLease
			releasedSoon := false
			for active := range p.active {
				if active.yielding {
					releasedSoon = true
				}
				if active.cancel != nil && active.priority > priority && (victim == nil || active.priority > victim.priority) {
					victim = active
				}
			}
			if victim != nil && !releasedSoon {
				victim.yielding = true
				cause := errPreviewYield
				if victim.priority == syncWork {
					cause = errSyncYield
				}
				victim.cancel(cause)
			}
		}
		ready := p.changed
		p.slotsMu.Unlock()
		select {
		case <-ready:
		case <-ctx.Done():
		}
		p.slotsMu.Lock()
	}
}

func (m *Manager) borrow(ctx context.Context, w *worker, a store.Account) (*imapclient.Client, func(), error) {
	return m.borrowTimed(ctx, w, a, nil)
}

func (m *Manager) borrowTimed(ctx context.Context, w *worker, a store.Account, tm *bodyTiming) (*imapclient.Client, func(), error) {
	if w == nil || w.account.ID != a.ID || w.account.Revision != a.Revision {
		return nil, nil, ErrInactive
	}
	return m.borrowWork(ctx, w, a, foregroundWork, nil, true, tm)
}

func (m *Manager) tryBorrowPreview(ctx context.Context, w *worker) (context.Context, *imapclient.Client, func(), error) {
	return m.borrowBackground(ctx, w, w.account, summaryWork, false)
}

func (m *Manager) borrowBackground(ctx context.Context, w *worker, a store.Account, priority workPriority, wait bool) (context.Context, *imapclient.Client, func(), error) {
	ctx, cancel := context.WithCancelCause(ctx)
	c, release, err := m.borrowWork(ctx, w, a, priority, cancel, wait, nil)
	if err != nil {
		if cause := context.Cause(ctx); cause == errPreviewYield || cause == errSyncYield {
			err = cause
		}
		cancel(nil)
		return ctx, nil, nil, err
	}
	return ctx, c, func() { release(); cancel(nil) }, nil
}

func (m *Manager) borrowWork(ctx context.Context, w *worker, a store.Account, priority workPriority, cancel context.CancelCauseFunc, wait bool, tm *bodyTiming) (*imapclient.Client, func(), error) {
	p := w.connections
	start := time.Now()
	unlock, err := p.claimWork(ctx, priority, cancel, wait)
	if tm != nil {
		tm.slot = time.Since(start)
	}
	if err != nil {
		return nil, nil, err
	}
	var client *imapclient.Client
	start = time.Now()
	p.mu.Lock()
	for len(p.available) > 0 {
		i := len(p.available) - 1
		entry := p.available[i]
		p.available = p.available[:i]
		if !entry.timer.Stop() || entry.owner != w || clientClosed(entry.client) {
			_ = entry.client.Close()
			continue
		}
		client = entry.client
		break
	}
	p.mu.Unlock()
	if tm != nil {
		tm.pool = time.Since(start)
		tm.connection = "reused"
	}
	if client == nil {
		if tm != nil {
			tm.connection = "new"
		}
		start = time.Now()
		client, err = m.open(ctx, a, nil)
		if tm != nil {
			tm.connect = time.Since(start)
		}
		if err != nil {
			unlock()
			return nil, nil, err
		}
	}
	stop := context.AfterFunc(ctx, func() { _ = client.Close() })
	return client, func() {
		defer unlock()
		p.mu.Lock()
		defer p.mu.Unlock()
		if !stop() || ctx.Err() != nil || w.ctx.Err() != nil || clientClosed(client) {
			_ = client.Close()
			return
		}
		// 空闲条目随 worker 生命周期失效，并在空闲超时后释放服务端连接。
		entry := &pooledIMAP{client: client, owner: w}
		entry.timer = time.AfterFunc(connectionIdleTTL, func() { p.removeIdle(entry) })
		p.available = append(p.available, entry)
	}, nil
}

func clientClosed(c *imapclient.Client) bool {
	select {
	case <-c.Closed():
		return true
	default:
		return false
	}
}

func (m *Manager) borrowForeground(ctx context.Context, a store.Account) (*imapclient.Client, func(), error) {
	w, _ := ctx.Value(workerKey{}).(*worker)
	return m.borrow(ctx, w, a)
}

func (m *Manager) watch(w *worker, a store.Account, notify func()) (*imapclient.Client, func(), error) {
	unlock, err := grab(w.ctx, w.connections.idleWatcher)
	if err != nil {
		return nil, nil, err
	}
	c, err := m.open(w.ctx, a, notify)
	if err != nil {
		unlock()
		return nil, nil, err
	}
	closeClient := closeOnCancel(w.ctx, c)
	return c, func() { closeClient(); unlock() }, nil
}

// WithIMAPProbe 给既有账户的候选配置测试保留工作槽，但不复用旧凭据的连接。
// 槽位忙时立即失败，避免账户改密持有凭据锁时等待使用旧配置的连接。
func (m *Manager) WithIMAPProbe(ctx context.Context, id string, probe func(context.Context) error) error {
	m.mu.Lock()
	if m.stopped || m.ctx.Err() != nil {
		m.mu.Unlock()
		return ErrInactive
	}
	w := m.workers[id]
	if w == nil {
		m.mu.Unlock()
		return probe(ctx)
	}
	m.wg.Add(1)
	m.mu.Unlock()
	defer m.wg.Done()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(w.ctx, cancel)
	defer stop()
	p := w.connections
	unlock, err := p.claimWork(ctx, foregroundWork, nil, false)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return &transport.Failure{Code: transport.ConnectFailed, Message: "IMAP 工作连接暂满，请稍后重试账户连通性测试"}
	}
	defer unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	p.mu.Lock()
	if n := len(p.available); n > 0 {
		entry := p.available[n-1]
		entry.timer.Stop()
		_ = entry.client.Close()
		p.available = p.available[:n-1]
	}
	p.mu.Unlock()
	return probe(ctx)
}
