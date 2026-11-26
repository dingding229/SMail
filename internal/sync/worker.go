package sync

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"smail/internal/store"
)

func closeOnCancel(ctx context.Context, c *imapclient.Client) func() {
	var once sync.Once
	closeClient := func() { once.Do(func() { _ = c.Close() }) }
	stop := context.AfterFunc(ctx, closeClient)
	return func() { stop(); closeClient() }
}

func (m *Manager) runSession(w *worker, a *store.Account) (bool, error) {
	updates := make(chan struct{}, 1)
	var watcher *imapclient.Client
	var closeWatcher func()
	defer func() {
		if closeWatcher != nil {
			closeWatcher()
		}
	}()
	pollingOnly := false
	var inbox store.Folder
	var observed mailboxSnapshot
	var nextOther, nextPoll time.Time
	full := true
	synced := false
	for w.ctx.Err() == nil {
		unlock, err := grab(w.ctx, w.gate)
		if err != nil {
			return synced, err
		}
		syncCtx, c, release, err := m.borrowBackground(w.ctx, w, *a, syncWork, true)
		if err != nil {
			unlock()
			if errors.Is(err, errSyncYield) {
				full = true
				continue
			}
			return synced, err
		}
		if !c.Caps().Has(imap.CapIdle) {
			pollingOnly = true
		}
		if full {
			var folders []store.Folder
			folders, err = m.listFolders(syncCtx, *a, c)
			if err == nil {
				inbox = store.Folder{}
				for _, f := range folders {
					if !f.Selectable {
						continue
					}
					var current mailboxSnapshot
					current, err = m.syncFolder(syncCtx, c, &f)
					if err != nil && mailboxGone(err) {
						// LIST 后文件夹可能被另一个客户端移动或删除；下一轮 LIST 校对。
						err = nil
						continue
					}
					if err != nil {
						break
					}
					if f.Role == store.RoleInbox {
						inbox, observed = f, current
					}
				}
			}
			nextOther = time.Now().Add(m.otherInterval(w.ctx))
		} else if inbox.ID != "" {
			var fresh store.Folder
			fresh, err = m.repo.Folder(syncCtx, inbox.ID)
			if err == nil {
				inbox = fresh
				observed, err = m.syncFolder(syncCtx, c, &inbox)
			}
			if mailboxGone(err) || errors.Is(err, store.ErrNotFound) {
				release()
				unlock()
				full = true
				continue
			}
		}
		nextPoll = time.Now().Add(m.cfg.InboxInterval)
		if err == nil {
			m.mark(w, a, "ok", "", true)
		}
		yielded := context.Cause(syncCtx) == errSyncYield
		if err != nil {
			_ = c.Close()
		}
		release()
		unlock()
		if yielded {
			full = true
			continue
		}
		if err != nil {
			return synced, err
		}
		synced = true
		signal(w.previewWake)
		if pollingOnly || inbox.ID == "" {
			if closeWatcher != nil {
				closeWatcher()
				watcher, closeWatcher = nil, nil
			}
			when := nextOther
			if inbox.ID != "" && nextPoll.Before(when) {
				when = nextPoll
			}
			force, err := waitPoll(w, when)
			if err != nil {
				return synced, err
			}
			full = force || !time.Now().Before(nextOther)
			continue
		}
		if watcher == nil {
			watcher, closeWatcher, err = m.watch(w, *a, func() { signal(updates) })
			if err != nil {
				return synced, err
			}
		}
		for {
			selectData, err := watcher.Select(inbox.Path, &imap.SelectOptions{ReadOnly: true, CondStore: watcher.Caps().Has(imap.CapCondStore)}).Wait()
			if mailboxGone(err) {
				full = true
				break
			}
			if err != nil {
				return synced, err
			}
			if snapshot(selectData) != observed {
				// SELECT 与上轮结束之间发生的变更未必会以 IDLE 通知重发。
				full = !time.Now().Before(nextOther)
				break
			}
			reason, err := waitIdle(w, watcher, updates, nextOther)
			if err != nil {
				var protocolErr *imap.Error
				if errors.As(err, &protocolErr) && protocolErr.Type == imap.StatusResponseTypeBad {
					// 少数服务器宣告 IDLE 却拒绝命令，关闭专用连接并回退轮询。
					pollingOnly = true
					full = false
					break
				}
				return synced, err
			}
			if reason == idleRenew {
				continue
			}
			full = reason == idleManual || reason == idleOther || !time.Now().Before(nextOther)
			break
		}
	}
	return synced, w.ctx.Err()
}

func mailboxGone(err error) bool {
	var response *imap.Error
	return errors.As(err, &response) && response.Code == imap.ResponseCodeNonExistent
}

func waitPoll(w *worker, deadline time.Time) (bool, error) {
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	select {
	case <-w.ctx.Done():
		return false, w.ctx.Err()
	case <-w.trigger:
		return true, nil
	case <-timer.C:
		return false, nil
	}
}

type idleReason int

const (
	idleUpdate idleReason = iota
	idleManual
	idleOther
	idleRenew
)

func waitIdle(w *worker, c *imapclient.Client, updates <-chan struct{}, nextOther time.Time) (idleReason, error) {
	idle, err := c.Idle()
	if err != nil {
		return idleUpdate, err
	}
	other := time.NewTimer(time.Until(nextOther))
	defer other.Stop()
	renew := time.NewTimer(25 * time.Minute)
	defer renew.Stop()
	var reason idleReason
	select {
	case <-updates:
		reason = idleUpdate
	case <-w.trigger:
		reason = idleManual
	case <-other.C:
		reason = idleOther
	case <-renew.C:
		reason = idleRenew
	case <-c.Closed():
		err = errors.New("邮件服务器已断开 IDLE")
	case <-w.ctx.Done():
		err = w.ctx.Err()
	}
	if err != nil {
		_ = idle.Close()
		return reason, err
	}
	if err := idle.Close(); err != nil {
		return reason, err
	}
	return reason, idle.Wait()
}
