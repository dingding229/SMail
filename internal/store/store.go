// Package store 定义与数据库方言无关的领域数据和存储接口。
package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"smail/internal/mailtext"
	"smail/internal/otp"
)

var (
	ErrNotFound = errors.New("记录不存在")
	ErrConflict = errors.New("记录冲突或已变更")
	ErrInvalid  = errors.New("存储参数无效")
)

type AuthState struct {
	Revision                         int64
	PasswordHash                     string
	Username, Email, NotifyAccountID string
	TOTP, PendingTOTP                []byte
	PendingOwner                     [32]byte
	PendingUntil                     time.Time
	LastTOTPStep                     int64
}
type PasswordReset struct {
	Revision  int64
	Digest    []byte
	ExpiresAt time.Time
	Attempts  int
}
type Session struct {
	TokenHash            [32]byte
	CreatedAt, ExpiresAt time.Time
}

type AuthRepository interface {
	AuthState(context.Context) (AuthState, error)
	Initialize(context.Context, AuthState, Session, []byte) error
	InstallHash(context.Context) ([]byte, error)
	SaveInstallHash(context.Context, []byte) error
	CreatePasswordReset(context.Context, int64, []byte, time.Time) error
	PasswordReset(context.Context) (PasswordReset, error)
	FailPasswordReset(context.Context, []byte) error
	ResetPassword(context.Context, int64, string, []byte, time.Time) error
	// SaveAuth 校验版本和当前会话，并在同一事务内按需清除会话。
	SaveAuth(context.Context, AuthState, Session, time.Time, SessionPolicy) error
}
type SessionPolicy int

const (
	KeepSessions SessionPolicy = iota
	KeepCurrentSession
	RevokeAllSessions
)

type SessionRepository interface {
	// CreateSession 绑定本次验证使用的认证版本；若使用 TOTP，事务内消费该时间步。
	CreateSession(context.Context, Session, int64, *int64) error
	Session(context.Context, [32]byte, time.Time) (Session, bool, error)
	DeleteSession(context.Context, [32]byte) error
}
type SettingsRepository interface {
	DeleteSetting(context.Context, string) error
	Setting(context.Context, string) (json.RawMessage, error)
	SetSetting(context.Context, string, json.RawMessage) error
	SetSettingIfAbsent(context.Context, string, json.RawMessage) error
}

type ServerConfig struct {
	Host          string `json:"host" yaml:"host"`
	Port          int    `json:"port" yaml:"port"`
	Security      string `json:"security" yaml:"security"`
	SkipTLSVerify bool   `json:"skipTlsVerify,omitempty" yaml:"skipTlsVerify,omitempty"`
}
type Account struct {
	ID, Email, Username, DisplayName, Label, Color, ProviderID, AuthType, Signature, Status, LastError string
	IMAP, SMTP                                                                                         ServerConfig
	Enabled                                                                                            bool
	CreatedAt                                                                                          time.Time
	LastSyncAt                                                                                         *time.Time
	SealedCredentials                                                                                  []byte `json:"-"`
	Revision                                                                                           int64  `json:"-"`
	SyncAuthBlocked                                                                                    bool
}
type AccountRepository interface {
	Account(context.Context, string) (Account, error)
	Accounts(context.Context) ([]Account, error)
	SaveAccount(context.Context, Account) error
	// UpdateAccount 只更新既有账户，且要求 Revision 与读取时一致。
	UpdateAccount(context.Context, Account) error
	// UpdateOAuthCredentials 只更新密文并检查 Revision；刷新不重启同步 worker。
	UpdateOAuthCredentials(context.Context, Account, []byte) error
	// BlockOAuth 标记当前版本的 OAuth 授权失效，并增加 Revision。
	BlockOAuth(context.Context, Account, string) error
	DeleteAccount(context.Context, string) error
}

type FolderRole string

const (
	RoleInbox   FolderRole = "inbox"
	RoleSent    FolderRole = "sent"
	RoleDrafts  FolderRole = "drafts"
	RoleTrash   FolderRole = "trash"
	RoleSpam    FolderRole = "spam"
	RoleArchive FolderRole = "archive"
	RoleStarred FolderRole = "starred"
	RoleAll     FolderRole = "all"
	RoleOther   FolderRole = "other"
)

