package sync

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"smail/internal/settings"
	"smail/internal/store"
)

const (
	bodyPrefetchBatch = 10
	maxPrefetchBody   = 2 << 20
	bodyPrefetchAge   = 7 * 24 * time.Hour
)

func (m *Manager) prefetchInboxBodies(w *worker) {
	folders, err := m.repo.Folders(w.ctx, w.account.ID)
	if err != nil {
		return
	}
	for _, f := range folders {
		if f.Role != store.RoleInbox || !f.Selectable {
			continue
		}
		// 查询只包含已补摘要的最近邮件。每轮保留固定候选，坏邮件不会在同一轮死循环。
		items, err := m.repo.PendingBodies(w.ctx, f.ID, time.Now().Add(-bodyPrefetchAge))
		if err != nil {
			return
		}
		for len(items) > 0 && w.ctx.Err() == nil && len(w.previewWake) == 0 {
			n := min(len(items), bodyPrefetchBatch)
			err := m.prefetchBodyBatch(w, f, items[:n])
			if !errors.Is(err, errPreviewYield) {
				items = items[n:]
			}
			if err != nil && !errors.Is(err, errPreviewYield) && !errors.Is(err, ErrStale) && w.ctx.Err() == nil {
				m.logUpstream(w.ctx, "后台预取邮件正文失败", w.account.ID, err)
			}
			if !pausePreview(w.ctx) {
				return
			}
		}
	}
}

func (m *Manager) prefetchBodyBatch(w *worker, f store.Folder, items []store.Message) (err error) {
	ctx, cancel := context.WithTimeout(w.ctx, 20*time.Second)
	defer cancel()
	var uids []imap.UID
	for _, item := range items {
		if item.Size <= maxPrefetchBody && item.UIDValidity == f.UIDValidity {
			uids = append(uids, imap.UID(item.UID))
		}
	}
	if len(uids) == 0 {
		return nil
	}
	bodies, err := m.loadPrefetchBatch(ctx, w, f, uids)
	if err != nil {
		return err
	}
	prefs, prefsErr := settings.Read(ctx, m.repo)
	for _, item := range items {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if len(w.previewWake) > 0 {
			return nil
		} // 新邮件摘要优先，剩余未保存的正文留给下一轮。
		raw := bodies[imap.UID(item.UID)]
		if len(raw) == 0 {
			continue
		}
		attachments, err := decodeBody(&item, raw)
		if err != nil {
			continue
		}
		extractPreviewOTP(&item, item.Text, prefsErr == nil && prefs.OTPExtraction)
		if err := m.saveFetchedBody(ctx, item, attachments); err != nil && !errors.Is(err, ErrStale) {
			return err
		}
	}
	return nil
}

func (m *Manager) loadPrefetchBatch(ctx context.Context, w *worker, f store.Folder, uids []imap.UID) (bodies map[imap.UID][]byte, err error) {
	network, c, release, err := m.borrowBackground(ctx, w, w.account, prefetchWork, false)
	if err != nil {
		return nil, err
	}
	defer func() {
		if context.Cause(network) == errPreviewYield {
			err = errPreviewYield
		}
		release()
	}()
	selected, err := c.Select(f.Path, &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		return nil, bodyStale(err)
	}
	if selected.UIDValidity != f.UIDValidity {
		return nil, ErrStale
	}
	return readBodyBatch(c, uids, maxPrefetchBody)
}

// readBodyBatch 对响应 literal 再做一次大小校验，不能仅依赖上游遵守 partial 请求。
func readBodyBatch(c *imapclient.Client, uids []imap.UID, limit int) (map[imap.UID][]byte, error) {
	set := imap.UIDSetNum(uids...)
	section := &imap.FetchItemBodySection{Peek: true, Partial: &imap.SectionPartial{Size: int64(limit) + 1}}
	cmd := c.Fetch(set, &imap.FetchOptions{UID: true, BodySection: []*imap.FetchItemBodySection{section}})
	out := make(map[imap.UID][]byte, len(uids))
	aborted := func(err error) (map[imap.UID][]byte, error) {
		go c.Close()
		_ = cmd.Close()
		return nil, err
	}
	for msg := cmd.Next(); msg != nil; msg = cmd.Next() {
		var uid imap.UID
		var raw []byte
		tooLarge := false
		for data := msg.Next(); data != nil; data = msg.Next() {
			switch v := data.(type) {
			case imapclient.FetchItemDataUID:
				uid = v.UID
			case imapclient.FetchItemDataBodySection:
				if v.Literal == nil || !v.MatchCommand(section) {
					continue
				}
				if size := v.Literal.Size(); size > int64(limit) {
					if size > int64(limit)+1 {
						return aborted(ErrBodyTooLarge)
					}
					// 遵守 partial 的服务器最多返回上限+1；跳过该封，不影响同批其他邮件。
					if _, err := io.Copy(io.Discard, v.Literal); err != nil {
						return aborted(err)
					}
					tooLarge = true
					continue
				}
				var err error
				raw, err = io.ReadAll(v.Literal)
				if err != nil {
					return aborted(err)
				}
			}
		}
		if set.Contains(uid) {
			if tooLarge {
				out[uid] = nil
			} else if len(raw) > 0 {
				out[uid] = raw
			}
		}
	}
	if err := cmd.Close(); err != nil {
		return nil, err
	}
	return out, nil
}
