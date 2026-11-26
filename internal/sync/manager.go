// Package sync 同步 IMAP 文件夹、邮件元数据及按需正文，并提供服务器写回入口。
package sync

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/emersion/go-imap/v2/imapclient"

	"smail/internal/mail/transport"
	"smail/internal/settings"
	"smail/internal/store"
)

type Repository interface {
	store.AccountRepository
	store.FolderRepository
	store.MessageRepository
	store.AttachmentRepository
	store.SettingsRepository
	store.SyncRepository
}

type Connector func(context.Context, store.Account, func()) (*imapclient.Client, error)

type Config struct {
	InitialLimit        int
	WorkConnections     int
	DisableBodyPrefetch bool
	InboxInterval       time.Duration
	Notifier            Notifier
	HasQuirk            func(store.Account, string) bool
	ProviderID          func(store.Account) string
}

type Manager struct {
	repo               Repository
	open               Connector
	cfg                Config
	log                *slog.Logger
	ctx                context.Context
	cancel             context.CancelFunc
	mu                 sync.Mutex
	workers            map[string]*worker
	bodyFlights        map[string]*bodyFlight
	wg                 sync.WaitGroup
	stopped            bool
	otpBackfillStarted bool
	done               chan struct{}
}

type worker struct {
	account     store.Account
	ctx         context.Context
	cancel      context.CancelFunc
	gate        chan struct{}
	trigger     chan struct{}
	previewWake chan struct{}
	connections *accountConnections
}

func New(parent context.Context, repo Repository, open Connector, cfg Config, log *slog.Logger) *Manager {
	if cfg.WorkConnections < 1 {
		cfg.WorkConnections = 2
	}
	if cfg.InitialLimit < 1 {
		cfg.InitialLimit = 500
	}
	if cfg.InboxInterval <= 0 {
		cfg.InboxInterval = 2 * time.Minute
	}
	if cfg.Notifier == nil {
		cfg.Notifier = NoopNotifier{}
	}
	if cfg.HasQuirk == nil {
		cfg.HasQuirk = func(store.Account, string) bool { return false }
	}
	if cfg.ProviderID == nil {
		cfg.ProviderID = func(store.Account) string { return "custom" }
	}
	if log == nil {
		log = slog.Default()
	}
	ctx, cancel := context.WithCancel(parent)
	return &Manager{repo: repo, open: open, cfg: cfg, log: log, ctx: ctx, cancel: cancel, workers: make(map[string]*worker), bodyFlights: make(map[string]*bodyFlight), done: make(chan struct{})}
}

func (m *Manager) Start() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	accounts, err := m.repo.Accounts(m.ctx)
	if err != nil {
		return err
	}
	for _, a := range accounts {
		m.reconcile(a)
	}
	if repo, ok := m.repo.(store.OTPBackfillRepository); ok && !m.otpBackfillStarted && !m.stopped {
		m.otpBackfillStarted = true
		m.wg.Add(1)
		go func() { defer m.wg.Done(); m.runOTPBackfill(repo) }()
	}
	return nil
}

func (m *Manager) AccountChanged(id string) {
	m.mu.Lock()
	if m.stopped || m.ctx.Err() != nil {
		m.mu.Unlock()
		return
	}
	a, err := m.repo.Account(m.ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		a = store.Account{ID: id}
	} else if err != nil {
		m.mu.Unlock()
		m.log.Warn("读取同步账户失败", "account_id", id)
		return
	}
	old := m.workers[id]
	disabled := old != nil && old.account.Enabled && a.Revision > 0 && !a.Enabled
	m.reconcile(a)
	m.mu.Unlock()
	if a.Revision == 0 {
		m.publish(m.ctx, Event{Kind: AccountRemoved, AccountID: id})
	}
	if disabled {
		m.publish(m.ctx, Event{Kind: AccountStatusChanged, AccountID: id, Status: "disabled", LastError: a.LastError})
	}
}

