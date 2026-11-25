package mailview

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	mailsync "smail/internal/sync"
)

const MaxAttachmentBytes = 32 << 20

var ErrAttachmentSize = errors.New("附件超过下载大小限制")

type cacheEntry struct {
	size   int64
	access time.Time
}
type Cache struct {
	root         string
	limit, total int64
	mu           sync.Mutex
	entries      map[string]cacheEntry
	load         chan struct{}
}

func NewCache(root string, limit int64) (*Cache, error) {
	if limit <= 0 {
		return nil, errors.New("附件缓存容量无效")
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	cache := &Cache{root: root, limit: limit, entries: make(map[string]cacheEntry), load: make(chan struct{}, 1)}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if strings.HasPrefix(d.Name(), ".part-") {
			return os.Remove(path)
		}
		segments := strings.Split(filepath.ToSlash(rel), "/")
		if len(segments) != 3 {
			return nil
		}
		for _, segment := range segments {
			if len(segment) != 64 {
				return nil
			}
			if _, err := hex.DecodeString(segment); err != nil {
				return nil
			}
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		cache.entries[rel] = cacheEntry{info.Size(), info.ModTime()}
		cache.total += info.Size()
		return nil
	})
	if err != nil {
		return nil, err
	}
	if err := cache.evict(0); err != nil {
		return nil, err
	}
	return cache, nil
}

func cacheID(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func cacheKey(account, message, attachment string) string {
	return filepath.Join(cacheID(account), cacheID(message), cacheID(attachment))
}

// Open 串行填充缓存，但已命中的并行读不等待 IMAP；返回的读者须关闭。
func (c *Cache) Open(ctx context.Context, account, message, attachment string, load func(io.Writer) error, valid func() error) (io.ReadCloser, error) {
	key := cacheKey(account, message, attachment)
	if f, err := c.lookup(key); f != nil || err != nil {
		return f, err
	}
	select {
	case c.load <- struct{}{}:
		defer func() { <-c.load }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if f, err := c.lookup(key); f != nil || err != nil {
		return f, err
	}
	var buffer bytes.Buffer
	if err := load(&boundedWriter{out: &buffer, left: MaxAttachmentBytes}); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// 同步删除已先提交数据库，再通过 Notify 清缓存；这里避免重建已经删除的文件。
	if err := valid(); err != nil {
		return nil, err
	}
	size := int64(buffer.Len())
	if size > c.limit {
		return io.NopCloser(&buffer), nil
	}
	if err := c.evict(size); err != nil {
		return nil, err
	}
	path := filepath.Join(c.root, key)
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	f, err := os.CreateTemp(dir, ".part-")
	if err != nil {
		return nil, err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(buffer.Bytes())
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		return nil, errors.Join(err, closeErr)
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return nil, err
	}
	c.entries[key] = cacheEntry{size, time.Now()}
	c.total += size
	return os.Open(path)
}

type boundedWriter struct {
	out  io.Writer
	left int64
}

func (w *boundedWriter) Write(p []byte) (int, error) {
	if int64(len(p)) > w.left {
		return 0, ErrAttachmentSize
	}
	n, err := w.out.Write(p)
	w.left -= int64(n)
	return n, err
}

func (c *Cache) lookup(key string) (*os.File, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok {
		return nil, nil
	}
	path := filepath.Join(c.root, key)
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		delete(c.entries, key)
		c.total -= entry.size
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	now := time.Now()
	entry.access = now
	c.entries[key] = entry
	_ = os.Chtimes(path, now, now)
	return f, nil
}

func (c *Cache) evict(required int64) error {
	if c.total+required <= c.limit {
		return nil
	}
	keys := make([]string, 0, len(c.entries))
	for k := range c.entries {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return c.entries[keys[i]].access.Before(c.entries[keys[j]].access) })
	for _, key := range keys {
		if c.total+required <= c.limit {
			return nil
		}
		if err := c.remove(key); err != nil {
			return err
		}
	}
	return nil
}

func (c *Cache) remove(key string) error {
	path := filepath.Join(c.root, key)
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	c.total -= c.entries[key].size
	delete(c.entries, key)
	_ = os.Remove(filepath.Dir(path))
	_ = os.Remove(filepath.Dir(filepath.Dir(path)))
	return nil
}

func (c *Cache) Purge(account, message string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	prefix := cacheID(account) + string(filepath.Separator)
	if message != "" {
		prefix += cacheID(message) + string(filepath.Separator)
	}
	var failure error
	for key := range c.entries {
		if strings.HasPrefix(key, prefix) {
			failure = errors.Join(failure, c.remove(key))
		}
	}
	return failure
}

func (c *Cache) Notify(_ context.Context, event mailsync.Event) {
	if event.Kind == mailsync.MessageRemoved || event.Kind == mailsync.AccountRemoved {
		_ = c.Purge(event.AccountID, event.MessageID)
	}
}
