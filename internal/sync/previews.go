package sync

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"mime/quotedprintable"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	mailimap "smail/internal/mail/imap"
	"smail/internal/mailtext"
	"smail/internal/otp"
	"smail/internal/settings"
	"smail/internal/store"
)

const previewBatch = 50
const recentPreviewAge = 30 * 24 * time.Hour

var errPreviewBytes = errors.New("IMAP 摘要部件超过局部请求的大小限制")

func previewPart(root imap.BodyStructure) *store.PreviewPart {
	if root == nil {
		return nil
	}
	var htmlPart, plainPart *store.PreviewPart
	root.Walk(func(path []int, bs imap.BodyStructure) bool {
		if plainPart != nil {
			return false
		}
		if d := bs.Disposition(); d != nil && strings.EqualFold(d.Value, "attachment") {
			return false
		}
		leaf, ok := bs.(*imap.BodyStructureSinglePart)
		if !ok {
			return true
		}
		kind := leaf.MediaType()
		if leaf.Filename() != "" || (kind != "text/plain" && kind != "text/html") {
			return false
		}
		part := &store.PreviewPart{Part: slices.Clone(path), Encoding: leaf.Encoding, Charset: leaf.Params["charset"], HTML: kind == "text/html"}
		if part.HTML {
			if htmlPart == nil {
				htmlPart = part
			}
		} else {
			plainPart = part
		}
		return false
	})
	if plainPart != nil {
		return plainPart
	}
	return htmlPart
}

func decodePreview(part *store.PreviewPart, raw []byte) string {
	var src io.Reader = bytes.NewReader(raw)
	switch strings.ToLower(strings.TrimSpace(part.Encoding)) {
	case "base64":
		src = base64.NewDecoder(base64.StdEncoding, src)
	case "quoted-printable":
		src = quotedprintable.NewReader(src)
	case "", "7bit", "8bit", "binary":
	default:
		return ""
	}
	// 局部读取可能结束在传输编码分组中，只使用已完整解码的前缀。
	decoded, _ := io.ReadAll(src)
	text := mailimap.DecodeCharset(part.Charset, decoded)
	if part.HTML {
		text = mailtext.HTML(text, otp.TextLimit)
	}
	return text
}

func setPreview(item *store.Message, text string, enabled bool) {
	item.Snippet = snippet(text)
	item.NotificationPreview = shortPreview(text, 300)
	extractPreviewOTP(item, text, enabled)
}

func extractPreviewOTP(item *store.Message, text string, enabled bool) {
	item.OTP = nil
	if enabled && (item.FolderRole == store.RoleInbox || item.FolderRole == store.RoleSpam) {
		item.OTP, _ = otp.ExtractParts(item.Subject, text, item.HTML, item.ReceiptTime())
	}
}

// 完整正文没有新结果时保留预取值；数据库写入亦保护同期提交的摘要验证码。
func extractBodyOTP(item *store.Message, enabled bool) {
	if !enabled || item.FolderRole != store.RoleInbox && item.FolderRole != store.RoleSpam {
		item.OTP = nil
		return
	}
	if value, ok := otp.ExtractParts(item.Subject, item.PlainBody(), item.HTML, item.ReceiptTime()); ok {
		item.OTP = value
	}
}

// 背景任务只在主 worker 提交邮件头后收到信号；错开批次，优先处理收件箱。
func (m *Manager) runPreviews(w *worker) {
	for {
		select {
		case <-w.ctx.Done():
			return
		case <-w.previewWake:
		}
		folders, err := m.repo.Folders(w.ctx, w.account.ID)
		if err != nil {
			continue
		}
		slices.SortStableFunc(folders, func(a, b store.Folder) int {
			rank := func(role store.FolderRole) int {
				switch role {
				case store.RoleInbox:
					return 0
				case store.RoleSpam:
					return 1
				default:
					return 2
				}
			}
			return rank(a.Role) - rank(b.Role)
		})
		// 每轮每个文件夹处理一批，避免大收件箱永远挡住其他文件夹。
		for len(folders) > 0 && w.ctx.Err() == nil {
			next := folders[:0]
			for _, f := range folders {
				if !f.Selectable || w.ctx.Err() != nil {
					continue
				}
				more, err := m.previewFolderBatch(w, f)
				if err != nil {
					if w.ctx.Err() == nil && !errors.Is(err, errPreviewYield) && !errors.Is(err, ErrStale) && !errors.Is(err, store.ErrNotFound) {
						m.logUpstream(w.ctx, "后台补取邮件摘要失败", w.account.ID, err)
					}
					// 远端失败等下一次同步再试；写入优先的让步可在下批重试。
					if errors.Is(err, errPreviewYield) {
						next = append(next, f)
					}
				} else if more {
					next = append(next, f)
				}
				if !pausePreview(w.ctx) {
					return
				}
			}
			folders = next
		}
		if !m.cfg.DisableBodyPrefetch && w.ctx.Err() == nil {
			m.prefetchInboxBodies(w)
		}
	}
}

