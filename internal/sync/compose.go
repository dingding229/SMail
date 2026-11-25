package sync

import (
	"context"
	"errors"
	"io"
	"strconv"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"smail/internal/store"
)

var ErrNotDraft = errors.New("邮件不在草稿箱，不能作为草稿删除")

type AppendRequest struct {
	Role      store.FolderRole
	MessageID string
	Date      time.Time
	Size      int64
	Reader    io.Reader
	DraftBCC  []store.Address
}

// Append 将发件或草稿存到指定角色文件夹，并立即把新的 UID 写入本地。
func (m *Manager) Append(ctx context.Context, accountID string, req AppendRequest) (store.Message, error) {
	if (req.Role != store.RoleSent && req.Role != store.RoleDrafts) || req.MessageID == "" || req.Reader == nil || req.Size < 1 {
		return store.Message{}, store.ErrInvalid
	}
	ctx, finish, err := m.foreground(ctx, accountID)
	if err != nil {
		return store.Message{}, err
	}
	defer finish()
	a, err := m.repo.Account(ctx, accountID)
	if err != nil {
		return store.Message{}, err
	}
	if !a.Enabled {
		return store.Message{}, ErrInactive
	}
	c, release, err := m.borrowForeground(ctx, a)
	if err != nil {
		return store.Message{}, err
	}
	defer release()
	folder, err := m.appendFolder(ctx, a, c, req.Role)
	if err != nil {
		return store.Message{}, err
	}
	flags := []imap.Flag{imap.FlagSeen}
	if req.Role == store.RoleDrafts {
		flags = append(flags, imap.FlagDraft)
	}
	command := c.Append(folder.Path, req.Size, &imap.AppendOptions{Flags: flags, Time: req.Date})
	if _, err := io.CopyN(command, req.Reader, req.Size); err != nil {
		_ = command.Close()
		return store.Message{}, err
	}
	if err := command.Close(); err != nil {
		return store.Message{}, err
	}
	appended, err := command.Wait()
	if err != nil {
		return store.Message{}, err
	}
	selected, err := c.Select(folder.Path, &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		return store.Message{}, err
	}
	if selected.UIDValidity == 0 {
		return store.Message{}, ErrStale
	}
	uid := appended.UID
	if uid == 0 || appended.UIDValidity != selected.UIDValidity {
		found, err := c.UIDSearch(&imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: "Message-ID", Value: "<" + req.MessageID + ">"}}}, nil).Wait()
		if err != nil {
			return store.Message{}, err
		}
		uids := found.AllUIDs()
		if len(uids) != 1 {
			return store.Message{}, ErrStale
		}
		uid = uids[0]
	}
	if folder.UIDValidity != selected.UIDValidity {
		previous, err := m.repo.MessageUIDs(ctx, folder.ID)
		if err != nil {
			return store.Message{}, err
		}
		folder.UIDValidity, folder.HighestUID, folder.ModSeq, folder.SyncInitialized = selected.UIDValidity, 0, 0, false
		folder.UnreadCount, folder.TotalCount = 0, 0
		if err := m.repo.ResetFolder(ctx, folder); err != nil {
			return store.Message{}, err
		}
		m.publishRemoved(ctx, folder, previous)
	}
	if err := m.fetchSummaries(ctx, c, folder, []imap.UID{uid}, false, false); err != nil {
		return store.Message{}, err
	}
	id := stableID(folder.ID, strconv.FormatUint(uint64(folder.UIDValidity), 10), strconv.FormatUint(uint64(uid), 10))
	item, err := m.repo.Message(ctx, id)
	if err != nil {
		return store.Message{}, err
	}
	if req.Role == store.RoleDrafts && len(req.DraftBCC) > 0 {
		// 密送只留在本机草稿元数据，不经 MIME 发送或同步给其他客户端。
		item.BCC = req.DraftBCC
		if err := m.repo.SaveMessage(ctx, item); err != nil {
			return store.Message{}, err
		}
	}
	if err := m.counts(ctx, &folder); err != nil {
		return store.Message{}, err
	}
	return item, nil
}

