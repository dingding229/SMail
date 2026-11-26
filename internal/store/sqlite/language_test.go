package sqlite

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"smail/internal/store"
)

func TestLanguageCacheBoundCascadeAndDailyAtomicQuota(t *testing.T) {
	ctx := context.Background()
	d := openTestDB(t, filepath.Join(t.TempDir(), "language.db"))
	requireOK(t, d.SaveAccount(ctx, store.Account{ID: "a"}))
	requireOK(t, d.SaveFolder(ctx, store.Folder{ID: "f", AccountID: "a", Path: "INBOX", Role: store.RoleInbox}))
	requireOK(t, d.SaveMessage(ctx, store.Message{ID: "m", AccountID: "a", FolderID: "f", UID: 1, UIDValidity: 1, Date: time.Now()}))
	key := store.LanguageCacheKey{MessageID: "m", Operation: "translate", Engine: "ai", Target: "fr"}
	for i := range 131 {
		key.BodyHash = fmt.Sprint(i)
		requireOK(t, d.SaveLanguageResult(ctx, key, []byte(`{"subject":"测试"}`)))
	}
	var count int
	requireOK(t, d.db.QueryRow(`SELECT count(*) FROM message_language_cache`).Scan(&count))
	if count != 128 {
		t.Fatal("译文缓存未限制条数")
	}
	key.BodyHash = "0"
	if _, err := d.LoadLanguageResult(ctx, key); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("最老结果未淘汰")
	}
	key.BodyHash = "130"
	if _, err := d.LoadLanguageResult(ctx, key); err != nil {
		t.Fatal(err)
	}
	key.BodyHash = "unseen"
	if _, err := d.LoadLanguageResult(ctx, key); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("不同正文哈希不应命中")
	}
	requireOK(t, d.DeleteMessage(ctx, "m"))
	requireOK(t, d.db.QueryRow(`SELECT count(*) FROM message_language_cache`).Scan(&count))
	if count != 0 {
		t.Fatal("删除邮件未级联清理缓存")
	}
	var accepted atomic.Int32
	var wg sync.WaitGroup
	for range 14 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			yes, err := d.ReserveTranslation(ctx, "2026-11-27", 10, 100)
			if err != nil {
				t.Error(err)
			}
			if yes {
				accepted.Add(1)
			}
		}()
	}
	wg.Wait()
	if accepted.Load() != 10 {
		t.Fatal("并行调用绕过每日额度")
	}
	if yes, err := d.ReserveTranslation(ctx, "2026-11-28", 10, 100); err != nil || !yes {
		t.Fatal("下一日未正确重置预算")
	}
}
