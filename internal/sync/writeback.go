package sync

import (
	"context"
	"errors"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"smail/internal/store"
)

var ErrNoTrash = errors.New("邮箱没有可用的回收站，未删除邮件")
var ErrUnsafeExpunge = errors.New("服务器不支持按 UID 清除，且已有其他待删除邮件")

// SetFlags 只管理已读和星标；nil 表示保留该旗标。
func (m *Manager) SetFlags(ctx context.Context, id string, seen, starred *bool) error {
	first, err := m.repo.Message(ctx, id)
	if err != nil {
		return err
	}
	ctx, finish, err := m.foreground(ctx, first.AccountID)
	if err != nil {
		return err
	}
	defer finish()
	item, err := m.repo.Message(ctx, id)
	if err != nil {
		return err
	}
	before, after := item.Flags, item.Flags
	if seen != nil {
		after.Seen = *seen
	}
	if starred != nil {
		after.Flagged = *starred
	}
	if before == after {
		return nil
	}
	folder, err := m.repo.Folder(ctx, item.FolderID)
	if err != nil {
		return err
	}
	if err := m.repo.SetMessageFlags(ctx, id, after); err != nil {
		return err
	}
	event := Event{Kind: FlagsChanged, AccountID: item.AccountID, FolderID: item.FolderID, MessageID: id, Flags: after}
	m.publish(ctx, event)
	perform := func() error {
		if err := m.counts(ctx, &folder); err != nil {
			return err
		}
		c, _, closeClient, err := m.openMessage(ctx, item, false)
		if err != nil {
			return err
		}
		defer closeClient()
		uid := imap.UIDSetNum(imap.UID(item.UID))
		if err := ensureUID(c, uid); err != nil {
			return err
		}
		var add, remove []imap.Flag
		for _, change := range []struct {
			old, now bool
			flag     imap.Flag
		}{{before.Seen, after.Seen, imap.FlagSeen}, {before.Flagged, after.Flagged, imap.FlagFlagged}} {
			if change.old == change.now {
				continue
			}
			if change.now {
				add = append(add, change.flag)
			} else {
				remove = append(remove, change.flag)
			}
		}
		if len(add) > 0 {
			if err := storeFlags(c, uid, imap.StoreFlagsAdd, add...); err != nil {
				return err
			}
		}
		if len(remove) > 0 {
			if err := storeFlags(c, uid, imap.StoreFlagsDel, remove...); err != nil {
				if len(add) > 0 && ctx.Err() == nil {
					_ = storeFlags(c, uid, imap.StoreFlagsDel, add...)
				}
				return err
			}
		}
		return nil
	}
	if err := perform(); err != nil {
		restore, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		restoreErr := m.repo.SetMessageFlags(restore, id, before)
		if restoreErr == nil {
			event.Flags = before
			m.publish(restore, event)
			restoreErr = m.counts(restore, &folder)
		}
		return errors.Join(err, restoreErr)
	}
	return nil
}

func storeFlags(c *imapclient.Client, uid imap.UIDSet, op imap.StoreFlagsOp, flags ...imap.Flag) error {
	return c.Store(uid, &imap.StoreFlags{Op: op, Silent: true, Flags: flags}, nil).Close()
}

func ensureUID(c *imapclient.Client, uid imap.UIDSet) error {
	found, err := c.Fetch(uid, &imap.FetchOptions{UID: true}).Collect()
	if err != nil {
		return err
	}
	if len(found) != 1 {
		return ErrStale
	}
	return nil
}

func (m *Manager) Move(ctx context.Context, id, destinationID string) error {
	return m.relocate(ctx, id, destinationID, false)
}

func (m *Manager) Delete(ctx context.Context, id string) error {
	return m.relocate(ctx, id, "", true)
}

