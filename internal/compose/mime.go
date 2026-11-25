package compose

import (
	"errors"
	"io"
	"mime"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/emersion/go-message"
	messagemail "github.com/emersion/go-message/mail"

	"smail/internal/store"
)

type Address struct {
	Name    string `json:"name"`
	Address string `json:"address"`
}
type ForwardPart struct {
	MessageID    string `json:"messageId"`
	AttachmentID string `json:"attachmentId"`
}
type InlineImage struct {
	UploadID  string `json:"uploadId"`
	ContentID string `json:"contentId"`
}

type Input struct {
	AccountID          string        `json:"accountId"`
	DraftID            string        `json:"draftId"`
	To                 []Address     `json:"to"`
	CC                 []Address     `json:"cc"`
	BCC                []Address     `json:"bcc"`
	Subject            string        `json:"subject"`
	HTML               string        `json:"html"`
	Text               *string       `json:"text"`
	UploadIDs          []string      `json:"uploadIds"`
	InlineImages       []InlineImage `json:"inlineImages"`
	ForwardAttachments []ForwardPart `json:"forwardAttachments"`
	InReplyToMessageID string        `json:"inReplyToMessageId"`
	Mode               string        `json:"mode"`
}

type Part struct {
	Ref, Filename, ContentType, ContentID string
	Inline                                bool
	Open                                  func() (io.ReadCloser, error)
}

type Mail struct {
	From                               Address
	To, CC, BCC                        []Address
	Subject, Text, HTML, ID, InReplyTo string
	References                         []string
	Date                               time.Time
	Parts                              []Part
}

var ErrInput = errors.New("发信或草稿参数无效")
var ErrInlineImage = errors.New("内联图片必须是有效的图片上传，并使用唯一且合法的 contentId")
var ErrRecipients = errors.New("请提供有效的收件人，且不能超过配置的数量上限")
var ErrDraft = errors.New("草稿不存在、已改变，或不属于此发件账户")
var ErrAccount = errors.New("发件账户不存在或未启用")
var prefixRE = regexp.MustCompile(`(?i)^(re|fw|fwd|回复|回覆|转发|轉發|轉寄)\s*[:：]\s*`)
var contentIDRE = regexp.MustCompile(`^[A-Za-z0-9._@-]{1,128}$`)
var messageIDRE = regexp.MustCompile(`^[^\s<>@]+@[^\s<>@]+$`)