func (m *Manager) appendFolder(ctx context.Context, a store.Account, c *imapclient.Client, role store.FolderRole) (store.Folder, error) {
	find := func() (store.Folder, error) {
		folders, err := m.listFolders(ctx, a, c)
		if err != nil {
			return store.Folder{}, err
		}
		for _, f := range folders {
			if f.Selectable && f.Role == role {
				return f, nil
			}
		}
		return store.Folder{}, store.ErrNotFound
	}
	f, err := find()
	if !errors.Is(err, store.ErrNotFound) {
		return f, err
	}
	name := "Sent"
	if role == store.RoleDrafts {
		name = "Drafts"
	}
	createErr := c.Create(name, nil).Wait()
	// 并发客户端已经创建同名文件夹时，也按重新 LIST 的结果使用。
	f, err = find()
	if err != nil {
		return f, errors.Join(err, createErr)
	}
	return f, nil
}

// DeleteDraft 仅从草稿箱定向清除原版本，不移入回收站。
func (m *Manager) DeleteDraft(ctx context.Context, id string) error {
	item, err := m.repo.Message(ctx, id)
	if err != nil {
		return err
	}
	ctx, finish, err := m.foreground(ctx, item.AccountID)
	if err != nil {
		return err
	}
	defer finish()
	item, err = m.repo.Message(ctx, id)
	if err != nil {
		return err
	}
	folder, err := m.repo.Folder(ctx, item.FolderID)
	if err != nil {
		return err
	}
	if folder.Role != store.RoleDrafts || !item.Flags.Draft {
		return ErrNotDraft
	}
	c, _, closeClient, err := m.openMessage(ctx, item, false)
	if err != nil {
		return err
	}
	defer closeClient()
	uid := imap.UID(item.UID)
	set := imap.UIDSetNum(uid)
	if err := ensureUID(c, set); err != nil {
		return err
	}
	if err := deleteRemote(c, set, uid); err != nil {
		return err
	}
	if err := m.repo.DeleteMessage(ctx, id); err != nil && !errors.Is(err, store.ErrNotFound) {
		m.log.WarnContext(ctx, "服务器已删除草稿，本地删除将在下轮同步校对", "account_id", item.AccountID)
		m.Request(item.AccountID)
		return nil
	}
	m.publish(ctx, Event{Kind: MessageRemoved, AccountID: item.AccountID, FolderID: item.FolderID, MessageID: id})
	if err := m.counts(ctx, &folder); err != nil {
		m.Request(item.AccountID)
	}
	return nil
}

func (m *Manager) MarkAnswered(ctx context.Context, id string) error {
	item, err := m.repo.Message(ctx, id)
	if err != nil {
		return err
	}
	ctx, finish, err := m.foreground(ctx, item.AccountID)
	if err != nil {
		return err
	}
	defer finish()
	item, err = m.repo.Message(ctx, id)
	if err != nil {
		return err
	}
	if item.Flags.Answered {
		return nil
	}
	c, _, closeClient, err := m.openMessage(ctx, item, false)
	if err != nil {
		return err
	}
	defer closeClient()
	set := imap.UIDSetNum(imap.UID(item.UID))
	if err := ensureUID(c, set); err != nil {
		return err
	}
	if err := storeFlags(c, set, imap.StoreFlagsAdd, imap.FlagAnswered); err != nil {
		return err
	}
	item.Flags.Answered = true
	if err := m.repo.SetMessageFlags(ctx, id, item.Flags); err != nil {
		return err
	}
	m.publish(ctx, Event{Kind: FlagsChanged, AccountID: item.AccountID, FolderID: item.FolderID, MessageID: id, Flags: item.Flags})
	return nil
}
