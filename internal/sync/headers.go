package sync

import (
	"bufio"
	"bytes"
	"errors"
	"net/textproto"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	mailimap "smail/internal/mail/imap"
	"smail/internal/store"
)

var messageIDPattern = regexp.MustCompile(`<([^<>\s]+)>`)
var subjectPrefix = regexp.MustCompile(`(?i)^(re|fw|fwd|回复|轉寄|转发)\s*[:：]\s*`)

func messageIDs(raw string) []string {
	matches := messageIDPattern.FindAllStringSubmatch(raw, 256)
	ids := make([]string, 0, len(matches))
	for _, match := range matches {
		ids = append(ids, match[1])
	}
	return ids
}

func headerText(raw string) string {
	decoded, err := mailimap.WordDecoder().DecodeHeader(raw)
	if err == nil && utf8.ValidString(decoded) {
		return decoded
	}
	return strings.ToValidUTF8(raw, "�")
}

func addrList(in []imap.Address) []store.Address {
	var out []store.Address
	for _, a := range in {
		if addr := a.Addr(); addr != "" {
			out = append(out, store.Address{Name: headerText(a.Name), Address: strings.ToValidUTF8(addr, "�")})
		}
	}
	return out
}

func flags(in []imap.Flag) store.Flags {
	var out store.Flags
	for _, f := range in {
		switch strings.ToLower(string(f)) {
		case `\seen`:
			out.Seen = true
		case `\flagged`:
			out.Flagged = true
		case `\answered`:
			out.Answered = true
		case `\draft`:
			out.Draft = true
		}
	}
	return out
}

func threadID(m store.Message) string {
	root := m.MessageIDHeader
	if len(m.References) > 0 {
		root = m.References[0]
	} else if m.InReplyTo != "" {
		root = m.InReplyTo
	}
	if root != "" {
		return stableID(m.AccountID, "message-id", root)
	}
	subject := strings.TrimSpace(m.Subject)
	for {
		updated := subjectPrefix.ReplaceAllString(subject, "")
		if updated == subject {
			break
		}
		subject = updated
	}
	var recipients []string
	for _, group := range [][]store.Address{{m.From}, m.To, m.CC, m.BCC} {
		for _, a := range group {
			if a.Address != "" {
				recipients = append(recipients, strings.ToLower(a.Address))
			}
		}
	}
	slices.Sort(recipients)
	return stableID(m.AccountID, "participants", strings.ToLower(strings.Join(strings.Fields(subject), " ")), strings.Join(slices.Compact(recipients), ","))
}

func decodeSummary(f store.Folder, b *imapclient.FetchMessageBuffer, section *imap.FetchItemBodySection) (store.Message, error) {
	e := b.Envelope
	if e == nil || b.UID == 0 {
		return store.Message{}, errors.New("邮件缺少必要的头部")
	}
	m := store.Message{AccountID: f.AccountID, FolderID: f.ID, UID: uint32(b.UID), UIDValidity: f.UIDValidity,
		Subject: headerText(e.Subject), MessageIDHeader: strings.Trim(e.MessageID, " <>\t"), Flags: flags(b.Flags), Date: e.Date.UTC(), Size: b.RFC822Size,
		To: addrList(e.To), CC: addrList(e.Cc), BCC: addrList(e.Bcc), ReplyTo: addrList(e.ReplyTo)}
	if len(e.InReplyTo) > 0 {
		m.InReplyTo = e.InReplyTo[0]
	}
	if from := addrList(e.From); len(from) > 0 {
		m.From = from[0]
	}
	m.ReceivedAt = b.InternalDate.UTC()
	m.FolderRole = f.Role
	if m.Date.IsZero() {
		m.Date = b.InternalDate.UTC()
	}
	if m.Date.IsZero() || m.Size < 0 {
		return store.Message{}, errors.New("邮件日期或大小无效")
	}
	if raw := b.FindBodySection(section); len(raw) > 0 {
		if int64(len(raw)) >= section.Partial.Size {
			return store.Message{}, errors.New("邮件补充头部超过限制")
		}
		h, err := textproto.NewReader(bufio.NewReader(bytes.NewReader(raw))).ReadMIMEHeader()
		if err != nil {
			return store.Message{}, errors.New("邮件补充头部格式无效")
		}
		m.References = messageIDs(h.Get("References"))
		if ids := messageIDs(h.Get("In-Reply-To")); len(ids) > 0 {
			m.InReplyTo = ids[0]
		}
		m.ListUnsubscribe = headersValue(h.Get("List-Unsubscribe"))
	}
	if b.BodyStructure != nil {
		m.PreviewPart = previewPart(b.BodyStructure)
		b.BodyStructure.Walk(func(_ []int, part imap.BodyStructure) bool {
			if leaf, ok := part.(*imap.BodyStructureSinglePart); ok {
				disp := leaf.Disposition()
				if leaf.Filename() != "" || disp != nil && strings.EqualFold(disp.Value, "attachment") || leaf.ID != "" && strings.HasPrefix(leaf.MediaType(), "image/") {
					m.HasAttachments = true
				}
			}
			return true
		})
	}
	m.ID = stableID(f.ID, strconv.FormatUint(uint64(f.UIDValidity), 10), strconv.FormatUint(uint64(m.UID), 10))
	m.ThreadID = threadID(m)
	return m, nil
}

func headersValue(s string) string { return strings.ToValidUTF8(strings.TrimSpace(s), "�") }
