package events

import (
	"context"
	"errors"
	"time"

	"smail/internal/otp"
	"smail/internal/store"
	mailsync "smail/internal/sync"
)

var ErrClosed = errors.New("实时事件服务正在关闭")

type Repository interface {
	Message(context.Context, string) (store.Message, error)
	Folder(context.Context, string) (store.Folder, error)
}

type Fanout []mailsync.Notifier

func (f Fanout) Notify(ctx context.Context, event mailsync.Event) {
	for _, target := range f {
		target.Notify(ctx, event)
	}
}

type Notifier struct {
	bus  *Bus
	repo Repository
}

func NewNotifier(bus *Bus, repo Repository) *Notifier { return &Notifier{bus, repo} }

func (n *Notifier) Notify(ctx context.Context, event mailsync.Event) {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	switch event.Kind {
	case mailsync.NewMail, mailsync.MessageRestored:
		m, err := n.repo.Message(ctx, event.MessageID)
		if err == nil {
			n.bus.emit("message.new", "", summary(m))
		}
	case mailsync.FlagsChanged:
		n.bus.emit("message.updated", "", struct {
			ID    string   `json:"id"`
			Flags flagData `json:"flags"`
		}{event.MessageID, flagData(event.Flags)})
	case mailsync.PreviewChanged:
		n.bus.emit("message.updated", "", struct {
			ID      string   `json:"id"`
			Snippet string   `json:"snippet"`
			OTP     *otp.Otp `json:"otp"`
		}{event.MessageID, event.Snippet, event.OTP})
	case mailsync.MessageRemoved:
		n.bus.emit("message.deleted", "", struct {
			ID string `json:"id"`
		}{event.MessageID})
	case mailsync.FolderCountsChanged:
		f, err := n.repo.Folder(ctx, event.FolderID)
		if err == nil {
			n.bus.emit("folder.updated", "folder:"+event.FolderID, folder(f))
		}
	case mailsync.AccountStatusChanged:
		status := event.Status
		if status == "error" {
			status = "connect_error"
		}
		n.bus.emit("account.status", "", struct {
			ID        string  `json:"id"`
			Status    string  `json:"status"`
			LastError *string `json:"lastError"`
		}{event.AccountID, status, optional(event.LastError)})
	case mailsync.SyncProgress:
		n.bus.emit("sync.progress", "", struct {
			AccountID string `json:"accountId"`
			FolderID  string `json:"folderId"`
			Done      int    `json:"done"`
			Total     int    `json:"total"`
		}{event.AccountID, event.FolderID, event.Done, event.Total})
	}
}

type address struct {
	Name    string `json:"name,omitempty"`
	Address string `json:"address"`
}
type flagData struct {
	Seen     bool `json:"seen"`
	Flagged  bool `json:"flagged"`
	Answered bool `json:"answered"`
	Draft    bool `json:"draft"`
}

func summary(m store.Message) any {
	to := make([]address, 0, len(m.To))
	for _, a := range m.To {
		to = append(to, address(a))
	}
	return struct {
		ID             string    `json:"id"`
		AccountID      string    `json:"accountId"`
		FolderID       string    `json:"folderId"`
		ThreadID       string    `json:"threadId"`
		Subject        string    `json:"subject"`
		From           address   `json:"from"`
		To             []address `json:"to"`
		Date           time.Time `json:"date"`
		Snippet        string    `json:"snippet"`
		Flags          flagData  `json:"flags"`
		HasAttachments bool      `json:"hasAttachments"`
		Size           int64     `json:"size"`
		OTP            *otp.Otp  `json:"otp"`
	}{m.ID, m.AccountID, m.FolderID, m.ThreadID, m.Subject, address(m.From), to, m.Date.UTC(), m.Snippet, flagData(m.Flags), m.HasAttachments, m.Size, m.VisibleOTP(true)}
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
func folder(f store.Folder) any {
	return struct {
		ID          string           `json:"id"`
		AccountID   string           `json:"accountId"`
		Name        string           `json:"name"`
		Path        string           `json:"path"`
		Delimiter   string           `json:"delimiter"`
		Role        store.FolderRole `json:"role"`
		UnreadCount int              `json:"unreadCount"`
		TotalCount  int              `json:"totalCount"`
		Selectable  bool             `json:"selectable"`
		ParentID    *string          `json:"parentId"`
	}{f.ID, f.AccountID, f.Name, f.Path, f.Delimiter, f.Role, f.UnreadCount, f.TotalCount, f.Selectable, optional(f.ParentID)}
}
