package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"smail/internal/account"
	"smail/internal/auth"
	"smail/internal/crypto"
	"smail/internal/mail/transport"
	"smail/internal/mailview"
	"smail/internal/store"
	"smail/internal/store/sqlite"
)

func mustMail(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

type httpMailFixture struct {
	http.Handler
	cookie *http.Cookie
	csrf   string
	signer *mailview.Signer
}

func testMailDB(t *testing.T) *sqlite.DB {
	t.Helper()
	db, err := sqlite.New(context.Background(), filepath.Join(t.TempDir(), "mail.sqlite"))
	mustMail(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func newMailFixture(t *testing.T, db *sqlite.DB, sync MailSync, cache *mailview.Cache) *httpMailFixture {
	t.Helper()
	key := [32]byte{7}
	cipher, err := crypto.New(key)
	mustMail(t, err)
	providers, err := account.LoadProviders()
	mustMail(t, err)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	signer := mailview.NewSigner(key)
	accounts := account.NewService(db, cipher, providers, transport.Dialer{}, Version, logger)
	if control, ok := sync.(account.SyncControl); ok {
		accounts.SetSyncControl(control)
	}
	f := &httpMailFixture{Handler: New(fixtureAuth(t, db, cipher, key), providers, logger, Options{Accounts: accounts, WebDir: t.TempDir(),
		Mail: &MailOptions{Repo: db, Search: db, Sync: sync, Signer: signer, Cache: cache}}), signer: signer}
	resp := f.call(t, "POST", "/api/v1/setup", fixtureSetup(`{"password":"test-admin-2026"}`), false, 200)
	f.cookie = resp.Result().Cookies()[0]
	var session auth.Session
	mustMail(t, json.Unmarshal(resp.Body.Bytes(), &session))
	f.csrf = session.CSRFToken
	return f
}

func (f *httpMailFixture) call(t *testing.T, method, path, body string, auth bool, expected int) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if auth {
		request.AddCookie(f.cookie)
		request.Header.Set("X-CSRF-Token", f.csrf)
	}
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response := httptest.NewRecorder()
	f.ServeHTTP(response, request)
	if response.Code != expected {
		t.Fatalf("%s %s 返回 %d，期望 %d：%s", method, strings.SplitN(path, "?", 2)[0], response.Code, expected, response.Body.String())
	}
	return response
}

func TestUnifiedViewFiltersAndStableCursor(t *testing.T) {
	ctx := context.Background()
	db := testMailDB(t)
	f := newMailFixture(t, db, nil, nil)
	for _, a := range []store.Account{{ID: "a", Enabled: true}, {ID: "b", Enabled: true}, {ID: "disabled"}} {
		mustMail(t, db.SaveAccount(ctx, a))
	}
	for _, folder := range []store.Folder{
		{ID: "a-in", AccountID: "a", Path: "INBOX", Role: store.RoleInbox, Delimiter: "/", TotalCount: 2, UnreadCount: 1},
		{ID: "b-in", AccountID: "b", Path: "INBOX", Role: store.RoleInbox, Delimiter: "/"},
		{ID: "a-out", AccountID: "a", Path: "INBOX/Sent", Role: store.RoleSent, Delimiter: "/"},
		{ID: "off", AccountID: "disabled", Path: "INBOX", Role: store.RoleInbox},
	} {
		mustMail(t, db.SaveFolder(ctx, folder))
	}
	date := time.Unix(1234567890, 0).UTC()
	save := func(id, a, folder string, uid int, offset int, seen, star, att bool) {
		mustMail(t, db.SaveMessage(ctx, store.Message{ID: id, AccountID: a, FolderID: folder, ThreadID: "thread", UIDValidity: 1, UID: uint32(uid), Date: date.Add(time.Duration(offset) * time.Second),
			Subject: "项目进度 quarterly", Flags: store.Flags{Seen: seen, Flagged: star}, HasAttachments: att}))
	}
	save("c", "a", "a-in", 1, 0, false, false, true)
	save("b", "b", "b-in", 1, 0, true, true, true)
	save("a", "a", "a-in", 2, 0, false, true, false)
	save("sent", "a", "a-out", 1, 2, false, true, true)
	save("disabled", "disabled", "off", 1, 3, false, true, true)
	get := func(query string, want string) messagePageResponse {
		t.Helper()
		r := f.call(t, "GET", "/api/v1/messages?"+query, "", true, 200)
		var result messagePageResponse
		mustMail(t, json.Unmarshal(r.Body.Bytes(), &result))
		var ids []string
		for _, m := range result.Items {
			ids = append(ids, m.ID)
		}
		if strings.Join(ids, ",") != want {
			t.Fatalf("查询 %s：得到 %v，期望 %s", query, ids, want)
		}
		return result
	}
	get("", "c,b,a")
	get("role=starred", "sent,b,a")
	get("role=starred&starred=false", "")
	get("role=all", "sent,c,b,a")
	get("role=all&q="+url.QueryEscape("进度 quarterly")+"&hasAttachments=true&unread=true&starred=false", "c")
	get("accountId=a&folderId=a-out", "sent")
	get("accountId=disabled", "disabled")
	page := get("limit=1", "c")
	if page.NextCursor == nil {
		t.Fatal("缺少续页游标")
	}
	save("newer", "a", "a-in", 3, 5, false, false, false)
	save("older-insert", "a", "a-in", 4, -2, false, false, false)
	page = get("limit=1&cursor="+url.QueryEscape(*page.NextCursor), "b")
	if page.NextCursor == nil {
		t.Fatal("缺少续页游标")
	}
	last := get("limit=1&cursor="+url.QueryEscape(*page.NextCursor), "a")
	if last.NextCursor != nil {
		t.Fatal("新插入的旧日期邮件不应混入当前遍历")
	}
	get("", "newer,c,b,a,older-insert")
	f.call(t, "GET", "/api/v1/messages?limit=201", "", true, 400)
	f.call(t, "GET", "/api/v1/messages?cursor=invalid", "", true, 400)
	f.call(t, "GET", "/api/v1/messages?unread=maybe", "", true, 400)
	response := f.call(t, "GET", "/api/v1/folders?accountId=a", "", true, 200)
	var folders []folderResponse
	mustMail(t, json.Unmarshal(response.Body.Bytes(), &folders))
	if len(folders) != 2 || folders[0].UnreadCount != 1 || folders[0].TotalCount != 2 || folders[1].ParentID == nil || *folders[1].ParentID != "a-in" {
		t.Fatal("文件夹计数或父级关系错误")
	}
	response = f.call(t, "GET", "/api/v1/messages/c/thread", "", true, 200)
	var thread []messageSummary
	mustMail(t, json.Unmarshal(response.Body.Bytes(), &thread))
	for _, item := range thread {
		if item.AccountID != "a" || item.ID == "c" {
			t.Fatal("会话串跨账户或包含原邮件")
		}
	}
}

type fixtureDownload struct {
	MailSync
	calls   int
	payload string
}

func (f *fixtureDownload) StreamAttachment(_ context.Context, _, _ string, dst io.Writer) error {
	f.calls++
	_, err := io.WriteString(dst, f.payload)
	return err
}

func TestSignedAttachmentWorksWithoutSession(t *testing.T) {
	ctx := context.Background()
	db := testMailDB(t)
	mustMail(t, db.SaveAccount(ctx, store.Account{ID: "a", Enabled: true}))
	mustMail(t, db.SaveFolder(ctx, store.Folder{ID: "in", AccountID: "a", Path: "INBOX", Role: store.RoleInbox}))
	mustMail(t, db.SaveMessage(ctx, store.Message{ID: "m", AccountID: "a", FolderID: "in", UID: 1, UIDValidity: 1, Date: time.Now(), BodyFetched: true,
		HTML: `<img src="cid:fixture"><img src="http://127.0.0.1/private">`}))
	mustMail(t, db.SaveAttachment(ctx, store.Attachment{ID: "png", MessageID: "m", Filename: "示例.png", ContentType: "image/png", ContentID: "fixture"}))
	cache, err := mailview.NewCache(t.TempDir(), 1<<20)
	mustMail(t, err)
	backend := &fixtureDownload{payload: "\x89PNG\r\n\x1a\nfixture"}
	f := newMailFixture(t, db, backend, cache)
	unsigned := mailview.AttachmentPath("m", "png") + "?inline=true"
	f.call(t, "GET", unsigned, "", false, 401)
	signed := f.signer.Attachment("m", "png", time.Now())
	response := f.call(t, "GET", signed, "", false, 200)
	if response.Body.String() != backend.payload || response.Header().Get("X-Content-Type-Options") != "nosniff" || response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("Content-Security-Policy") != "sandbox; default-src 'none'" || response.Header().Get("Cross-Origin-Resource-Policy") != "cross-origin" || !strings.HasPrefix(response.Header().Get("Content-Disposition"), "inline;") || !strings.Contains(response.Header().Get("Content-Disposition"), "filename*=UTF-8''%E7%A4%BA%E4%BE%8B.png") {
		t.Fatal("附件响应的内容、文件名或安全头不正确")
	}
	f.call(t, "GET", unsigned, "", true, 200)
	if backend.calls != 1 {
		t.Fatal("没有命中附件缓存")
	}
	f.call(t, "GET", strings.Replace(signed, "inline=true", "inline=false", 1), "", true, 403)
	f.call(t, "GET", f.signer.Attachment("m", "png", time.Now().Add(-mailview.Lifetime-time.Second)), "", false, 403)
	f.call(t, "GET", mailview.ProxyPath+"?url=https://fixture.test/image.png", "", true, 403)
	f.call(t, "GET", f.signer.Proxy("http://169.254.169.254/metadata", time.Now()), "", false, 403)
	response = f.call(t, "GET", "/api/v1/messages/m", "", true, 200)
	var m messageDetail
	mustMail(t, json.Unmarshal(response.Body.Bytes(), &m))
	if m.Flags.Seen || m.HTML == nil || !m.HasRemoteImages || !strings.Contains(*m.HTML, fmt.Sprintf("%s?exp=", mailview.AttachmentPath("m", "png"))) {
		t.Fatal("正文未返回可访问的签名图片，或意外改为已读")
	}
}
