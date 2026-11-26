package sync

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-imap/v2/imapserver"

	"smail/internal/store"
)

type timedIMAPSession struct {
	imapserver.Session
	onLogin      func()
	onSelect     func()
	selectResult func(*imap.SelectData)
	onFetch      func(*imap.FetchOptions)
}

func (s *timedIMAPSession) Login(user, password string) error {
	if s.onLogin != nil {
		s.onLogin()
	}
	return s.Session.Login(user, password)
}
func (s *timedIMAPSession) Select(path string, options *imap.SelectOptions) (*imap.SelectData, error) {
	if s.onSelect != nil {
		s.onSelect()
	}
	data, err := s.Session.Select(path, options)
	if err == nil && s.selectResult != nil {
		s.selectResult(data)
	}
	return data, err
}
func (s *timedIMAPSession) Fetch(w *imapserver.FetchWriter, set imap.NumSet, options *imap.FetchOptions) error {
	if s.onFetch != nil {
		s.onFetch(options)
	}
	return s.Session.Fetch(w, set, options)
}

func seedBodyFixture(t *testing.T, ctx context.Context, m *Manager, db Repository, a store.Account, connect Connector) (store.Folder, []store.Message) {
	t.Helper()
	c, err := connect(ctx, a, nil)
	must(t, err)
	defer c.Close()
	must(t, c.Create("INBOX", nil).Wait())
	for _, name := range []string{"body-one", "body-two"} {
		upload(t, c, "INBOX", rawMail(name+"@fixture.test", name, "正文测试", "utf-8", ""))
	}
	_, err = m.listFolders(ctx, a, c)
	must(t, err)
	f := chooseFolder(t, db, a.ID, "INBOX")
	_, err = m.syncFolder(ctx, c, &f)
	must(t, err)
	page, err := db.Messages(ctx, store.MessageFilter{FolderID: f.ID})
	must(t, err)
	if len(page.Items) != 2 {
		t.Fatal("需要两封测试邮件")
	}
	return f, page.Items
}

func isolatedWorker(m *Manager, a store.Account) *worker {
	ctx, cancel := context.WithCancel(m.ctx)
	w := &worker{account: a, ctx: ctx, cancel: cancel, gate: make(chan struct{}, 1), connections: newAccountConnections(m.cfg.WorkConnections)}
	m.workers[a.ID] = w
	return w
}

func TestForegroundBodyPreemptsBackground(t *testing.T) {
	for _, priority := range []workPriority{syncWork, prefetchWork} {
		name := "sync"
		if priority == prefetchWork {
			name = "prefetch"
		}
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			started, unblock := make(chan struct{}), make(chan struct{})
			var block, blocked atomic.Bool
			cfg, connect := instrumentedFixture(t, func(s imapserver.Session) imapserver.Session {
				return &timedIMAPSession{Session: s, onFetch: func(options *imap.FetchOptions) {
					if block.Load() && blocked.CompareAndSwap(false, true) {
						close(started)
						<-unblock
					}
				}}
			})
			defer close(unblock)
			db := testDB(t)
			a := store.Account{ID: "a", IMAP: cfg, Enabled: true}
			must(t, db.SaveAccount(ctx, a))
			a, err := db.Account(ctx, a.ID)
			must(t, err)
			m := New(ctx, db, connect, Config{WorkConnections: 1}, testLogger())
			t.Cleanup(func() { _ = m.Stop(context.Background()) })
			folder, items := seedBodyFixture(t, ctx, m, db, a, connect)
			w := isolatedWorker(m, a)
			block.Store(true)
			yielded := make(chan error, 1)
			go func() {
				if priority == prefetchWork {
					_, err := m.loadPrefetchBatch(ctx, w, folder, []imap.UID{imap.UID(items[1].UID)})
					yielded <- err
					return
				}
				unlock, err := grab(ctx, w.gate)
				if err != nil {
					yielded <- err
					return
				}
				defer unlock()
				background, c, release, err := m.borrowBackground(ctx, w, a, syncWork, true)
				if err != nil {
					yielded <- err
					return
				}
				defer release()
				_, err = m.syncFolder(background, c, &folder)
				if cause := context.Cause(background); cause != nil {
					err = cause
				}
				yielded <- err
			}()
			select {
			case <-started:
			case <-ctx.Done():
				t.Fatal("后台未进入真实 IMAP FETCH")
			}
			fast, stop := context.WithTimeout(ctx, 1500*time.Millisecond)
			defer stop()
			began := time.Now()
			item, err := m.FetchBody(fast, items[0].ID)
			must(t, err)
			if !item.BodyFetched || item.Flags.Seen {
				t.Fatal("前台没有读到正文或设置了 Seen")
			}
			expected := errSyncYield
			if priority == prefetchWork {
				expected = errPreviewYield
			}
			select {
			case err := <-yielded:
				if !errors.Is(err, expected) {
					t.Fatal("后台未因前台请求让出连接：", err)
				}
			case <-fast.Done():
				t.Fatal("后台未退出")
			}
			t.Logf("%s 已阻塞在伪造服务器 FETCH，单工作槽；前台中止后台并完成正文读取：%s", name, time.Since(began).Round(time.Millisecond))
		})
	}
}

