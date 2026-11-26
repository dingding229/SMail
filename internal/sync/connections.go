package sync

import (
	"context"
	"sync"
	"time"

	"github.com/emersion/go-imap/v2/imapclient"

	"smail/internal/mail/transport"
	"smail/internal/store"
)

const connectionIdleTTL = 2 * time.Minute

type accountConnections struct {
	work, idleWatcher chan struct{}
	mu                sync.Mutex
	priority          sync.Mutex
	cancelPreview     context.CancelCauseFunc
	available         []*pooledIMAP
}
type pooledIMAP struct {
	client *imapclient.Client
	owner  *worker
	timer  *time.Timer
}
type workerKey struct{}

func newAccountConnections(limit int) *accountConnections {
	return &accountConnections{work: make(chan struct{}, limit), idleWatcher: make(chan struct{}, 1)}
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

func (m *Manager) borrow(ctx context.Context, w *worker, a store.Account) (*imapclient.Client, func(), error) {
	if w == nil || w.account.ID != a.ID || w.account.Revision != a.Revision {
		return nil, nil, ErrInactive
	}
	return m.borrowWork(ctx, w, a, nil)
}

func (m *Manager) tryBorrowPreview(ctx context.Context, w *worker) (context.Context, *imapclient.Client, func(), error) {
	ctx, cancel := context.WithCancelCause(ctx)
	c, release, err := m.borrowWork(ctx, w, w.account, cancel)
	if err != nil {
		if cause := context.Cause(ctx); cause == errPreviewYield {
			err = cause
		}
		cancel(nil)
		return ctx, nil, nil, err
	}
	return ctx, c, func() { release(); cancel(nil) }, nil
}

func (p *accountConnections) workSlot(ctx context.Context, preview context.CancelCauseFunc) (func(), error) {
	p.priority.Lock()
	if preview != nil && p.cancelPreview != nil {
		p.priority.Unlock()
		return nil, errPreviewYield
	}
	select {
	case p.work <- struct{}{}:
		if preview != nil {
			p.cancelPreview = preview
		}
		p.priority.Unlock()
		release := func() {
			p.priority.Lock()
			if preview != nil {
				p.cancelPreview = nil
			}
			<-p.work
			p.priority.Unlock()
		}
		if err := ctx.Err(); err != nil {
			release()
			return nil, err
		}
		return release, nil
	default:
		if preview != nil {
			p.priority.Unlock()
			return nil, errPreviewYield
		}
		// 主同步和前台可抢占正在使用最后一个槽位的摘要 FETCH。
		if p.cancelPreview != nil {
			p.cancelPreview(errPreviewYield)
		}
		p.priority.Unlock()
		return grab(ctx, p.work)
	}
}

func (m *Manager) borrowWork(ctx context.Context, w *worker, a store.Account, preview context.CancelCauseFunc) (*imapclient.Client, func(), error) {
	p := w.connections
	unlock, err := p.workSlot(ctx, preview)
	if err != nil {
		return nil, nil, err
	}
	var client *imapclient.Client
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
	if client == nil {
		client, err = m.open(ctx, a, nil)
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
	select {
	case p.work <- struct{}{}:
		defer func() { <-p.work }()
	case <-ctx.Done():
		return ctx.Err()
	default:
		return &transport.Failure{Code: transport.ConnectFailed, Message: "IMAP 工作连接暂满，请稍后重试账户连通性测试"}
	}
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
