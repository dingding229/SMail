package sync

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"smail/internal/store"
)

type BatchAction string

const (
	MarkRead   BatchAction = "markRead"
	MarkUnread BatchAction = "markUnread"
	Star       BatchAction = "star"
	Unstar     BatchAction = "unstar"
	Remove     BatchAction = "delete"
	Relocate   BatchAction = "move"
	Archive    BatchAction = "archive"
	MarkSpam   BatchAction = "markSpam"
)

var ErrNoRole = errors.New("该账户没有可用的归档或垃圾邮件文件夹")

type batchGroup struct {
	source, dst store.Folder
	items       []store.Message
}
type savedItem struct {
	message     store.Message
	attachments []store.Attachment
}

// Batch 在每账户复用连接，并按源邮箱和目标分组发送 UID 集合。UID 不能跨邮箱用在一个命令中。
func (m *Manager) Batch(ctx context.Context, ids []string, action BatchAction, target string) map[string]error {
	result := make(map[string]error, len(ids))
	byAccount := make(map[string][]string)
	var accounts []string
	for _, id := range ids {
		item, err := m.repo.Message(ctx, id)
		if err != nil {
			result[id] = err
			continue
		}
		if _, exists := byAccount[item.AccountID]; !exists {
			accounts = append(accounts, item.AccountID)
		}
		byAccount[item.AccountID] = append(byAccount[item.AccountID], id)
	}
	for _, account := range accounts {
		m.batchAccount(ctx, account, byAccount[account], action, target, result)
	}
	return result
}

func (m *Manager) batchAccount(ctx context.Context, accountID string, ids []string, action BatchAction, target string, result map[string]error) {
	failAll := func(err error) {
		for _, id := range ids {
			result[id] = err
		}
	}
	ctx, finish, err := m.foreground(ctx, accountID)
	if err != nil {
		failAll(err)
		return
	}
	defer finish()
	a, err := m.repo.Account(ctx, accountID)
	if err != nil {
		failAll(err)
		return
	}
	folders, err := m.repo.Folders(ctx, accountID)
	if err != nil {
		failAll(err)
		return
	}
	byID := make(map[string]store.Folder, len(folders))
	byRole := make(map[store.FolderRole]store.Folder)
	for _, f := range folders {
		byID[f.ID] = f
		if f.Selectable && byRole[f.Role].ID == "" {
			byRole[f.Role] = f
		}
	}
	groups := make(map[[2]string]*batchGroup)
	var keys [][2]string
	for _, id := range ids {
		item, err := m.repo.Message(ctx, id)
		if err != nil {
			result[id] = err
			continue
		}
		src := byID[item.FolderID]
		if item.AccountID != accountID || src.ID == "" {
			result[id] = ErrStale
			continue
		}
		var dst store.Folder
		switch action {
		case Relocate:
			dst = byID[target]
			if dst.ID == "" || !dst.Selectable {
				result[id] = store.ErrInvalid
				continue
			}
		case Archive, MarkSpam:
			role := store.RoleArchive
			if action == MarkSpam {
				role = store.RoleSpam
			}
			dst = byRole[role]
			if dst.ID == "" {
				result[id] = ErrNoRole
				continue
			}
		case Remove:
			if src.Role != store.RoleTrash {
				dst = byRole[store.RoleTrash]
				if dst.ID == "" {
					result[id] = ErrNoTrash
					continue
				}
			}
		case MarkRead, MarkUnread, Star, Unstar:
		default:
			result[id] = store.ErrInvalid
			continue
		}
		if src.ID == dst.ID {
			result[id] = nil
			continue
		}
		key := [2]string{src.ID, dst.ID}
		if groups[key] == nil {
			groups[key] = &batchGroup{source: src, dst: dst}
			keys = append(keys, key)
		}
		groups[key].items = append(groups[key].items, item)
	}
	if len(keys) == 0 {
		return
	}
	c, release, err := m.borrowForeground(ctx, a)
	if err != nil {
		for _, key := range keys {
			for _, item := range groups[key].items {
				result[item.ID] = err
			}
		}
		return
	}
	defer release()
	for _, key := range keys {
		m.batchGroup(ctx, c, groups[key], action, result)
	}
	m.Request(accountID)
}

