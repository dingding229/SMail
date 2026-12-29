package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"smail/internal/mail/transport"

	"smail/internal/auth"
	"smail/internal/mailview"
	"smail/internal/otp"
	"smail/internal/settings"
	"smail/internal/store"
	mailsync "smail/internal/sync"
)

type MailRepository interface {
	store.FolderRepository
	store.MessageRepository
	store.AttachmentRepository
}

type MailSync interface {
	FetchBody(context.Context, string) (store.Message, error)
	StreamRaw(context.Context, string, func(io.Reader, int64) error) error
	StreamAttachment(context.Context, string, string, io.Writer) error
	SetFlags(context.Context, string, *bool, *bool) error
	Move(context.Context, string, string) error
	Delete(context.Context, string) error
	Batch(context.Context, []string, mailsync.BatchAction, string) map[string]error
}

type MailOptions struct {
	Now    func() time.Time
	Repo   MailRepository
	Search store.SearchIndex
	Sync   MailSync
	Signer *mailview.Signer
	Cache  *mailview.Cache
}

type mailEndpoints struct {
	MailOptions
	renderer *mailview.Renderer
	proxy    interface {
		Fetch(context.Context, string) ([]byte, string, error)
	}
	now func() time.Time
}

func (s *server) mountMail(r chi.Router, opts *MailOptions) {
	clock := opts.Now
	if clock == nil {
		clock = time.Now
	}
	s.mail = &mailEndpoints{MailOptions: *opts, renderer: mailview.NewRenderer(opts.Signer), proxy: mailview.NewImageProxy(), now: clock}
	r.Get("/folders", s.protected(s.listFolders))
	r.Get("/messages", s.protected(s.listMessages))
	r.Get("/messages/otp/latest", s.protected(s.latestOTP))
	r.Post("/messages/batch", s.protected(s.batchMessages))
	r.Get("/messages/{messageId}", s.protected(s.getMessage))
	r.Patch("/messages/{messageId}", s.protected(s.patchMessage))
	r.Delete("/messages/{messageId}", s.protected(s.deleteMessage))
	r.Get("/messages/{messageId}/thread", s.protected(s.getThread))
	r.Get("/messages/{messageId}/raw", s.protected(s.rawMessage))
	r.Get("/messages/{messageId}/attachments/{attachmentId}", s.downloadAttachment)
	r.Get("/proxy/image", s.proxyImage)
}

type folderResponse struct {
	ID          string           `json:"id"`
	AccountID   string           `json:"accountId"`
	Name        string           `json:"name"`
	Path        string           `json:"path"`
	Role        store.FolderRole `json:"role"`
	Delimiter   string           `json:"delimiter"`
	UnreadCount int              `json:"unreadCount"`
	TotalCount  int              `json:"totalCount"`
	Selectable  bool             `json:"selectable"`
	ParentID    *string          `json:"parentId"`
}

