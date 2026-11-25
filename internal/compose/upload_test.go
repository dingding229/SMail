package compose

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"smail/internal/store"
	"smail/internal/store/sqlite"
)

func testRepo(t *testing.T) *sqlite.DB {
	t.Helper()
	db, err := sqlite.New(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	require(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestUploadFileAndExpiryCleanup(t *testing.T) {
	ctx := context.Background()
	db := testRepo(t)
	root := t.TempDir()
	u, err := NewUploads(db, root, 32)
	require(t, err)
	now := time.Now().UTC()
	u.now = func() time.Time { return now }
	first, err := u.Save(ctx, `C:\secret\`+"命名\x01.txt", "image/png", strings.NewReader("hello"))
	require(t, err)
	if first.Filename != "命名.txt" || first.ContentType != "text/plain" || first.Size != 5 || !first.ExpiresAt.Equal(now.Add(UploadTTL)) {
		t.Fatalf("上传结果不正确：%+v", first)
	}
	file, err := u.Open(ctx, first.ID)
	require(t, err)
	body, err := io.ReadAll(file)
	require(t, err)
	require(t, file.Close())
	if string(body) != "hello" {
		t.Fatal("上传内容变化")
	}
	if _, err := u.Save(ctx, "too-big", "text/plain", strings.NewReader(strings.Repeat("x", 33))); !errors.Is(err, ErrSize) {
		t.Fatalf("未拒绝超限上传：%v", err)
	}
	orphan := filepath.Join(root, ".part-orphan")
	require(t, os.WriteFile(orphan, []byte("interrupted"), 0600))
	require(t, os.Chtimes(orphan, now.Add(-time.Hour), now.Add(-time.Hour)))
	now = now.Add(time.Hour)
	second, err := u.Save(ctx, "keep.bin", "application/x-example", strings.NewReader("\x00\x00"))
	require(t, err)
	if second.ContentType != "application/x-example" {
		t.Fatal("嗅探不确定时未使用声明类型")
	}
	now = now.Add(23 * time.Hour)
	if _, err := u.Open(ctx, first.ID); !errors.Is(err, ErrUpload) {
		t.Fatal("到期时仍可打开上传")
	}
	require(t, u.Cleanup(ctx))
	if _, err := os.Stat(filepath.Join(root, first.StorageKey)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("过期文件未清理")
	}
	if _, err := os.Stat(orphan); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("中断留下的临时文件未清理")
	}
	if _, err := db.Upload(ctx, first.ID, now.Add(-UploadTTL)); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("过期元数据未清理")
	}
	if _, err := u.Lookup(ctx, second.ID); err != nil {
		t.Fatal("存续上传被提前删掉")
	}
	files, err := os.ReadDir(root)
	require(t, err)
	if len(files) != 1 || files[0].Name() != second.ID {
		t.Fatal("文件清理边界不正确")
	}
}
