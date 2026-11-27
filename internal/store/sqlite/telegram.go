package sqlite

import (
	"context"
	"time"

	"smail/internal/store"
)

func (d *DB) TelegramState(ctx context.Context) ([]byte, error) {
	var raw []byte
	err := d.db.QueryRowContext(ctx, `SELECT data FROM telegram_state WHERE id=1`).Scan(&raw)
	return raw, mapped(err)
}
func (d *DB) SaveTelegramState(ctx context.Context, raw []byte, clearQueue, clearCallbacks bool) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `INSERT INTO telegram_state VALUES(1,?) ON CONFLICT(id) DO UPDATE SET data=excluded.data`, raw); err != nil {
		return err
	}
	if clearQueue {
		if _, err = tx.ExecContext(ctx, `DELETE FROM telegram_queue`); err != nil {
			return err
		}
	}
	if clearCallbacks {
		if _, err = tx.ExecContext(ctx, `DELETE FROM telegram_callbacks`); err != nil {
			return err
		}
	}
	return tx.Commit()
}
func (d *DB) QueueTelegram(ctx context.Context, j store.TelegramJob) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `DELETE FROM telegram_queue WHERE created_at<=?`, j.CreatedAt.Add(-24*time.Hour).UnixMicro()); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO telegram_queue(message_id,binding,created_at,next_at)
 SELECT id,?,?,? FROM messages WHERE id=? AND folder_role='inbox' ON CONFLICT(message_id) DO NOTHING`, j.Binding, j.CreatedAt.UnixMicro(), j.NextAt.UnixMicro(), j.MessageID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM telegram_queue WHERE rowid IN (SELECT rowid FROM telegram_queue ORDER BY created_at DESC,rowid DESC LIMIT -1 OFFSET 2000)`); err != nil {
		return err
	}
	return tx.Commit()
}
func (d *DB) NextTelegram(ctx context.Context, now time.Time) (j store.TelegramJob, err error) {
	if _, err = d.db.ExecContext(ctx, `DELETE FROM telegram_queue WHERE created_at<=?`, now.Add(-24*time.Hour).UnixMicro()); err != nil {
		return
	}
	var made, next int64
	err = d.db.QueryRowContext(ctx, `SELECT message_id,binding,created_at,next_at,attempts FROM telegram_queue WHERE next_at<=? ORDER BY next_at,created_at LIMIT 1`, now.UnixMicro()).Scan(&j.MessageID, &j.Binding, &made, &next, &j.Attempts)
	j.CreatedAt, j.NextAt = time.UnixMicro(made), time.UnixMicro(next)
	return j, mapped(err)
}
func (d *DB) AdvanceTelegram(ctx context.Context, j store.TelegramJob, drop bool) error {
	if drop {
		_, err := d.db.ExecContext(ctx, `DELETE FROM telegram_queue WHERE message_id=? AND binding=? AND created_at=?`, j.MessageID, j.Binding, j.CreatedAt.UnixMicro())
		return err
	}
	_, err := d.db.ExecContext(ctx, `UPDATE telegram_queue SET next_at=?,attempts=? WHERE message_id=? AND binding=? AND created_at=?`, j.NextAt.UnixMicro(), j.Attempts, j.MessageID, j.Binding, j.CreatedAt.UnixMicro())
	return err
}
func (d *DB) TelegramMail(ctx context.Context, id string) (store.Message, error) {
	return readMessage(d.db.QueryRowContext(ctx, `SELECT json_remove(data,'$.HTML','$.Text'),folder_role,snippet_ready,otp_code,otp_expires_at,otp_confidence,received_at FROM messages WHERE id=?`, id))
}
func (d *DB) SaveTelegramCallback(ctx context.Context, ref, id, binding string, until, now time.Time) (string, error) {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `DELETE FROM telegram_callbacks WHERE expires_at<=?`, now.UnixMicro()); err != nil {
		return "", err
	}
	if err = tx.QueryRowContext(ctx, `INSERT INTO telegram_callbacks(ref,message_id,binding,expires_at) VALUES(?,?,?,?)
 ON CONFLICT(binding,message_id) DO UPDATE SET expires_at=excluded.expires_at RETURNING ref`, ref, id, binding, until.UnixMicro()).Scan(&ref); err != nil {
		return "", mapped(err)
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM telegram_callbacks WHERE rowid IN (SELECT rowid FROM telegram_callbacks ORDER BY expires_at DESC,rowid DESC LIMIT -1 OFFSET 5000)`); err != nil {
		return "", err
	}
	return ref, tx.Commit()
}
func (d *DB) TelegramCallback(ctx context.Context, ref, binding string, now time.Time) (string, error) {
	var id string
	err := d.db.QueryRowContext(ctx, `SELECT message_id FROM telegram_callbacks WHERE ref=? AND binding=? AND expires_at>?`, ref, binding, now.UnixMicro()).Scan(&id)
	return id, mapped(err)
}