type Folder struct {
	ID, AccountID, Name, Path, Delimiter, ParentID string
	Role                                           FolderRole
	UIDValidity                                    uint32
	HighestUID                                     uint32
	ModSeq                                         uint64
	SyncInitialized                                bool
	UnreadCount, TotalCount                        int
	Selectable                                     bool
}
type FolderRepository interface {
	Folder(context.Context, string) (Folder, error)
	Folders(context.Context, string) ([]Folder, error)
	SaveFolder(context.Context, Folder) error
	DeleteFolder(context.Context, string) error
}

type Address struct{ Name, Address string }
type Contact struct {
	Name       string    `json:"name"`
	Address    string    `json:"address"`
	LastSeenAt time.Time `json:"lastSeenAt"`
	Count      int64     `json:"count"`
}

type ContactRepository interface {
	Contacts(context.Context, string, int) ([]Contact, error)
	RecordSentContacts(context.Context, Message) error
}

type Flags struct{ Seen, Flagged, Answered, Draft bool }
type Message struct {
	OTP                                                                                                          *otp.Otp   `json:"-"`
	FolderRole                                                                                                   FolderRole `json:"-"`
	SnippetReady                                                                                                 bool       `json:"-"`
	ReceivedAt                                                                                                   time.Time
	PreviewPart                                                                                                  *PreviewPart `json:",omitempty"`
	HTMLTextDerived                                                                                              *bool        `json:",omitempty"`
	NotificationPreview                                                                                          string       `json:",omitempty"`
	ID, AccountID, FolderID, ThreadID, Subject, Snippet, Text, HTML, MessageIDHeader, InReplyTo, ListUnsubscribe string
	UIDValidity, UID                                                                                             uint32
	From                                                                                                         Address
	To, CC, BCC, ReplyTo                                                                                         []Address
	References                                                                                                   []string
	Date                                                                                                         time.Time
	Flags                                                                                                        Flags
	HasAttachments, HasRemoteImages                                                                              bool
	BodyFetched                                                                                                  bool
	Size                                                                                                         int64
}

// PreviewPart 描述正文摘要所需的 MIME 部件，不包含任何原文。
type PreviewPart struct {
	Part              []int
	Encoding, Charset string
	HTML              bool
}

// PlainBody 排除详情展示所需的 HTML 派生文本，否则引用内容会绕过 HTML 转文本规则。
func (m Message) PlainBody() string {
	if m.HTMLTextDerived != nil {
		if *m.HTMLTextDerived {
			return ""
		}
	} else if m.Text != "" && m.HTML != "" {
		// 旧摘要回填只读有限前缀，因此优先比较完整短文本，否则比较共同前缀。
		const budget = 2048
		sample := mailtext.BytePrefix(m.Text, budget)
		legacy := mailtext.LegacyHTMLText(mailtext.BytePrefix(m.HTML, 384<<10), budget)
		if sample == legacy || len(sample) >= budget-3 && strings.HasPrefix(legacy, sample) {
			return ""
		}
	}
	return m.Text
}

func (m Message) ReceiptTime() time.Time {
	if m.ReceivedAt.IsZero() {
		return m.Date
	}
	return m.ReceivedAt
}

// VisibleOTP 的有效期只用于展示；最新验证码接口另行按有效期过滤。
func (m Message) VisibleOTP(enabled bool) *otp.Otp {
	if enabled && (m.FolderRole == RoleInbox || m.FolderRole == RoleSpam) {
		return m.OTP
	}
	return nil
}

type MessageFilter struct {
	AccountID, FolderID, Cursor          string
	OnlyEnabled, SummaryOnly, AllStarred bool
	Role                                 FolderRole
	Unread, Starred, HasAttachments      *bool
	Limit                                int
}
type MessagePage struct {
	Items      []Message
	NextCursor string
}
type MessageRepository interface {
	Message(context.Context, string) (Message, error)
	LatestOTP(context.Context, time.Time) (Message, error)
	Messages(context.Context, MessageFilter) (MessagePage, error)
	ThreadMessages(context.Context, string, string, string) ([]Message, error)
	SaveMessage(context.Context, Message) error
	DeleteMessage(context.Context, string) error
}

// SearchIndex 独立于 Repository；SQLite 和未来的 PostgreSQL 可提供不同实现。
type SearchIndex interface {
	Search(context.Context, string, MessageFilter) (MessagePage, error)
}