func TestBodyPhaseTimingsColdAndReused(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	var emulate atomic.Bool
	var dials atomic.Int32
	cfg, connect := instrumentedFixture(t, func(s imapserver.Session) imapserver.Session {
		delay := func(d time.Duration) {
			if emulate.Load() {
				time.Sleep(d)
			}
		}
		return &timedIMAPSession{Session: s, onLogin: func() { delay(80 * time.Millisecond) }, onSelect: func() { delay(35 * time.Millisecond) }, onFetch: func(*imap.FetchOptions) { delay(55 * time.Millisecond) }}
	})
	db := testDB(t)
	a := store.Account{ID: "timed", IMAP: cfg, Enabled: true}
	must(t, db.SaveAccount(ctx, a))
	a, err := db.Account(ctx, a.ID)
	must(t, err)
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	m := New(ctx, db, func(ctx context.Context, a store.Account, n func()) (*imapclient.Client, error) {
		dials.Add(1)
		return connect(ctx, a, n)
	}, Config{}, logger)
	t.Cleanup(func() { _ = m.Stop(context.Background()) })
	_, items := seedBodyFixture(t, ctx, m, db, a, connect)
	w := isolatedWorker(m, a)
	unlock, err := grab(ctx, w.gate)
	must(t, err)
	defer unlock() // 整个测试都占用写锁。
	emulate.Store(true)
	for _, item := range items {
		got, err := m.FetchBody(ctx, item.ID)
		must(t, err)
		if !got.BodyFetched {
			t.Fatal("测试正文未读到")
		}
	}
	if dials.Load() != 1 {
		t.Fatal("连续只读正文请求没有复用已登录连接")
	}
	type sample struct {
		Connection                         string
		Total, Select, Fetch, Decode, Save int64
		Connect                            int64 `json:"connect_login"`
		GateUsed                           bool  `json:"gate_used"`
	}
	var timings []sample
	for _, line := range strings.Split(strings.TrimSpace(logs.String()), "\n") {
		if !strings.Contains(line, "邮件正文拉取分段耗时") {
			continue
		}
		var phase sample
		must(t, json.Unmarshal([]byte(line), &phase))
		timings = append(timings, phase)
	}
	if len(timings) != 2 || timings[0].Connection != "new" || timings[1].Connection != "reused" || timings[1].Connect != 0 || timings[0].GateUsed || timings[1].GateUsed {
		t.Fatal("分段日志没有区分新连接/复用及绕开写锁")
	}
	for _, x := range timings {
		t.Logf("模拟 %s：总计 %s，建连+认证 %s，SELECT %s，FETCH %s，decode %s，save %s", x.Connection, time.Duration(x.Total).Round(time.Millisecond), time.Duration(x.Connect).Round(time.Millisecond), time.Duration(x.Select).Round(time.Millisecond), time.Duration(x.Fetch).Round(time.Millisecond), time.Duration(x.Decode).Round(time.Microsecond), time.Duration(x.Save).Round(time.Microsecond))
	}
	if strings.Contains(logs.String(), "@fixture.test") || strings.Contains(logs.String(), "正文测试") {
		t.Fatal("耗时日志泄露邮件内容或地址")
	}
}

func TestForegroundBodyRejectsMissingAndChangedRemoteUID(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	var changed atomic.Bool
	cfg, connect := instrumentedFixture(t, func(s imapserver.Session) imapserver.Session {
		return &timedIMAPSession{Session: s, selectResult: func(data *imap.SelectData) {
			if changed.Load() {
				data.UIDValidity++
			}
		}}
	})
	db := testDB(t)
	a := store.Account{ID: "stale", IMAP: cfg, Enabled: true}
	must(t, db.SaveAccount(ctx, a))
	a, err := db.Account(ctx, a.ID)
	must(t, err)
	m := New(ctx, db, connect, Config{}, testLogger())
	t.Cleanup(func() { _ = m.Stop(context.Background()) })
	_, items := seedBodyFixture(t, ctx, m, db, a, connect)
	isolatedWorker(m, a)
	changed.Store(true)
	if _, err := m.FetchBody(ctx, items[0].ID); !errors.Is(err, ErrStale) {
		t.Fatalf("远端 UIDVALIDITY 变化应返回 ErrStale：%v", err)
	}
	changed.Store(false)
	remote, err := connect(ctx, a, nil)
	must(t, err)
	defer remote.Close()
	_, err = remote.Select("INBOX", nil).Wait()
	must(t, err)
	uid := imap.UID(items[1].UID)
	must(t, deleteRemote(remote, imap.UIDSetNum(uid), uid))
	if _, err := m.FetchBody(ctx, items[1].ID); !errors.Is(err, ErrStale) {
		t.Fatalf("远端 UID 消失应返回 ErrStale：%v", err)
	}
}