func pausePreview(ctx context.Context) bool {
	timer := time.NewTimer(30 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func (m *Manager) previewFolderBatch(w *worker, f store.Folder) (bool, error) {
	ctx, cancel := context.WithTimeout(w.ctx, 12*time.Second)
	defer cancel()
	items, err := m.repo.PendingPreviews(ctx, f.ID, time.Now().Add(-recentPreviewAge), previewBatch)
	if err != nil || len(items) == 0 {
		return false, err
	}
	// 先处理已经缓存的正文；只有缺正文的项目才占用 IMAP 工作槽。
	var remote []*store.Message
	for i := range items {
		if !items[i].BodyFetched {
			remote = append(remote, &items[i])
		}
	}
	texts := make(map[uint32]string)
	if len(remote) > 0 {
		if err := m.fetchPreviews(ctx, w, f, remote, texts); err != nil {
			return false, err
		}
	}
	values, err := settings.Read(ctx, m.repo)
	if err != nil {
		return false, err
	}
	for _, item := range items {
		text := texts[item.UID]
		if item.BodyFetched {
			text = otp.Prefix(item.PlainBody())
			if text == "" && item.HTML != "" {
				text = mailtext.HTML(item.HTML, otp.TextLimit)
			}
		}
		setPreview(&item, text, values.OTPExtraction)
		saved, err := m.repo.SavePreview(ctx, item)
		if err != nil {
			return false, err
		}
		if saved {
			m.publish(ctx, Event{Kind: PreviewChanged, AccountID: item.AccountID, FolderID: item.FolderID, MessageID: item.ID, Snippet: item.Snippet, OTP: item.OTP})
		}
	}
	return len(items) == previewBatch, nil
}

var errPreviewYield = errors.New("上游工作槽供主同步或前台请求优先使用")

func (m *Manager) fetchPreviews(ctx context.Context, w *worker, f store.Folder, items []*store.Message, texts map[uint32]string) (err error) {
	ctx, c, release, err := m.tryBorrowPreview(ctx, w)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = c.Close()
		}
		if context.Cause(ctx) == errPreviewYield {
			err = errPreviewYield
		}
		release()
	}()
	selected, err := c.Select(f.Path, &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		return err
	}
	if selected.UIDValidity != f.UIDValidity {
		return ErrStale
	}
	// 旧版本已同步的头部没有部件描述，分批读 BODYSTRUCTURE 补齐。
	var unknown []imap.UID
	byUID := make(map[imap.UID]*store.Message, len(items))
	for _, m := range items {
		uid := imap.UID(m.UID)
		byUID[uid] = m
		if m.PreviewPart == nil {
			unknown = append(unknown, uid)
		}
	}
	if len(unknown) > 0 {
		results, err := c.Fetch(imap.UIDSetNum(unknown...), &imap.FetchOptions{UID: true, BodyStructure: &imap.FetchItemBodyStructure{Extended: true}}).Collect()
		if err != nil {
			return err
		}
		for _, row := range results {
			if item := byUID[row.UID]; item != nil {
				item.PreviewPart = previewPart(row.BodyStructure)
			}
		}
	}
	type request struct {
		part []int
		uids []imap.UID
	}
	groups := make(map[string]*request)
	for _, item := range items {
		if item.PreviewPart == nil {
			continue
		}
		var key strings.Builder
		for _, n := range item.PreviewPart.Part {
			key.WriteString(strconv.Itoa(n))
			key.WriteByte('.')
		}
		k := key.String()
		if groups[k] == nil {
			groups[k] = &request{part: item.PreviewPart.Part}
		}
		groups[k].uids = append(groups[k].uids, imap.UID(item.UID))
	}
	for _, group := range groups {
		section := &imap.FetchItemBodySection{Part: group.part, Peek: true, Partial: &imap.SectionPartial{Size: otp.TextLimit}}
		cmd := c.Fetch(imap.UIDSetNum(group.uids...), &imap.FetchOptions{UID: true, BodySection: []*imap.FetchItemBodySection{section}})
		for msg := cmd.Next(); msg != nil; msg = cmd.Next() {
			var uid imap.UID
			var raw []byte
			for field := msg.Next(); field != nil; field = msg.Next() {
				switch field := field.(type) {
				case imapclient.FetchItemDataUID:
					uid = field.UID
				case imapclient.FetchItemDataBodySection:
					if !field.MatchCommand(section) || field.Literal == nil {
						continue
					}
					if field.Literal.Size() > otp.TextLimit {
						// 消费者中止读 literal 时必须并行关闭连接和排空命令。
						go c.Close()
						_ = cmd.Close()
						return errPreviewBytes
					}
					raw, err = io.ReadAll(field.Literal)
					if err != nil {
						go c.Close()
						_ = cmd.Close()
						return err
					}
				}
			}
			if item := byUID[uid]; item != nil && item.PreviewPart != nil && raw != nil {
				texts[uint32(uid)] = decodePreview(item.PreviewPart, raw)
			}
		}
		if err := cmd.Close(); err != nil {
			return err
		}
	}
	return nil
}
