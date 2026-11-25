package sync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"smail/internal/store"
)

func stableID(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		fmt.Fprintf(h, "%d:%s", len(p), p)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func mailboxRole(path, name string, attrs []imap.MailboxAttr) store.FolderRole {
	if strings.EqualFold(path, "INBOX") {
		return store.RoleInbox
	}
	for _, a := range attrs {
		switch strings.ToLower(string(a)) {
		case `\sent`:
			return store.RoleSent
		case `\drafts`:
			return store.RoleDrafts
		case `\trash`:
			return store.RoleTrash
		case `\junk`, `\spam`:
			return store.RoleSpam
		case `\archive`:
			return store.RoleArchive
		case `\all`, `\allmail`:
			return store.RoleAll
		case `\flagged`:
			return store.RoleStarred
		}
	}
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "sent", "sent items", "sent mail", "sent messages", "已发送", "已发送邮件", "已寄出", "寄件备份", "寄件備份", "已傳送郵件":
		return store.RoleSent
	case "draft", "drafts", "drafts folder", "草稿", "草稿箱":
		return store.RoleDrafts
	case "trash", "deleted", "deleted items", "deleted messages", "已删除", "已删除邮件", "已刪除郵件", "废纸篓", "垃圾桶", "回收站":
		return store.RoleTrash
	case "junk", "junk email", "junk e-mail", "spam", "bulk mail", "垃圾邮件", "垃圾郵件", "垃圾箱", "广告邮件":
		return store.RoleSpam
	case "archive", "archives", "归档", "歸檔", "封存":
		return store.RoleArchive
	case "starred", "flagged", "已加星标", "星标邮件", "已加星號":
		return store.RoleStarred
	case "all mail", "allmail", "所有邮件", "所有郵件":
		return store.RoleAll
	}
	return store.RoleOther
}

func (m *Manager) listFolders(ctx context.Context, a store.Account, c *imapclient.Client) ([]store.Folder, error) {
	var opts *imap.ListOptions
	if c.Caps().Has(imap.CapSpecialUse) {
		opts = &imap.ListOptions{ReturnSpecialUse: true}
	}
	items, err := c.List("", "*", opts).Collect()
	if err != nil {
		return nil, err
	}
	old, err := m.repo.Folders(ctx, a.ID)
	if err != nil {
		return nil, err
	}
	byPath := make(map[string]store.Folder, len(old))
	for _, f := range old {
		byPath[f.Path] = f
	}
	gmail := m.cfg.HasQuirk(a, "gmail_labels")
	folders := make([]store.Folder, 0, len(items))
	seen := make(map[string]string, len(items))
	for _, item := range items {
		path := item.Mailbox // go-imap 已按会话协商解码 modified UTF-7 或 UTF-8。
		if strings.EqualFold(path, "INBOX") {
			path = "INBOX"
		}
		name := path
		delim := ""
		if item.Delim != 0 {
			delim = string(item.Delim)
			if i := strings.LastIndex(path, delim); i >= 0 {
				name = path[i+len(delim):]
			}
		}
		role := mailboxRole(path, name, item.Attrs)
		if gmail && role != store.RoleInbox && role != store.RoleSent && role != store.RoleDrafts && role != store.RoleTrash && role != store.RoleSpam && role != store.RoleStarred {
			continue
		}
		if path == "" || seen[path] != "" {
			continue
		}
		selectable := true
		for _, attr := range item.Attrs {
			if strings.EqualFold(string(attr), `\noselect`) || strings.EqualFold(string(attr), `\nonexistent`) {
				selectable = false
			}
		}
		f := byPath[path]
		if f.ID == "" {
			f.ID = stableID(a.ID, path)
		}
		f.AccountID, f.Name, f.Path, f.Delimiter, f.Role, f.Selectable = a.ID, name, path, delim, role, selectable
		f.ParentID = ""
		seen[path] = f.ID
		folders = append(folders, f)
	}
	for i, f := range folders {
		if f.Delimiter != "" {
			if idx := strings.LastIndex(f.Path, f.Delimiter); idx >= 0 {
				f.ParentID = seen[f.Path[:idx]]
			}
		}
		if err := m.repo.SaveFolder(ctx, f); err != nil {
			return nil, err
		}
		folders[i] = f
	}
	for _, f := range old {
		if seen[f.Path] == "" {
			messages, err := m.repo.MessageUIDs(ctx, f.ID)
			if err != nil {
				return nil, err
			}
			if err := m.repo.DeleteFolder(ctx, f.ID); err != nil {
				return nil, err
			}
			m.publishRemoved(ctx, f, messages)
			m.publish(ctx, Event{Kind: FolderCountsChanged, AccountID: a.ID, FolderID: f.ID})
		}
	}
	return folders, nil
}

func (m *Manager) counts(ctx context.Context, f *store.Folder) error {
	messages, err := m.repo.MessageUIDs(ctx, f.ID)
	if err != nil {
		return err
	}
	unread := 0
	for _, item := range messages {
		if !item.Flags.Seen {
			unread++
		}
	}
	changed := unread != f.UnreadCount || len(messages) != f.TotalCount
	f.UnreadCount, f.TotalCount = unread, len(messages)
	if err := m.repo.SaveFolder(ctx, *f); err != nil {
		return err
	}
	if changed {
		m.publish(ctx, Event{Kind: FolderCountsChanged, AccountID: f.AccountID, FolderID: f.ID, Unread: unread, Total: len(messages)})
	}
	return nil
}

func (m *Manager) publishRemoved(ctx context.Context, f store.Folder, messages []store.MessageUID) {
	for _, item := range messages {
		m.publish(ctx, Event{Kind: MessageRemoved, AccountID: f.AccountID, FolderID: f.ID, MessageID: item.ID})
	}
}
