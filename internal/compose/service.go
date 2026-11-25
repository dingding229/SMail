package compose

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	smtp "github.com/emersion/go-smtp"

	"golang.org/x/net/html"
	"smail/internal/mail/transport"
	"smail/internal/mailview"
	"smail/internal/store"
	mailsync "smail/internal/sync"
)

const (
	SMTPBudget     = 40 * time.Second
	PostSendBudget = 15 * time.Second
	ComposeBudget  = 50 * time.Second
)

var ErrSMTP = errors.New("邮件服务器未确认发信成功，请检查账号配置或稍后重试")
var ErrSMTPInitial = errors.New("无法连接或登录 SMTP 服务器，请检查发件账户配置")
var ErrSMTPMail = errors.New("SMTP 服务器拒绝发件人或邮件大小")
var ErrSMTPRecipient = errors.New("SMTP 服务器拒绝一个或多个收件人，未提交邮件")
var ErrSMTPData = errors.New("SMTP 服务器拒收邮件内容，未确认发送成功")

type SMTPError struct{ explanation string }

func (e *SMTPError) Error() string { return e.explanation }

type RateError struct{ RetryAfter time.Duration }

func (e *RateError) Error() string { return "发件速率已达上限，请稍后重试" }

type Repository interface {
	store.ContactRepository
	store.AccountRepository
	store.FolderRepository
	store.MessageRepository
	store.AttachmentRepository
}
type MailAccounts interface {
	OpenSMTP(context.Context, store.Account) (*smtp.Client, error)
	HasQuirk(store.Account, string) bool
	MessageLimit(store.Account, int64) int64
}
type IMAP interface {
	Append(context.Context, string, mailsync.AppendRequest) (store.Message, error)
	DeleteDraft(context.Context, string) error
	MarkAnswered(context.Context, string) error
	StreamAttachment(context.Context, string, string, io.Writer) error
	FetchBody(context.Context, string) (store.Message, error)
	Request(string)
}

type Options struct {
	MaxMessageBytes int64
	MaxRecipients   int
	PerMinute       int
	SpoolDir        string
}

type Service struct {
	repo     Repository
	accounts MailAccounts
	imap     IMAP
	uploads  *Uploads
	cache    *mailview.Cache
	limits   Options
	logger   *slog.Logger
	now      func() time.Time
	rate     sendLimiter
	deliver  func(context.Context, store.Account, Mail, io.Reader, int64) error
}

func NewService(repo Repository, accounts MailAccounts, imap IMAP, uploads *Uploads, cache *mailview.Cache, opts Options, logger *slog.Logger) (*Service, error) {
	if opts.MaxMessageBytes < 1 {
		opts.MaxMessageBytes = 25 << 20
	}
	if opts.MaxRecipients < 1 {
		opts.MaxRecipients = 100
	}
	if opts.PerMinute < 1 {
		opts.PerMinute = 30
	}
	if err := os.MkdirAll(opts.SpoolDir, 0700); err != nil {
		return nil, err
	}
	if logger == nil {
		logger = slog.Default()
	}
	s := &Service{repo: repo, accounts: accounts, imap: imap, uploads: uploads, cache: cache, limits: opts, now: time.Now, logger: logger}
	s.deliver = s.deliverSMTP
	return s, nil
}

