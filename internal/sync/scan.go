package sync

import (
	"context"
	"errors"
	"slices"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"smail/internal/store"
)

const batchSize = 100

type mailboxSnapshot struct {
	validity uint32
	next     imap.UID
	count    uint32
	modseq   uint64
}

func snapshot(selected *imap.SelectData) mailboxSnapshot {
	return mailboxSnapshot{selected.UIDValidity, selected.UIDNext, selected.NumMessages, selected.HighestModSeq}
}

func (m *Manager) syncFolder(ctx context.Context, c *imapclient.Client, f *store.Folder) (mailboxSnapshot, error) {
	return m.syncFolderWithLive(ctx, c, f, true)
}

func (m *Manager) syncFolderWithLive(ctx context.Context, c *imapclient.Client, f *store.Folder, notifyLive bool) (mailboxSnapshot, error) {
	condStore := c.Caps().Has(imap.CapCondStore)
	selected, err := c.Select(f.Path, &imap.SelectOptions{ReadOnly: true, CondStore: condStore}).Wait()
	if err != nil {
		return mailboxSnapshot{}, err
	}
	seen := snapshot(selected)
	if seen.validity == 0 {
		return seen, errors.New("服务器未提供有效的 UIDVALIDITY")
	}
	if seen.validity != f.UIDValidity {
		previous, err := m.repo.MessageUIDs(ctx, f.ID)
		if err != nil {
			return seen, err
		}
		oldUnread, oldTotal := f.UnreadCount, f.TotalCount
		f.UIDValidity, f.HighestUID, f.ModSeq, f.SyncInitialized = seen.validity, 0, 0, false
		f.UnreadCount, f.TotalCount = 0, 0
		if err := m.repo.ResetFolder(ctx, *f); err != nil {
			return seen, err
		}
		m.publishRemoved(ctx, *f, previous)
		if oldUnread != 0 || oldTotal != 0 {
			m.publish(ctx, Event{Kind: FolderCountsChanged, AccountID: f.AccountID, FolderID: f.ID})
		}
	}
	listed, err := c.UIDSearch(&imap.SearchCriteria{}, nil).Wait()
	if err != nil {
		return seen, err
	}
	uids := listed.AllUIDs()
	slices.Sort(uids)
	seen.count = uint32(len(uids))
	remote := make(map[uint32]bool, len(uids))
	for _, uid := range uids {
		remote[uint32(uid)] = true
	}
	local, err := m.repo.MessageUIDs(ctx, f.ID)
	if err != nil {
		return seen, err
	}
	var deleted []uint32
	var removed []string
	existing := make(map[uint32]store.MessageUID, len(local))
	existingSet := make([]imap.UID, 0, len(local))
	highest := f.HighestUID
	for _, item := range local {
		if !remote[item.UID] {
			deleted = append(deleted, item.UID)
			removed = append(removed, item.ID)
			continue
		}
		// 已缓存的 UID 不会再下载头部，因此在增量扫描中就地修复旧主题。
		if raw := item.EncodedSubject; raw != "" {
			if decoded := headerText(raw); decoded != raw {
				if err := m.repo.SetMessageSubject(ctx, item.ID, raw, decoded); err != nil && !errors.Is(err, store.ErrConflict) {
					return seen, err
				}
			}
		}
		existing[item.UID] = item
		existingSet = append(existingSet, imap.UID(item.UID))
	}
	if err := m.repo.RemoveMessageUIDs(ctx, f.ID, deleted); err != nil {
		return seen, err
	}
	for _, id := range removed {
		m.publish(context.WithoutCancel(ctx), Event{Kind: MessageRemoved, AccountID: f.AccountID, FolderID: f.ID, MessageID: id})
	}
	if !f.SyncInitialized && len(uids) > m.cfg.InitialLimit {
		uids = uids[len(uids)-m.cfg.InitialLimit:]
	}
	var pending []imap.UID
	for i := len(uids) - 1; i >= 0; i-- {
		uid := uids[i]
		if _, ok := existing[uint32(uid)]; !ok && (!f.SyncInitialized || uint32(uid) > highest) {
			pending = append(pending, uid)
		}
	}
	if err := m.fetchSummaries(ctx, c, *f, pending, notifyLive && f.SyncInitialized && f.Role == store.RoleInbox, true); err != nil {
		return seen, err
	}
	if condStore && f.ModSeq > 0 && seen.modseq >= f.ModSeq {
		if seen.modseq > f.ModSeq && len(existingSet) > 0 {
			// CHANGEDSINCE 包括 SELECT 后、FETCH 前发生的变化；持久化仅使用 SELECT 的安全水位。
			if err := m.fetchFlags(ctx, c, *f, existingSet, existing, f.ModSeq); err != nil {
				return seen, err
			}
		}
	} else if err := m.fetchFlags(ctx, c, *f, existingSet, existing, 0); err != nil {
		return seen, err
	}
	if len(uids) > 0 {
		f.HighestUID = max(highest, uint32(uids[len(uids)-1]))
	}
	f.ModSeq = seen.modseq
	f.SyncInitialized = true
	return seen, m.counts(ctx, f)
}

