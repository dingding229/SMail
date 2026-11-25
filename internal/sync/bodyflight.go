package sync

import (
	"context"
	"time"

	"smail/internal/store"
)

type bodyFlight struct {
	done    chan struct{}
	cancel  context.CancelFunc
	waiters int
	item    store.Message
	err     error
}

// 每封邮件最多一次上游 FETCH。某一请求取消不会影响其他订阅者；最后一个退出才中止上游。
func (m *Manager) joinBody(ctx context.Context, id string) (store.Message, error) {
	m.mu.Lock()
	if m.stopped || m.ctx.Err() != nil {
		m.mu.Unlock()
		return store.Message{}, ErrInactive
	}
	f := m.bodyFlights[id]
	if f == nil {
		work, cancel := context.WithTimeout(m.ctx, 45*time.Second)
		f = &bodyFlight{done: make(chan struct{}), cancel: cancel}
		m.bodyFlights[id] = f
		m.wg.Add(1)
		go func(f *bodyFlight) {
			defer m.wg.Done()
			defer f.cancel()
			item, err := m.fetchBody(work, id)
			m.mu.Lock()
			f.item, f.err = item, err
			if m.bodyFlights[id] == f {
				delete(m.bodyFlights, id)
			}
			close(f.done)
			m.mu.Unlock()
		}(f)
	}
	f.waiters++
	m.mu.Unlock()
	select {
	case <-ctx.Done():
		m.mu.Lock()
		f.waiters--
		if f.waiters == 0 && m.bodyFlights[id] == f {
			delete(m.bodyFlights, id)
			f.cancel()
		}
		m.mu.Unlock()
		return store.Message{}, ctx.Err()
	case <-f.done:
		return f.item, f.err
	}
}
