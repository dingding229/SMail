package sync

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-message"
	"golang.org/x/net/html"

	"smail/internal/settings"
	"smail/internal/store"
)

const maxBodySize = 32 << 20

var ErrBodyTooLarge = errors.New("邮件正文超过缓存大小限制")
var ErrStale = errors.New("邮件已移动、删除或邮箱已重建，请先同步")
var ErrInactive = errors.New("邮箱账户未启用或同步管理器已停止")

// foreground 将按需请求与该账户的后台写入串行化，连接随请求、账户或服务停止而关闭。
func (m *Manager) foreground(ctx context.Context, accountID string) (context.Context, func(), error) {
	return m.foregroundMode(ctx, accountID, true)
}

func (m *Manager) foregroundMode(ctx context.Context, accountID string, writes bool) (context.Context, func(), error) {
	m.mu.Lock()
	w := m.workers[accountID]
	if m.stopped || w == nil || !w.account.Enabled || m.ctx.Err() != nil {
		m.mu.Unlock()
		return nil, nil, ErrInactive
	}
	m.wg.Add(1)
	m.mu.Unlock()
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(w.ctx, cancel)
	unlock := func() {}
	var err error
	if writes {
		unlock, err = grab(ctx, w.gate)
	} else {
		err = ctx.Err()
	}
	if err != nil {
		stop()
		cancel()
		m.wg.Done()
		return nil, nil, err
	}
	return context.WithValue(ctx, workerKey{}, w), func() { unlock(); stop(); cancel(); m.wg.Done() }, nil
}

func (m *Manager) FetchBody(ctx context.Context, messageID string) (store.Message, error) {
	item, err := m.repo.Message(ctx, messageID)
	if err != nil || item.BodyFetched {
		return item, err
	}
	return m.joinBody(ctx, messageID)
}

func (m *Manager) fetchBody(ctx context.Context, messageID string) (store.Message, error) {
	item, err := m.repo.Message(ctx, messageID)
	if err != nil || item.BodyFetched {
		return item, err
	}
	ctx, finish, err := m.foreground(ctx, item.AccountID)
	if err != nil {
		return store.Message{}, err
	}
	defer finish()
	item, err = m.repo.Message(ctx, messageID)
	if err != nil || item.BodyFetched {
		return item, err
	}
	if item.Size > maxBodySize {
		return store.Message{}, ErrBodyTooLarge
	}
	c, _, closeClient, err := m.openMessage(ctx, item, true)
	if err != nil {
		return store.Message{}, err
	}
	defer closeClient()
	section := &imap.FetchItemBodySection{Peek: true, Partial: &imap.SectionPartial{Size: maxBodySize + 1}}
	found, err := c.Fetch(imap.UIDSetNum(imap.UID(item.UID)), &imap.FetchOptions{UID: true, BodySection: []*imap.FetchItemBodySection{section}}).Collect()
	if err != nil {
		return store.Message{}, err
	}
	if len(found) != 1 {
		return store.Message{}, ErrStale
	}
	raw := found[0].FindBodySection(section)
	if len(raw) == 0 {
		return store.Message{}, ErrStale
	}
	if len(raw) > maxBodySize {
		return store.Message{}, ErrBodyTooLarge
	}
	attachments, err := decodeBody(&item, raw)
	if err != nil {
		return store.Message{}, err
	}
	values, readErr := settings.Read(ctx, m.repo)
	setPreview(&item, item.Text, readErr == nil && values.OTPExtraction)
	if err := m.repo.SaveMessageBody(ctx, item, attachments); err != nil {
		return store.Message{}, err
	}
	m.publish(ctx, Event{Kind: PreviewChanged, AccountID: item.AccountID, FolderID: item.FolderID, MessageID: item.ID, Snippet: item.Snippet, OTP: item.OTP})
	return item, nil
}

func (m *Manager) openMessage(ctx context.Context, item store.Message, readonly bool) (*imapclient.Client, store.Folder, func(), error) {
	a, err := m.repo.Account(ctx, item.AccountID)
	if err != nil {
		return nil, store.Folder{}, nil, err
	}
	folder, err := m.repo.Folder(ctx, item.FolderID)
	if err != nil {
		return nil, folder, nil, err
	}
	if !a.Enabled {
		return nil, folder, nil, ErrInactive
	}
	c, closeClient, err := m.borrowForeground(ctx, a)
	if err != nil {
		return nil, folder, nil, err
	}
	sel, err := c.Select(folder.Path, &imap.SelectOptions{ReadOnly: readonly}).Wait()
	if err == nil && sel.UIDValidity != item.UIDValidity {
		err = ErrStale
	}
	if err != nil {
		closeClient()
		return nil, folder, nil, err
	}
	return c, folder, closeClient, nil
}