var smtpDomain = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]*[A-Za-z0-9])?$`)

func messageDomain(address string) (string, error) {
	domain := strings.ToLower(address[strings.LastIndexByte(address, '@')+1:])
	if len(domain) > 253 {
		return "", ErrAccount
	}
	for _, label := range strings.Split(domain, ".") {
		if len(label) > 63 || !smtpDomain.MatchString(label) {
			return "", ErrAccount
		}
	}
	return domain, nil
}

func (s *Service) Uploads() *Uploads { return s.uploads }

type SendResult struct {
	MessageID string `json:"messageId"`
	Warning   string `json:"warning,omitempty"`
}

type prepared struct {
	a    store.Account
	mail Mail
	file *os.File
	size int64
}

func (p *prepared) close() { _ = p.file.Close(); _ = os.Remove(p.file.Name()) }

type limitedWriter struct {
	out       io.Writer
	remaining int64
}

func (w *limitedWriter) Write(data []byte) (int, error) {
	if int64(len(data)) > w.remaining {
		return 0, ErrSize
	}
	n, err := w.out.Write(data)
	w.remaining -= int64(n)
	return n, err
}

func (s *Service) draft(ctx context.Context, id, account string) (store.Message, error) {
	m, err := s.repo.Message(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return m, ErrDraft
	}
	if err != nil {
		return m, err
	}
	if !m.Flags.Draft || account != "" && m.AccountID != account {
		return m, ErrDraft
	}
	folder, err := s.repo.Folder(ctx, m.FolderID)
	if errors.Is(err, store.ErrNotFound) {
		return m, ErrDraft
	}
	if err != nil {
		return m, err
	}
	if folder.Role != store.RoleDrafts {
		return m, ErrDraft
	}
	return m, nil
}

func (s *Service) prepare(ctx context.Context, in Input) (*prepared, error) {
	a, err := s.repo.Account(ctx, in.AccountID)
	if errors.Is(err, store.ErrNotFound) || err == nil && !a.Enabled {
		return nil, ErrAccount
	}
	if err != nil {
		return nil, err
	}
	from, err := normalizeAddress(Address{Name: a.DisplayName, Address: a.Email})
	if err != nil {
		return nil, ErrAccount
	}
	mode := in.Mode
	if mode == "" {
		mode = "new"
	}
	in.Mode = mode
	switch mode {
	case "new", "reply", "replyAll", "forward":
	default:
		return nil, ErrInput
	}
	var origin *store.Message
	if in.InReplyToMessageID != "" && mode != "new" {
		m, err := s.repo.Message(ctx, in.InReplyToMessageID)
		if errors.Is(err, store.ErrNotFound) {
			return nil, ErrInput
		}
		if err != nil {
			return nil, err
		}
		origin = &m
	}
	if (mode == "reply" || mode == "replyAll") && origin == nil {
		return nil, ErrInput
	}
	var accounts []store.Account
	if mode == "replyAll" {
		accounts, err = s.repo.Accounts(ctx)
		if err != nil {
			return nil, err
		}
	}
	var draft *store.Message
	if in.DraftID != "" {
		previous, err := s.draft(ctx, in.DraftID, a.ID)
		if err != nil {
			return nil, err
		}
		draft = &previous
		if in.BCC == nil {
			in.BCC = plainAddresses(previous.BCC)
		}
	}
	to, err := recipients(in, origin, accounts, s.limits.MaxRecipients)
	if err != nil {
		return nil, err
	}
	subject := in.Subject
	if subject == "" && origin != nil {
		subject = origin.Subject
	}
	subject = normalizedSubject(mode, subject)
	if !safeHeader(subject, 998) {
		return nil, ErrInput
	}
	host, err := messageDomain(from.Address)
	if err != nil {
		return nil, err
	}
	nonce, err := randomID()
	if err != nil {
		return nil, err
	}
	id := nonce + "@" + host
	parts, err := s.parts(ctx, in, draft)
	if err != nil {
		return nil, err
	}
	html := cleanOutgoing(in.HTML, id, in.DraftID, parts)
	text := ""
	if in.Text != nil {
		text = *in.Text
	} else {
		text = htmlText(html)
	}
	parent, refs := replyHeaders(origin)
	m := Mail{From: from, To: to[0], CC: to[1], BCC: to[2], Subject: subject, HTML: html, Text: text, ID: id, InReplyTo: parent,
		References: refs, Date: s.now().UTC(), Parts: parts}
	file, err := os.CreateTemp(s.limits.SpoolDir, ".part-compose-")
	if err != nil {
		return nil, err
	}
	p := &prepared{a: a, mail: m, file: file}
	limit := s.accounts.MessageLimit(a, s.limits.MaxMessageBytes)
	w := &limitedWriter{out: file, remaining: limit}
	if err := WriteMIME(w, m); err != nil {
		p.close()
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		p.close()
		return nil, err
	}
	p.size = limit - w.remaining
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		p.close()
		return nil, err
	}
	return p, nil
}

func (s *Service) parts(ctx context.Context, in Input, draft *store.Message) ([]Part, error) {
	if len(in.UploadIDs)+len(in.ForwardAttachments)+len(in.InlineImages) > 100 {
		return nil, ErrInput
	}
	var parts []Part
	seen := make(map[string]bool)
	cids := make(map[string]bool)
	for _, ref := range in.InlineImages {
		k := strings.ToLower(ref.ContentID)
		if ref.UploadID == "" || !contentIDRE.MatchString(ref.ContentID) || cids[k] || seen[ref.UploadID] {
			return nil, ErrInlineImage
		}
		cids[k], seen[ref.UploadID] = true, true
		upload, err := s.uploads.Lookup(ctx, ref.UploadID)
		if err != nil {
			return nil, err
		}
		if !isInlineImage(upload.ContentType) {
			return nil, ErrInlineImage
		}
		src, err := s.uploads.Open(ctx, ref.UploadID)
		if err != nil {
			return nil, err
		}
		var prefix [512]byte
		n, readErr := io.ReadFull(src, prefix[:])
		closeErr := src.Close()
		if readErr != nil && !errors.Is(readErr, io.EOF) && !errors.Is(readErr, io.ErrUnexpectedEOF) {
			return nil, readErr
		}
		if closeErr != nil {
			return nil, closeErr
		}
		kind := http.DetectContentType(prefix[:n])
		if !isInlineImage(kind) {
			return nil, ErrInlineImage
		}
		parts = append(parts, Part{Ref: ref.UploadID, Filename: upload.Filename, ContentType: kind, ContentID: ref.ContentID,
			Open: func() (io.ReadCloser, error) { return s.uploads.Open(ctx, ref.UploadID) }})
	}
	for _, id := range in.UploadIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		upload, err := s.uploads.Lookup(ctx, id)
		if err != nil {
			return nil, err
		}
		parts = append(parts, Part{Ref: id, Filename: upload.Filename, ContentType: upload.ContentType,
			Open: func() (io.ReadCloser, error) { return s.uploads.Open(ctx, id) }})
	}
	forward := append([]ForwardPart(nil), in.ForwardAttachments...)
	if draft != nil {
		preserveAll := in.UploadIDs == nil && in.ForwardAttachments == nil && in.InlineImages == nil
		ids, cids := map[string]bool{}, map[string]bool{}
		walkImages(in.HTML, func(n *html.Node) {
			src := strings.TrimSpace(nodeAttr(n, "src"))
			if id := draftPartRef(src, draft.ID); id != "" {
				ids[id] = true
			}
			if id := cidReference(src); id != "" {
				cids[id] = true
			}
		})
		if preserveAll || len(ids) > 0 || len(cids) > 0 {
			if !draft.BodyFetched && draft.HasAttachments {
				if _, err := s.imap.FetchBody(ctx, draft.ID); err != nil {
					return nil, err
				}
			}
			items, err := s.repo.Attachments(ctx, draft.ID)
			if err != nil {
				return nil, err
			}
			for _, p := range items {
				if preserveAll || (p.Inline && (ids[p.ID] || cids[strings.ToLower(p.ContentID)])) {
					forward = append(forward, ForwardPart{draft.ID, p.ID})
				}
			}
		}
	}

	if len(parts)+len(forward) > 100 {
		return nil, ErrInput
	}
	for _, ref := range forward {
		key := ref.MessageID + "\x00" + ref.AttachmentID
		if seen[key] {
			continue
		}
		seen[key] = true
		m, err := s.repo.Message(ctx, ref.MessageID)
		if errors.Is(err, store.ErrNotFound) {
			return nil, ErrInput
		}
		if err != nil {
			return nil, err
		}
		part, err := s.repo.Attachment(ctx, m.ID, ref.AttachmentID)
		if errors.Is(err, store.ErrNotFound) {
			return nil, ErrInput
		}
		if err != nil {
			return nil, err
		}
		parts = append(parts, Part{Ref: part.ID, Filename: part.Filename, ContentType: part.ContentType, ContentID: part.ContentID,
			Open: func() (io.ReadCloser, error) {
				return s.cache.Open(ctx, m.AccountID, m.ID, part.ID, func(dst io.Writer) error {
					return s.imap.StreamAttachment(ctx, m.ID, part.ID, dst)
				}, func() error { _, err := s.repo.Attachment(ctx, m.ID, part.ID); return err })
			}})
	}
	return parts, nil
}

func (s *Service) Send(ctx context.Context, in Input) (SendResult, error) {
	prepare, cancelPrepare := context.WithTimeout(ctx, ComposeBudget)
	defer cancelPrepare()
	p, err := s.prepare(prepare, in)
	cancelPrepare()
	if err != nil {
		return SendResult{}, err
	}
	defer p.close()
	if wait, ok := s.rate.reserve(p.a.ID, s.now(), s.limits.PerMinute); !ok {
		return SendResult{}, &RateError{wait}
	}
	deliver, cancel := context.WithTimeout(ctx, SMTPBudget)
	err = s.deliver(deliver, p.a, p.mail, p.file, p.size)
	cancel()
	if err != nil {
		return SendResult{}, err
	}
	out := SendResult{MessageID: "<" + p.mail.ID + ">"}
	post, cancelPost := context.WithTimeout(context.WithoutCancel(ctx), PostSendBudget)
	defer cancelPost()
	warn := func(text string) {
		if out.Warning != "" {
			out.Warning += "；"
		}
		out.Warning += text
		s.logger.Warn(text, "account_id", p.a.ID)
	}
	// 先记录成功投递，与之后的 Sent 同步按 Message-ID 去重。
	if err := s.repo.RecordSentContacts(post, store.Message{AccountID: p.a.ID, MessageIDHeader: p.mail.ID, Date: p.mail.Date,
		From: store.Address(p.mail.From), To: contactAddresses(p.mail.To), CC: contactAddresses(p.mail.CC)}); err != nil {
		s.logger.Warn("邮件已发送，但无法更新联系人", "account_id", p.a.ID)
	}
	if !s.accounts.HasQuirk(p.a, "server_saves_sent") {
		if _, err := s.append(post, p, store.RoleSent); err != nil {
			warn("邮件已发送，但未能保存到已发送文件夹")
		}
	}
	if in.DraftID != "" {
		if err := s.imap.DeleteDraft(post, in.DraftID); err != nil {
			warn("邮件已发送，但未能删除原草稿")
		}
	}
	if in.InReplyToMessageID != "" && (in.Mode == "reply" || in.Mode == "replyAll") {
		if err := s.imap.MarkAnswered(post, in.InReplyToMessageID); err != nil {
			warn("邮件已发送，但未能更新原邮件的回复标记")
		}
	}
	s.imap.Request(p.a.ID)
	return out, nil
}

func (s *Service) append(ctx context.Context, p *prepared, role store.FolderRole) (store.Message, error) {
	if _, err := p.file.Seek(0, io.SeekStart); err != nil {
		return store.Message{}, err
	}
	req := mailsync.AppendRequest{Role: role, MessageID: p.mail.ID, Date: p.mail.Date, Size: p.size, Reader: p.file}
	if role == store.RoleDrafts {
		for _, a := range p.mail.BCC {
			req.DraftBCC = append(req.DraftBCC, store.Address(a))
		}
	}
	return s.imap.Append(ctx, p.a.ID, req)
}

func (s *Service) SaveDraft(ctx context.Context, in Input, oldID string) (string, error) {
	if in.DraftID != "" && in.DraftID != oldID {
		return "", ErrDraft
	}
	in.DraftID = oldID
	ctx, cancel := context.WithTimeout(ctx, ComposeBudget)
	defer cancel()
	p, err := s.prepare(ctx, in)
	if err != nil {
		return "", err
	}
	defer p.close()
	newDraft, err := s.append(ctx, p, store.RoleDrafts)
	if err != nil {
		return "", err
	}
	if oldID != "" {
		if err := s.imap.DeleteDraft(ctx, oldID); err != nil {
			// 远端可能已清除旧版但确认包丢失，不能再删除新版而使两份内容均丢失。
			s.logger.Warn("未能确认旧草稿已清除，保留已保存的新版本", "account_id", p.a.ID)
			s.imap.Request(p.a.ID)
			return "", err
		}
	}
	s.imap.Request(p.a.ID)
	return newDraft.ID, nil
}

func (s *Service) DeleteDraft(ctx context.Context, id string) error {
	m, err := s.draft(ctx, id, "")
	if err != nil {
		return err
	}
	if err := s.imap.DeleteDraft(ctx, id); err != nil {
		return err
	}
	s.imap.Request(m.AccountID)
	return nil
}

func (s *Service) deliverSMTP(ctx context.Context, a store.Account, m Mail, src io.Reader, size int64) error {
	client, err := s.accounts.OpenSMTP(ctx, a)
	if err != nil {
		var failure *transport.Failure
		if errors.As(err, &failure) && failure.Code == transport.TimedOut {
			return &SMTPError{"SMTP 连接或登录超时"}
		}
		return &SMTPError{ErrSMTPInitial.Error()}
	}
	stop := context.AfterFunc(ctx, func() { _ = client.Close() })
	defer stop()
	defer client.Close()
	client.CommandTimeout = 15 * time.Second
	client.SubmissionTimeout = SMTPBudget
	if err := client.Mail(m.From.Address, &smtp.MailOptions{Size: size, UTF8: smtpUTF8(m)}); err != nil {
		return &SMTPError{ErrSMTPMail.Error()}
	}
	for _, address := range m.EnvelopeRecipients() {
		if err := client.Rcpt(address, nil); err != nil {
			return &SMTPError{ErrSMTPRecipient.Error()}
		}
	}
	data, err := client.Data()
	if err != nil {
		return &SMTPError{ErrSMTPData.Error()}
	}
	if _, err := io.CopyN(data, src, size); err != nil {
		return &SMTPError{ErrSMTP.Error()}
	}
	if err := data.Close(); err != nil {
		return &SMTPError{ErrSMTPData.Error()}
	}
	return nil
}

func contactAddresses(in []Address) []store.Address {
	out := make([]store.Address, len(in))
	for i, a := range in {
		out[i] = store.Address(a)
	}
	return out
}
