//go:build integration

package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"golang.org/x/net/html"

	mailimap "smail/internal/mail/imap"
	"smail/internal/mail/transport"
	"smail/internal/mailview"
	"smail/internal/store"
	mailsync "smail/internal/sync"
)

func TestMailAPIIntegration(t *testing.T) {
	host := os.Getenv("SMAIL_MAIL_INTEGRATION_HOST")
	markers := strings.Fields(os.Getenv("SMAIL_T13_MARKERS"))
	if host == "" || len(markers) != 2 {
		t.Skip("需要测试邮局主机及 mail-helper.sh send 生成的两个独立标记")
	}
	markerFormat := regexp.MustCompile(`^smail-t12-[a-f0-9]{32}$`)
	if markers[0] == markers[1] || !markerFormat.MatchString(markers[0]) || !markerFormat.MatchString(markers[1]) {
		t.Fatal("测试标记无效，拒绝写入共享邮局")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
	t.Cleanup(cancel)
	a := store.Account{ID: "alice-t13", Enabled: true, Email: "alice@test.local", IMAP: store.ServerConfig{Host: host, Port: 993, Security: "tls", SkipTLSVerify: true}}
	connect := func(ctx context.Context, a store.Account, notify func()) (*imapclient.Client, error) {
		return mailimap.Open(ctx, transport.Dialer{}, a.IMAP, transport.Credentials{Username: a.Email, Password: "testpass"}, mailimap.Options{OnUpdate: notify})
	}
	remote, err := connect(ctx, a, nil)
	mustMail(t, err)
	t.Cleanup(func() { _ = remote.Close() })
	if !remote.Caps().Has(imap.CapUIDPlus) {
		t.Fatal("共享邮局必须支持 UIDPLUS")
	}
	destPath := "SMail-T13-" + markers[0][len(markers[0])-20:]
	trashPath := ""
	ownTrash := false
	db := testMailDB(t)
	root := t.TempDir()
	cache, err := mailview.NewCache(root, 8<<20)
	mustMail(t, err)
	mustMail(t, db.SaveAccount(ctx, a))
	manager := mailsync.New(ctx, db, connect, mailsync.Config{Notifier: cache}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	t.Cleanup(func() {
		end, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if err := manager.Stop(end); err != nil {
			t.Error(err)
		}
		cleanup, err := connect(end, a, nil)
		if err != nil {
			t.Error("连接共享邮局清理失败")
			return
		}
		defer cleanup.Close()
		for _, folder := range []string{"INBOX", destPath, trashPath} {
			if folder == "" {
				continue
			}
			if _, err := cleanup.Select(folder, nil).Wait(); err != nil {
				continue
			}
			for _, marker := range markers {
				uids, err := lookupMarker(cleanup, marker)
				if err != nil {
					t.Error("无法定位本次测试邮件")
					continue
				}
				if len(uids) == 0 {
					continue
				}
				set := imap.UIDSetNum(uids...)
				if err := cleanup.Store(set, &imap.StoreFlags{Op: imap.StoreFlagsAdd, Silent: true, Flags: []imap.Flag{imap.FlagDeleted}}, nil).Close(); err != nil {
					t.Error(err)
					continue
				}
				if err := cleanup.UIDExpunge(set).Close(); err != nil {
					t.Error(err)
				}
			}
		}
		if ownTrash {
			_ = cleanup.Delete(trashPath).Wait()
		}
		_ = cleanup.Delete(destPath).Wait()
	})
	mustMail(t, remote.Create(destPath, nil).Wait())
	mustMail(t, manager.Start())
	f := newMailFixture(t, db, manager, cache)
	pollMail(t, 10*time.Second, func() bool {
		state, err := db.Account(ctx, a.ID)
		return err == nil && state.Status == "ok" && state.LastSyncAt != nil
	})
	folders, err := db.Folders(ctx, a.ID)
	mustMail(t, err)
	for _, folder := range folders {
		if folder.Role == store.RoleTrash && folder.Selectable {
			trashPath = folder.Path
			break
		}
	}
	if trashPath == "" {
		trashPath = destPath + "/Trash"
		ownTrash = true
		mustMail(t, remote.Create(trashPath, nil).Wait())
		manager.Request(a.ID)
	}
	folderID := func(path string) string {
		items, _ := db.Folders(ctx, a.ID)
		for _, item := range items {
			if item.Path == path {
				return item.ID
			}
		}
		return ""
	}
	pollMail(t, 8*time.Second, func() bool { return folderID(trashPath) != "" })
	base := "/api/v1"
	f.call(t, "GET", base+"/folders?accountId="+a.ID, "", true, 200)
	getMessages := func(query string) messagePageResponse {
		var result messagePageResponse
		mustMail(t, json.Unmarshal(f.call(t, "GET", base+"/messages?"+query, "", true, 200).Body.Bytes(), &result))
		return result
	}
	items, err := db.Messages(ctx, store.MessageFilter{FolderID: folderID("INBOX"), Limit: 200})
	mustMail(t, err)
	mail := make(map[string]store.Message)
	for _, m := range items.Items {
		mail[m.MessageIDHeader] = m
	}
	names := []string{"attachments", "big5", "cid", "gb2312", "gbk", "html", "long", "malicious", "plain", "thread-reply", "thread-root", "unsubscribe"}
	for _, name := range names {
		if mail["smail-"+name+"@test.local"].ID == "" {
			t.Fatalf("缺少共享样例 %s", name)
		}
	}
	if len(getMessages("limit=200").Items) < 14 {
		t.Fatal("API 列表缺少样例或测试邮件")
	}
	zh := getMessages("q=" + url.QueryEscape("纯文本测试"))
	en := getMessages("q=" + url.QueryEscape("SMail T-12 "+markers[0]))
	if len(zh.Items) != 1 || zh.Items[0].ID != mail["smail-plain@test.local"].ID || len(en.Items) != 1 {
		t.Fatal("中文或英文 FTS 结果错误")
	}
	t.Logf("列表包含 12 封样例及 2 封本次邮件；中文「纯文本测试」=%d，英文「SMail T-12 + 标记」=%d", len(zh.Items), len(en.Items))
	detail := func(name string) messageDetail {
		var m messageDetail
		id := mail["smail-"+name+"@test.local"].ID
		mustMail(t, json.Unmarshal(f.call(t, "GET", base+"/messages/"+id, "", true, 200).Body.Bytes(), &m))
		return m
	}
	htmlMail := detail("html")
	if htmlMail.HTML == nil || *htmlMail.HTML == "" {
		t.Fatal("HTML 正文缺失")
	}
	if malicious := detail("malicious"); malicious.HTML != nil && (strings.Contains(*malicious.HTML, "<script") || strings.Contains(*malicious.HTML, "onerror=") || strings.Contains(*malicious.HTML, "javascript:")) {
		t.Fatal("真实恶意样例未正确清洗")
	}
	cid := detail("cid")
	if cid.HTML == nil || cid.Flags.Seen != mail["smail-cid@test.local"].Flags.Seen {
		t.Fatal("CID 正文缺失或读取更改了 Seen")
	}
	signed := findInline(*cid.HTML)
	if signed == "" {
		t.Fatal("HTML 未生成 CID 签名 URL")
	}
	image := f.call(t, "GET", signed, "", false, 200)
	if !strings.HasPrefix(image.Header().Get("Content-Type"), "image/") || !strings.HasPrefix(image.Header().Get("Content-Disposition"), "inline;") {
		t.Fatal("签名 CID 图片未以内联图片返回")
	}
	m := detail("attachments")
	part := ""
	for _, att := range m.Attachments {
		if att.Filename == "sample.txt" {
			part = att.ID
		}
	}
	if part == "" {
		t.Fatal("未读取附件元数据")
	}
	attachment := f.call(t, "GET", mailview.AttachmentPath(m.ID, part)+"?inline=true", "", true, 200)
	if attachment.Body.String() != "fixture text\n" || !strings.HasPrefix(attachment.Header().Get("Content-Disposition"), "attachment;") {
		t.Fatal("附件没有正确解码或强制下载")
	}
	raw := f.call(t, "GET", base+"/messages/"+m.ID+"/raw", "", true, 200)
	if raw.Header().Get("Content-Type") != "message/rfc822" || !strings.Contains(raw.Body.String(), "Message-ID: <smail-attachments@test.local>") {
		t.Fatal("原文流式响应不正确")
	}
	thread := f.call(t, "GET", base+"/messages/"+mail["smail-thread-root@test.local"].ID+"/thread", "", true, 200)
	var others []messageSummary
	mustMail(t, json.Unmarshal(thread.Body.Bytes(), &others))
	if len(others) != 1 || others[0].ID != mail["smail-thread-reply@test.local"].ID {
		t.Fatal("会话串结果不正确")
	}
	t.Log("HTML/XSS、无 Cookie 的 CID、MIME 附件、EML 原文及同账户会话串通过")
	ids := []string{mail[markers[0]+"@test.local"].ID, mail[markers[1]+"@test.local"].ID}
	if ids[0] == "" || ids[1] == "" {
		t.Fatal("需要本次专属邮件，拒绝执行写返回")
	}
	f.call(t, "PATCH", base+"/messages/"+ids[0], `{"seen":true}`, true, 204)
	if !markerHasFlag(t, remote, "INBOX", markers[0], imap.FlagSeen) {
		t.Fatal("服务器没有收到 Seen 写回")
	}
	batch := func(action, target string, ids []string, wantFail int) {
		input, err := json.Marshal(map[string]any{"ids": ids, "action": action, "targetFolderId": target})
		mustMail(t, err)
		var result struct {
			Succeeded []string       `json:"succeeded"`
			Failed    []batchFailure `json:"failed"`
		}
		mustMail(t, json.Unmarshal(f.call(t, "POST", base+"/messages/batch", string(input), true, 200).Body.Bytes(), &result))
		if len(result.Failed) != wantFail || len(result.Succeeded) != len(ids)-wantFail {
			t.Fatalf("批量 %s 结果计数不符：%+v", action, result)
		}
	}
	batch("star", "", append(append([]string{}, ids...), "not-found"), 1)
	for _, marker := range markers {
		if !markerHasFlag(t, remote, "INBOX", marker, imap.FlagFlagged) {
			t.Fatal("服务器没有收到星标写回")
		}
	}
	batch("move", folderID(destPath), ids, 0)
	for _, marker := range markers {
		assertMarkerCount(t, remote, "INBOX", marker, 0)
		assertMarkerCount(t, remote, destPath, marker, 1)
	}
	readIDs := func(path string) []string {
		page := getMessages("folderId=" + url.QueryEscape(folderID(path)))
		var changed []string
		for _, item := range page.Items {
			for _, marker := range markers {
				if strings.Contains(item.Subject, marker) {
					changed = append(changed, item.ID)
				}
			}
		}
		if len(changed) != 2 {
			t.Fatal("目标文件夹没有两封专属测试邮件")
		}
		return changed
	}
	batch("delete", "", readIDs(destPath), 0)
	for _, marker := range markers {
		assertMarkerCount(t, remote, destPath, marker, 0)
		assertMarkerCount(t, remote, trashPath, marker, 1)
	}
	batch("delete", "", readIDs(trashPath), 0)
	for _, marker := range markers {
		assertMarkerCount(t, remote, trashPath, marker, 0)
	}
	t.Log("服务器确认 Seen、Flagged、两封批量移动、移入回收站及永久删除；不存在的 ID 单独失败")
	entries, err := os.ReadDir(root)
	mustMail(t, err)
	if len(entries) == 0 {
		t.Fatal("实际附件未入缓存")
	}
	f.call(t, "DELETE", base+"/accounts/"+a.ID, "", true, 204)
	entries, err = os.ReadDir(root)
	mustMail(t, err)
	if len(entries) != 0 {
		t.Fatal("删除账户未清除磁盘附件缓存")
	}
	f.call(t, "GET", signed, "", false, 404)
	_, err = remote.Select("INBOX", &imap.SelectOptions{ReadOnly: true}).Wait()
	mustMail(t, err)
	for _, name := range names {
		result, err := remote.UIDSearch(&imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: "Message-ID", Value: "<smail-" + name + "@test.local>"}}}, nil).Wait()
		mustMail(t, err)
		if len(result.AllUIDs()) != 1 {
			t.Fatalf("共享样例完整性检查失败：%s", name)
		}
	}
	t.Log("删除本地账户清理附件文件；共享邮局原 12 封样例保持完整")
}