func safeHeader(text string, limit int) bool {
	if len(text) > limit || !utf8.ValidString(text) {
		return false
	}
	for _, r := range text {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func normalizeAddress(addr Address) (Address, error) {
	addr.Address = strings.TrimSpace(addr.Address)
	if !safeHeader(addr.Name, 256) || !safeHeader(addr.Address, 320) || !strings.Contains(addr.Address, "@") {
		return Address{}, ErrRecipients
	}
	parsed, err := mail.ParseAddress(addr.Address)
	if err != nil || parsed.Address != addr.Address || parsed.Name != "" {
		return Address{}, ErrRecipients
	}
	return addr, nil
}

func plainAddresses(in []store.Address) []Address {
	var out []Address
	for _, v := range in {
		if v.Address != "" {
			out = append(out, Address(v))
		}
	}
	return out
}

func replyTarget(original store.Message) []Address {
	if addresses := plainAddresses(original.ReplyTo); len(addresses) > 0 {
		return addresses
	}
	return plainAddresses([]store.Address{original.From})
}

func recipients(in Input, origin *store.Message, accounts []store.Account, limit int) ([][]Address, error) {
	to, cc, bcc := in.To, in.CC, in.BCC
	if origin != nil && (in.Mode == "reply" || in.Mode == "replyAll") {
		if to == nil {
			to = replyTarget(*origin)
			if in.Mode == "replyAll" {
				to = append(to, plainAddresses(origin.To)...)
			}
		}
		if in.Mode == "replyAll" && cc == nil {
			cc = plainAddresses(origin.CC)
		}
	}
	if len(to)+len(cc)+len(bcc) > max(4*limit, 1000) {
		return nil, ErrRecipients
	}
	seen := make(map[string]bool)
	if in.Mode == "replyAll" {
		for _, a := range accounts {
			seen[strings.ToLower(strings.TrimSpace(a.Email))] = true
		}
	}
	var out = make([][]Address, 3)
	count := 0
	for i, group := range [][]Address{to, cc, bcc} {
		for _, addr := range group {
			addr, err := normalizeAddress(addr)
			if err != nil {
				return nil, err
			}
			key := strings.ToLower(addr.Address)
			if seen[key] {
				continue
			}
			seen[key] = true
			count++
			out[i] = append(out[i], addr)
		}
	}
	if count < 1 || count > limit {
		return nil, ErrRecipients
	}
	return out, nil
}

func normalizedSubject(mode, subject string) string {
	if mode != "reply" && mode != "replyAll" && mode != "forward" {
		return subject
	}
	subject = strings.TrimSpace(subject)
	for {
		trimmed := prefixRE.ReplaceAllString(subject, "")
		if trimmed == subject {
			break
		}
		subject = trimmed
	}
	if mode == "forward" {
		return "Fwd: " + subject
	}
	return "Re: " + subject
}

func replyHeaders(origin *store.Message) (string, []string) {
	if origin == nil {
		return "", nil
	}
	id := strings.Trim(origin.MessageIDHeader, " <>\t")
	if !messageIDRE.MatchString(id) || !safeHeader(id, 500) {
		id = ""
	}
	seen := make(map[string]bool)
	var out []string
	parents := origin.References
	if len(parents) == 0 && origin.InReplyTo != "" {
		parents = []string{origin.InReplyTo}
	}
	for _, ref := range append(append([]string{}, parents...), id) {
		ref = strings.Trim(ref, " <>\t")
		if !seen[ref] && messageIDRE.MatchString(ref) && safeHeader(ref, 500) {
			seen[ref] = true
			out = append(out, ref)
		}
	}
	if len(out) > 40 {
		out = append(out[:1], out[len(out)-39:]...)
	}
	return id, out
}

func (m Mail) EnvelopeRecipients() []string {
	var out []string
	for _, addresses := range [][]Address{m.To, m.CC, m.BCC} {
		for _, a := range addresses {
			out = append(out, a.Address)
		}
	}
	return out
}

func smtpUTF8(m Mail) bool {
	for _, a := range append([]string{m.From.Address}, m.EnvelopeRecipients()...) {
		for _, r := range a {
			if r > 127 {
				return true
			}
		}
	}
	return false
}

func addressList(in []Address) []*messagemail.Address {
	out := make([]*messagemail.Address, 0, len(in))
	for _, a := range in {
		out = append(out, &messagemail.Address{Name: a.Name, Address: a.Address})
	}
	return out
}

func WriteMIME(out io.Writer, m Mail) error {
	var root messagemail.Header
	root.SetAddressList("From", addressList([]Address{m.From}))
	if len(m.To) > 0 {
		root.SetAddressList("To", addressList(m.To))
	}
	if len(m.CC) > 0 {
		root.SetAddressList("Cc", addressList(m.CC))
	}
	// Bcc 只用于 SMTP envelope，不能写进 MIME 头。
	root.SetSubject(m.Subject)
	root.SetDate(m.Date.UTC())
	root.SetMessageID(m.ID)
	if m.InReplyTo != "" {
		root.SetMsgIDList("In-Reply-To", []string{m.InReplyTo})
	}
	if len(m.References) > 0 {
		root.SetMsgIDList("References", m.References)
	}
	root.SetContentType("multipart/mixed", nil)
	return multipart(out, root.Header, func(mixed *message.Writer) error {
		writeAlternative := func(parent *message.Writer) error {
			var alternative message.Header
			alternative.SetContentType("multipart/alternative", nil)
			return createPart(parent, alternative, func(alt *message.Writer) error {
				if err := textPart(alt, "text/plain", m.Text); err != nil {
					return err
				}
				if m.HTML != "" {
					return textPart(alt, "text/html", m.HTML)
				}
				return nil
			})
		}
		var inline []Part
		for _, part := range m.Parts {
			if part.Inline {
				inline = append(inline, part)
			}
		}
		if len(inline) == 0 {
			if err := writeAlternative(mixed); err != nil {
				return err
			}
		} else {
			var related message.Header
			related.SetContentType("multipart/related", map[string]string{"type": "multipart/alternative"})
			if err := createPart(mixed, related, func(rel *message.Writer) error {
				if err := writeAlternative(rel); err != nil {
					return err
				}
				for _, part := range inline {
					if err := filePart(rel, part); err != nil {
						return err
					}
				}
				return nil
			}); err != nil {
				return err
			}
		}

		for _, part := range m.Parts {
			if !part.Inline {
				if err := filePart(mixed, part); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func multipart(out io.Writer, h message.Header, write func(*message.Writer) error) error {
	w, err := message.CreateWriter(out, h)
	if err != nil {
		return err
	}
	return closePart(w, write)
}
func createPart(parent *message.Writer, h message.Header, write func(*message.Writer) error) error {
	w, err := parent.CreatePart(h)
	if err != nil {
		return err
	}
	return closePart(w, write)
}
func closePart(w *message.Writer, write func(*message.Writer) error) error {
	return errors.Join(write(w), w.Close())
}

func textPart(w *message.Writer, kind, body string) error {
	var h message.Header
	h.SetContentType(kind, map[string]string{"charset": "UTF-8"})
	h.Set("Content-Transfer-Encoding", "quoted-printable")
	return createPart(w, h, func(dst *message.Writer) error { _, err := io.WriteString(dst, body); return err })
}

func filePart(w *message.Writer, part Part) error {
	name := fileName(part.Filename)
	var h message.Header
	h.SetContentType(mediaType(part.ContentType), map[string]string{"name": name})
	disposition := "attachment"
	if part.Inline {
		disposition = "inline"
		h.Set("Content-ID", "<"+part.ContentID+">")
	}
	// 标准参数编码会为非 ASCII 文件名输出 RFC 2231 的 filename*=utf-8''…。
	encoded := mime.FormatMediaType(disposition, map[string]string{"filename": name})
	if strings.Contains(encoded, "filename*=") {
		fallback := strings.Map(func(r rune) rune {
			if r >= 127 {
				return '_'
			}
			return r
		}, name)
		_, extended, _ := strings.Cut(encoded, ";")
		encoded = mime.FormatMediaType(disposition, map[string]string{"filename": fallback}) + ";" + extended
	}
	h.Set("Content-Disposition", encoded)
	h.Set("Content-Transfer-Encoding", "base64")
	return createPart(w, h, func(dst *message.Writer) error {
		src, err := part.Open()
		if err != nil {
			return err
		}
		_, err = io.Copy(dst, src)
		return errors.Join(err, src.Close())
	})
}
