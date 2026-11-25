package sync

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"mime/quotedprintable"
	"net/textproto"
	"strconv"
	"strings"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"smail/internal/store"
)

// StreamRaw 将 BODY.PEEK[] 中的 literal 直接交给响应，不在内存累积原始邮件。
func (m *Manager) StreamRaw(ctx context.Context, id string, copyTo func(io.Reader, int64) error) error {
	return m.withDownload(ctx, id, func(item store.Message, c *imapclient.Client, closeClient func(), _ context.Context) error {
		return streamSection(c, closeClient, imap.UID(item.UID), &imap.FetchItemBodySection{Peek: true}, copyTo)
	})
}

// StreamAttachment 只取目标 MIME 部件及其编码头，解码传输编码，但不改写附件字符集。
func (m *Manager) StreamAttachment(ctx context.Context, id, attachmentID string, out io.Writer) error {
	return m.withDownload(ctx, id, func(item store.Message, c *imapclient.Client, closeClient func(), ctx context.Context) error {
		att, err := m.repo.Attachment(ctx, id, attachmentID)
		if err != nil {
			return err
		}
		var part []int
		for _, coordinate := range strings.Split(att.MIMEPart, ".") {
			n, err := strconv.Atoi(coordinate)
			if err != nil || n < 1 || len(part) > 64 {
				return ErrStale
			}
			part = append(part, n)
		}
		uid := imap.UID(item.UID)
		mimeHeader := &imap.FetchItemBodySection{Part: part, Specifier: imap.PartSpecifierMIME, Peek: true, Partial: &imap.SectionPartial{Size: 64 << 10}}
		encoding, err := readTransferEncoding(c, uid, mimeHeader)
		if err != nil && !errors.Is(err, ErrStale) {
			return err
		}
		if len(part) == 1 && part[0] == 1 && (errors.Is(err, ErrStale) || encoding == "") {
			// 顶层单部件的 MIME 头在部分服务器上仅可通过主头部取得。
			encoding, err = readTransferEncoding(c, uid, &imap.FetchItemBodySection{Specifier: imap.PartSpecifierHeader,
				HeaderFields: []string{"Content-Transfer-Encoding"}, Peek: true, Partial: &imap.SectionPartial{Size: 64 << 10}})
		}
		if err != nil {
			return err
		}
		return streamSection(c, closeClient, uid, &imap.FetchItemBodySection{Part: part, Peek: true}, func(body io.Reader, _ int64) error {
			switch encoding {
			case "base64":
				body = base64.NewDecoder(base64.StdEncoding, body)
			case "quoted-printable":
				body = quotedprintable.NewReader(body)
			case "", "7bit", "8bit", "binary":
			default:
				return errors.New("附件使用不支持的传输编码")
			}
			_, err := io.Copy(out, body)
			return err
		})
	})
}

func readTransferEncoding(c *imapclient.Client, uid imap.UID, section *imap.FetchItemBodySection) (string, error) {
	items, err := c.Fetch(imap.UIDSetNum(uid), &imap.FetchOptions{UID: true, BodySection: []*imap.FetchItemBodySection{section}}).Collect()
	if err != nil {
		return "", err
	}
	if len(items) != 1 {
		return "", ErrStale
	}
	raw := items[0].FindBodySection(section)
	if len(raw) == 0 {
		return "", ErrStale
	}
	if int64(len(raw)) >= section.Partial.Size {
		return "", errors.New("附件 MIME 头部过大")
	}
	head, err := textproto.NewReader(bufio.NewReader(bytes.NewReader(raw))).ReadMIMEHeader()
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.ToLower(strings.TrimSpace(head.Get("Content-Transfer-Encoding"))), nil
}

func (m *Manager) withDownload(ctx context.Context, id string, run func(store.Message, *imapclient.Client, func(), context.Context) error) error {
	item, err := m.repo.Message(ctx, id)
	if err != nil {
		return err
	}
	ctx, finish, err := m.foregroundMode(ctx, item.AccountID, false)
	if err != nil {
		return err
	}
	defer finish()
	item, err = m.repo.Message(ctx, id)
	if err != nil {
		return err
	}
	c, _, closeClient, err := m.openMessage(ctx, item, true)
	if err != nil {
		return err
	}
	defer closeClient()
	return run(item, c, func() { _ = c.Close() }, ctx)
}

func streamSection(c *imapclient.Client, closeClient func(), uid imap.UID, section *imap.FetchItemBodySection, copyTo func(io.Reader, int64) error) error {
	cmd := c.Fetch(imap.UIDSetNum(uid), &imap.FetchOptions{UID: true, BodySection: []*imap.FetchItemBodySection{section}})
	found := false
	for msg := cmd.Next(); msg != nil; msg = cmd.Next() {
		for next := msg.Next(); next != nil; next = msg.Next() {
			body, ok := next.(imapclient.FetchItemDataBodySection)
			if !ok || body.Literal == nil || !body.MatchCommand(section) || found {
				continue
			}
			found = true
			if err := copyTo(body.Literal, body.Literal.Size()); err != nil {
				// 解码器正在等待 literal 消费，先中断连接并并行释放命令。
				go closeClient()
				_ = cmd.Close()
				return err
			}
		}
	}
	if err := cmd.Close(); err != nil {
		return err
	}
	if !found {
		return ErrStale
	}
	return nil
}
