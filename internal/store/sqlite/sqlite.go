// Package sqlite 提供 SMail 的 SQLite 存储。
package sqlite

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	driver "modernc.org/sqlite"
	"smail/internal/store"
)

//go:embed migrations/[0-9]*.sql
var migrations embed.FS

type DB struct {
	db             *sql.DB
	stopCheckpoint context.CancelFunc
	checkpointDone chan struct{}
}

var _ store.Repository = (*DB)(nil)
var _ store.SearchIndex = (*DB)(nil)

func New(ctx context.Context, filename string) (*DB, error) {
	if filename == "" {
		return nil, store.ErrInvalid
	}
	path, err := filepath.Abs(filename)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = f.Close(); err != nil {
		return nil, err
	}
	u := url.URL{Scheme: "file", Path: path}
	q := url.Values{"_pragma": {"busy_timeout(5000)", "foreign_keys(1)", "journal_mode(WAL)", "synchronous(NORMAL)", "wal_autocheckpoint(1000)", "journal_size_limit(8388608)"}, "_txlock": {"immediate"}}
	u.RawQuery = q.Encode()
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	// 单写连接避免同步与 API 同时争抢 SQLite 写锁；WAL 仍支持外部只读快照。
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if err = migrate(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}
	checkpointCtx, cancel := context.WithCancel(context.Background())
	d := &DB{db: db, stopCheckpoint: cancel, checkpointDone: make(chan struct{})}
	go d.runCheckpoints(checkpointCtx)
	return d, nil
}

func migrate(ctx context.Context, db *sql.DB) error {
	names, err := fs.Glob(migrations, "migrations/[0-9]*.sql")
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err = tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version < 0 || version > len(names) {
		return errors.New("SQLite 数据库版本高于当前应用支持范围")
	}
	for i, name := range names {
		step := i + 1
		if !strings.HasPrefix(filepath.Base(name), fmt.Sprintf("%04d_", step)) {
			return fmt.Errorf("SQLite 迁移编号必须连续：第 %d 步的文件是 %s", step, name)
		}
		if version >= step {
			continue
		}
		raw, err := migrations.ReadFile(name)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, string(raw)); err != nil {
			return fmt.Errorf("SQLite 迁移 %d 失败: %w", step, err)
		}
		if step == 6 {
			if err := backfillContacts(ctx, tx); err != nil {
				return fmt.Errorf("SQLite 联系人回填失败: %w", err)
			}
		}
		if _, err = tx.ExecContext(ctx, "PRAGMA user_version="+strconv.Itoa(step)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Checkpoint 不等待读者结束，不阻塞其他 SQLite 进程的读事务。
func (d *DB) Checkpoint(ctx context.Context) (frames, written int, err error) {
	var busy int
	err = d.db.QueryRowContext(ctx, `PRAGMA wal_checkpoint(PASSIVE)`).Scan(&busy, &frames, &written)
	return
}

func (d *DB) runCheckpoints(ctx context.Context) {
	defer close(d.checkpointDone)
	timer := time.NewTicker(time.Minute)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			attempt, cancel := context.WithTimeout(ctx, 2*time.Second)
			_, _, _ = d.Checkpoint(attempt)
			cancel()
		}
	}
}

func (d *DB) Close() error {
	d.stopCheckpoint()
	<-d.checkpointDone
	return d.db.Close()
}

func mapped(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return store.ErrNotFound
	}
	var e *driver.Error
	if errors.As(err, &e) {
		switch e.Code() {
		case 1555, 2067:
			return store.ErrConflict
		case 275, 787, 1299:
			return store.ErrInvalid
		}
	}
	return err
}

func changed(result sql.Result, err error) error {
	if err != nil {
		return mapped(err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return store.ErrConflict
	}
	return nil
}
