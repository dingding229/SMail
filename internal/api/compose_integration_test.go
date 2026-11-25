//go:build integration

package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	messagemail "github.com/emersion/go-message/mail"

	"smail/internal/compose"
	mailimap "smail/internal/mail/imap"
	"smail/internal/mail/transport"
	"smail/internal/mailview"
	"smail/internal/store"
	mailsync "smail/internal/sync"
)

func TestComposeIntegration(t *testing.T) {
	host := os.Getenv("SMAIL_MAIL_INTEGRATION_HOST")
	if host == "" {
		t.Skip("需要 smail-test-net 上的测试邮局")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
	t.Cleanup(cancel)
	var nonce [12]byte
	_, err := rand.Read(nonce[:])
	mustMail(t, err)
	tag := "SMail-T30-" + hex.EncodeToString(nonce[:])
	root, sentFolder, draftFolder := tag, tag+"/Sent", tag+"/Drafts"
	server := store.ServerConfig{Host: host, Port: 993, Security: "tls", SkipTLSVerify: true}
	remote := func(address string) *imapclient.Client {
		client, err := mailimap.Open(ctx, transport.Dialer{}, server, transport.Credentials{Username: address, Password: "testpass"}, mailimap.Options{})
		mustMail(t, err)
		if !client.Caps().Has(imap.CapUIDPlus) {
			t.Fatal("共享邮局测试必须支持 UIDPLUS")
		}
		t.Cleanup(func() { _ = client.Close() })
		return client
	}
	alice := remote("alice@test.local")
	bob := remote("bob@test.local")
	clients := []*imapclient.Client{alice, bob}
	t.Cleanup(func() {
		cleanComposeMail(t, clients, tag, root, sentFolder, draftFolder)
		for _, client := range clients {
			assertComposeSamples(t, client)
		}
		t.Log("仅清理本次邮件和专属文件夹；Alice 与 Bob 的 12 封共享样例分别保持完整")
	})
	for _, client := range clients {
		mustMail(t, client.Create(root, nil).Wait())
		mustMail(t, client.Create(sentFolder, nil).Wait())
		mustMail(t, client.Create(draftFolder, nil).Wait())
	}
	db := testMailDB(t)
	dep := composeDependencies(t, db)
	data := t.TempDir()
	cache, err := mailview.NewCache(filepath.Join(data, "attachments"), 2<<20)
	mustMail(t, err)
	uploads, err := compose.NewUploads(db, filepath.Join(data, "uploads"), 25<<20)
	mustMail(t, err)
	manager := mailsync.New(ctx, db, dep.accounts.OpenIMAP, mailsync.Config{Notifier: cache}, dep.logger)
	mustMail(t, manager.Start())
	dep.accounts.SetSyncControl(manager)
	t.Cleanup(func() {
		end, done := context.WithTimeout(context.Background(), 8*time.Second)
		defer done()
		if err := manager.Stop(end); err != nil {
			t.Error(err)
		}
	})
	service, err := compose.NewService(db, dep.accounts, manager, uploads, cache, compose.Options{SpoolDir: filepath.Join(data, "uploads")}, dep.logger)
	mustMail(t, err)
	f := newComposeFixture(t, db, dep, service, &MailOptions{Repo: db, Search: db, Sync: manager, Cache: cache, Signer: mailview.NewSigner(dep.key)})
	aID := createComposeAccount(t, f, "alice@test.local", "艾丽丝", host)
	bID := createComposeAccount(t, f, "bob@test.local", "鲍勃", host)
	upload := httpUpload(t, f, "会议资料.txt", "application/octet-stream", []byte("fixture attachment\n"), true, false, 201)
	if upload.ContentType != "text/plain" || upload.UploadID == "" {
		t.Fatal("上传 API 未保存测试文件")
	}
	send := func(in compose.Input) compose.SendResult {
		t.Helper()
		var result compose.SendResult
		mustMail(t, json.Unmarshal(f.call(t, "POST", "/api/v1/send", composeJSON(t, in), true, 202).Body.Bytes(), &result))
		if result.Warning != "" || !strings.HasSuffix(result.MessageID, "@test.local>") {
			t.Fatalf("发信结果异常：%+v", result)
		}
		return result
	}
	pixel, err := base64.StdEncoding.DecodeString("R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7")
	mustMail(t, err)
	image := httpUpload(t, f, "pixel.gif", "image/gif", pixel, true, false, 201)
	inline := []compose.InlineImage{{UploadID: image.UploadID, ContentID: "pixel@fixture.test"}}
	imageMail := send(compose.Input{AccountID: aID, To: []compose.Address{{Address: "bob@test.local"}}, Subject: "内联图片 " + tag,
		HTML: `<img src="cid:pixel@fixture.test">`, InlineImages: inline})
	imageUID := waitByMessageID(t, bob, "INBOX", imageMail.MessageID)
	imageMIME := parseComposeMIME(t, composeRemoteRaw(t, bob, imageUID))
	if imageMIME.inline["<pixel@fixture.test>"] != string(pixel) || !strings.Contains(imageMIME.html, "cid:pixel@fixture.test") {
		t.Fatal("Bob 未收到带 CID 的内联图片")
	}
	t.Log("SMTP 发送内联图片：收到 CID、inline MIME 部件及图片原字节")

	first := send(compose.Input{AccountID: aID, To: []compose.Address{{Address: "bob@test.local", Name: "鲍勃"}}, Subject: "中文会议 " + tag,
		HTML: `<p>会议通知 <a href="https://example.test/notice">详情</a></p><ul><li>第一项</li></ul>`, UploadIDs: []string{upload.UploadID}})
	uid := waitByMessageID(t, bob, "INBOX", first.MessageID)
	primaryRaw := composeRemoteRaw(t, bob, uid)
	inboxMail := parseComposeMIME(t, primaryRaw)
	if inboxMail.subject != "中文会议 "+tag || inboxMail.from != "艾丽丝" || !strings.Contains(inboxMail.text, "详情 (https://example.test/notice)") || !strings.Contains(inboxMail.text, "- 第一项") || inboxMail.files["会议资料.txt"] != "fixture attachment\n" || inboxMail.html == "" {
		t.Fatal("Bob 收到的中文头部、正文或附件不一致")
	}
	if inboxMail.id != strings.Trim(first.MessageID, "<>") || inboxMail.hasBCC {
		t.Fatal("Message-ID 不一致或泄露密送头")
	}
	folders, err := db.Folders(ctx, aID)
	mustMail(t, err)
	sentCopies := 0
	for _, folder := range folders {
		if folder.Role != store.RoleSent || !folder.Selectable {
			continue
		}
		_, err := alice.Select(folder.Path, &imap.SelectOptions{ReadOnly: true}).Wait()
		mustMail(t, err)
		copies, err := findComposeRemote(alice, first.MessageID)
		mustMail(t, err)
		sentCopies += len(copies)
		if len(copies) > 0 && !hasComposeFlag(t, alice, copies[0], imap.FlagSeen) {
			t.Fatal("Sent 归档未标记为已读")
		}
	}
	if sentCopies != 1 {
		t.Fatalf("Alice 的已发送归档应恰好一份，实际 %d", sentCopies)
	}
	t.Log("上传、Alice→Bob、中文 RFC 2047/2231、HTML/纯文本、附件字节及 Alice Sent 单份通过")
	stored := localComposeMessage(t, ctx, db, manager, bID, first.MessageID)
	answer := send(compose.Input{AccountID: bID, To: []compose.Address{{Address: "alice@test.local"}}, Subject: "回复：Re: 中文会议 " + tag,
		Text: composeString("确认收到"), Mode: "reply", InReplyToMessageID: stored.ID})
	answerUID := waitByMessageID(t, alice, "INBOX", answer.MessageID)
	reply := parseComposeMIME(t, composeRemoteRaw(t, alice, answerUID))
	if reply.subject != "Re: 中文会议 "+tag || len(reply.to) != 1 || reply.to[0] != "alice@test.local" || reply.inReplyTo != inboxMail.id || len(reply.refs) != 1 || reply.refs[0] != inboxMail.id {
		t.Fatal("回复收件人、前缀或引用头不正确")
	}
	_, err = bob.Select("INBOX", &imap.SelectOptions{ReadOnly: true}).Wait()
	mustMail(t, err)
	if !hasComposeFlag(t, bob, uid, imap.FlagAnswered) {
		t.Fatal("服务端未标记原邮件为 Answered")
	}
	t.Log("回复后 Bob 原邮件的 \\Answered、引用线程头及收件人通过")
	msgPath := "/api/v1/messages/" + stored.ID
	var original messageDetail
	mustMail(t, json.Unmarshal(f.call(t, "GET", msgPath, "", true, 200).Body.Bytes(), &original))
	if len(original.Attachments) != 1 {
		t.Fatal("原邮件附件未同步")
	}
	forward := send(compose.Input{AccountID: bID, To: []compose.Address{{Address: "alice@test.local"}}, Subject: "转发：中文会议 " + tag,
		Mode: "forward", InReplyToMessageID: stored.ID, Text: composeString("已转发"), ForwardAttachments: []compose.ForwardPart{{MessageID: stored.ID, AttachmentID: original.Attachments[0].ID}}})
	forwardUID := waitByMessageID(t, alice, "INBOX", forward.MessageID)
	forwarded := parseComposeMIME(t, composeRemoteRaw(t, alice, forwardUID))
	if forwarded.subject != "Fwd: 中文会议 "+tag || forwarded.files["会议资料.txt"] != "fixture attachment\n" {
		t.Fatal("转发前缀或 IMAP 附件字节不正确")
	}
	t.Log("转发从原邮件按需读取附件，主题和附件字节一致")
	draftRequest := compose.Input{AccountID: aID, To: []compose.Address{{Address: "bob@test.local"}}, BCC: []compose.Address{{Address: "blind@test.local"}},
		Subject: "草稿 " + tag, HTML: `<p>旧草稿</p><img src="cid:pixel@fixture.test">`, UploadIDs: []string{upload.UploadID}, InlineImages: inline}
	create := f.call(t, "POST", "/api/v1/drafts", composeJSON(t, draftRequest), true, 201)
	var old struct {
		ID string `json:"draftId"`
	}
	mustMail(t, json.Unmarshal(create.Body.Bytes(), &old))
	previous, err := db.Message(ctx, old.ID)
	mustMail(t, err)
	if !previous.Flags.Draft || !previous.Flags.Seen || len(previous.BCC) != 1 {
		t.Fatal("创建后本地未立即可见或草稿标记、密送元数据不正确")
	}
	folder, err := db.Folder(ctx, previous.FolderID)
	mustMail(t, err)
	oldUID := waitByMessageID(t, alice, folder.Path, "<"+previous.MessageIDHeader+">")
	if !hasComposeFlag(t, alice, oldUID, imap.FlagDraft) || !hasComposeFlag(t, alice, oldUID, imap.FlagSeen) {
		t.Fatal("远端草稿旗标不正确")
	}
	oldOnServer := parseComposeMIME(t, composeRemoteRaw(t, alice, oldUID))
	if oldOnServer.hasBCC || oldOnServer.files["会议资料.txt"] != "fixture attachment\n" {
		t.Fatal("远端草稿缺失附件或泄露密送")
	}
	var opened messageDetail
	mustMail(t, json.Unmarshal(f.call(t, "GET", "/api/v1/messages/"+old.ID, "", true, 200).Body.Bytes(), &opened))
	if opened.HTML == nil || len(opened.Attachments) != 2 {
		t.Fatal("打开草稿未返回正文与内联部件")
	}
	signedURL := ""
	for _, part := range opened.Attachments {
		if part.Inline && part.ContentID != nil && *part.ContentID == "pixel@fixture.test" {
			prefix := "/api/v1/messages/" + old.ID + "/attachments/" + part.ID + "?"
			if _, rest, ok := strings.Cut(*opened.HTML, prefix); ok {
				q, _, _ := strings.Cut(rest, `"`)
				signedURL = prefix + strings.ReplaceAll(q, "&amp;", "&")
			}
		}
	}
	if !strings.Contains(signedURL, "sig=") || !strings.Contains(signedURL, "exp=") {
		t.Fatal("草稿 HTML 未返回按 Content-ID 对应的签名图片 URL")
	}
	response := httptest.NewRecorder()
	f.ServeHTTP(response, httptest.NewRequest("GET", signedURL, nil))
	if response.Code != http.StatusOK || !bytes.Equal(response.Body.Bytes(), pixel) {
		t.Fatal("无 Cookie 的草稿签名图片无法读取原字节")
	}
	draftRequest.InlineImages = nil
	draftRequest.BCC = nil
	draftRequest.HTML = *opened.HTML + "<p>新版本</p>"

	var current struct {
		ID string `json:"draftId"`
	}
	mustMail(t, json.Unmarshal(f.call(t, "PUT", "/api/v1/drafts/"+old.ID, composeJSON(t, draftRequest), true, 200).Body.Bytes(), &current))
	if current.ID == old.ID || current.ID == "" {
		t.Fatal("更新草稿未返回新 ID")
	}
	newDraft, err := db.Message(ctx, current.ID)
	mustMail(t, err)
	newUID := waitByMessageID(t, alice, folder.Path, "<"+newDraft.MessageIDHeader+">")
	stillOld, err := findComposeRemote(alice, "<"+previous.MessageIDHeader+">")
	mustMail(t, err)
	if len(stillOld) != 0 {
		t.Fatal("更新后服务器仍有旧草稿")
	}
	newData := parseComposeMIME(t, composeRemoteRaw(t, alice, newUID))
	if !strings.Contains(newData.html, "新版本") || !strings.Contains(newData.html, "cid:pixel@fixture.test") || strings.Contains(newData.html, "/api/v1/") || newData.inline["<pixel@fixture.test>"] != string(pixel) || newData.files["会议资料.txt"] != "fixture attachment\n" {
		t.Fatal("草稿更新没有保留附件")
	}
	var detail messageDetail
	mustMail(t, json.Unmarshal(f.call(t, "GET", "/api/v1/messages/"+current.ID, "", true, 200).Body.Bytes(), &detail))
	if len(detail.Attachments) != 2 || len(detail.BCC) != 1 {
		t.Fatal("从本地打开草稿未恢复附件和 Bcc")
	}
	f.call(t, "DELETE", "/api/v1/drafts/"+current.ID, "", true, 204)
	_, err = alice.Select(folder.Path, &imap.SelectOptions{ReadOnly: true}).Wait()
	mustMail(t, err)
	remaining, err := findComposeRemote(alice, "<"+newDraft.MessageIDHeader+">")
	mustMail(t, err)
	if len(remaining) != 0 {
		t.Fatal("远端草稿未被永久删除")
	}
	f.call(t, "GET", "/api/v1/messages/"+current.ID, "", true, 404)
	t.Log("草稿 APPEND 带 Draft/Seen、立即可见、更新替换旧版、重开恢复附件及签名内联图片、删除通过")
}

func composeString(s string) *string { return &s }
func composeJSON(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	mustMail(t, err)
	return string(data)
}

func createComposeAccount(t *testing.T, f *httpMailFixture, address, name, host string) string {
	t.Helper()
	input := map[string]any{"email": address, "displayName": name, "authType": "password", "password": "testpass",
		"imap": store.ServerConfig{Host: host, Port: 993, Security: "tls", SkipTLSVerify: true}, "smtp": store.ServerConfig{Host: host, Port: 465, Security: "tls", SkipTLSVerify: true}}
	var result struct {
		ID string `json:"id"`
	}
	mustMail(t, json.Unmarshal(f.call(t, "POST", "/api/v1/accounts", composeJSON(t, input), true, 201).Body.Bytes(), &result))
	if result.ID == "" {
		t.Fatal("测试账户未保存")
	}
	return result.ID
}

func findComposeRemote(c *imapclient.Client, id string) ([]imap.UID, error) {
	data, err := c.UIDSearch(&imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: "Message-ID", Value: id}}}, nil).Wait()
	if err != nil {
		return nil, err
	}
	return data.AllUIDs(), nil
}
func waitByMessageID(t *testing.T, c *imapclient.Client, path, id string) imap.UID {
	t.Helper()
	_, err := c.Select(path, &imap.SelectOptions{ReadOnly: true}).Wait()
	mustMail(t, err)
	var uid imap.UID
	pollMail(t, 10*time.Second, func() bool {
		uids, err := findComposeRemote(c, id)
		mustMail(t, err)
		if len(uids) > 1 {
			t.Fatal("同一测试 Message-ID 出现重复邮件")
		}
		if len(uids) == 1 {
			uid = uids[0]
			return true
		}
		return false
	})
	return uid
}
func hasComposeFlag(t *testing.T, c *imapclient.Client, uid imap.UID, flag imap.Flag) bool {
	t.Helper()
	items, err := c.Fetch(imap.UIDSetNum(uid), &imap.FetchOptions{UID: true, Flags: true}).Collect()
	mustMail(t, err)
	if len(items) != 1 {
		return false
	}
	for _, actual := range items[0].Flags {
		if strings.EqualFold(string(actual), string(flag)) {
			return true
		}
	}
	return false
}
func composeRemoteRaw(t *testing.T, c *imapclient.Client, uid imap.UID) []byte {
	t.Helper()
	peek := &imap.FetchItemBodySection{Peek: true}
	items, err := c.Fetch(imap.UIDSetNum(uid), &imap.FetchOptions{UID: true, BodySection: []*imap.FetchItemBodySection{peek}}).Collect()
	mustMail(t, err)
	if len(items) != 1 {
		t.Fatal("没有取得本次邮件原文")
	}
	return items[0].FindBodySection(peek)
}
func localComposeMessage(t *testing.T, ctx context.Context, db store.MessageRepository, m *mailsync.Manager, account, id string) store.Message {
	t.Helper()
	var result store.Message
	m.Request(account)
	pollMail(t, 10*time.Second, func() bool {
		page, err := db.Messages(ctx, store.MessageFilter{AccountID: account, Role: store.RoleInbox, Limit: 200, SummaryOnly: true})
		mustMail(t, err)
		for _, item := range page.Items {
			if item.MessageIDHeader == strings.Trim(id, "<>") {
				result = item
				return true
			}
		}
		return false
	})
	return result
}

