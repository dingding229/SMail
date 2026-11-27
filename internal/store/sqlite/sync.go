package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"smail/internal/otp"
	"smail/internal/store"
)

func (d *DB) SetSyncStatus(ctx context.Context, a store.Account, status, message string, at *time.Time) error {
	var last any
	if at != nil {
		last = at.UTC().Format(time.RFC3339Nano)
	}
	return changed(d.db.ExecContext(ctx, `UPDATE accounts SET data=json_set(data,
		'$.Status',?, '$.LastError',?, '$.LastSyncAt', CASE WHEN ? IS NULL THEN json_extract(data,'$.LastSyncAt') ELSE ? END,
		'$.SyncAuthBlocked', json(CASE WHEN ?='auth_error' OR json_extract(data,'$.SyncAuthBlocked')=1 THEN 'true' ELSE 'false' END)), revision=revision+CASE WHEN ?='auth_error' THEN 1 ELSE 0 END
		WHERE id=? AND revision=? AND json_extract(data,'$.Enabled')=1`, status, message, last, last, status, status, a.ID, a.Revision))
}

func (d *DB) ResetFolder(ctx context.Context, folder store.Folder) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM messages WHERE folder_id=?`, folder.ID); err != nil {
		return mapped(err)
	}
	data, err := json.Marshal(folder)
	if err != nil {
		return err
	}
	if err := changed(tx.ExecContext(ctx, `UPDATE folders SET data=? WHERE id=?`, string(data), folder.ID)); err != nil {
		return err
	}
	return tx.Commit()
}

func (d *DB) MessageUIDs(ctx context.Context, folderID string) ([]store.MessageUID, error) {
	rows, err := d.db.QueryContext(ctx, `SELECT id,uid,seen,starred,
		CASE WHEN instr(subject,'=?')>0 AND instr(subject,'?=')>0 THEN subject ELSE '' END,
		coalesce(json_extract(data,'$.Flags.Answered'),0),coalesce(json_extract(data,'$.Flags.Draft'),0)
		FROM messages WHERE folder_id=? ORDER BY uid`, folderID)
	return collect(rows, err, func(row scanner) (item store.MessageUID, err error) {
		err = row.Scan(&item.ID, &item.UID, &item.Flags.Seen, &item.Flags.Flagged, &item.EncodedSubject, &item.Flags.Answered, &item.Flags.Draft)
		return item, mapped(err)
	})
}

func (d *DB) RemoveMessageUIDs(ctx context.Context, folderID string, uids []uint32) error {
	if len(uids) == 0 {
		return nil
	}
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for start := 0; start < len(uids); start += 200 {
		batch := uids[start:min(start+200, len(uids))]
		args := make([]any, 1, len(batch)+1)
		args[0] = folderID
		for _, uid := range batch {
			args = append(args, uid)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM messages WHERE folder_id=? AND uid IN (`+strings.Repeat("?,", len(batch)-1)+`?)`, args...); err != nil {
			return mapped(err)
		}
	}
	return tx.Commit()
}

func (d *DB) SetMessageFlags(ctx context.Context, id string, flags store.Flags) error {
	raw, err := json.Marshal(flags)
	if err != nil {
		return err
	}
	return changed(d.db.ExecContext(ctx, `UPDATE messages SET seen=?,starred=?,data=json_set(data,'$.Flags',json(?)) WHERE id=?`, flags.Seen, flags.Flagged, string(raw), id))
}

// SetMessageSubject 同时更新列表数据和 FTS 源列；FTS 触发器重建该邮件索引。
func (d *DB) SetMessageSubject(ctx context.Context, id, old, decoded string) error {
	return changed(d.db.ExecContext(ctx, `UPDATE messages SET subject=?,data=json_set(data,'$.Subject',?) WHERE id=? AND subject=?`, decoded, decoded, id, old))
}

