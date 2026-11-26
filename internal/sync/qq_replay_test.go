package sync

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	mailimap "smail/internal/mail/imap"
	"smail/internal/mail/transport"
	"smail/internal/store"
)

var replayLiteral = regexp.MustCompile(`\{([0-9]+)\}\r\n$`)

func TestQQFetchReplay(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	server, open := fixtureServer(t)
	a := store.Account{ID: "replay", Enabled: true, IMAP: server}
	writer, err := open(ctx, a, nil)
	must(t, err)
	defer writer.Close()
	for _, folder := range []string{"INBOX", "Archive", "Trash"} {
		must(t, writer.Create(folder, nil).Wait())
	}
	const mid = "qq-fixture@fixture.test"
	uid := upload(t, writer, "INBOX", rawMail(mid, "QQ replay", "原样正文 ) \r\n* 9 FETCH ()", "utf-8", "References: <parent@fixture.test>\r\n"))
	proxy, err := net.Listen("tcp4", "127.0.0.1:0")
	must(t, err)
	t.Cleanup(func() { _ = proxy.Close() })
	upstream := net.JoinHostPort(server.Host, strconv.Itoa(server.Port))
	var padded, literals, unsolicited atomic.Int32
	go func() {
		for {
			down, err := proxy.Accept()
			if err != nil {
				return
			}
			go func(down net.Conn) {
				defer down.Close()
				up, err := net.Dial("tcp4", upstream)
				if err != nil {
					return
				}
				defer up.Close()
				go func() { _, _ = io.Copy(up, down); _ = up.Close() }()
				reader := bufio.NewReader(up)
				fetch := false
				for {
					line, err := reader.ReadString('\n')
					if err != nil {
						return
					}
					upper := strings.ToUpper(line)
					fetch = fetch || (strings.HasPrefix(upper, "* ") && strings.Contains(upper, " FETCH ("))
					if !strings.HasPrefix(line, "*") && strings.Contains(upper, " OK UID STORE COMPLETED") {
						unsolicited.Add(1)
						_, _ = io.WriteString(down, "* 1 FETCH ()\r\n* 1 FETCH (UID 1 FLAGS (\\Seen) )\r\n")
					}
					if m := replayLiteral.FindStringSubmatch(line); fetch && m != nil {
						count, _ := strconv.ParseInt(m[1], 10, 64)
						_, _ = io.WriteString(down, line)
						if _, err := io.CopyN(down, reader, count); err != nil {
							return
						}
						literals.Add(1)
						continue
					}
					if fetch && strings.HasSuffix(line, ")\r\n") {
						padded.Add(1)
						line = strings.TrimSuffix(line, ")\r\n") + " )\r\n"
					}
					fetch = false
					if _, err := io.WriteString(down, line); err != nil {
						return
					}
				}
			}(down)
		}
	}()
	a.IMAP.Port = proxy.Addr().(*net.TCPAddr).Port
	raw, err := net.Dial("tcp4", proxy.Addr().String())
	must(t, err)
	strict := imapclient.New(raw, nil)
	must(t, strict.Login("fixture", "fixture-only").Wait())
	_, err = strict.Select("INBOX", nil).Wait()
	must(t, err)
	_, err = strict.Fetch(imap.UIDSetNum(uid), &imap.FetchOptions{UID: true}).Collect()
	_ = strict.Close()
	if err == nil || !strings.Contains(err.Error(), `expected msg-att name, got ")"`) {
		t.Fatalf("原始解析器未重现报告的故障：%v", err)
	}
	t.Logf("原始解析器重现：%s", transport.UpstreamCause(err))
	db := testDB(t)
	must(t, db.SaveAccount(ctx, a))
	connect := func(ctx context.Context, a store.Account, notify func()) (*imapclient.Client, error) {
		return mailimap.Open(ctx, transport.Dialer{AllowLoopback: true}, a.IMAP, transport.Credentials{Username: "fixture", Password: "fixture-only"}, mailimap.Options{OnUpdate: notify})
	}
	m := New(ctx, db, connect, Config{DisableBodyPrefetch: true}, testLogger())
	must(t, m.Start())
	t.Cleanup(func() { _ = m.Stop(context.Background()) })
	waitUntil(t, 2*time.Second, func() bool { fresh, err := db.Account(ctx, a.ID); return err == nil && fresh.Status == "ok" })
	inbox := chooseFolder(t, db, a.ID, "INBOX")
	archive := chooseFolder(t, db, a.ID, "Archive")
	trash := chooseFolder(t, db, a.ID, "Trash")
	item := sample(t, db, inbox.ID)[mid]
	if item.ID == "" {
		t.Fatal("同步未写入正文头部")
	}
	t.Log("同步：带尾随空格（含头部 literal）成功")
	flag := true
	must(t, m.SetFlags(ctx, item.ID, &flag, &flag))
	fresh, err := db.Message(ctx, item.ID)
	must(t, err)
	if !fresh.Flags.Seen || !fresh.Flags.Flagged || unsolicited.Load() == 0 {
		t.Fatal("没有覆盖 SILENT STORE 后的空 FETCH 和主动旗标通知")
	}
	t.Log("标记已读、星标：SILENT STORE 后的空列表和主动 FETCH 均被接受")
	fetched, err := m.FetchBody(ctx, item.ID)
	must(t, err)
	if !strings.Contains(fetched.Text, "原样正文 )") || !strings.Contains(fetched.Text, "* 9 FETCH ()") {
		t.Fatal("literal 内容被协议清洗器更改")
	}
	t.Log("按需拉正文：保留 literal 内看似 FETCH 的文本")
	must(t, m.Move(ctx, item.ID, archive.ID))
	moved := sample(t, db, archive.ID)[mid]
	if moved.ID == "" {
		t.Fatal("移动后未同步目标文件夹")
	}
	must(t, m.Delete(ctx, moved.ID))
	trashed := sample(t, db, trash.ID)[mid]
	if trashed.ID == "" {
		t.Fatal("未移入回收站")
	}
	must(t, m.Delete(ctx, trashed.ID))
	if _, err := db.Message(ctx, trashed.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("未永久删除邮件")
	}
	t.Logf("移动、移入回收站、永久删除成功：注入 %d 个尾随空格、%d 次空 FETCH + 主动通知，透传 %d 个 literal", padded.Load(), unsolicited.Load(), literals.Load())
}