type composeMIME struct {
	subject, from, id, inReplyTo, text, html string
	to, refs                                 []string
	files, inline                            map[string]string
	hasBCC                                   bool
}

func parseComposeMIME(t *testing.T, raw []byte) composeMIME {
	t.Helper()
	r, err := messagemail.CreateReader(bytes.NewReader(raw))
	mustMail(t, err)
	defer r.Close()
	m := composeMIME{files: make(map[string]string), inline: make(map[string]string), hasBCC: r.Header.Has("Bcc")}
	m.subject, err = r.Header.Subject()
	mustMail(t, err)
	m.id, err = r.Header.MessageID()
	mustMail(t, err)
	from, err := r.Header.AddressList("From")
	mustMail(t, err)
	if len(from) == 1 {
		m.from = from[0].Name
	}
	to, err := r.Header.AddressList("To")
	mustMail(t, err)
	for _, a := range to {
		m.to = append(m.to, a.Address)
	}
	if r.Header.Has("References") {
		m.refs, err = r.Header.MsgIDList("References")
		mustMail(t, err)
	}
	if r.Header.Has("In-Reply-To") {
		refs, err := r.Header.MsgIDList("In-Reply-To")
		mustMail(t, err)
		if len(refs) == 1 {
			m.inReplyTo = refs[0]
		}
	}
	for {
		part, err := r.NextPart()
		if err == io.EOF {
			break
		}
		mustMail(t, err)
		data, err := io.ReadAll(part.Body)
		mustMail(t, err)
		switch h := part.Header.(type) {
		case *messagemail.AttachmentHeader:
			name, err := h.Filename()
			mustMail(t, err)
			m.files[name] = string(data)
		case *messagemail.InlineHeader:
			kind, _, err := h.ContentType()
			mustMail(t, err)
			if kind == "text/plain" {
				m.text = string(data)
			} else if kind == "text/html" {
				m.html = string(data)
			} else if cid := h.Get("Content-ID"); cid != "" {
				m.inline[cid] = string(data)
			}
		}
	}
	return m
}