func (m *Manager) relocate(ctx context.Context, id, destinationID string, remove bool) error {
	initial, err := m.repo.Message(ctx, id)
	if err != nil {
		return err
	}
	ctx, finish, err := m.foreground(ctx, initial.AccountID)
	if err != nil {
		return err
	}
	defer finish()
	item, err := m.repo.Message(ctx, id)
	if err != nil {
		return err
	}
	source, err := m.repo.Folder(ctx, item.FolderID)
	if err != nil {
		return err
	}
	var destination store.Folder
	permanent := remove && source.Role == store.RoleTrash
	if !permanent {
		if remove {
			folders, err := m.repo.Folders(ctx, item.AccountID)
			if err != nil {
				return err
			}
			for _, f := range folders {
				if f.Role == store.RoleTrash && f.Selectable {
					destination = f
					break
				}
			}
			if destination.ID == "" {
				return ErrNoTrash
			}
		} else {
			destination, err = m.repo.Folder(ctx, destinationID)
			if err != nil {
				return err
			}
			if destination.AccountID != item.AccountID || !destination.Selectable {
				return store.ErrInvalid
			}
		}
		if destination.ID == source.ID {
			return nil
		}
	}
	attachments, err := m.repo.Attachments(ctx, id)
	if err != nil {
		return err
	}
	if err := m.repo.DeleteMessage(ctx, id); err != nil {
		return err
	}
	m.publish(ctx, Event{Kind: MessageRemoved, AccountID: item.AccountID, FolderID: source.ID, MessageID: id})
	perform := func() error {
		if err := m.counts(ctx, &source); err != nil {
			return err
		}
		c, _, closeClient, err := m.openMessage(ctx, item, false)
		if err != nil {
			return err
		}
		defer closeClient()
		uid := imap.UIDSetNum(imap.UID(item.UID))
		if err := ensureUID(c, uid); err != nil {
			return err
		}
		if permanent {
			return deleteRemote(c, uid, imap.UID(item.UID))
		}
		if c.Caps().Has(imap.CapMove) {
			if _, err = c.Move(uid, destination.Path).Wait(); err != nil {
				return err
			}
		} else {
			// 等待 COPY 成功后才标记删除，避免流水线执行失败时丢掉源邮件。
			if err := checkExpunge(c, imap.UID(item.UID)); err != nil {
				return err
			}
			if _, err = c.Copy(uid, destination.Path).Wait(); err != nil {
				return err
			}
			if err := deleteRemote(c, uid, imap.UID(item.UID)); err != nil {
				return err
			}
		}
		// 远端操作已承诺，不因后续刷新失败而复活源邮件。
		if _, err := m.syncFolder(ctx, c, &destination); err != nil {
			m.log.WarnContext(ctx, "移动后刷新目标文件夹失败", "account_id", item.AccountID)
		}
		return nil
	}
	if err := perform(); err != nil {
		restore, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		restoreErr := m.repo.SaveMessageBody(restore, item, attachments)
		if restoreErr == nil {
			m.publish(restore, Event{Kind: MessageRestored, AccountID: item.AccountID, FolderID: source.ID, MessageID: id})
			restoreErr = m.counts(restore, &source)
		}
		return errors.Join(err, restoreErr)
	}
	m.Request(item.AccountID)
	return nil
}

func checkExpunge(c *imapclient.Client, uid imap.UID) error {
	if c.Caps().Has(imap.CapUIDPlus) {
		return nil
	}
	deleted, err := c.UIDSearch(&imap.SearchCriteria{Flag: []imap.Flag{imap.FlagDeleted}}, nil).Wait()
	if err != nil {
		return err
	}
	for _, other := range deleted.AllUIDs() {
		if other != uid {
			return ErrUnsafeExpunge
		}
	}
	return nil
}

func deleteRemote(c *imapclient.Client, set imap.UIDSet, uid imap.UID) error {
	if err := checkExpunge(c, uid); err != nil {
		return err
	}
	if err := storeFlags(c, set, imap.StoreFlagsAdd, imap.FlagDeleted); err != nil {
		return err
	}
	var err error
	if c.Caps().Has(imap.CapUIDPlus) {
		err = c.UIDExpunge(set).Close()
	} else {
		if err = checkExpunge(c, uid); err == nil {
			err = c.Expunge().Close()
		}
	}
	if err != nil {
		_ = storeFlags(c, set, imap.StoreFlagsDel, imap.FlagDeleted)
	}
	return err
}
