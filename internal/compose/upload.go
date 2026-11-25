// Package compose 构建 MIME 邮件，并管理上传、发信及草稿。
package compose

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"smail/internal/store"
)

var ErrSize = errors.New("邮件或附件超过配置的大小限制")
var ErrUpload = errors.New("上传文件不存在、已过期或无法读取")

const UploadTTL = 24 * time.Hour

type Uploads struct {
	repo store.UploadRepository
	root string
	max  int64
	now  func() time.Time
}

func NewUploads(repo store.UploadRepository, root string, max int64) (*Uploads, error) {
	if max < 1 {
		return nil, ErrSize
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	return &Uploads{repo: repo, root: root, max: max, now: time.Now}, nil
}

func (u *Uploads) MaxBytes() int64 { return u.max }

func randomID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func fileName(name string) string {
	name = path.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, name))
	if name == "" || name == "." || name == ".." || name == "/" {
		return "attachment"
	}
	for i := range name {
		if i > 240 {
			return name[:i]
		}
	}
	return name
}

func mediaType(raw string) string {
	kind, _, err := mime.ParseMediaType(raw)
	if err != nil || !strings.Contains(kind, "/") {
		return "application/octet-stream"
	}
	return kind
}

func sniffType(prefix []byte, declared string) string {
	kind := mediaType(http.DetectContentType(prefix))
	if kind == "application/octet-stream" || len(prefix) == 0 {
		return mediaType(declared)
	}
	return kind
}

func (u *Uploads) Save(ctx context.Context, name, declared string, src io.Reader) (store.Upload, error) {
	id, err := randomID()
	if err != nil {
		return store.Upload{}, err
	}
	file, err := os.CreateTemp(u.root, ".part-")
	if err != nil {
		return store.Upload{}, err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	r := bufio.NewReader(io.LimitReader(src, u.max+1))
	prefix, err := r.Peek(512)
	if err != nil && !errors.Is(err, io.EOF) {
		return store.Upload{}, err
	}
	kind := sniffType(prefix, declared)
	size, err := io.Copy(file, r)
	if err != nil {
		return store.Upload{}, err
	}
	if size > u.max {
		return store.Upload{}, ErrSize
	}
	if err := ctx.Err(); err != nil {
		return store.Upload{}, err
	}
	if err := file.Close(); err != nil {
		return store.Upload{}, err
	}
	destination := filepath.Join(u.root, id)
	if err := os.Rename(file.Name(), destination); err != nil {
		return store.Upload{}, err
	}
	item := store.Upload{ID: id, StorageKey: id, Filename: fileName(name), ContentType: kind, Size: size, ExpiresAt: u.now().UTC().Add(UploadTTL)}
	if err := u.repo.SaveUpload(ctx, item); err != nil {
		_ = os.Remove(destination)
		return store.Upload{}, err
	}
	return item, nil
}

func validUploadKey(key string) bool {
	if len(key) != 32 || key != strings.ToLower(key) {
		return false
	}
	_, err := hex.DecodeString(key)
	return err == nil
}

func (u *Uploads) Lookup(ctx context.Context, id string) (store.Upload, error) {
	if !validUploadKey(id) {
		return store.Upload{}, ErrUpload
	}
	item, err := u.repo.Upload(ctx, id, u.now())
	if errors.Is(err, store.ErrNotFound) {
		return store.Upload{}, ErrUpload
	}
	if err != nil {
		return store.Upload{}, err
	}
	if item.StorageKey != id {
		return store.Upload{}, ErrUpload
	}
	return item, nil
}

func (u *Uploads) Open(ctx context.Context, id string) (io.ReadCloser, error) {
	item, err := u.Lookup(ctx, id)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(filepath.Join(u.root, item.StorageKey))
	if err != nil {
		return nil, ErrUpload
	}
	return file, nil
}

func (u *Uploads) Discard(ctx context.Context, item store.Upload) error {
	if !validUploadKey(item.ID) || item.StorageKey != item.ID {
		return ErrUpload
	}
	if err := os.Remove(filepath.Join(u.root, item.StorageKey)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return u.repo.DeleteUpload(ctx, item.ID)
}

func (u *Uploads) Cleanup(ctx context.Context) error {
	now := u.now()
	for {
		items, err := u.repo.ExpiredUploads(ctx, now, 128)
		if err != nil {
			return err
		}
		for _, item := range items {
			if !validUploadKey(item.ID) || item.StorageKey != item.ID {
				// 不允许旧的或损坏的元数据指向上传目录外的路径。
				if err := u.repo.DeleteUpload(ctx, item.ID); err != nil {
					return err
				}
			} else if err := u.Discard(ctx, item); err != nil {
				return err
			}
		}
		if len(items) < 128 {
			break
		}
	}
	files, err := os.ReadDir(u.root)
	if err != nil {
		return err
	}
	for _, entry := range files {
		if !entry.Type().IsRegular() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return err
		}
		if now.Sub(info.ModTime()) < UploadTTL {
			continue
		}
		name := entry.Name()
		stale := strings.HasPrefix(name, ".part-")
		if validUploadKey(name) {
			_, err := u.repo.Upload(ctx, name, now)
			if err != nil && !errors.Is(err, store.ErrNotFound) {
				return err
			}
			stale = errors.Is(err, store.ErrNotFound)
		}
		if stale {
			if err := os.Remove(filepath.Join(u.root, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	return nil
}

func (u *Uploads) RunCleanup(ctx context.Context, logger *slog.Logger) {
	ticker := time.NewTicker(15 * time.Minute)
	defer ticker.Stop()
	for ctx.Err() == nil {
		if err := u.Cleanup(ctx); err != nil && ctx.Err() == nil {
			logger.Warn("清理过期上传失败")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