// reconcile 在管理器锁内运行；旧、新 worker 共用写入令牌。
func (m *Manager) reconcile(a store.Account) {
	if m.stopped || m.ctx.Err() != nil {
		return
	}
	old := m.workers[a.ID]
	if old != nil && a.Enabled && old.account.Revision == a.Revision {
		return
	}
	gate := make(chan struct{}, 1)
	connections := newAccountConnections(m.cfg.WorkConnections)
	if old != nil {
		gate = old.gate
		old.cancel()
		connections = old.connections
		connections.clear(old)
		delete(m.workers, a.ID)
	}
	if !a.Enabled && a.Revision == 0 {
		return
	}
	ctx, cancel := context.WithCancel(m.ctx)
	w := &worker{account: a, ctx: ctx, cancel: cancel, gate: gate, connections: connections, trigger: make(chan struct{}, 1), previewWake: make(chan struct{}, 1)}
	m.workers[a.ID] = w
	if a.Enabled && !a.SyncAuthBlocked && a.Status != "auth_error" {
		m.wg.Add(2)
		go func() { defer m.wg.Done(); m.run(w) }()
		go func() { defer m.wg.Done(); m.runPreviews(w) }()
	}
}

func signal(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

func (m *Manager) Request(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if w := m.workers[id]; w != nil && w.account.Enabled {
		signal(w.trigger)
	}
}

// Reschedule 唤醒正在等待的 worker，重新读取轮询间隔并计算下次执行时间。
func (m *Manager) Reschedule() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, w := range m.workers {
		if w.account.Enabled && !w.account.SyncAuthBlocked {
			signal(w.trigger)
		}
	}
}

func (m *Manager) Stop(ctx context.Context) error {
	m.mu.Lock()
	if !m.stopped {
		m.stopped = true
		m.cancel()
		for _, w := range m.workers {
			w.connections.clear(w)
		}
		go func() { m.wg.Wait(); close(m.done) }()
	}
	m.mu.Unlock()
	select {
	case <-m.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func grab(ctx context.Context, gate chan struct{}) (func(), error) {
	select {
	case gate <- struct{}{}:
		if err := ctx.Err(); err != nil {
			<-gate
			return nil, err
		}
		return func() { <-gate }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (m *Manager) otherInterval(ctx context.Context) time.Duration {
	values, err := settings.Read(ctx, m.repo)
	if err != nil || values.SyncIntervalMinutes < 1 || values.SyncIntervalMinutes > 1440 {
		return 5 * time.Minute
	}
	return time.Duration(values.SyncIntervalMinutes) * time.Minute
}

func (m *Manager) publish(ctx context.Context, event Event) { m.cfg.Notifier.Notify(ctx, event) }

func (m *Manager) mark(w *worker, a *store.Account, status, message string, synced bool) {
	var at *time.Time
	if synced {
		now := time.Now().UTC()
		at = &now
	}
	if a.Status == status && a.LastError == message && at == nil {
		return
	}
	if err := m.repo.SetSyncStatus(w.ctx, *a, status, message, at); err != nil {
		return
	}
	changed := a.Status != status || a.LastError != message
	a.Status, a.LastError = status, message
	if changed {
		m.publish(w.ctx, Event{Kind: AccountStatusChanged, AccountID: a.ID, Status: status, LastError: message})
	}
}

// logUpstream 记录可诊断的错误分类和服务商；不记录邮箱、原始响应或命令参数。
func (m *Manager) logUpstream(ctx context.Context, message, accountID string, err error) {
	provider := "custom"
	if a, e := m.repo.Account(ctx, accountID); e == nil {
		provider = m.cfg.ProviderID(a)
	}
	m.log.WarnContext(ctx, message, "account_id", accountID, "provider", provider, "cause", transport.UpstreamCause(err))
}

func (m *Manager) run(w *worker) {
	a := w.account
	backoff := time.Second
	for w.ctx.Err() == nil {
		m.mark(w, &a, "syncing", "", false)
		synced, err := m.runSession(w, &a)
		if w.ctx.Err() != nil {
			return
		}
		if synced {
			backoff = time.Second
		}
		var failure *transport.Failure
		if errors.As(err, &failure) && failure.Code == transport.AuthFailed {
			m.log.Warn("邮箱同步认证失败", "account_id", a.ID, "provider", m.cfg.ProviderID(a), "cause", transport.UpstreamCause(err))
			m.mark(w, &a, "auth_error", failure.Message, false)
			return
		}
		message := "邮箱同步失败，将稍后重试"
		if errors.As(err, &failure) {
			message = failure.Message
		}
		m.mark(w, &a, "error", message, false)
		m.log.Warn("邮箱同步暂时失败", "account_id", a.ID, "provider", m.cfg.ProviderID(a), "cause", transport.UpstreamCause(err), "retry_in", backoff)
		timer := time.NewTimer(backoff)
		select {
		case <-timer.C:
		case <-w.trigger:
		case <-w.ctx.Done():
		}
		timer.Stop()
		backoff = min(2*backoff, 15*time.Minute)
	}
}
