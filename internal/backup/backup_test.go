package backup

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"smail/internal/config"
	"smail/internal/store"
	"smail/internal/store/sqlite"
)

const phrase = "fixture-backup-phrase"

func verify(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func fixture(t *testing.T) (*Service, *sqlite.DB, config.Config) {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Config{DataDir: dir, DBDSN: filepath.Join(dir, "smail.db"), DBDriver: "sqlite", BackupUploadBytes: 32 << 20}
	_, err := cfg.ResolveSecret()
	verify(t, err)
	db, err := sqlite.New(context.Background(), cfg.DBDSN)
	verify(t, err)
	t.Cleanup(func() { _ = db.Close() })
	svc, err := New(db, cfg, "main-fixture")
	verify(t, err)
	return svc, db, cfg
}
func TestBackupRoundTripRotationAndRestart(t *testing.T) {
	ctx := context.Background()
	source, db, from := fixture(t)
	target, db2, to := fixture(t)
	if _, err := source.Manual(ctx); !errors.Is(err, ErrPassphrase) {
		t.Fatal("未设置口令也可备份")
	}
	now := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)
	source.now = func() time.Time { return now }
	wanted := phrase
	_, err := source.Update(ctx, &Schedule{true, "daily", "03:00", 1}, &wanted)
	verify(t, err)
	settings, err := db.Setting(ctx, stateKey)
	verify(t, err)
	if bytes.Contains(settings, []byte(wanted)) {
		t.Fatal("设置明文保存了备份口令")
	}
	verify(t, db.SetSetting(ctx, "backup-fixture", json.RawMessage(`"source"`)))
	digest := make([]byte, 32)
	verify(t, db.SaveInstallHash(ctx, digest))
	now = now.Add(time.Nanosecond)
	sess := store.Session{TokenHash: [32]byte{1}, CreatedAt: now, ExpiresAt: now.Add(time.Hour)}
	verify(t, db.Initialize(ctx, store.AuthState{Username: "origin", PasswordHash: "fixture-hash"}, sess, digest))
	item, err := source.Manual(ctx)
	verify(t, err)
	if _, _, err = source.Open("../" + item.Name); !errors.Is(err, ErrInvalid) {
		t.Fatal("路径穿越未拒绝")
	}
	raw, err := os.ReadFile(filepath.Join(source.directory(), item.Name))
	verify(t, err)
	if bytes.Contains(raw, []byte("SQLite format 3")) || bytes.Contains(raw, from.SecretKey[:]) {
		t.Fatal("备份明文暴露快照或实例密钥")
	}
	source.scheduled(ctx)
	now = now.Add(24 * time.Hour)
	source.scheduled(ctx)
	source.scheduled(ctx)
	list, err := source.List()
	verify(t, err)
	if len(list) != 2 || list[0].Source != "scheduled" || list[1].Source != "manual" {
		t.Fatal("定时轮转删除了手动文件或重复执行")
	}
	if _, err = target.Restore(ctx, bytes.NewReader(raw), "wrong-restore-phrase"); !errors.Is(err, ErrPassphrase) {
		t.Fatal("口令错误未拒绝")
	}
	corrupt := append([]byte(nil), raw...)
	corrupt[len(corrupt)-20] ^= 2
	if _, err = target.Restore(ctx, bytes.NewReader(corrupt), phrase); !errors.Is(err, ErrPassphrase) {
		t.Fatal("篡改或截断未鉴别")
	}
	p, err := recipient(phrase)
	verify(t, err)
	var future bytes.Buffer
	verify(t, encrypt(ctx, &future, p, Metadata{"future", sqlite.SchemaVersion() + 1, now, from.SecretKey}, bytes.NewReader([]byte("fixture"))))
	if _, err = target.Restore(ctx, &future, phrase); !errors.Is(err, sqlite.ErrFutureSnapshot) {
		t.Fatal("接受高版本迁移")
	}
	verify(t, db2.SetSetting(ctx, "backup-fixture", json.RawMessage(`"target"`)))
	protect, err := target.Restore(ctx, bytes.NewReader(raw), phrase)
	verify(t, err)
	if protect.Source != "pre-restore" {
		t.Fatal("没有先备份当前实例")
	}
	if got, err := db2.Setting(ctx, "backup-fixture"); err != nil || string(got) != `"target"` {
		t.Fatal("运行中数据库被写入恢复内容")
	}
	verify(t, db2.Close())
	applied, err := ApplyPending(to)
	verify(t, err)
	if !applied {
		t.Fatal("重启未应用待恢复数据")
	}
	if _, err = to.ResolveSecret(); err != nil || to.SecretKey != from.SecretKey {
		t.Fatal("恢复后实例密钥错误")
	}
	restored, err := sqlite.New(ctx, to.DBDSN)
	verify(t, err)
	defer restored.Close()
	if got, err := restored.Setting(ctx, "backup-fixture"); err != nil || string(got) != `"source"` {
		t.Fatal("恢复后数据库不是上传备份")
	}
	if _, _, err = restored.Session(ctx, sess.TokenHash, now); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("恢复后旧会话仍然有效")
	}
	if again, err := ApplyPending(to); err != nil || again {
		t.Fatal("待恢复标记未清除")
	}
}
