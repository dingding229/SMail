package sqlite

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"smail/internal/store"
)

func (d *DB) Message(ctx context.Context, id string) (store.Message, error) {
	return readMessage(d.db.QueryRowContext(ctx, `SELECT data,folder_role,snippet_ready,otp_code,otp_expires_at,otp_confidence,received_at FROM messages WHERE id=?`, id))
}

type executor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func (d *DB) SaveMessage(ctx context.Context, m store.Message) error {
	return d.SaveMessages(ctx, []store.Message{m})
}

func (d *DB) SaveMessages(ctx context.Context, items []store.Message) error {
	if len(items) == 0 {
		return nil
	}
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	roles := make(map[string]store.FolderRole)
	for _, m := range items {
		if err := saveMessage(ctx, tx, m); err != nil {
			return err
		}
		if m.Flags.Draft {
			continue
		}
		role, ok := roles[m.FolderID]
		if !ok {
			if err := tx.QueryRowContext(ctx, `SELECT role FROM folders WHERE id=?`, m.FolderID).Scan(&role); err != nil {
				return mapped(err)
			}
			roles[m.FolderID] = role
		}
		if err := recordContacts(ctx, tx, m, role); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func saveMessage(ctx context.Context, exec executor, m store.Message) error {
	if m.ID == "" || len(m.ID) > 512 || m.AccountID == "" || m.FolderID == "" || m.UID == 0 || m.UIDValidity == 0 || m.Date.IsZero() || m.Size < 0 {
		return store.ErrInvalid
	}
	m.Date = m.Date.UTC().Truncate(time.Microsecond)
	var correspondents strings.Builder
	correspondents.WriteString(m.From.Name + " " + m.From.Address)
	for _, group := range [][]store.Address{m.To, m.CC, m.BCC} {
		for _, a := range group {
			correspondents.WriteString(" " + a.Name + " " + a.Address)
		}
	}
	code, expires, confidence := otpColumns(m)
	body := m.Text
	if !m.BodyFetched && body == "" {
		body = m.Snippet
	}
	return saveJSON(ctx, exec, `INSERT INTO messages(id,account_id,folder_id,uidvalidity,uid,date,seen,starred,has_attachments,subject,sender,body,folder_role,received_at,snippet_ready,otp_code,otp_expires_at,otp_confidence,data)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,coalesce((SELECT role FROM folders WHERE id=?),''),?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET account_id=excluded.account_id,folder_id=excluded.folder_id,
		uidvalidity=excluded.uidvalidity,uid=excluded.uid,date=excluded.date,seen=excluded.seen,starred=excluded.starred,
		has_attachments=excluded.has_attachments,subject=excluded.subject,sender=excluded.sender,body=excluded.body,data=excluded.data,folder_role=excluded.folder_role,received_at=excluded.received_at,snippet_ready=excluded.snippet_ready,
 otp_code=excluded.otp_code,otp_expires_at=excluded.otp_expires_at,otp_confidence=excluded.otp_confidence`,
		m, m.ID, m.AccountID, m.FolderID, m.UIDValidity, m.UID, m.Date.UnixMicro(), m.Flags.Seen, m.Flags.Flagged, m.HasAttachments, m.Subject, correspondents.String(), body, m.FolderID, m.ReceiptTime().UnixMicro(), m.SnippetReady || m.BodyFetched || m.Snippet != "", code, expires, confidence)
}

func (d *DB) DeleteMessage(ctx context.Context, id string) error {
	return d.deleteOne(ctx, `DELETE FROM messages WHERE id=?`, id)
}

func (d *DB) Messages(ctx context.Context, f store.MessageFilter) (store.MessagePage, error) {
	return d.messagePage(ctx, f, "", nil)
}

func (d *DB) Search(ctx context.Context, query string, f store.MessageFilter) (store.MessagePage, error) {
	terms := strings.Fields(query)
	if len(terms) == 0 || len(terms) > 64 || len(query) > 4096 || strings.ContainsRune(query, 0) {
		return store.MessagePage{}, store.ErrInvalid
	}
	// trigram 对不足三个字符的词无索引项，改用受同一筛选约束的字面子串匹配。
	var indexed, short []string
	for _, term := range terms {
		if utf8.RuneCountInString(term) < 3 {
			short = append(short, term)
		} else {
			indexed = append(indexed, `"`+strings.ReplaceAll(term, `"`, `""`)+`"`)
		}
	}
	return d.messagePage(ctx, f, strings.Join(indexed, " AND "), short)
}

const threadMessagesSQL = `SELECT json_remove(data,'$.Text','$.HTML'),folder_role,snippet_ready,otp_code,otp_expires_at,otp_confidence,received_at FROM messages WHERE account_id=?
 AND json_extract(data,'$.ThreadID')=? AND id<>? ORDER BY date DESC,id DESC`

func (d *DB) ThreadMessages(ctx context.Context, accountID, threadID, excludeID string) ([]store.Message, error) {
	rows, err := d.db.QueryContext(ctx, threadMessagesSQL, accountID, threadID, excludeID)
	return collect(rows, err, readMessage)
}

type pageCursor struct {
	Date      int64  `json:"d"`
	ID        string `json:"i"`
	Watermark int64  `json:"w"`
}

func (d *DB) messagePage(ctx context.Context, f store.MessageFilter, match string, short []string) (store.MessagePage, error) {
	var page store.MessagePage
	if f.Limit < 0 || f.Limit > 200 {
		return page, store.ErrInvalid
	}
	if f.Limit == 0 {
		f.Limit = 50
	}
	query, args, watermark, err := d.messagePageSQL(ctx, f, match, short)
	if err != nil {
		return page, err
	}
	rows, err := d.db.QueryContext(ctx, query, args...)

	page.Items, err = collect(rows, err, readMessage)
	if err != nil {
		return store.MessagePage{}, err
	}
	if len(page.Items) > f.Limit {
		page.Items = page.Items[:f.Limit]
		last := page.Items[len(page.Items)-1]
		raw, err := json.Marshal(pageCursor{last.Date.UnixMicro(), last.ID, watermark})
		if err != nil {
			return store.MessagePage{}, err
		}
		page.NextCursor = base64.RawURLEncoding.EncodeToString(raw)
	}
	return page, nil
}

func (d *DB) messagePageSQL(ctx context.Context, f store.MessageFilter, match string, short []string) (string, []any, int64, error) {
	column := "m.data"
	if f.SummaryOnly {
		column = "json_remove(m.data,'$.Text','$.HTML')"
	}
	query := `SELECT ` + column + `,m.folder_role,m.snippet_ready,m.otp_code,m.otp_expires_at,m.otp_confidence,m.received_at FROM messages m`
	var where []string
	var args []any
	add := func(cond string, values ...any) {
		where = append(where, cond)
		args = append(args, values...)
	}
	if match != "" {
		query += ` JOIN message_fts ON message_fts.rowid=m.rowid`
		add(`message_fts MATCH ?`, match)
	}
	for _, term := range short {
		add(`(instr(lower(m.subject), lower(?))>0 OR instr(lower(m.sender), lower(?))>0 OR instr(lower(m.body), lower(?))>0)`, term, term, term)
	}
	if f.OnlyEnabled {
		query += ` JOIN accounts a ON a.id=m.account_id`
		add(`json_extract(a.data,'$.Enabled')=1`)
	}
	if f.AccountID != "" {
		add(`m.account_id=?`, f.AccountID)
	}
	if f.FolderID != "" {
		add(`m.folder_id=?`, f.FolderID)
	}
	if f.Role != "" {
		add(`m.folder_role=?`, f.Role)
	}
	if f.Unread != nil {
		add(`m.seen=?`, !*f.Unread)
	}
	if f.AllStarred {
		add(`m.starred=1`)
	}
	if f.Starred != nil {
		add(`m.starred=?`, *f.Starred)
	}
	if f.HasAttachments != nil {
		add(`m.has_attachments=?`, *f.HasAttachments)
	}
	var watermark int64
	if f.Cursor != "" {
		if len(f.Cursor) > 8192 {
			return "", nil, 0, store.ErrInvalid
		}
		raw, err := base64.RawURLEncoding.DecodeString(f.Cursor)
		var c pageCursor
		if err != nil || json.Unmarshal(raw, &c) != nil || c.ID == "" || len(c.ID) > 512 || c.Watermark <= 0 {
			return "", nil, 0, store.ErrInvalid
		}
		add(`(m.date,m.id)<(?,?)`, c.Date, c.ID)
		watermark = c.Watermark
	} else if err := d.db.QueryRowContext(ctx, `SELECT value FROM message_list_counter WHERE id=1`).Scan(&watermark); err != nil {
		return "", nil, 0, err
	}
	// 续页固定首次查询前的插入水位，阻止后来插入的旧日期邮件进入这一次遍历。
	add(`m.list_sequence<=?`, watermark)
	if len(where) > 0 {
		query += ` WHERE ` + strings.Join(where, ` AND `)
	}
	return query + ` ORDER BY m.date DESC,m.id DESC LIMIT ?`, append(args, f.Limit+1), watermark, nil
}
