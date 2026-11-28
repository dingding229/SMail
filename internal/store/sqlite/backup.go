package sqlite

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io/fs"
	"net/url"
	"path/filepath"
)

func SchemaVersion() int { names, _ := fs.Glob(migrations, "migrations/*.sql"); return len(names) }
func (d *DB) Snapshot(ctx context.Context, path string) error {
	_, err := d.db.ExecContext(ctx, `VACUUM INTO ?`, path)
	return err
}

var ErrFutureSnapshot = errors.New("备份数据库的迁移版本高于当前程序")
var ErrBadSnapshot = errors.New("备份中不是有效的 SMail 数据库")

// CleanSnapshot 仅操作独立临时副本；预检完整性并清理不应随文件还原的状态。
func CleanSnapshot(ctx context.Context, path string, expected int) (int, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return 0, err
	}
	u := url.URL{Scheme: "file", Path: abs, RawQuery: "mode=rw"}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return 0, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	var version int
	if db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version) != nil || version < 1 {
		return 0, ErrBadSnapshot
	}
	if version > SchemaVersion() {
		return version, ErrFutureSnapshot
	}
	if expected > 0 && expected != version {
		return version, ErrBadSnapshot
	}
	var check string
	if db.QueryRowContext(ctx, `PRAGMA integrity_check(1)`).Scan(&check) != nil || check != "ok" {
		return version, ErrBadSnapshot
	}
	var valid int
	if db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_schema WHERE type='table' AND name IN ('accounts','messages','settings','sessions','auth_state')`).Scan(&valid) != nil || valid != 5 {
		return version, ErrBadSnapshot
	}
	if _, err = db.ExecContext(ctx, `PRAGMA trusted_schema=OFF; PRAGMA secure_delete=ON; PRAGMA journal_mode=DELETE; DELETE FROM sessions`); err != nil {
		return version, ErrBadSnapshot
	}
	for _, table := range []string{"password_reset", "install_key", "uploads", "message_language_cache", "telegram_queue", "telegram_callbacks"} {
		var count int
		if err = db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_schema WHERE type='table' AND name=?`, table).Scan(&count); err != nil {
			return version, ErrBadSnapshot
		}
		if count == 1 {
			if _, err = db.ExecContext(ctx, `DELETE FROM `+table); err != nil {
				return version, ErrBadSnapshot
			}
		}
	}
	if _, err = db.ExecContext(ctx, `UPDATE auth_state SET pending_totp=NULL,pending_owner=NULL,pending_until=0`); err != nil {
		return version, ErrBadSnapshot
	}
	// 即使恢复同一密钥，也不能复活旧的 Telegram 小程序票据。
	var telegram []byte
	if version >= 12 {
		err = db.QueryRowContext(ctx, `SELECT data FROM telegram_state WHERE id=1`).Scan(&telegram)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return version, ErrBadSnapshot
		}
		if err == nil {
			var state map[string]json.RawMessage
			if json.Unmarshal(telegram, &state) != nil || state == nil {
				return version, ErrBadSnapshot
			}
			var nonce [18]byte
			if _, err = rand.Read(nonce[:]); err != nil {
				return version, err
			}
			state["BindingID"], _ = json.Marshal(base64.RawURLEncoding.EncodeToString(nonce[:]))
			state["CodeHash"] = json.RawMessage(`null`)
			raw, err := json.Marshal(state)
			if err != nil {
				return version, err
			}
			if _, err = db.ExecContext(ctx, `UPDATE telegram_state SET data=? WHERE id=1`, raw); err != nil {
				return version, ErrBadSnapshot
			}
		}
	}
	return version, nil
}
