//go:build performance

package api

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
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
	"smail/internal/store/sqlite"
	mailsync "smail/internal/sync"
)

var largeFolders = []string{"INBOX", "Sent", "Archive"}

const largeMailboxSize = 20000

func performanceMail(folder string, i int) string {
	subject := "合成邮件中心 synthetic correspondence"
	if i%10 == 0 {
		subject = "中文季度报告 quarterly project review"
	}
	date := time.Unix(1700000000+int64(i)*60, 0).UTC().Format(time.RFC1123Z)
	return fmt.Sprintf("From: 联系人 <sender-%03d@fixture.test>\r\nTo: Alice <receiver@fixture.test>\r\nDate: %s\r\nMessage-ID: <%s-%05d@fixture.test>\r\nSubject: %s %05d\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nSynthetic body (not loaded by list).\r\n", i%200, date, folder, i, subject, i)
}

type performanceLiteral struct{ *strings.Reader }

func (r performanceLiteral) Size() int64 { return r.Reader.Size() }

// 测试 IMAP 跑在子进程中，RSS 只计入运行 SMail 同步和 API 的父进程。
func TestPerformanceMailboxServer(t *testing.T) {
	if os.Getenv("SMAIL_PERF_HELPER") != "1" {
		t.Skip("仅用于性能测试的子进程")
	}
	mem := imapmemserver.New()
	user := imapmemserver.NewUser("receiver@fixture.test", "fixture-populate")
	mem.AddUser(user)
	for _, folder := range largeFolders {
		mustMail(t, user.Create(folder, nil))
		for i := 1; i <= largeMailboxSize; i++ {
			opts := &imap.AppendOptions{}
			if i%2 == 0 {
				opts.Flags = []imap.Flag{imap.FlagSeen}
			}
			_, err := user.Append(folder, performanceLiteral{strings.NewReader(performanceMail(folder, i))}, opts)
			mustMail(t, err)
		}
	}
	server := imapserver.New(&imapserver.Options{InsecureAuth: true, Logger: log.New(io.Discard, "", 0), NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
		return mem.NewSession(), nil, nil
	}})
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	mustMail(t, err)
	fmt.Printf("SMail-fixture: %s\n", ln.Addr())
	mustMail(t, server.Serve(ln))
}