type Attachment struct {
	ID, MessageID, Filename, ContentType, ContentID, StorageKey, MIMEPart string
	Size                                                                  int64
	Inline                                                                bool
}
type AttachmentRepository interface {
	Attachment(context.Context, string, string) (Attachment, error)
	Attachments(context.Context, string) ([]Attachment, error)
	SaveAttachment(context.Context, Attachment) error
	DeleteAttachment(context.Context, string, string) error
}
type PushSubscription struct {
	Endpoint, P256DH, Auth, DeviceName string
	CreatedAt                          time.Time
}
type PushSubscriptionRepository interface {
	PushSubscriptions(context.Context) ([]PushSubscription, error)
	SavePushSubscription(context.Context, PushSubscription) error
	DeletePushSubscription(context.Context, string) error
	DeletePushSubscriptionIfCurrent(context.Context, PushSubscription) error
}
type Upload struct {
	ID, Filename, ContentType, StorageKey string
	Size                                  int64
	ExpiresAt                             time.Time
}
type UploadRepository interface {
	Upload(context.Context, string, time.Time) (Upload, error)
	SaveUpload(context.Context, Upload) error
	ExpiredUploads(context.Context, time.Time, int) ([]Upload, error)
	DeleteUpload(context.Context, string) error
}

// SyncRepository 提供同步所需的轻量查询及原子写入。
type SyncRepository interface {
	PendingPreviews(context.Context, string, time.Time, int) ([]Message, error)
	PendingBodies(context.Context, string, time.Time) ([]Message, error)
	SavePreview(context.Context, Message) (bool, error)
	// SaveMessages 在一个短事务中提交同步头部和联系人索引。
	SaveMessages(context.Context, []Message) error
	CountFolderMessages(context.Context, string) (unread, total int, err error)

	SetSyncStatus(context.Context, Account, string, string, *time.Time) error
	ResetFolder(context.Context, Folder) error
	MessageUIDs(context.Context, string) ([]MessageUID, error)
	RemoveMessageUIDs(context.Context, string, []uint32) error
	SetMessageFlags(context.Context, string, Flags) error
	SetMessageSubject(context.Context, string, string, string) error
	// SaveMessageBody 只更新相同 UID 实例，并返回原子提交后实际保存的验证码；若正文已缓存则返回 false。
	SaveMessageBody(context.Context, Message, []Attachment) (bool, *otp.Otp, error)
	// RestoreMessage 只供写回失败回滚显式恢复本地快照。
	RestoreMessage(context.Context, Message, []Attachment) error
}

type MessageUID struct {
	ID             string
	EncodedSubject string
	UID            uint32
	Flags          Flags
}

type Repository interface {
	TelegramRepository
	LanguageRepository
	ContactRepository
	SyncRepository
	AuthRepository
	SessionRepository
	SettingsRepository
	AccountRepository
	FolderRepository
	MessageRepository
	AttachmentRepository
	PushSubscriptionRepository
	UploadRepository
	Close() error
}

// OTPBackfillRepository 仅访问本地缓存，不触发邮件正文下载。
type OTPBackfillRepository interface {
	OTPBackfillBatch(context.Context, time.Time, time.Time, string, int) ([]Message, error)
	SaveBackfillOTP(context.Context, Message, *otp.Otp) error
}

// LanguageCacheKey 区分邮件、操作、引擎、语言和对应输入版本。
type LanguageCacheKey struct{ MessageID, Operation, Engine, Target, BodyHash string }

type LanguageRepository interface {
	LoadLanguageResult(context.Context, LanguageCacheKey) ([]byte, error)
	SaveLanguageResult(context.Context, LanguageCacheKey, []byte) error
	ReserveTranslation(context.Context, string, int, int) (bool, error)
}

// TelegramJob 只保存引用和调度信息，不另存邮件正文或验证码。
type TelegramJob struct {
	MessageID, Binding string
	CreatedAt, NextAt  time.Time
	Attempts           int
}

type TelegramRepository interface {
	TelegramState(context.Context) ([]byte, error)
	SaveTelegramState(context.Context, []byte, bool, bool) error
	QueueTelegram(context.Context, TelegramJob) error
	NextTelegram(context.Context, time.Time) (TelegramJob, error)
	AdvanceTelegram(context.Context, TelegramJob, bool) error
	TelegramMail(context.Context, string) (Message, error)
	SaveTelegramCallback(context.Context, string, string, string, time.Time, time.Time) (string, error)
	TelegramCallback(context.Context, string, string, time.Time) (string, error)
}
