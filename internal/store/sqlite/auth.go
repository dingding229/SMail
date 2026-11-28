package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"smail/internal/store"
)

func (d *DB) AuthState(ctx context.Context) (s store.AuthState, err error) {
	var owner []byte
	var until int64
	err = d.db.QueryRowContext(ctx, `SELECT revision,password_hash,username,email,notify_account_id,totp,pending_totp,pending_owner,pending_until,last_totp_step FROM auth_state WHERE id=1`).Scan(&s.Revision, &s.PasswordHash, &s.Username, &s.Email, &s.NotifyAccountID, &s.TOTP, &s.PendingTOTP, &owner, &until, &s.LastTOTPStep)
	if errors.Is(err, sql.ErrNoRows) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	copy(s.PendingOwner[:], owner)
	if until != 0 {
		s.PendingUntil = time.UnixMicro(until).UTC()
	}
	return s, nil
}

func (d *DB) Initialize(ctx context.Context, profile store.AuthState, session store.Session, installHash []byte) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = changed(tx.ExecContext(ctx, `INSERT INTO auth_state(id,revision,password_hash,username,email)
 SELECT 1,1,?,?,? WHERE EXISTS(SELECT 1 FROM install_key WHERE id=1 AND digest=?) ON CONFLICT(id) DO NOTHING`, profile.PasswordHash, profile.Username, profile.Email, installHash)); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM install_key`); err != nil {
		return err
	}

	if err = insertSession(ctx, tx, session); err != nil {
		return err
	}
	return tx.Commit()
}

func (d *DB) SaveAuth(ctx context.Context, s store.AuthState, actor store.Session, now time.Time, policy store.SessionPolicy) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var pendingOwner []byte
	var until int64
	if len(s.PendingTOTP) > 0 {
		pendingOwner = s.PendingOwner[:]
		until = s.PendingUntil.UnixMicro()
	}
	err = changed(tx.ExecContext(ctx, `UPDATE auth_state SET revision=revision+1,password_hash=?,username=?,email=?,notify_account_id=?,totp=?,pending_totp=?,pending_owner=?,pending_until=?,last_totp_step=? WHERE id=1 AND revision=? AND EXISTS(SELECT 1 FROM sessions WHERE token_hash=? AND expires_at>?)`, s.PasswordHash, s.Username, s.Email, s.NotifyAccountID, s.TOTP, s.PendingTOTP, pendingOwner, until, s.LastTOTPStep, s.Revision, actor.TokenHash[:], now.UnixMicro()))
	if err != nil {
		return err
	}
	switch policy {
	case store.KeepSessions:
	case store.KeepCurrentSession:
		_, err = tx.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash<>?`, actor.TokenHash[:])
	case store.RevokeAllSessions:
		_, err = tx.ExecContext(ctx, `DELETE FROM sessions`)
	default:
		return store.ErrInvalid
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (d *DB) CreateSession(ctx context.Context, s store.Session, revision int64, step *int64) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if step != nil {
		if err = changed(tx.ExecContext(ctx, `UPDATE auth_state SET last_totp_step=?,revision=revision+1 WHERE id=1 AND revision=? AND last_totp_step<?`, *step, revision, *step)); err != nil {
			return err
		}
	} else {
		var current int64
		if err = tx.QueryRowContext(ctx, `SELECT revision FROM auth_state WHERE id=1`).Scan(&current); err != nil {
			return mapped(err)
		}
		if current != revision {
			return store.ErrConflict
		}
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at<=?`, s.CreatedAt.UnixMicro()); err != nil {
		return err
	}
	if err = insertSession(ctx, tx, s); err != nil {
		return err
	}
	return tx.Commit()
}
func insertSession(ctx context.Context, tx *sql.Tx, s store.Session) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO sessions(token_hash,created_at,expires_at) VALUES(?,?,?)`, s.TokenHash[:], s.CreatedAt.UnixMicro(), s.ExpiresAt.UnixMicro())
	return mapped(err)
}
func (d *DB) Session(ctx context.Context, hash [32]byte, now time.Time) (s store.Session, enabled bool, err error) {
	var created, expires int64
	s.TokenHash = hash
	err = d.db.QueryRowContext(ctx, `SELECT s.created_at,s.expires_at,coalesce(length(a.totp),0)>0 FROM sessions s JOIN auth_state a ON a.id=1 WHERE s.token_hash=? AND s.expires_at>?`, hash[:], now.UnixMicro()).Scan(&created, &expires, &enabled)
	if err != nil {
		return s, false, mapped(err)
	}
	s.CreatedAt, s.ExpiresAt = time.UnixMicro(created).UTC(), time.UnixMicro(expires).UTC()
	return s, enabled, nil
}
func (d *DB) DeleteSession(ctx context.Context, hash [32]byte) error {
	_, err := d.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash=?`, hash[:])
	return err
}

func (d *DB) Setting(ctx context.Context, key string) (json.RawMessage, error) {
	var raw string
	err := d.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key=?`, key).Scan(&raw)
	return json.RawMessage(raw), mapped(err)
}
func (d *DB) SetSetting(ctx context.Context, key string, value json.RawMessage) error {
	if key == "" || !json.Valid(value) {
		return store.ErrInvalid
	}
	_, err := d.db.ExecContext(ctx, `INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, string(value))
	return mapped(err)
}

func (d *DB) SetSettingIfAbsent(ctx context.Context, key string, value json.RawMessage) error {
	if key == "" || !json.Valid(value) {
		return store.ErrInvalid
	}
	_, err := d.db.ExecContext(ctx, `INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO NOTHING`, key, string(value))
	return mapped(err)
}

func (d *DB) DeleteSetting(ctx context.Context, key string) error {
	_, err := d.db.ExecContext(ctx, `DELETE FROM settings WHERE key=?`, key)
	return mapped(err)
}

func (d *DB) InstallHash(ctx context.Context) ([]byte, error) {
	var digest []byte
	err := d.db.QueryRowContext(ctx, `SELECT digest FROM install_key WHERE id=1`).Scan(&digest)
	return digest, mapped(err)
}
func (d *DB) SaveInstallHash(ctx context.Context, digest []byte) error {
	_, err := d.db.ExecContext(ctx, `INSERT INTO install_key SELECT 1,? WHERE NOT EXISTS(SELECT 1 FROM auth_state) ON CONFLICT(id) DO UPDATE SET digest=excluded.digest`, digest)
	return mapped(err)
}
func (d *DB) CreatePasswordReset(ctx context.Context, rev int64, digest []byte, expires time.Time) error {
	return changed(d.db.ExecContext(ctx, `INSERT INTO password_reset(id,revision,digest,expires_at) SELECT 1,revision,?,? FROM auth_state WHERE id=1 AND revision=? ON CONFLICT(id) DO UPDATE SET revision=excluded.revision,digest=excluded.digest,expires_at=excluded.expires_at,attempts=0`, digest, expires.UnixMicro(), rev))
}
func (d *DB) PasswordReset(ctx context.Context) (r store.PasswordReset, err error) {
	var us int64
	err = d.db.QueryRowContext(ctx, `SELECT revision,digest,expires_at,attempts FROM password_reset WHERE id=1`).Scan(&r.Revision, &r.Digest, &us, &r.Attempts)
	r.ExpiresAt = time.UnixMicro(us)
	return r, mapped(err)
}
func (d *DB) FailPasswordReset(ctx context.Context, digest []byte) error {
	_, err := d.db.ExecContext(ctx, `UPDATE password_reset SET attempts=attempts+1 WHERE id=1 AND digest=? AND attempts<5`, digest)
	return mapped(err)
}
func (d *DB) ResetPassword(ctx context.Context, rev int64, password string, digest []byte, now time.Time) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if digest != nil {
		if err = changed(tx.ExecContext(ctx, `DELETE FROM password_reset WHERE id=1 AND digest=? AND revision=? AND expires_at>? AND attempts<5`, digest, rev, now.UnixMicro())); err != nil {
			return err
		}
	}
	if err = changed(tx.ExecContext(ctx, `UPDATE auth_state SET revision=revision+1,password_hash=?,pending_totp=NULL,pending_owner=NULL,pending_until=0 WHERE id=1 AND revision=?`, password, rev)); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM password_reset; DELETE FROM sessions;`); err != nil {
		return err
	}
	return tx.Commit()
}