func TestLargeMailboxPerformance(t *testing.T) {
	if _, err := os.Stat("/proc/self/status"); err != nil {
		t.Fatal("性能测试须在 Linux 测试容器执行")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestPerformanceMailboxServer$")
	child.Env = append(os.Environ(), "SMAIL_PERF_HELPER=1")
	pipe, err := child.StdoutPipe()
	mustMail(t, err)
	child.Stderr = os.Stderr
	mustMail(t, child.Start())
	t.Cleanup(func() { _ = child.Process.Kill(); _ = child.Wait() })
	var endpoint string
	lines := bufio.NewScanner(pipe)
	for lines.Scan() {
		if addr, ok := strings.CutPrefix(lines.Text(), "SMail-fixture: "); ok {
			endpoint = addr
			break
		}
	}
	if endpoint == "" {
		t.Fatal("未能启动 3×20,000 封内存 IMAP 样本")
	}
	host, portText, err := net.SplitHostPort(endpoint)
	mustMail(t, err)
	port, err := strconv.Atoi(portText)
	mustMail(t, err)
	server := store.ServerConfig{Host: host, Port: port, Security: "none"}
	account := store.Account{ID: "perf", Enabled: true, AuthType: "password", Email: "receiver@fixture.test", Username: "receiver@fixture.test", IMAP: server}
	connect := func(ctx context.Context, a store.Account, notify func()) (*imapclient.Client, error) {
		return mailimap.Open(ctx, transport.Dialer{AllowLoopback: true}, a.IMAP, transport.Credentials{Username: a.Username, Password: "fixture-populate"}, mailimap.Options{OnUpdate: notify})
	}
	for _, limit := range []int{500, largeMailboxSize} {
		t.Run(strconv.Itoa(limit), func(t *testing.T) {
			filename := filepath.Join(t.TempDir(), "large.sqlite")
			db, err := sqlite.New(ctx, filename)
			mustMail(t, err)
			t.Cleanup(func() { _ = db.Close() })
			mustMail(t, db.SaveAccount(ctx, account))
			m := mailsync.New(ctx, db, connect, mailsync.Config{InitialLimit: limit, InboxInterval: time.Minute}, composeDependencies(t, db).logger)
			t.Cleanup(func() {
				end, stop := context.WithTimeout(context.Background(), 4*time.Second)
				defer stop()
				mustMail(t, m.Stop(end))
			})
			finishRSS := measureRSS()
			start := time.Now()
			mustMail(t, m.Start())
			waitLargeSync(t, ctx, db, account.ID, limit)
			t.Logf("首次同步 %d × 3（远端每夹 20,000）：%s，进程峰值 RSS %.1f MiB", limit, time.Since(start).Round(time.Millisecond), float64(finishRSS())/1024)
			if limit != largeMailboxSize {
				return
			}
			cache, err := mailview.NewCache(t.TempDir(), 1<<20)
			mustMail(t, err)
			f := newMailFixture(t, db, m, cache)
			h := httptest.NewServer(f)
			t.Cleanup(h.Close)
			get := func(route string) ([]byte, time.Duration) {
				t.Helper()
				req, err := http.NewRequestWithContext(ctx, http.MethodGet, h.URL+"/api/v1"+route, nil)
				mustMail(t, err)
				req.AddCookie(f.cookie)
				start := time.Now()
				resp, err := h.Client().Do(req)
				mustMail(t, err)
				defer resp.Body.Close()
				b, err := io.ReadAll(resp.Body)
				mustMail(t, err)
				if resp.StatusCode != 200 {
					t.Fatalf("%s → %d", route, resp.StatusCode)
				}
				return b, time.Since(start)
			}
			folders, err := db.Folders(ctx, account.ID)
			mustMail(t, err)
			var inbox store.Folder
			for _, folder := range folders {
				if folder.Role == store.RoleInbox {
					inbox = folder
				}
			}
			if inbox.ID == "" || inbox.UnreadCount != 10000 {
				t.Fatal("INBOX 或已知未读数不正确")
			}
			folderRoute := "/messages?folderId=" + url.QueryEscape(inbox.ID) + "&limit=50"
			readPage := func(route string) messagePageResponse {
				b, _ := get(route)
				var p messagePageResponse
				mustMail(t, json.Unmarshal(b, &p))
				return p
			}
			deepRoute := folderRoute
			for i := 1; i < 200; i++ {
				p := readPage(deepRoute)
				if p.NextCursor == nil {
					t.Fatalf("第 %d 页缺少游标", i)
				}
				deepRoute = folderRoute + "&cursor=" + url.QueryEscape(*p.NextCursor)
			}
			if len(readPage(deepRoute).Items) != 50 {
				t.Fatal("第 200 页不足 50 封")
			}
			for _, part := range []struct {
				name, route string
				expect      int
			}{
				{"首页", folderRoute, 50}, {"第 200 页", deepRoute, 50}, {"统一 INBOX", "/messages?role=inbox&limit=50", 50}, {"统一全部", "/messages?role=all&limit=50", 50},
				{"中文 FTS", "/messages?role=all&q=" + url.QueryEscape("中文季度报告"), 50}, {"英文 FTS", "/messages?role=all&q=" + url.QueryEscape("quarterly project"), 50}, {"未读列表", folderRoute + "&unread=true", 50},
			} {
				if len(readPage(part.route).Items) != part.expect {
					t.Fatal("列表或搜索未命中预期数量")
				}
				t.Logf("%s：%s", part.name, perfLatency(25, func() time.Duration { _, elapsed := get(part.route); return elapsed }))
			}
			t.Logf("未读计数 10000/20000：%s", perfLatency(25, func() time.Duration {
				start := time.Now()
				u, total, err := db.CountFolderMessages(ctx, inbox.ID)
				mustMail(t, err)
				if u != 10000 || total != 20000 {
					t.Fatal("计数不正确")
				}
				return time.Since(start)
			}))
			t.Logf("GET /folders（同步后的计数）：%s", perfLatency(25, func() time.Duration { _, elapsed := get("/folders"); return elapsed }))
			first := readPage(folderRoute).Items[0].ID
			writer, err := connect(ctx, account, nil)
			mustMail(t, err)
			defer writer.Close()
			for _, folder := range largeFolders {
				for i := 1; i <= 40; i++ {
					mail := performanceMail(folder, largeMailboxSize+i)
					dst := writer.Append(folder, int64(len(mail)), nil)
					_, err = io.WriteString(dst, mail)
					mustMail(t, err)
					mustMail(t, dst.Close())
					_, err = dst.Wait()
					mustMail(t, err)
				}
			}
			finishRSS = measureRSS()
			start = time.Now()
			m.Request(account.ID)
			const contentionSamples = 40
			waits := make(chan []time.Duration, 1)
			writeErrors := make(chan error, 1)
			go func() {
				var durations []time.Duration
				for i := 0; i < contentionSamples; i++ {
					begin := time.Now()
					err := db.SetMessageFlags(ctx, first, store.Flags{Seen: i%2 == 0})
					if err != nil {
						writeErrors <- err
						return
					}
					durations = append(durations, time.Since(begin))
					time.Sleep(5 * time.Millisecond)
				}
				waits <- durations
			}()
			waitLargeSync(t, ctx, db, account.ID, largeMailboxSize+40)
			t.Logf("增量 +120 封（3 夹；含无 CONDSTORE 的旗标扫描）：%s，RSS %.1f MiB", time.Since(start).Round(time.Millisecond), float64(finishRSS())/1024)
			select {
			case err := <-writeErrors:
				t.Fatal(err)
			case times := <-waits:
				t.Logf("同步并发写入：%d 次，0 次 SQLITE_BUSY，%s", len(times), durationsSummary(times))
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			wal, err := os.Stat(filename + "-wal")
			mustMail(t, err)
			frames, written, err := db.Checkpoint(ctx)
			mustMail(t, err)
			t.Logf("WAL=%.2f MiB，PASSIVE checkpoint=%d/%d 帧", float64(wal.Size())/(1<<20), written, frames)
		})
	}
}

func waitLargeSync(t *testing.T, ctx context.Context, db *sqlite.DB, id string, perFolder int) {
	t.Helper()
	for {
		folders, err := db.Folders(ctx, id)
		mustMail(t, err)
		good := 0
		for _, folder := range folders {
			if folder.TotalCount == perFolder {
				good++
			}
		}
		if good == len(largeFolders) {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatal("同步性能测试超时")
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func perfLatency(n int, f func() time.Duration) string {
	times := make([]time.Duration, n)
	for i := range times {
		times[i] = f()
	}
	return durationsSummary(times)
}

func durationsSummary(times []time.Duration) string {
	sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
	return fmt.Sprintf("p50=%s p95=%s max=%s", times[len(times)/2].Round(time.Microsecond), times[(len(times)*95+99)/100-1].Round(time.Microsecond), times[len(times)-1].Round(time.Microsecond))
}

func measureRSS() func() int64 {
	stop, done := make(chan struct{}), make(chan struct{})
	var peak atomic.Int64
	sample := func() {
		raw, _ := os.ReadFile("/proc/self/status")
		for _, line := range strings.Split(string(raw), "\n") {
			if rest, ok := strings.CutPrefix(line, "VmRSS:"); ok {
				fields := strings.Fields(rest)
				if len(fields) > 0 {
					n, _ := strconv.ParseInt(fields[0], 10, 64)
					if n > peak.Load() {
						peak.Store(n)
					}
				}
				return
			}
		}
	}
	go func() {
		defer close(done)
		tick := time.NewTicker(10 * time.Millisecond)
		defer tick.Stop()
		sample()
		for {
			select {
			case <-stop:
				sample()
				return
			case <-tick.C:
				sample()
			}
		}
	}()
	return func() int64 { close(stop); <-done; return peak.Load() }
}
