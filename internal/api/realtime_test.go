package api

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"smail/internal/auth"
	"smail/internal/events"
	"smail/internal/push"
	"smail/internal/settings"
	"smail/internal/store"
	"smail/internal/store/sqlite"
	mailsync "smail/internal/sync"
)

func newRealtimeFixture(t *testing.T, db *sqlite.DB, dep composeTestParts, rt *RealtimeOptions, mail *MailOptions) *httpMailFixture {
	t.Helper()
	f := &httpMailFixture{Handler: New(fixtureAuth(t, db, dep.cipher, dep.key), dep.catalog, dep.logger,
		Options{Accounts: dep.accounts, Realtime: rt, Mail: mail, WebDir: t.TempDir()})}
	resp := f.call(t, "POST", "/api/v1/setup", fixtureSetup(`{"password":"realtime-fixture-admin"}`), false, 200)
	f.cookie = resp.Result().Cookies()[0]
	var session auth.Session
	mustMail(t, json.Unmarshal(resp.Body.Bytes(), &session))
	f.csrf = session.CSRFToken
	return f
}

type sseFrame struct{ event, id, data, comment string }

func readSSE(r *bufio.Reader) (sseFrame, error) {
	var frame sseFrame
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return frame, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			return frame, nil
		}
		key, value, _ := strings.Cut(line, ":")
		value = strings.TrimPrefix(value, " ")
		switch key {
		case "event":
			frame.event = value
		case "id":
			frame.id = value
		case "data":
			frame.data = value
		case "":
			frame.comment = value
		}
	}
}

func openSSE(t *testing.T, ctx context.Context, client *http.Client, base string, cookie *http.Cookie, last string) (*http.Response, *bufio.Reader) {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/v1/events", nil)
	mustMail(t, err)
	req.AddCookie(cookie)
	if last != "" {
		req.Header.Set("Last-Event-ID", last)
	}
	res, err := client.Do(req)
	mustMail(t, err)
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "text/event-stream" || res.Header.Get("Cache-Control") != "no-store" || res.Header.Get("X-Accel-Buffering") != "no" || res.Header.Get("X-Content-Type-Options") != "nosniff" || res.Header.Get("Referrer-Policy") != "no-referrer" {
		res.Body.Close()
		t.Fatal("SSE 响应状态或响应头不正确")
	}
	r := bufio.NewReader(res.Body)
	frame, err := readSSE(r)
	mustMail(t, err)
	if frame.comment != "connected" {
		res.Body.Close()
		t.Fatal("SSE 未即时刷新响应")
	}
	return res, r
}

func waitSSE(t *testing.T, r *bufio.Reader, name string, match func(sseFrame) bool) sseFrame {
	t.Helper()
	for {
		frame, err := readSSE(r)
		mustMail(t, err)
		if frame.event == name && (match == nil || match(frame)) {
			return frame
		}
	}
}

func TestSSEHeartbeatReplayAndLogout(t *testing.T) {
	db := testMailDB(t)
	dep := composeDependencies(t, db)
	bus := events.New()
	defer bus.Close()
	f := newRealtimeFixture(t, db, dep, &RealtimeOptions{Bus: bus, Heartbeat: 70 * time.Millisecond}, nil)
	f.call(t, "GET", "/api/v1/events", "", false, 401)
	httpServer := httptest.NewUnstartedServer(f)
	httpServer.Config.WriteTimeout = 40 * time.Millisecond
	httpServer.Start()
	defer httpServer.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res, reader := openSSE(t, ctx, httpServer.Client(), httpServer.URL, f.cookie, "")
	defer res.Body.Close()
	frame, err := readSSE(reader)
	mustMail(t, err)
	if frame.comment != "heartbeat" {
		t.Fatal("没有心跳，或受到服务器默认写超时截断")
	}
	n := events.NewNotifier(bus, db)
	n.Notify(ctx, mailsync.Event{Kind: mailsync.FlagsChanged, MessageID: "first", Flags: store.Flags{Seen: true}})
	first := waitSSE(t, reader, "message.updated", nil)
	n.Notify(ctx, mailsync.Event{Kind: mailsync.MessageRemoved, MessageID: "second"})
	second := waitSSE(t, reader, "message.deleted", nil)
	if first.id == "" || second.data != `{"id":"second"}` {
		t.Fatal("实时数据结构不正确")
	}
	next, replay := openSSE(t, ctx, httpServer.Client(), httpServer.URL, f.cookie, first.id)
	defer next.Body.Close()
	if got := waitSSE(t, replay, "message.deleted", nil); got.id != second.id {
		t.Fatal("重连没有重放所需事件")
	}
	stale, reset := openSSE(t, ctx, httpServer.Client(), httpServer.URL, f.cookie, "1")
	defer stale.Body.Close()
	if got := waitSSE(t, reset, "reset", nil); got.id != second.id {
		t.Fatal("过期游标未发送 reset")
	}
	f.call(t, "POST", "/api/v1/auth/logout", "", true, 204)
	for _, stream := range []*bufio.Reader{reader, replay, reset} {
		for {
			if _, err := readSSE(stream); err != nil {
				if err != io.EOF || ctx.Err() != nil {
					t.Fatalf("退出后没有正常关闭 SSE：%v", err)
				}
				break
			}
		}
	}
}

