package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"smail/internal/otp"
	"smail/internal/store"
)

func readMessage(row scanner) (m store.Message, err error) {
	var raw string
	var role store.FolderRole
	var ready bool
	var code sql.NullString
	var expires sql.NullInt64
	var received int64
	if err = row.Scan(&raw, &role, &ready, &code, &expires, &received); err != nil {
		return m, mapped(err)
	}
	err = json.Unmarshal([]byte(raw), &m)
	m.FolderRole, m.SnippetReady = role, ready
	m.ReceivedAt = time.UnixMicro(received).UTC()
	if code.Valid && expires.Valid {
		m.OTP = &otp.Otp{Code: code.String, ExpiresAt: time.UnixMicro(expires.Int64).UTC()}
	}
	return
}

const latestOTPSQL = `SELECT json_remove(data,'$.Text','$.HTML'),folder_role,snippet_ready,otp_code,otp_expires_at,received_at FROM messages INDEXED BY messages_otp_active
 WHERE folder_role='inbox' AND otp_code IS NOT NULL AND otp_expires_at>? ORDER BY received_at DESC,id DESC LIMIT 1`

func (d *DB) LatestOTP(ctx context.Context, now time.Time) (store.Message, error) {
	return readMessage(d.db.QueryRowContext(ctx, latestOTPSQL, now.UnixMicro()))
}

// 两个有界索引查询取并集：最近收到的待取邮件，以及无论日期的列表前 200 封。
const pendingPreviewsSQL = `WITH recent AS (
 SELECT id,received_at FROM messages WHERE folder_id=? AND snippet_ready=0 AND received_at>=? ORDER BY received_at DESC,id DESC LIMIT ?
), top AS (
 SELECT id,received_at,snippet_ready FROM messages WHERE folder_id=? ORDER BY date DESC,id DESC LIMIT 200
), pending AS (
 SELECT id,received_at FROM recent UNION SELECT id,received_at FROM top WHERE snippet_ready=0
) SELECT json_set(json_remove(m.data,'$.Text','$.HTML'),
 '$.Text',coalesce(substr(json_extract(m.data,'$.Text'),1,4096),''),
 '$.HTML',CASE WHEN coalesce(json_extract(m.data,'$.Text'),'')='' THEN coalesce(substr(json_extract(m.data,'$.HTML'),1,4096),'') ELSE '' END),m.folder_role,m.snippet_ready,m.otp_code,m.otp_expires_at,m.received_at FROM pending p
 JOIN messages m ON m.id=p.id ORDER BY p.received_at DESC,p.id DESC LIMIT ?`

func (d *DB) PendingPreviews(ctx context.Context, id string, cutoff time.Time, limit int) ([]store.Message, error) {
	if limit < 1 || limit > 50 {
		return nil, store.ErrInvalid
	}
	rows, err := d.db.QueryContext(ctx, pendingPreviewsSQL, id, cutoff.UnixMicro(), limit, id, limit)
	return collect(rows, err, readMessage)
}

func otpColumns(m store.Message) (code, expires any) {
	if m.OTP != nil {
		return m.OTP.Code, m.OTP.ExpiresAt.UnixMicro()
	}
	return nil, nil
}

// SavePreview 仅更新摘要/索引/验证码，不覆盖并发旗标、正文缓存或 UID 重置。
func (d *DB) SavePreview(ctx context.Context, m store.Message) (bool, error) {
	code, expires := otpColumns(m)
	result, err := d.db.ExecContext(ctx, `UPDATE messages SET snippet_ready=1,data=json_set(data,'$.Snippet',?),
 body=CASE WHEN coalesce(json_extract(data,'$.BodyFetched'),0)=0 THEN ? ELSE body END,
 otp_code=CASE WHEN folder_role IN ('inbox','spam') THEN ? END,
 otp_expires_at=CASE WHEN folder_role IN ('inbox','spam') THEN ? END
 WHERE id=? AND folder_id=? AND uidvalidity=? AND uid=? AND folder_role=? AND snippet_ready=0`, m.Snippet, m.Snippet, code, expires, m.ID, m.FolderID, m.UIDValidity, m.UID, m.FolderRole)
	if err != nil {
		return false, mapped(err)
	}
	n, err := result.RowsAffected()
	return n == 1, err
}
