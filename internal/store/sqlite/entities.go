package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"smail/internal/store"
)

type scanner interface{ Scan(...any) error }

func readJSON[T any](row scanner) (v T, err error) {
	var raw string
	if err = row.Scan(&raw); err != nil {
		return v, mapped(err)
	}
	err = json.Unmarshal([]byte(raw), &v)
	return v, err
}

func collect[T any](rows *sql.Rows, err error, read func(scanner) (T, error)) ([]T, error) {
	if err != nil {
		return nil, mapped(err)
	}
	defer rows.Close()
	items := make([]T, 0)
	for rows.Next() {
		item, err := read(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (d *DB) saveJSON(ctx context.Context, query string, value any, args ...any) error {
	return saveJSON(ctx, d.db, query, value, args...)
}

func saveJSON(ctx context.Context, exec executor, query string, value any, args ...any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = exec.ExecContext(ctx, query, append(args, string(raw))...)
	return mapped(err)
}

func (d *DB) deleteOne(ctx context.Context, query string, args ...any) error {
	r, err := d.db.ExecContext(ctx, query, args...)
	if err != nil {
		return mapped(err)
	}
	n, err := r.RowsAffected()
	if err == nil && n == 0 {
		return store.ErrNotFound
	}
	return err
}

func readAccount(row scanner) (a store.Account, err error) {
	var raw string
	var credentials []byte
	if err = row.Scan(&raw, &credentials, &a.Revision); err != nil {
		return a, mapped(err)
	}
	err = json.Unmarshal([]byte(raw), &a)
	a.SealedCredentials = credentials
	return a, err
}

func (d *DB) Account(ctx context.Context, id string) (store.Account, error) {
	return readAccount(d.db.QueryRowContext(ctx, `SELECT data,sealed_credentials,revision FROM accounts WHERE id=?`, id))
}

func (d *DB) Accounts(ctx context.Context) ([]store.Account, error) {
	rows, err := d.db.QueryContext(ctx, `SELECT data,sealed_credentials,revision FROM accounts ORDER BY id`)
	return collect(rows, err, readAccount)
}

func (d *DB) SaveAccount(ctx context.Context, a store.Account) error {
	if a.ID == "" {
		return store.ErrInvalid
	}
	return d.saveJSON(ctx, `INSERT INTO accounts(id,sealed_credentials,data) VALUES(?,?,?)
		ON CONFLICT(id) DO UPDATE SET sealed_credentials=excluded.sealed_credentials,data=excluded.data,revision=accounts.revision+1`, a, a.ID, a.SealedCredentials)
}

func (d *DB) UpdateAccount(ctx context.Context, a store.Account) error {
	if a.ID == "" || a.Revision <= 0 {
		return store.ErrInvalid
	}
	raw, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return changed(d.db.ExecContext(ctx, `UPDATE accounts SET sealed_credentials=?,data=?,revision=revision+1 WHERE id=? AND revision=?`,
		a.SealedCredentials, string(raw), a.ID, a.Revision))
}

func (d *DB) UpdateOAuthCredentials(ctx context.Context, a store.Account, sealed []byte) error {
	return changed(d.db.ExecContext(ctx, `UPDATE accounts SET sealed_credentials=?
		WHERE id=? AND revision=? AND sealed_credentials=?`, sealed, a.ID, a.Revision, a.SealedCredentials))
}

func (d *DB) BlockOAuth(ctx context.Context, a store.Account, message string) error {
	return changed(d.db.ExecContext(ctx, `UPDATE accounts SET data=json_set(data,
		'$.Status','auth_error','$.LastError',?,'$.SyncAuthBlocked',json('true')), revision=revision+1
		WHERE id=? AND revision=? AND sealed_credentials=?`, message, a.ID, a.Revision, a.SealedCredentials))
}

// DeleteAccount 以单条语句原子级联删除文件夹、邮件、附件元数据及 FTS 索引。
func (d *DB) DeleteAccount(ctx context.Context, id string) error {
	return d.deleteOne(ctx, `DELETE FROM accounts WHERE id=?`, id)
}

func (d *DB) Folder(ctx context.Context, id string) (store.Folder, error) {
	return readJSON[store.Folder](d.db.QueryRowContext(ctx, `SELECT data FROM folders WHERE id=?`, id))
}

func (d *DB) Folders(ctx context.Context, accountID string) ([]store.Folder, error) {
	query := `SELECT data FROM folders`
	var args []any
	if accountID != "" {
		query += ` WHERE account_id=?`
		args = append(args, accountID)
	}
	rows, err := d.db.QueryContext(ctx, query+` ORDER BY account_id,path`, args...)
	return collect(rows, err, readJSON[store.Folder])
}

func (d *DB) SaveFolder(ctx context.Context, f store.Folder) error {
	if f.ID == "" || f.AccountID == "" || f.Path == "" {
		return store.ErrInvalid
	}
	return d.saveJSON(ctx, `INSERT INTO folders(id,account_id,path,role,data) VALUES(?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET account_id=excluded.account_id,path=excluded.path,role=excluded.role,data=excluded.data`, f, f.ID, f.AccountID, f.Path, f.Role)
}

func (d *DB) DeleteFolder(ctx context.Context, id string) error {
	return d.deleteOne(ctx, `DELETE FROM folders WHERE id=?`, id)
}

func (d *DB) Attachment(ctx context.Context, messageID, id string) (store.Attachment, error) {
	return readJSON[store.Attachment](d.db.QueryRowContext(ctx, `SELECT data FROM attachments WHERE message_id=? AND id=?`, messageID, id))
}

func (d *DB) Attachments(ctx context.Context, messageID string) ([]store.Attachment, error) {
	rows, err := d.db.QueryContext(ctx, `SELECT data FROM attachments WHERE message_id=? ORDER BY id`, messageID)
	return collect(rows, err, readJSON[store.Attachment])
}

func (d *DB) SaveAttachment(ctx context.Context, a store.Attachment) error {
	return saveAttachment(ctx, d.db, a)
}

func saveAttachment(ctx context.Context, exec executor, a store.Attachment) error {
	if a.ID == "" || a.MessageID == "" || a.Size < 0 {
		return store.ErrInvalid
	}
	return saveJSON(ctx, exec, `INSERT INTO attachments(message_id,id,data) VALUES(?,?,?)
		ON CONFLICT(message_id,id) DO UPDATE SET data=excluded.data`, a, a.MessageID, a.ID)
}

func (d *DB) DeleteAttachment(ctx context.Context, messageID, id string) error {
	return d.deleteOne(ctx, `DELETE FROM attachments WHERE message_id=? AND id=?`, messageID, id)
}

func (d *DB) PushSubscriptions(ctx context.Context) ([]store.PushSubscription, error) {
	rows, err := d.db.QueryContext(ctx, `SELECT data FROM push_subscriptions ORDER BY endpoint`)
	return collect(rows, err, readJSON[store.PushSubscription])
}

func (d *DB) SavePushSubscription(ctx context.Context, s store.PushSubscription) error {
	if s.Endpoint == "" {
		return store.ErrInvalid
	}
	s.CreatedAt = s.CreatedAt.UTC()
	return d.saveJSON(ctx, `INSERT INTO push_subscriptions(endpoint,data) VALUES(?,?)
		ON CONFLICT(endpoint) DO UPDATE SET data=excluded.data`, s, s.Endpoint)
}

func (d *DB) DeletePushSubscription(ctx context.Context, endpoint string) error {
	return d.deleteOne(ctx, `DELETE FROM push_subscriptions WHERE endpoint=?`, endpoint)
}

// 仅删除发送时读取的版本，避免旧的 410 响应删除刚刚续订的设备。
func (d *DB) DeletePushSubscriptionIfCurrent(ctx context.Context, s store.PushSubscription) error {
	_, err := d.db.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE endpoint=? AND
		json_extract(data,'$.P256DH')=? AND json_extract(data,'$.Auth')=? AND json_extract(data,'$.CreatedAt')=?`,
		s.Endpoint, s.P256DH, s.Auth, s.CreatedAt.UTC().Format(time.RFC3339Nano))
	return mapped(err)
}

func (d *DB) Upload(ctx context.Context, id string, now time.Time) (store.Upload, error) {
	return readJSON[store.Upload](d.db.QueryRowContext(ctx, `SELECT data FROM uploads WHERE id=? AND expires_at>?`, id, now.UnixMicro()))
}

func (d *DB) SaveUpload(ctx context.Context, u store.Upload) error {
	if u.ID == "" || u.Size < 0 || u.ExpiresAt.IsZero() {
		return store.ErrInvalid
	}
	u.ExpiresAt = u.ExpiresAt.UTC()
	return d.saveJSON(ctx, `INSERT INTO uploads(id,expires_at,data) VALUES(?,?,?)
		ON CONFLICT(id) DO UPDATE SET expires_at=excluded.expires_at,data=excluded.data`, u, u.ID, u.ExpiresAt.UnixMicro())
}

func (d *DB) DeleteUpload(ctx context.Context, id string) error {
	return d.deleteOne(ctx, `DELETE FROM uploads WHERE id=?`, id)
}

func (d *DB) ExpiredUploads(ctx context.Context, now time.Time, limit int) ([]store.Upload, error) {
	if limit < 1 || limit > 1000 {
		return nil, store.ErrInvalid
	}
	rows, err := d.db.QueryContext(ctx, `SELECT data FROM uploads WHERE expires_at<=? ORDER BY expires_at,id LIMIT ?`, now.UnixMicro(), limit)
	return collect(rows, err, readJSON[store.Upload])
}