func pollMail(t *testing.T, wait time.Duration, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(wait)
	for !fn() {
		if time.Now().After(deadline) {
			t.Fatal("等待同步超时")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func lookupMarker(c *imapclient.Client, marker string) ([]imap.UID, error) {
	result, err := c.UIDSearch(&imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: "Message-ID", Value: "<" + marker + "@test.local>"}}}, nil).Wait()
	if err != nil {
		return nil, err
	}
	return result.AllUIDs(), nil
}
func assertMarkerCount(t *testing.T, c *imapclient.Client, folder, marker string, count int) []imap.UID {
	t.Helper()
	_, err := c.Select(folder, &imap.SelectOptions{ReadOnly: true}).Wait()
	mustMail(t, err)
	uids, err := lookupMarker(c, marker)
	mustMail(t, err)
	if len(uids) != count {
		t.Fatalf("%s 中专属邮件数 %d，期望 %d", folder, len(uids), count)
	}
	return uids
}
func markerHasFlag(t *testing.T, c *imapclient.Client, folder, marker string, flag imap.Flag) bool {
	t.Helper()
	uids := assertMarkerCount(t, c, folder, marker, 1)
	messages, err := c.Fetch(imap.UIDSetNum(uids...), &imap.FetchOptions{Flags: true, UID: true}).Collect()
	mustMail(t, err)
	if len(messages) != 1 {
		return false
	}
	for _, actual := range messages[0].Flags {
		if strings.EqualFold(string(actual), string(flag)) {
			return true
		}
	}
	return false
}
func findInline(body string) string {
	tokens := html.NewTokenizer(strings.NewReader(body))
	for {
		kind := tokens.Next()
		if kind == html.ErrorToken {
			if !errors.Is(tokens.Err(), io.EOF) {
				return ""
			}
			break
		}
		if kind == html.StartTagToken || kind == html.SelfClosingTagToken {
			node := tokens.Token()
			if node.Data != "img" {
				continue
			}
			for _, a := range node.Attr {
				if a.Key == "src" && strings.HasPrefix(a.Val, "/api/v1/messages/") && strings.Contains(a.Val, "&sig=") {
					return a.Val
				}
			}
		}
	}
	return ""
}