func TestValidatedPreferencesAndPushAPI(t *testing.T) {
	ctx := context.Background()
	db := testMailDB(t)
	dep := composeDependencies(t, db)
	var updates int
	prefs := settings.New(db, func(before, after settings.Values) {
		if before.SyncIntervalMinutes != after.SyncIntervalMinutes {
			updates++
		}
	})
	notifications, err := push.New(ctx, db, dep.cipher, "admin@test.local", dep.logger)
	mustMail(t, err)
	f := newRealtimeFixture(t, db, dep, &RealtimeOptions{Settings: prefs, Push: notifications}, nil)
	var defaults settings.Values
	mustMail(t, json.Unmarshal(f.call(t, "GET", "/api/v1/settings", "", true, 200).Body.Bytes(), &defaults))
	if defaults != settings.Defaults() {
		t.Fatal("默认设置与契约不符")
	}
	for _, body := range []string{`null`, `{"theme":"blue"}`, `{"language":"other"}`, `{"syncIntervalMinutes":0}`, `{"pageSize":201}`, `{"pageSize":1.5}`, `{"markReadOnOpen":null}`, `{"notifications":"false"}`, `{"blockRemoteImages":2}`, `{"unexpected":true}`, `{"listDensity":"dense"}`, `{"showSnippet":null}`, `{"otpExtraction":"false"}`, `{"otpInNotifications":0}`, `{"htmlDarkMode":"auto"}`, `{"htmlDarkMode":null}`} {
		f.call(t, "PUT", "/api/v1/settings", body, true, 400)
	}
	resp := f.call(t, "PUT", "/api/v1/settings", `{"pageSize":42,"syncIntervalMinutes":2,"notifications":false,"blockRemoteImages":false,"markReadOnOpen":false,"language":"en","theme":"dark"}`, true, 200)
	want := settings.Values{PageSize: 42, SyncIntervalMinutes: 2, Language: "en", Theme: "dark", ListDensity: "comfortable", ShowSnippet: true, OTPExtraction: true, OTPInNotifications: true, HTMLDarkMode: "smart"}
	var got settings.Values
	mustMail(t, json.Unmarshal(resp.Body.Bytes(), &got))
	if got != want || updates != 1 {
		t.Fatal("更新未应用或没有重算轮询")
	}
	f.call(t, "PUT", "/api/v1/settings", `{"pageSize":43}`, true, 200)
	persisted, err := prefs.Get(ctx)
	mustMail(t, err)
	if updates != 1 || persisted.PageSize != 43 || persisted.Notifications || persisted.SyncIntervalMinutes != 2 {
		t.Fatal("局部更新未持久化")
	}
	f.call(t, "PUT", "/api/v1/settings", `{"listDensity":"compact","showSnippet":false,"otpExtraction":false,"otpInNotifications":false,"htmlDarkMode":"original"}`, true, 200)
	persisted, err = prefs.Get(ctx)
	mustMail(t, err)
	if persisted.ListDensity != "compact" || persisted.ShowSnippet || persisted.OTPExtraction || persisted.OTPInNotifications || persisted.HTMLDarkMode != "original" {
		t.Fatal("阅读和验证码设置没有持久化")
	}

	var vapid map[string]string
	mustMail(t, json.Unmarshal(f.call(t, "GET", "/api/v1/push/vapid-key", "", true, 200).Body.Bytes(), &vapid))
	if len(vapid) != 1 || vapid["publicKey"] == "" {
		t.Fatal("VAPID 接口未仅返回公钥")
	}
	f.call(t, "POST", "/api/v1/push/subscriptions", `{"endpoint":"https://127.0.0.1/"}`, true, 400)
	f.call(t, "DELETE", "/api/v1/push/subscriptions", `{"endpoint":"https://test.invalid/push"}`, true, 204)
}

func TestSSEConnectionLimitHTTP(t *testing.T) {
	db := testMailDB(t)
	dep := composeDependencies(t, db)
	bus := events.New()
	defer bus.Close()
	f := newRealtimeFixture(t, db, dep, &RealtimeOptions{Bus: bus}, nil)
	h := httptest.NewServer(f)
	defer h.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var bodies []io.ReadCloser
	defer func() {
		for _, body := range bodies {
			body.Close()
		}
	}()
	var first *bufio.Reader
	for i := 0; i < 6; i++ {
		res, r := openSSE(t, ctx, h.Client(), h.URL, f.cookie, "")
		bodies = append(bodies, res.Body)
		if i == 0 {
			first = r
		}
	}
	if _, err := readSSE(first); err != io.EOF || ctx.Err() != nil {
		t.Fatalf("同会话第六条未关闭最早连接：%v", err)
	}
}

func sequence(t *testing.T, frame sseFrame) uint64 {
	t.Helper()
	id, err := strconv.ParseUint(frame.id, 10, 64)
	mustMail(t, err)
	return id
}

func TestReadingSettingsDefaultsForLegacyData(t *testing.T) {
	db := testMailDB(t)
	ctx := context.Background()
	mustMail(t, db.SetSetting(ctx, "appSettings", json.RawMessage(`{"theme":"dark","pageSize":83,"markReadOnOpen":false}`)))
	prefs, err := settings.Read(ctx, db)
	mustMail(t, err)
	if prefs.Theme != "dark" || prefs.PageSize != 83 || prefs.MarkReadOnOpen || prefs.ListDensity != "comfortable" || !prefs.ShowSnippet || !prefs.OTPExtraction || !prefs.OTPInNotifications {
		t.Fatal("旧设置升级丢失字段或默认值")
	}
}