func (m *Manager) batchGroup(ctx context.Context, c *imapclient.Client, g *batchGroup, action BatchAction, result map[string]error) {
	failAll := func(err error) {
		for _, item := range g.items {
			result[item.ID] = err
		}
	}
	selection, err := c.Select(g.source.Path, nil).Wait()
	if err != nil {
		failAll(err)
		return
	}
	var candidates []store.Message
	var requested imap.UIDSet
	for _, item := range g.items {
		if selection.UIDValidity != item.UIDValidity {
			result[item.ID] = ErrStale
			continue
		}
		candidates = append(candidates, item)
		requested.AddNum(imap.UID(item.UID))
	}
	if len(candidates) == 0 {
		return
	}
	available, err := c.Fetch(requested, &imap.FetchOptions{UID: true}).Collect()
	if err != nil {
		for _, item := range candidates {
			result[item.ID] = err
		}
		return
	}
	present := make(map[imap.UID]bool, len(available))
	for _, item := range available {
		present[item.UID] = true
	}
	var saved []savedItem
	var uids imap.UIDSet
	var uidList []imap.UID
	flagAction, add, flag := actionFlag(action)
	for _, item := range candidates {
		uid := imap.UID(item.UID)
		if !present[uid] {
			result[item.ID] = ErrStale
			continue
		}
		snapshot := savedItem{message: item}
		if flagAction {
			updated := item.Flags
			if flag == imap.FlagSeen {
				updated.Seen = add
			} else {
				updated.Flagged = add
			}
			if item.Flags == updated {
				result[item.ID] = nil
				continue
			}
			err = m.repo.SetMessageFlags(ctx, item.ID, updated)
			if err == nil {
				m.publish(ctx, Event{Kind: FlagsChanged, AccountID: item.AccountID, FolderID: item.FolderID, MessageID: item.ID, Flags: updated})
			}
		} else {
			snapshot.attachments, err = m.repo.Attachments(ctx, item.ID)
			if err == nil {
				err = m.repo.DeleteMessage(ctx, item.ID)
			}
			if err == nil {
				m.publish(ctx, Event{Kind: MessageRemoved, AccountID: item.AccountID, FolderID: item.FolderID, MessageID: item.ID})
			}
		}
		if err != nil {
			result[item.ID] = err
			continue
		}
		saved = append(saved, snapshot)
		uids.AddNum(uid)
		uidList = append(uidList, uid)
	}
	if len(saved) == 0 {
		return
	}
	err = m.counts(ctx, &g.source)
	if err == nil {
		switch {
		case flagAction:
			op := imap.StoreFlagsDel
			if add {
				op = imap.StoreFlagsAdd
			}
			err = storeFlags(c, uids, op, flag)
		case g.dst.ID == "":
			err = deleteUIDs(c, uids, uidList)
		case c.Caps().Has(imap.CapMove):
			_, err = c.Move(uids, g.dst.Path).Wait()
		default:
			if err = expungeAllowed(c, uidList); err == nil {
				_, err = c.Copy(uids, g.dst.Path).Wait()
			}
			if err == nil {
				err = deleteUIDs(c, uids, uidList)
			}
		}
	}
	if err != nil {
		restore, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		for _, snapshot := range saved {
			item := snapshot.message
			var restoreErr error
			event := Event{Kind: MessageRestored, AccountID: item.AccountID, FolderID: item.FolderID, MessageID: item.ID}
			if flagAction {
				restoreErr = m.repo.SetMessageFlags(restore, item.ID, item.Flags)
				event.Kind = FlagsChanged
				event.Flags = item.Flags
			} else {
				restoreErr = m.repo.SaveMessageBody(restore, item, snapshot.attachments)
			}
			if restoreErr == nil {
				m.publish(restore, event)
			}
			result[item.ID] = errors.Join(err, restoreErr)
		}
		_ = m.counts(restore, &g.source)
		return
	}
	for _, snapshot := range saved {
		result[snapshot.message.ID] = nil
	}
	if g.dst.ID != "" {
		if _, err := m.syncFolderWithLive(ctx, c, &g.dst, false); err != nil {
			m.log.WarnContext(ctx, "批量移动后刷新目标文件夹失败", "account_id", g.source.AccountID)
		}
	}
}

func actionFlag(action BatchAction) (bool, bool, imap.Flag) {
	switch action {
	case MarkRead:
		return true, true, imap.FlagSeen
	case MarkUnread:
		return true, false, imap.FlagSeen
	case Star:
		return true, true, imap.FlagFlagged
	case Unstar:
		return true, false, imap.FlagFlagged
	default:
		return false, false, ""
	}
}

func expungeAllowed(c *imapclient.Client, targets []imap.UID) error {
	if c.Caps().Has(imap.CapUIDPlus) {
		return nil
	}
	deleted, err := c.UIDSearch(&imap.SearchCriteria{Flag: []imap.Flag{imap.FlagDeleted}}, nil).Wait()
	if err != nil {
		return err
	}
	for _, uid := range deleted.AllUIDs() {
		if !slices.Contains(targets, uid) {
			return ErrUnsafeExpunge
		}
	}
	return nil
}

func deleteUIDs(c *imapclient.Client, set imap.UIDSet, targets []imap.UID) error {
	if err := expungeAllowed(c, targets); err != nil {
		return err
	}
	if err := storeFlags(c, set, imap.StoreFlagsAdd, imap.FlagDeleted); err != nil {
		return err
	}
	var err error
	if c.Caps().Has(imap.CapUIDPlus) {
		err = c.UIDExpunge(set).Close()
	} else if err = expungeAllowed(c, targets); err == nil {
		err = c.Expunge().Close()
	}
	if err != nil {
		_ = storeFlags(c, set, imap.StoreFlagsDel, imap.FlagDeleted)
	}
	return err
}
