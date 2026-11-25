package mailview

import (
	"context"
	"io"
	"testing"

	mailsync "smail/internal/sync"
)

func TestCacheLRUAndPurge(t *testing.T) {
	root := t.TempDir()
	c, err := NewCache(root, 6)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	calls := 0
	read := func(account, message, part string) {
		r, err := c.Open(ctx, account, message, part, func(dst io.Writer) error { calls++; _, err := io.WriteString(dst, "abc"); return err }, func() error { return nil })
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		data, err := io.ReadAll(r)
		if err != nil || string(data) != "abc" {
			t.Fatal("缓存正文错误")
		}
	}
	read("a", "m1", "att")
	read("a", "m2", "att")
	read("a", "m1", "att")
	read("b", "m3", "att")
	if len(c.entries) != 2 || calls != 3 || c.entries[cacheKey("a", "m2", "att")].size != 0 {
		t.Fatal("未按 LRU 淘汰")
	}
	c, err = NewCache(root, 6)
	if err != nil {
		t.Fatal(err)
	}
	read("a", "m1", "att")
	if calls != 3 {
		t.Fatal("重启后缓存未恢复")
	}
	c.Notify(ctx, mailsync.Event{Kind: mailsync.MessageRemoved, AccountID: "a", MessageID: "m1"})
	if len(c.entries) != 1 {
		t.Fatal("删除邮件未清理缓存")
	}
	c.Notify(ctx, mailsync.Event{Kind: mailsync.AccountRemoved, AccountID: "b"})
	if c.total != 0 || len(c.entries) != 0 {
		t.Fatal("删除账户未清理缓存")
	}
}