func (m *Manager) fetchSummaries(ctx context.Context, c *imapclient.Client, f store.Folder, pending []imap.UID, liveInbox, progress bool) error {
	const headerLimit = 128 << 10
	section := &imap.FetchItemBodySection{Peek: true, Specifier: imap.PartSpecifierHeader,
		HeaderFields: []string{"References", "In-Reply-To", "List-Unsubscribe"}, Partial: &imap.SectionPartial{Size: headerLimit}}
	if progress && len(pending) > 0 {
		m.publish(ctx, Event{Kind: SyncProgress, AccountID: f.AccountID, FolderID: f.ID, Total: len(pending)})
	}
	for i := 0; i < len(pending); i += batchSize {
		if err := ctx.Err(); err != nil {
			return err
		}
		items, err := c.Fetch(imap.UIDSetNum(pending[i:min(i+batchSize, len(pending))]...), &imap.FetchOptions{
			UID: true, Envelope: true, Flags: true, RFC822Size: true, InternalDate: true, BodyStructure: &imap.FetchItemBodyStructure{Extended: true}, BodySection: []*imap.FetchItemBodySection{section},
		}).Collect()
		if err != nil {
			return err
		}
		slices.SortFunc(items, func(a, b *imapclient.FetchMessageBuffer) int {
			if a.UID > b.UID {
				return -1
			}
			if a.UID < b.UID {
				return 1
			}
			return 0
		})
		batch := make([]store.Message, 0, len(items))
		for _, item := range items {
			mail, err := decodeSummary(f, item, section)
			if err != nil {
				m.log.WarnContext(ctx, "跳过格式无效的邮件头部", "account_id", f.AccountID, "folder_id", f.ID, "uid", item.UID)
				continue
			}
			batch = append(batch, mail)
		}
		if err := m.repo.SaveMessages(ctx, batch); err != nil {
			return err
		}
		for _, mail := range batch {
			m.publish(context.WithoutCancel(ctx), Event{Kind: NewMail, AccountID: f.AccountID, FolderID: f.ID, MessageID: mail.ID, LiveInbox: liveInbox, ReceivedAt: mail.ReceiptTime()})
		}
		if progress {
			m.publish(ctx, Event{Kind: SyncProgress, AccountID: f.AccountID, FolderID: f.ID, Done: min(i+batchSize, len(pending)), Total: len(pending)})
		}
	}
	return nil
}

func (m *Manager) fetchFlags(ctx context.Context, c *imapclient.Client, f store.Folder, uids []imap.UID, local map[uint32]store.MessageUID, since uint64) error {
	for i := 0; i < len(uids); i += batchSize {
		if err := ctx.Err(); err != nil {
			return err
		}
		items, err := c.Fetch(imap.UIDSetNum(uids[i:min(i+batchSize, len(uids))]...), &imap.FetchOptions{
			UID: true, Flags: true, ChangedSince: since,
		}).Collect()
		if err != nil {
			return err
		}
		for _, item := range items {
			previous, ok := local[uint32(item.UID)]
			newFlags := flags(item.Flags)
			if !ok || previous.Flags == newFlags {
				continue
			}
			if err := m.repo.SetMessageFlags(ctx, previous.ID, newFlags); err != nil {
				return err
			}
			m.publish(context.WithoutCancel(ctx), Event{Kind: FlagsChanged, AccountID: f.AccountID, FolderID: f.ID, MessageID: previous.ID, Flags: newFlags})
		}
	}
	return nil
}