func (d *DB) RestoreMessage(ctx context.Context, m store.Message, attachments []store.Attachment) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := saveMessage(ctx, tx, m); err != nil {
		return err
	}
	if err := replaceBodyAttachments(ctx, tx, m.ID, attachments); err != nil {
		return err
	}
	return tx.Commit()
}

func (d *DB) SaveMessageBody(ctx context.Context, m store.Message, attachments []store.Attachment) (bool, *otp.Otp, error) {
	if !m.BodyFetched {
		return false, nil, store.ErrInvalid
	}
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return false, nil, err
	}
	defer tx.Rollback()
	key := []any{m.ID, m.AccountID, m.FolderID, m.UIDValidity, m.UID}
	match := `id=? AND account_id=? AND folder_id=? AND uidvalidity=? AND uid=?`
	code, expires, confidence := otpColumns(m)
	// 不写 Flags、发送者、主题或其他同步字段，也不重新插入已经删除的邮件。
	args := []any{m.Text, m.HasAttachments, m.Text, m.HTML, derivedTextJSON(m), m.Snippet, m.NotificationPreview, m.HasRemoteImages, m.HasAttachments, code, expires, confidence}
	var storedCode sql.NullString
	var storedExpiry sql.NullInt64
	var storedConfidence sql.NullFloat64
	err = tx.QueryRowContext(ctx, `UPDATE messages SET body=?,has_attachments=?,snippet_ready=1,
 data=json_set(data,'$.Text',?,'$.HTML',?,'$.HTMLTextDerived',json(?),'$.Snippet',?,'$.NotificationPreview',?,'$.HasRemoteImages',json(CASE WHEN ? THEN 'true' ELSE 'false' END),
 '$.HasAttachments',json(CASE WHEN ? THEN 'true' ELSE 'false' END),'$.BodyFetched',json('true')),
 otp_code=CASE WHEN folder_role IN ('inbox','spam') THEN coalesce(?,otp_code) END,
 otp_expires_at=CASE WHEN folder_role IN ('inbox','spam') THEN coalesce(?,otp_expires_at) END,
 otp_confidence=CASE WHEN folder_role IN ('inbox','spam') THEN coalesce(?,otp_confidence) END
 WHERE `+match+` AND coalesce(json_extract(data,'$.BodyFetched'),0)=0 RETURNING otp_code,otp_expires_at,otp_confidence`, append(args, key...)...).Scan(&storedCode, &storedExpiry, &storedConfidence)
	if errors.Is(err, sql.ErrNoRows) {
		var exists int
		err = tx.QueryRowContext(ctx, `SELECT 1 FROM messages WHERE `+match, key...).Scan(&exists)
		return false, nil, mapped(err)
	}
	if err != nil {
		return false, nil, mapped(err)
	}
	if err := replaceBodyAttachments(ctx, tx, m.ID, attachments); err != nil {
		return false, nil, err
	}
	if err := tx.Commit(); err != nil {
		return false, nil, err
	}
	return true, storedOTP(storedCode, storedExpiry, storedConfidence), nil
}

func derivedTextJSON(m store.Message) string {
	if m.HTMLTextDerived == nil {
		return "null"
	}
	if *m.HTMLTextDerived {
		return "true"
	}
	return "false"
}

func replaceBodyAttachments(ctx context.Context, tx *sql.Tx, id string, attachments []store.Attachment) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM attachments WHERE message_id=?`, id); err != nil {
		return mapped(err)
	}
	for _, a := range attachments {
		if a.MessageID != id {
			return store.ErrInvalid
		}
		if err := saveAttachment(ctx, tx, a); err != nil {
			return err
		}
	}
	return nil
}

const folderCountsSQL = `SELECT coalesce(sum(seen=0),0),count(*) FROM messages WHERE folder_id=?`

func (d *DB) CountFolderMessages(ctx context.Context, id string) (unread, total int, err error) {
	err = d.db.QueryRowContext(ctx, folderCountsSQL, id).Scan(&unread, &total)
	return
}
