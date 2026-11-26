package sqlite

import (
	"context"
	"time"

	"smail/internal/store"
)

func (d *DB) LoadLanguageResult(ctx context.Context, k store.LanguageCacheKey) ([]byte, error) {
	var raw []byte
	err := d.db.QueryRowContext(ctx, `SELECT result FROM message_language_cache WHERE message_id=? AND operation=? AND engine=? AND target=? AND body_hash=?`, k.MessageID, k.Operation, k.Engine, k.Target, k.BodyHash).Scan(&raw)
	return raw, mapped(err)
}

func (d *DB) SaveLanguageResult(ctx context.Context, k store.LanguageCacheKey, raw []byte) error {
	// 128 条，每条最多 512 KiB。保留最近生成的结果，无需在读取时写库。
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `INSERT INTO message_language_cache(message_id,operation,engine,target,body_hash,result,saved_at)
 SELECT id,?,?,?,?,?,? FROM messages WHERE id=? ON CONFLICT DO UPDATE SET result=excluded.result,saved_at=excluded.saved_at`, k.Operation, k.Engine, k.Target, k.BodyHash, raw, time.Now().UnixMicro(), k.MessageID)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM message_language_cache WHERE rowid IN (SELECT rowid FROM message_language_cache ORDER BY saved_at DESC,rowid DESC LIMIT -1 OFFSET 128)`)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (d *DB) ReserveTranslation(ctx context.Context, day string, n, limit int) (bool, error) {
	if n > limit {
		return false, nil
	}
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `DELETE FROM translation_usage WHERE day<?`, day); err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO translation_usage VALUES(?,?) ON CONFLICT(day) DO UPDATE SET characters=characters+excluded.characters WHERE characters+excluded.characters<=?`, day, n, limit)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return count == 1, tx.Commit()
}