func cleanComposeMail(t *testing.T, clients []*imapclient.Client, tag string, owned ...string) {
	t.Helper()
	for _, c := range clients {
		folders, err := c.List("", "*", nil).Collect()
		if err != nil {
			t.Error("列出共享文件夹用于清理失败")
			continue
		}
		for _, f := range folders {
			if _, err := c.Select(f.Mailbox, nil).Wait(); err != nil {
				continue
			}
			found, err := c.UIDSearch(&imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: "Subject", Value: tag}}}, nil).Wait()
			if err != nil {
				t.Error("查找专属测试邮件以清理失败")
				continue
			}
			if uids := found.AllUIDs(); len(uids) > 0 {
				set := imap.UIDSetNum(uids...)
				if err := c.Store(set, &imap.StoreFlags{Op: imap.StoreFlagsAdd, Silent: true, Flags: []imap.Flag{imap.FlagDeleted}}, nil).Close(); err != nil {
					t.Error(err)
					continue
				}
				if err := c.UIDExpunge(set).Close(); err != nil {
					t.Error(err)
				}
			}
		}
		_, _ = c.Select("INBOX", &imap.SelectOptions{ReadOnly: true}).Wait()
		for i := len(owned) - 1; i >= 0; i-- {
			_ = c.Delete(owned[i]).Wait()
		}
	}
}

func assertComposeSamples(t *testing.T, c *imapclient.Client) {
	t.Helper()
	_, err := c.Select("INBOX", &imap.SelectOptions{ReadOnly: true}).Wait()
	mustMail(t, err)
	for _, name := range []string{"attachments", "big5", "cid", "gb2312", "gbk", "html", "long", "malicious", "plain", "thread-reply", "thread-root", "unsubscribe"} {
		uids, err := findComposeRemote(c, "<smail-"+name+"@test.local>")
		mustMail(t, err)
		if len(uids) != 1 {
			t.Fatalf("共享样例不完整：%s", name)
		}
	}
}
