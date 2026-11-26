package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"

	mailimap "smail/internal/mail/imap"
	"smail/internal/mail/transport"
	"smail/internal/mailview"
	"smail/internal/store"
	mailsync "smail/internal/sync"
)

type bodyCountingSync struct {
	*mailsync.Manager
	reads atomic.Int32
}

func (w *bodyCountingSync) FetchBody(ctx context.Context, id string) (store.Message, error) {
	w.reads.Add(1)
	return w.Manager.FetchBody(ctx, id)
}

type bodyCountingSession struct {
	imapserver.Session
	observe func(imap.NumSet, *imap.FetchOptions)
}

func (s *bodyCountingSession) Fetch(w *imapserver.FetchWriter, set imap.NumSet, options *imap.FetchOptions) error {
	s.observe(set, options)
	return s.Session.Fetch(w, set, options)
}

func TestFirstMessageGETUsesPrefetchedBody(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var commands, largest atomic.Int32
	var invalid atomic.Bool
	mem := imapmemserver.New()
	mem.AddUser(imapmemserver.NewUser("fixture", "fixture-only"))
	server := imapserver.New(&imapserver.Options{InsecureAuth: true, Logger: log.New(io.Discard, "", 0), NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
		return &bodyCountingSession{Session: mem.NewSession(), observe: func(set imap.NumSet, opts *imap.FetchOptions) {
			for _, section := range opts.BodySection {
				if len(section.Part) != 0 || section.Specifier != "" {
					continue
				}
				commands.Add(1)
				uids, ok := set.(imap.UIDSet)
				if !ok {
					invalid.Store(true)
					continue
				}
				nums, static := uids.Nums()
				if !static || !section.Peek || section.Partial == nil || section.Partial.Size != (2<<20)+1 || len(nums) > 10 {
					invalid.Store(true)
				}
				for n := int32(len(nums)); n > largest.Load(); {
					old := largest.Load()
					if n <= old || largest.CompareAndSwap(old, n) {
						break
					}
				}
			}
		}}, nil, nil
	}})
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	mustMail(t, err)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = listener.Close(); _ = server.Close() })
	config := store.ServerConfig{Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port, Security: "none"}
	connect := func(ctx context.Context, a store.Account, n func()) (*imapclient.Client, error) {
		return mailimap.Open(ctx, transport.Dialer{AllowLoopback: true}, a.IMAP, transport.Credentials{Username: "fixture", Password: "fixture-only"}, mailimap.Options{OnUpdate: n})
	}
	a := store.Account{ID: "a", Enabled: true, Email: "inbox@fixture.test", IMAP: config}
	db := testMailDB(t)
	mustMail(t, db.SaveAccount(ctx, a))
	c, err := connect(ctx, a, nil)
	mustMail(t, err)
	defer c.Close()
	mustMail(t, c.Create("INBOX", nil).Wait())
	upload := func(i int) {
		text := fmt.Sprintf("From: A <sender@fixture.test>\r\nTo: B <inbox@fixture.test>\r\nDate: %s\r\nMessage-ID: <body-%d@fixture.test>\r\nSubject: Body prefetch\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n正文已预取\r\n", time.Now().UTC().Format(time.RFC1123Z), i)
		appendCmd := c.Append("INBOX", int64(len(text)), nil)
		_, err := io.WriteString(appendCmd, text)
		mustMail(t, err)
		mustMail(t, appendCmd.Close())
		_, err = appendCmd.Wait()
		mustMail(t, err)
	}
	for i := 1; i <= 12; i++ {
		upload(i)
	}
	m := mailsync.New(ctx, db, connect, mailsync.Config{InboxInterval: time.Hour}, composeDependencies(t, db).logger)
	mustMail(t, m.Start())
	t.Cleanup(func() { _ = m.Stop(context.Background()) })
	waitForBodies := func(count int) []store.Message {
		t.Helper()
		for {
			p, err := db.Messages(ctx, store.MessageFilter{Role: store.RoleInbox, Limit: 25})
			mustMail(t, err)
			ready := len(p.Items) == count
			for _, item := range p.Items {
				ready = ready && item.BodyFetched && item.SnippetReady && !item.Flags.Seen
			}
			if ready {
				return p.Items
			}
			select {
			case <-ctx.Done():
				t.Fatal("等待后台摘要和正文预取超时")
			case <-time.After(10 * time.Millisecond):
			}
		}
	}
	waitForBodies(12)
	if largest.Load() != 10 || commands.Load() != 2 || invalid.Load() {
		t.Fatalf("首轮预取未以 10+2 封通过两次有界 UID FETCH 完成：%d", commands.Load())
	}
	upload(13)
	m.Request(a.ID)
	items := waitForBodies(13)
	var newest string
	for _, item := range items {
		if item.MessageIDHeader == "body-13@fixture.test" {
			newest = item.ID
			break
		}
	}
	cache, err := mailview.NewCache(t.TempDir(), 1<<20)
	mustMail(t, err)
	wrapped := &bodyCountingSync{Manager: m}
	f := newMailFixture(t, db, wrapped, cache)
	previous := commands.Load()
	start := time.Now()
	w := f.call(t, "GET", "/api/v1/messages/"+newest, "", true, 200)
	elapsed := time.Since(start)
	var detail messageDetail
	mustMail(t, json.Unmarshal(w.Body.Bytes(), &detail))
	if detail.Text == nil || *detail.Text != "正文已预取\r\n" && *detail.Text != "正文已预取\n" || detail.Flags.Seen || wrapped.reads.Load() != 0 || commands.Load() != previous || previous != 3 {
		t.Fatal("新邮件首开没有命中缓存，或服务器意外收到 FETCH")
	}
	t.Logf("首轮 12 封分 2 个 FETCH，新邮件追加 1 个 FETCH；首次 GET 未访问 IMAP，耗时 %s", elapsed.Round(time.Microsecond))
}
