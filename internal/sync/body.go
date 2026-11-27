package sync

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strconv"
	"strings"
	"time"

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

type bodyTiming struct {
	gate, slot, pool, connect, selectMailbox, fetch, decode, save time.Duration
	connection                                                    string
}

func (m *Manager) fetchBody(ctx context.Context, messageID string) (out store.Message, err error) {
	began := time.Now()
	tm := bodyTiming{connection: "none"}
	defer func() {
		outcome := "ok"
		if err != nil {
			outcome = "failed"
		}
		m.log.DebugContext(ctx, "邮件正文拉取分段耗时", "result", outcome, "total", time.Since(began), "gate_wait", tm.gate, "gate_used", false,
			"slot_wait", tm.slot, "pool_lookup", tm.pool, "connection", tm.connection, "connect_login", tm.connect, "select", tm.selectMailbox,
			"fetch", tm.fetch, "decode", tm.decode, "save", tm.save)
	}()
	item, err := m.repo.Message(ctx, messageID)
	if err != nil || item.BodyFetched {
		return item, bodyStale(err)
	}
	// IMAP PEEK 不改旗标；持久化阶段以同一邮件的 UID 身份做原子条件更新。
	ctx, finish, err := m.foregroundMode(ctx, item.AccountID, false)
	if err != nil {
		return store.Message{}, err
	}
	defer finish()
	if item.Size > maxBodySize {
		return store.Message{}, ErrBodyTooLarge
	}
	c, _, release, err := m.openMessageTimed(ctx, item, true, &tm)
	if err != nil {
		return store.Message{}, bodyStale(err)
	}
	start := time.Now()
	bodies, err := readBodyBatch(c, []imap.UID{imap.UID(item.UID)}, maxBodySize)
	tm.fetch = time.Since(start)
	release()
	if err != nil {
		return store.Message{}, bodyStale(err)
	}
	raw, ok := bodies[imap.UID(item.UID)]
	if !ok {
		return store.Message{}, ErrStale
	}
	if raw == nil {
		return store.Message{}, ErrBodyTooLarge
	}
	prefs, prefsErr := settings.Read(ctx, m.repo)
	start = time.Now()
	attachments, err := decodeBody(&item, raw)
	if err == nil {
		extractBodyOTP(&item, prefsErr == nil && prefs.OTPExtraction)
	}
	tm.decode = time.Since(start)
	if err != nil {
		return store.Message{}, err
	}
	start = time.Now()
	err = m.saveFetchedBody(ctx, item, attachments)
	tm.save = time.Since(start)
	if err != nil {
		return store.Message{}, err
	}
	// 合并返回同期 PATCH 更新的 Flags，或另一个任务已经保存的正文。
	current, err := m.repo.Message(ctx, messageID)
	if err == nil && (current.UIDValidity != item.UIDValidity || current.UID != item.UID || current.FolderID != item.FolderID) {
		err = ErrStale
	}
	return current, bodyStale(err)
}

func (m *Manager) saveFetchedBody(ctx context.Context, item store.Message, attachments []store.Attachment) error {
	saved, storedOTP, err := m.repo.SaveMessageBody(ctx, item, attachments)
	if err != nil {
		return bodyStale(err)
	}
	if saved {
		m.publish(ctx, Event{Kind: PreviewChanged, AccountID: item.AccountID, FolderID: item.FolderID, MessageID: item.ID, Snippet: item.Snippet, OTP: storedOTP})
	}
	return nil
}

func bodyStale(err error) error {
	if errors.Is(err, store.ErrNotFound) || mailboxGone(err) {
		return ErrStale
	}
	return err
}

func (m *Manager) openMessage(ctx context.Context, item store.Message, readonly bool) (*imapclient.Client, store.Folder, func(), error) {
	return m.openMessageTimed(ctx, item, readonly, nil)
}

func (m *Manager) openMessageTimed(ctx context.Context, item store.Message, readonly bool, tm *bodyTiming) (*imapclient.Client, store.Folder, func(), error) {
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
	if folder.UIDValidity != 0 && folder.UIDValidity != item.UIDValidity {
		return nil, folder, nil, ErrStale
	}
	w, _ := ctx.Value(workerKey{}).(*worker)
	c, release, err := m.borrowTimed(ctx, w, a, tm)
	if err != nil {
		return nil, folder, nil, err
	}
	// 复用已登录连接，但每次重新 EXAMINE/SELECT，核对远端邮箱代际。
	start := time.Now()
	sel, err := c.Select(folder.Path, &imap.SelectOptions{ReadOnly: readonly}).Wait()
	if tm != nil {
		tm.selectMailbox = time.Since(start)
	}
	if err == nil && sel.UIDValidity != item.UIDValidity {
		err = ErrStale
	}
	if err != nil {
		release()
		return nil, folder, nil, err
	}
	return c, folder, release, nil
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
	derived := strings.TrimSpace(item.Text) == "" && item.HTML != ""
	item.HTMLTextDerived = &derived
	if derived {
		item.Text = htmlText
	}
	item.HasRemoteImages = remote
	item.Snippet = snippet(item.Text)
	item.NotificationPreview = shortPreview(item.Text, 300)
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

func snippet(s string) string { return shortPreview(s, 200) }

func shortPreview(s string, limit int) string {
	s = strings.Join(strings.Fields(s), " ")
	i := 0
	for offset := range s {
		if i == limit {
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
