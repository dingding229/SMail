package sync

import (
	"context"
	"sync"
	"time"

	"smail/internal/otp"
	"smail/internal/store"
)

type EventKind string

const (
	NewMail              EventKind = "new_mail"
	FlagsChanged         EventKind = "flags_changed"
	PreviewChanged       EventKind = "preview_changed"
	FolderCountsChanged  EventKind = "folder_counts_changed"
	AccountStatusChanged EventKind = "account_status_changed"
	MessageRemoved       EventKind = "message_removed"
	MessageRestored      EventKind = "message_restored"
	AccountRemoved       EventKind = "account_removed"
	SyncProgress         EventKind = "sync_progress"
)

type Event struct {
	Kind                                              EventKind
	AccountID, FolderID, MessageID, Status, LastError string
	Flags                                             store.Flags
	Snippet                                           string
	OTP                                               *otp.Otp
	Unread, Total, Done                               int
	LiveInbox                                         bool
	ReceivedAt                                        time.Time
}

// Notifier 的实现不能长时间阻塞同步 worker。
type Notifier interface{ Notify(context.Context, Event) }

type NoopNotifier struct{}

func (NoopNotifier) Notify(context.Context, Event) {}

type Recorder struct {
	mu     sync.Mutex
	events []Event
}

func (r *Recorder) Notify(_ context.Context, event Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, event)
}
func (r *Recorder) Snapshot() []Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Event(nil), r.events...)
}