func decodeBody(item *store.Message, raw []byte) ([]store.Attachment, error) {
	entity, err := message.Read(bytes.NewReader(raw))
	if err != nil {
		return nil, errors.New("邮件 MIME 格式或编码无效")
	}
	var attachments []store.Attachment
	var plain, markup strings.Builder
	err = entity.Walk(func(path []int, part *message.Entity, partErr error) error {
		if partErr != nil {
			return errors.New("邮件 MIME 部件格式或编码无效")
		}
		kind, params, err := part.Header.ContentType()
		if err != nil {
			return errors.New("邮件内容类型无效")
		}
		if strings.HasPrefix(kind, "multipart/") {
			return nil
		}
		disposition, dp, _ := part.Header.ContentDisposition()
		cid := strings.Trim(part.Header.Get("Content-ID"), " <>\t")
		filename := dp["filename"]
		if filename == "" {
			filename = params["name"]
		}
		inline := disposition == "inline" || cid != "" && strings.HasPrefix(kind, "image/")
		if disposition != "attachment" && filename == "" && cid == "" && (kind == "text/plain" || kind == "text/html") {
			data, err := io.ReadAll(io.LimitReader(part.Body, maxBodySize+1))
			if err != nil {
				return errors.New("邮件正文编码无效")
			}
			if len(data) > maxBodySize {
				return ErrBodyTooLarge
			}
			out := &plain
			if kind == "text/html" {
				out = &markup
			}
			if out.Len()+len(data) > maxBodySize {
				return ErrBodyTooLarge
			}
			if out.Len() > 0 {
				out.WriteByte('\n')
			}
			out.WriteString(strings.ToValidUTF8(string(data), "�"))
			return nil
		}
		size, err := io.Copy(io.Discard, io.LimitReader(part.Body, maxBodySize+1))
		if err != nil {
			return errors.New("邮件附件编码无效")
		}
		if size > maxBodySize {
			return ErrBodyTooLarge
		}
		var coordinates []string
		for _, n := range path {
			coordinates = append(coordinates, strconv.Itoa(n+1))
		}
		attachments = append(attachments, store.Attachment{ID: stableID(item.ID, strings.Join(coordinates, ".")), MessageID: item.ID,
			Filename: headerText(filename), ContentType: kind, ContentID: cid, Size: size, Inline: inline, MIMEPart: mimePart(coordinates)})
		return nil
	})
	if err != nil {
		return nil, err
	}
	item.Text, item.HTML = plain.String(), markup.String()
	htmlText, remote := plainHTML(item.HTML)
	if strings.TrimSpace(item.Text) == "" {
		item.Text = htmlText
	}
	item.HasRemoteImages = remote
	item.Snippet = snippet(item.Text)
	item.HasAttachments = len(attachments) > 0
	item.BodyFetched = true
	return attachments, nil
}

func mimePart(coordinates []string) string {
	if len(coordinates) == 0 {
		return "1"
	}
	return strings.Join(coordinates, ".")
}

func snippet(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	i := 0
	for offset := range s {
		if i == 200 {
			return s[:offset]
		}
		i++
	}
	return s
}

func plainHTML(s string) (string, bool) {
	t := html.NewTokenizer(strings.NewReader(s))
	var text strings.Builder
	var ignored string
	remote := false
	for {
		switch t.Next() {
		case html.ErrorToken:
			return strings.TrimSpace(text.String()), remote
		case html.TextToken:
			if ignored == "" {
				text.Write(t.Text())
				text.WriteByte(' ')
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			tag := t.Token()
			if tag.Data == "script" || tag.Data == "style" {
				ignored = tag.Data
			}
			if tag.Data == "img" {
				for _, a := range tag.Attr {
					if a.Key == "src" {
						value := strings.ToLower(strings.TrimSpace(a.Val))
						remote = remote || strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://") || strings.HasPrefix(value, "//")
					}
				}
			}
		case html.EndTagToken:
			if tag, _ := t.TagName(); string(tag) == ignored {
				ignored = ""
			}
		}
	}
}