func (s *server) listFolders(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	folders, err := s.mail.Repo.Folders(r.Context(), r.URL.Query().Get("accountId"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	byPath := make(map[[2]string]string, len(folders))
	for _, f := range folders {
		byPath[[2]string{f.AccountID, f.Path}] = f.ID
	}
	out := make([]folderResponse, 0, len(folders))
	for _, f := range folders {
		var parent *string
		if f.Delimiter != "" {
			if i := strings.LastIndex(f.Path, f.Delimiter); i > 0 {
				if id := byPath[[2]string{f.AccountID, f.Path[:i]}]; id != "" {
					parent = &id
				}
			}
		}
		out = append(out, folderResponse{f.ID, f.AccountID, f.Name, f.Path, f.Role, f.Delimiter, f.UnreadCount, f.TotalCount, f.Selectable, parent})
	}
	writeJSON(w, http.StatusOK, out)
}

type messageAddress struct {
	Name    string `json:"name,omitempty"`
	Address string `json:"address"`
}
type messageFlags struct {
	Seen     bool `json:"seen"`
	Flagged  bool `json:"flagged"`
	Answered bool `json:"answered"`
	Draft    bool `json:"draft"`
}
type messageSummary struct {
	ID             string           `json:"id"`
	AccountID      string           `json:"accountId"`
	FolderID       string           `json:"folderId"`
	ThreadID       string           `json:"threadId"`
	Subject        string           `json:"subject"`
	From           messageAddress   `json:"from"`
	To             []messageAddress `json:"to"`
	Date           time.Time        `json:"date"`
	Snippet        string           `json:"snippet"`
	Flags          messageFlags     `json:"flags"`
	HasAttachments bool             `json:"hasAttachments"`
	Size           int64            `json:"size"`
	OTP            *otp.Otp         `json:"otp"`
}
type messagePageResponse struct {
	Items      []messageSummary `json:"items"`
	NextCursor *string          `json:"nextCursor"`
}
type attachmentResponse struct {
	ID          string  `json:"id"`
	Filename    string  `json:"filename"`
	ContentType string  `json:"contentType"`
	Size        int64   `json:"size"`
	Inline      bool    `json:"inline"`
	ContentID   *string `json:"contentId"`
	DownloadURL string  `json:"downloadUrl,omitempty"`
	InlineURL   string  `json:"inlineUrl,omitempty"`
}
type messageDetail struct {
	messageSummary
	CC              []messageAddress     `json:"cc"`
	BCC             []messageAddress     `json:"bcc"`
	ReplyTo         []messageAddress     `json:"replyTo"`
	MessageIDHeader string               `json:"messageIdHeader"`
	InReplyTo       *string              `json:"inReplyTo"`
	References      []string             `json:"references"`
	HTML            *string              `json:"html"`
	Text            *string              `json:"text"`
	HasRemoteImages bool                 `json:"hasRemoteImages"`
	Attachments     []attachmentResponse `json:"attachments"`
	ListUnsubscribe *string              `json:"listUnsubscribe"`
}

func addresses(in []store.Address) []messageAddress {
	out := make([]messageAddress, 0, len(in))
	for _, a := range in {
		out = append(out, messageAddress(a))
	}
	return out
}
func summary(m store.Message, enabled bool) messageSummary {
	return messageSummary{m.ID, m.AccountID, m.FolderID, m.ThreadID, m.Subject, messageAddress(m.From), addresses(m.To), m.Date.UTC(), m.Snippet, messageFlags(m.Flags), m.HasAttachments, m.Size, m.VisibleOTP(enabled)}
}
func summaries(list []store.Message, enabled bool) []messageSummary {
	out := make([]messageSummary, 0, len(list))
	for _, m := range list {
		out = append(out, summary(m, enabled))
	}
	return out
}
func nullable(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func parseBool(q url.Values, key string) (*bool, error) {
	value := q[key]
	if len(value) == 0 {
		return nil, nil
	}
	if len(value) != 1 || (value[0] != "true" && value[0] != "false") {
		return nil, store.ErrInvalid
	}
	flag := value[0] == "true"
	return &flag, nil
}

func messageFilter(q url.Values) (store.MessageFilter, error) {
	f := store.MessageFilter{AccountID: q.Get("accountId"), FolderID: q.Get("folderId"), Cursor: q.Get("cursor"), SummaryOnly: true}
	f.OnlyEnabled = f.AccountID == "" && f.FolderID == ""
	role := store.FolderRole(q.Get("role"))
	if role == "" && f.OnlyEnabled {
		role = store.RoleInbox
	}
	switch role {
	case "", store.RoleAll:
	case store.RoleStarred:
		f.AllStarred = true
	case store.RoleInbox, store.RoleSent, store.RoleDrafts, store.RoleTrash, store.RoleSpam, store.RoleArchive, store.RoleOther:
		f.Role = role
	default:
		return f, store.ErrInvalid
	}
	for _, field := range []struct {
		key string
		dst **bool
	}{{"unread", &f.Unread}, {"starred", &f.Starred}, {"hasAttachments", &f.HasAttachments}} {
		value, err := parseBool(q, field.key)
		if err != nil {
			return f, err
		}
		*field.dst = value
	}
	if values := q["limit"]; len(values) > 0 {
		if len(values) != 1 {
			return f, store.ErrInvalid
		}
		limit, err := strconv.Atoi(values[0])
		if err != nil || limit < 1 || limit > 200 {
			return f, store.ErrInvalid
		}
		f.Limit = limit
	}
	return f, nil
}

func (s *server) listMessages(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		s.mailError(w, r, store.ErrInvalid)
		return
	}
	f, err := messageFilter(q)
	if err != nil {
		s.mailError(w, r, err)
		return
	}
	prefs, err := s.mailSettings(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if f.Limit == 0 {
		f.Limit = prefs.PageSize
	}
	var page store.MessagePage
	if term := strings.TrimSpace(q.Get("q")); term != "" {
		page, err = s.mail.Search.Search(r.Context(), term, f)
	} else {
		page, err = s.mail.Repo.Messages(r.Context(), f)
	}
	if err != nil {
		if errors.Is(err, store.ErrInvalid) {
			s.mailError(w, r, err)
		} else {
			s.fail(w, r, err)
		}
		return
	}
	writeJSON(w, http.StatusOK, messagePageResponse{summaries(page.Items, prefs.OTPExtraction), nullable(page.NextCursor)})
}

func (s *server) mailSettings(ctx context.Context) (settings.Values, error) {
	if s.realtime != nil && s.realtime.Settings != nil {
		return s.realtime.Settings.Get(ctx)
	}
	return settings.Defaults(), nil
}

func (s *server) latestOTP(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	prefs, err := s.mailSettings(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !prefs.OTPExtraction {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	item, err := s.mail.Repo.LatestOTP(r.Context(), s.mail.now())
	if errors.Is(err, store.ErrNotFound) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		MessageID  string         `json:"messageId"`
		AccountID  string         `json:"accountId"`
		From       messageAddress `json:"from"`
		Subject    string         `json:"subject"`
		ReceivedAt time.Time      `json:"receivedAt"`
		OTP        *otp.Otp       `json:"otp"`
	}{item.ID, item.AccountID, messageAddress(item.From), item.Subject, item.ReceiptTime(), item.OTP})
}

func (s *server) getMessage(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	s.serveMessageDetail(w, r, time.Time{})
}

func (s *server) serveMessageDetail(w http.ResponseWriter, r *http.Request, expires time.Time) {
	allow, err := parseBool(r.URL.Query(), "allowRemoteImages")
	if err != nil {
		s.mailError(w, r, err)
		return
	}
	id := chi.URLParam(r, "messageId")
	m, ok := s.languageMessage(w, r)
	if !ok {
		return
	}

	parts, err := s.mail.Repo.Attachments(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	prefs, err := s.mailSettings(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	showImages := allow != nil && *allow || allow == nil && expires.IsZero() && !prefs.BlockRemoteImages
	now := s.mail.now()
	clean, remote := s.mail.renderer.Until(expires).Render(id, m.HTML, parts, showImages, now)
	out := make([]attachmentResponse, 0, len(parts))
	for _, a := range parts {
		item := attachmentResponse{ID: a.ID, Filename: a.Filename, ContentType: a.ContentType, Size: a.Size, Inline: a.Inline, ContentID: nullable(a.ContentID)}
		if !expires.IsZero() {
			signer := s.mail.Signer.Until(expires)
			item.DownloadURL = signer.AttachmentURL(id, a.ID, false, now)
			if mailview.InlineType(a.ContentType) {
				item.InlineURL = signer.AttachmentURL(id, a.ID, true, now)
			}
		}
		out = append(out, item)
	}
	writeJSON(w, http.StatusOK, messageDetail{messageSummary: summary(m, prefs.OTPExtraction), CC: addresses(m.CC), BCC: addresses(m.BCC), ReplyTo: addresses(m.ReplyTo),
		MessageIDHeader: m.MessageIDHeader, InReplyTo: nullable(m.InReplyTo), References: append([]string{}, m.References...), HTML: nullable(clean), Text: nullable(m.Text),
		HasRemoteImages: remote || m.HasRemoteImages, Attachments: out, ListUnsubscribe: nullable(m.ListUnsubscribe)})
}

func (s *server) getThread(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	m, err := s.mail.Repo.Message(r.Context(), chi.URLParam(r, "messageId"))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			s.mailError(w, r, err)
		} else {
			s.fail(w, r, err)
		}
		return
	}
	var list []store.Message
	if m.ThreadID != "" {
		list, err = s.mail.Repo.ThreadMessages(r.Context(), m.AccountID, m.ThreadID, m.ID)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	prefs, err := s.mailSettings(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, summaries(list, prefs.OTPExtraction))
}

func (s *server) patchMessage(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	var patch *struct {
		Seen     *bool   `json:"seen"`
		Flagged  *bool   `json:"flagged"`
		FolderID *string `json:"folderId"`
	}
	if !readJSONObject(w, r, &patch, false) {
		return
	}
	ctx := r.Context()
	id := chi.URLParam(r, "messageId")
	m, err := s.mail.Repo.Message(ctx, id)
	if err != nil {
		s.mailError(w, r, err)
		return
	}
	if patch.FolderID != nil {
		target, err := s.mail.Repo.Folder(ctx, *patch.FolderID)
		if errors.Is(err, store.ErrNotFound) || err == nil && (target.AccountID != m.AccountID || !target.Selectable) {
			s.mailError(w, r, store.ErrInvalid)
			return
		}
		if err != nil {
			s.fail(w, r, err)
			return
		}
	}
	if patch.Seen != nil || patch.Flagged != nil {
		if err := s.mail.Sync.SetFlags(ctx, id, patch.Seen, patch.Flagged); err != nil {
			s.mailError(w, r, err)
			return
		}
	}
	if patch.FolderID != nil {
		if err := s.mail.Sync.Move(ctx, id, *patch.FolderID); err != nil {
			if patch.Seen != nil || patch.Flagged != nil {
				undo, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
				var seen, starred *bool
				if patch.Seen != nil {
					seen = &m.Flags.Seen
				}
				if patch.Flagged != nil {
					starred = &m.Flags.Flagged
				}
				_ = s.mail.Sync.SetFlags(undo, id, seen, starred)
				cancel()
			}
			s.mailError(w, r, err)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) deleteMessage(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	if err := s.mail.Sync.Delete(r.Context(), chi.URLParam(r, "messageId")); err != nil {
		s.mailError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type batchFailure struct {
	ID    string `json:"id"`
	Error string `json:"error"`
}

func (s *server) batchMessages(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	var input *struct {
		IDs    []string             `json:"ids"`
		Action mailsync.BatchAction `json:"action"`
		Target string               `json:"targetFolderId"`
	}
	if !readJSONObject(w, r, &input, false) {
		return
	}
	if input.IDs == nil || len(input.IDs) > 500 || input.Action == mailsync.Relocate && input.Target == "" {
		s.mailError(w, r, store.ErrInvalid)
		return
	}
	switch input.Action {
	case mailsync.MarkRead, mailsync.MarkUnread, mailsync.Star, mailsync.Unstar, mailsync.Remove, mailsync.Relocate, mailsync.Archive, mailsync.MarkSpam:
	default:
		s.mailError(w, r, store.ErrInvalid)
		return
	}
	var ids []string
	seen := make(map[string]bool)
	for _, id := range input.IDs {
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 42*time.Second)
	defer cancel()
	results := s.mail.Sync.Batch(ctx, ids, input.Action, input.Target)
	out := struct {
		Succeeded []string       `json:"succeeded"`
		Failed    []batchFailure `json:"failed"`
	}{[]string{}, []batchFailure{}}
	for _, id := range ids {
		err, ok := results[id]
		if ok && err == nil {
			out.Succeeded = append(out.Succeeded, id)
			continue
		}
		_, _, message := mailProblem(err)
		out.Failed = append(out.Failed, batchFailure{id, message})
	}
	writeJSON(w, http.StatusOK, out)
}

func mailProblem(err error) (status int, code, message string) {
	switch {
	case errors.Is(err, store.ErrNotFound), errors.Is(err, mailsync.ErrStale):
		return http.StatusNotFound, "not_found", "邮件、附件或文件夹不存在或已移动"
	case errors.Is(err, store.ErrInvalid):
		return http.StatusBadRequest, "invalid_input", "邮件查询参数或目标文件夹无效"
	case errors.Is(err, store.ErrConflict):
		return http.StatusConflict, "conflict", "邮件状态已变化，请刷新后重试"
	case errors.Is(err, mailsync.ErrNoTrash), errors.Is(err, mailsync.ErrNoRole), errors.Is(err, mailsync.ErrUnsafeExpunge):
		return http.StatusUnprocessableEntity, "invalid_input", err.Error()
	case errors.Is(err, mailview.ErrBlockedAddress):
		return http.StatusForbidden, "forbidden", mailview.ErrBlockedAddress.Error()
	case errors.Is(err, mailsync.ErrBodyTooLarge), errors.Is(err, mailview.ErrAttachmentSize):
		return http.StatusRequestEntityTooLarge, "invalid_input", err.Error()
	default:
		return http.StatusBadGateway, "upstream_error", "无法从上游完成邮件或媒体操作"
	}
}

func (s *server) mailError(w http.ResponseWriter, r *http.Request, err error) {
	status, code, message := mailProblem(err)
	if status >= http.StatusInternalServerError {
		provider := "custom"
		if s.accounts != nil && s.mail != nil && s.mail.Repo != nil {
			if id := chi.URLParam(r, "messageId"); id != "" {
				if item, e := s.mail.Repo.Message(r.Context(), id); e == nil {
					if a, e := s.accounts.Get(r.Context(), item.AccountID); e == nil {
						provider = s.accounts.ProviderID(a)
					}
				}
			}
		}
		s.logger.WarnContext(r.Context(), "邮件操作上游失败", "route", routePattern(r), "provider", provider, "cause", upstreamCause(err))
	}
	writeError(w, status, code, message)
}

// upstreamCause 与同步 worker 共用同一脱敏分类和截断规则。
func upstreamCause(err error) string { return transport.UpstreamCause(err) }
