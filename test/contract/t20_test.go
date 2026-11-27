package contract

import (
	"bufio"
	"bytes"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const t20Token = "123456789:fake_telegram_token_t20_0123456"
const t20NextToken = "123456780:fake_telegram_token_t20_abcdefg"
const t20Chat int64 = 49281350

type t20Fake struct {
	mu      sync.Mutex
	next    int64
	calls   int
	updates []map[string]any
	sends   []t20Send
	answers map[string]string
}
type t20Button struct {
	Callback string                 `json:"callback_data"`
	Copy     *struct{ Text string } `json:"copy_text"`
	Web      *struct{ URL string }  `json:"web_app"`
}
type t20Send struct {
	ID     int64  `json:"-"`
	Chat   int64  `json:"chat_id"`
	Text   string `json:"text"`
	Mode   string `json:"parse_mode"`
	Markup struct {
		Rows [][]t20Button `json:"inline_keyboard"`
	} `json:"reply_markup"`
	Reply struct {
		ID int64 `json:"message_id"`
	} `json:"reply_parameters"`
}

func (f *t20Fake) add(key string, what any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.next++
	f.updates = append(f.updates, map[string]any{"update_id": f.next, key: what})
}
func (f *t20Fake) records() ([]t20Send, map[string]string, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	a := make(map[string]string, len(f.answers))
	for k, v := range f.answers {
		a[k] = v
	}
	return append([]t20Send(nil), f.sends...), a, f.calls
}
func t20LocalProxy(t *testing.T) (*t20Fake, string, string) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	cert := x509.Certificate{SerialNumber: big.NewInt(2020), Subject: pkix.Name{CommonName: "T20 本地假 Telegram"}, DNSNames: []string{"api.telegram.org"}, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, &cert, &cert, public, private)
	if err != nil {
		t.Fatal(err)
	}
	caFile := filepath.Join(t.TempDir(), "mock-ca.pem")
	if err = os.WriteFile(caFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0600); err != nil {
		t.Fatal(err)
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: private}}}
	fake := &t20Fake{next: 100, answers: make(map[string]string)}
	// 不转发 CONNECT：在测试进程内终止 TLS、模拟固定域名，完全不解析或访问 Telegram 公网。
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "CONNECT" || r.Host != "api.telegram.org:443" {
			t.Error("Bot API 访问了未知目标")
			w.WriteHeader(403)
			return
		}
		user, pass, ok := proxyBasicAuth(r.Header.Get("Proxy-Authorization"))
		if !ok || user != "mock-proxy" || pass != "t20-proxy-secret" {
			t.Error("代理未收到测试凭据")
			w.WriteHeader(407)
			return
		}
		conn, channel, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(12 * time.Second))
		_, _ = channel.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
		if channel.Flush() != nil {
			return
		}
		encrypted := tls.Server(conn, tlsConfig)
		defer encrypted.Close()
		req, err := http.ReadRequest(bufio.NewReader(encrypted))
		if err != nil {
			return
		}
		defer req.Body.Close()
		if req.Method != "POST" || !(strings.HasPrefix(req.URL.Path, "/bot"+t20Token+"/") || strings.HasPrefix(req.URL.Path, "/bot"+t20NextToken+"/")) {
			t.Error("请求未使用预期假 Token")
			return
		}
		method := req.URL.Path[strings.LastIndex(req.URL.Path, "/")+1:]
		var result any
		switch method {
		case "getMe":
			result = map[string]any{"id": 987654, "is_bot": true, "username": "t20_fake_bot"}
		case "getUpdates":
			var input struct {
				Offset  int64
				Timeout int
				Allowed []string `json:"allowed_updates"`
			}
			if json.NewDecoder(req.Body).Decode(&input) != nil || len(input.Allowed) != 2 || input.Allowed[0] != "message" || input.Allowed[1] != "callback_query" || input.Timeout < 20 {
				t.Error("长轮询参数不符")
			}
			fake.mu.Lock()
			updates := make([]map[string]any, 0)
			for _, e := range fake.updates {
				if e["update_id"].(int64) >= input.Offset {
					updates = append(updates, e)
				}
			}
			fake.mu.Unlock()
			if len(updates) == 0 {
				time.Sleep(90 * time.Millisecond)
			}
			result = updates
		case "sendMessage":
			var sent t20Send
			if json.NewDecoder(req.Body).Decode(&sent) != nil {
				t.Error("发送结构错误")
			}
			fake.mu.Lock()
			sent.ID = int64(len(fake.sends) + 500)
			fake.sends = append(fake.sends, sent)
			fake.mu.Unlock()
			result = map[string]any{"message_id": sent.ID}
		case "answerCallbackQuery":
			var in struct {
				ID   string `json:"callback_query_id"`
				Text string
			}
			_ = json.NewDecoder(req.Body).Decode(&in)
			fake.mu.Lock()
			fake.answers[in.ID] = in.Text
			fake.mu.Unlock()
			result = true
		default:
			t.Error("调用了未知 Bot API 方法")
			return
		}
		fake.mu.Lock()
		fake.calls++
		fake.mu.Unlock()
		payload, _ := json.Marshal(map[string]any{"ok": true, "result": result})
		resp := http.Response{StatusCode: 200, ProtoMajor: 1, ProtoMinor: 1, Header: http.Header{"Content-Type": {"application/json"}}, ContentLength: int64(len(payload)), Body: io.NopCloser(bytes.NewReader(payload)), Close: true}
		_ = resp.Write(encrypted)
	}))
	t.Cleanup(proxy.Close)
	addr, _ := url.Parse(proxy.URL)
	addr.User = url.UserPassword("mock-proxy", "t20-proxy-secret")
	return fake, addr.String(), caFile
}
func proxyBasicAuth(header string) (string, string, bool) {
	r := &http.Request{Header: http.Header{"Authorization": {header}}}
	return r.BasicAuth()
}
func t20ChatData(id int64, kind string) map[string]any {
	return map[string]any{"id": id, "type": kind, "first_name": "合成私聊"}
}
func t20User(id int64) map[string]any {
	return map[string]any{"id": id, "is_bot": false, "first_name": "测试"}
}
func t20Message(id int64, kind, text string) map[string]any {
	return map[string]any{"message_id": 123, "chat": t20ChatData(id, kind), "from": t20User(id), "text": text}
}
func t20Callback(id, reference string, chat, messageID int64) map[string]any {
	return map[string]any{"id": id, "from": t20User(chat), "data": reference, "message": map[string]any{"message_id": messageID, "chat": t20ChatData(chat, "private")}}
}
func t20InitData(at time.Time, id int64) string {
	q := url.Values{"auth_date": {strconv.FormatInt(at.Unix(), 10)}, "user": {`{"id":` + strconv.FormatInt(id, 10) + `,"first_name":"合成私聊"}`}, "query_id": {"t20-test-id"}}
	var fields []string
	for k := range q {
		fields = append(fields, k+"="+q.Get(k))
	}
	sort.Strings(fields)
	key := hmac.New(sha256.New, []byte("WebAppData"))
	_, _ = key.Write([]byte(t20Token))
	digest := hmac.New(sha256.New, key.Sum(nil))
	_, _ = digest.Write([]byte(strings.Join(fields, "\n")))
	q.Set("hash", hex.EncodeToString(digest.Sum(nil)))
	return q.Encode()
}
func t20Wait(t *testing.T, predicate func() bool, label string) {
	t.Helper()
	until := time.Now().Add(15 * time.Second)
	for time.Now().Before(until) {
		if predicate() {
			return
		}
		time.Sleep(180 * time.Millisecond)
	}
	t.Fatalf("等待%s超时", label)
}

func TestT20TelegramWebAppAndBot(t *testing.T) {
	sensitive = append(sensitive, t20Token, t20NextToken, "t20-proxy-secret")
	fake, proxy, ca := t20LocalProxy(t)
	a := startConfigured(t, true, "SMAIL_BASE_URL=https://smail.example.invalid", "SSL_CERT_FILE="+ca, "SMAIL_SYNC_INTERVAL=1s")
	s := a.setup(t)
	config := func() map[string]any {
		return decodeJSON[map[string]any](t, jsonCall(t, a, "GET", "/settings/telegram", "", s, false, 200))
	}
	obj := func(b []byte) map[string]any { return decodeJSON[map[string]any](t, b) }
	noSecret := func(b []byte) {
		t.Helper()
		for _, secret := range []string{t20Token, t20NextToken, "t20-proxy-secret", "mock-proxy"} {
			if bytes.Contains(b, []byte(secret)) {
				t.Error("响应或日志含 Bot 凭据")
			}
		}
	}
	if c := config(); c["enabled"] != false || c["botTokenSet"] != false || c["webAppAvailable"] != true {
		t.Fatal("默认开关或 HTTPS 能力错误")
	}
	if v := obj(jsonCall(t, a, "POST", "/settings/telegram/test", "", s, true, 200)); v["ok"] != false {
		t.Error("未设置 Token 的 getMe 不应成功")
	}
	errorCode := func(b []byte, want string) {
		t.Helper()
		if obj(b)["code"] != want {
			t.Errorf("期望错误码 %s", want)
		}
	}
	errorCode(jsonCall(t, a, "PUT", "/settings/telegram", `{"proxyUrl":"http://169.254.169.254"}`, s, true, 400), "telegram_blocked")
	b := jsonCall(t, a, "PUT", "/settings/telegram", bodyJSON(t, map[string]any{"enabled": true, "botToken": t20Token, "proxyUrl": proxy}), s, true, 200)
	noSecret(b)
	u, _ := url.Parse(proxy)
	if v := obj(b); v["proxyUrl"] != u.Host || v["botTokenSet"] != true {
		t.Error("代理状态未脱敏或 Token 状态错误")
	}
	v := obj(jsonCall(t, a, "POST", "/settings/telegram/test", "", s, true, 200))
	if v["ok"] != true || v["botUsername"] != "t20_fake_bot" {
		t.Fatal("无法连接本地假 Bot API")
	}
	type bind struct {
		Code, DeepLink string
		ExpiresAt      time.Time
	}
	binding := decodeJSON[bind](t, jsonCall(t, a, "POST", "/settings/telegram/bind-code", "", s, true, 200))
	sensitive = append(sensitive, binding.Code)
	if !strings.HasSuffix(binding.DeepLink, "?start="+binding.Code) || time.Until(binding.ExpiresAt) < 9*time.Minute {
		t.Fatal("绑定链接错误")
	}
	fake.add("message", t20Message(t20Chat, "group", "/start "+binding.Code))
	fake.add("callback_query", t20Callback("before-bound", "invalid", t20Chat, 123))
	t20Wait(t, func() bool { _, answers, _ := fake.records(); _, ok := answers["before-bound"]; return ok }, "未绑定回调应答")
	if config()["binding"] != nil {
		t.Fatal("群聊消耗了私聊绑定码")
	}
	fake.add("message", t20Message(t20Chat, "private", "/start "+binding.Code))
	t20Wait(t, func() bool {
		v, _ := config()["binding"].(map[string]any)
		return v["chatId"] == strconv.FormatInt(t20Chat, 10)
	}, "私聊绑定")
	fake.add("message", t20Message(t20Chat+1, "private", "/start "+binding.Code))
	fake.add("message", t20Message(t20Chat+1, "private", "/stop"))
	fake.add("callback_query", t20Callback("wrong-chat", "invalid", t20Chat+1, 123))
	t20Wait(t, func() bool { _, answers, _ := fake.records(); _, ok := answers["wrong-chat"]; return ok }, "非绑定 chat 回调应答")
	if config()["binding"].(map[string]any)["chatId"] != strconv.FormatInt(t20Chat, 10) {
		t.Fatal("复用绑定码或外部私聊影响了绑定")
	}

	// 用同一本地假 AI 覆盖 Bot 回调与 TMA，不能访问外网翻译引擎。
	summaryGate := make(chan struct{})
	var releaseSummary sync.Once
	fakeAI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Messages []struct{ Content string } }
		if json.NewDecoder(r.Body).Decode(&req) != nil || len(req.Messages) != 2 {
			w.WriteHeader(400)
			return
		}
		var answer any = map[string]any{"summary": "这是一封合成邮件。它用于校验接口。无需进一步处理。", "keyPoints": []string{"本地假服务"}}
		if strings.Contains(req.Messages[0].Content, "texts 数组") {
			var in struct{ Texts []string }
			_ = json.Unmarshal([]byte(req.Messages[1].Content), &in)
			for i := range in.Texts {
				in.Texts[i] = "译文 " + in.Texts[i]
			}
			answer = map[string]any{"translations": in.Texts}
		}
		if strings.Contains(req.Messages[0].Content, "概括邮件") {
			select {
			case <-summaryGate:
			case <-r.Context().Done():
				return
			}
		}
		raw, _ := json.Marshal(answer)
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": string(raw)}}}})
	}))
	defer func() { releaseSummary.Do(func() { close(summaryGate) }); fakeAI.Close() }()
	jsonCall(t, a, "PUT", "/settings/ai", bodyJSON(t, map[string]any{"enabled": true, "baseUrl": fakeAI.URL + "/v1", "model": "t20-local", "allowPrivateNetwork": true}), s, true, 200)
	jsonCall(t, a, "PUT", "/settings/translation", `{"enabledEngines":["ai"],"defaultEngine":"ai"}`, s, true, 200)
	syncAccount(t, a, s)
	marker := ownedMail(t, "send-xss")
	otpMark := ownedMail(t, "send-otp-zh")
	htmlMail := findMarker(t, a, s, marker)
	otpMail := findMarker(t, a, s, otpMark)
	var pushed t20Send
	t20Wait(t, func() bool {
		sent, _, _ := fake.records()
		foundOTP := false
		for _, row := range sent {
			if strings.Contains(row.Text, marker) {
				pushed = row
			}
			if strings.Contains(row.Text, otpMark) {
				for _, buttons := range row.Markup.Rows {
					for _, btn := range buttons {
						if btn.Copy != nil && btn.Copy.Text == "482913" {
							foundOTP = true
						}
					}
				}
			}
		}
		return pushed.ID != 0 && foundOTP
	}, "HTML 通知及验证码复制按钮")
	if pushed.Mode != "HTML" || pushed.Chat != t20Chat {
		t.Error("通知未发往已绑定私聊或模式错误")
	}
	callback := ""
	translationCallback := ""
	appLink := ""
	for _, row := range pushed.Markup.Rows {
		for _, btn := range row {
			if len(btn.Callback) > 64 {
				t.Error("callback_data 超出 Telegram 上限")
			}
			if strings.HasPrefix(btn.Callback, "t.") {
				translationCallback = btn.Callback
			}
			if strings.HasPrefix(btn.Callback, "s.") {
				callback = btn.Callback
			}
			if btn.Web != nil {
				appLink = btn.Web.URL
			}
		}
	}
	if callback == "" || translationCallback == "" || appLink != "https://smail.example.invalid/tma/mail/"+htmlMail.ID {
		t.Fatal("通知缺少 AI 或 TMA 按钮")
	}
	fake.add("callback_query", t20Callback("forged", callback[:len(callback)-2]+"!!", t20Chat, pushed.ID))
	fake.add("callback_query", t20Callback("sum", callback, t20Chat, pushed.ID))
	fake.add("callback_query", t20Callback("sum-again", callback, t20Chat, pushed.ID))
	t20Wait(t, func() bool {
		_, answers, _ := fake.records()
		return strings.Contains(answers["sum-again"], "已有请求")
	}, "同一邮件重复回调去重")
	releaseSummary.Do(func() { close(summaryGate) })

	t20Wait(t, func() bool {
		sent, answers, _ := fake.records()
		if !strings.Contains(answers["forged"], "无效") || answers["sum"] != "正在总结…" {
			return false
		}
		for _, msg := range sent {
			if msg.Reply.ID == pushed.ID && strings.Contains(msg.Text, "合成邮件") {
				return true
			}
		}
		return false
	}, "合法回调回复及伪造回调拒绝")

	fake.add("callback_query", t20Callback("translate", translationCallback, t20Chat, pushed.ID))
	t20Wait(t, func() bool {
		sent, answers, _ := fake.records()
		if answers["translate"] != "正在翻译…" {
			return false
		}
		for _, msg := range sent {
			if msg.Reply.ID == pushed.ID && strings.HasPrefix(msg.Text, "翻译：译文") && msg.Mode == "" {
				return true
			}
		}
		return false
	}, "纯文本回调译文")

	startURL := "/telegram/webapp/session"
	startBody := func(init, id string) string { return bodyJSON(t, map[string]string{"initData": init, "messageId": id}) }
	at := time.Now()
	for _, data := range []string{t20InitData(at.Add(-25*time.Hour), t20Chat), t20InitData(at, t20Chat+1), strings.Replace(t20InitData(at, t20Chat), "t20-test-id", "tampered", 1)} {
		errorCode(jsonCall(t, a, "POST", startURL, startBody(data, htmlMail.ID), nil, false, 403), "telegram_init_invalid")
	}
	b, resp := a.call(t, "POST", startURL, startBody(t20InitData(at, t20Chat), htmlMail.ID), "application/json", nil, false, nil, 200, false)
	ticket := decodeJSON[struct {
		Ticket    string
		ExpiresAt time.Time
	}](t, b)
	sensitive = append(sensitive, ticket.Ticket)
	if len(resp.Cookies()) != 0 || time.Until(ticket.ExpiresAt) > 15*time.Minute || time.Until(ticket.ExpiresAt) < 14*time.Minute {
		t.Error("TMA 票据时效错误或错误下发站点 Cookie")
	}
	query := "?ticket=" + url.QueryEscape(ticket.Ticket)
	endpoint := "/telegram/webapp/messages/" + htmlMail.ID
	errorCode(jsonCall(t, a, "GET", "/telegram/webapp/messages/"+otpMail.ID+query, "", nil, false, 403), "telegram_ticket_invalid")
	errorCode(jsonCall(t, a, "GET", endpoint+"?ticket=x"+ticket.Ticket, "", nil, false, 403), "telegram_ticket_invalid")
	jsonCall(t, a, "GET", "/messages/"+htmlMail.ID+query, "", nil, false, 401)
	jsonCall(t, a, "PUT", "/settings", `{"blockRemoteImages":false}`, s, true, 200)
	type rendered struct {
		HTML        string
		Attachments []struct{ DownloadURL, InlineURL string }
	}
	detail := decodeJSON[rendered](t, jsonCall(t, a, "GET", endpoint+query, "", nil, false, 200))
	if strings.Contains(detail.HTML, "/proxy/image") || strings.Contains(detail.HTML, "<script") || len(detail.Attachments) == 0 {
		t.Fatal("TMA 默认过滤或附件不正确")
	}
	if u, err := url.Parse(detail.Attachments[0].DownloadURL); err != nil || u.Query().Get("exp") != strconv.FormatInt(ticket.ExpiresAt.Unix(), 10) || u.Query().Get("inline") != "false" {
		t.Fatal("附件地址超出票据时效或签名参数错误")
	}
	jsonCall(t, a, "GET", detail.Attachments[0].DownloadURL[len("/api/v1"):], "", nil, false, 200)
	shown := decodeJSON[rendered](t, jsonCall(t, a, "GET", endpoint+query+"&allowRemoteImages=true", "", nil, false, 200))
	if !strings.Contains(shown.HTML, "/proxy/image") {
		t.Error("TMA 显式开启外部图片不符合主站语义")
	}
	if v := obj(jsonCall(t, a, "POST", endpoint+"/translate"+query, `{"targetLang":"fr"}`, nil, false, 200)); v["targetLang"] != "fr" {
		t.Error("TMA 翻译未使用主站服务")
	}
	if v := obj(jsonCall(t, a, "POST", endpoint+"/ai/summary"+query, `{}`, nil, false, 200)); v["cached"] != true {
		t.Error("Bot 回调与 TMA 未复用同一份主站 AI 缓存")
	}
	for _, path := range []string{"/", "/tma/mail/" + htmlMail.ID} {
		resp, err := a.client.Get(a.base + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if got := strings.Contains(resp.Header.Get("Content-Security-Policy"), "https://telegram.org/js/telegram-web-app.js"); got != (path != "/") {
			t.Error("Telegram 脚本 CSP 未隔离到 TMA 页面")
		}
	}
	fake.add("message", t20Message(t20Chat, "private", "/stop"))
	t20Wait(t, func() bool { return config()["binding"] == nil }, "/stop 解绑")
	errorCode(jsonCall(t, a, "GET", endpoint+query, "", nil, false, 403), "telegram_ticket_invalid")
	replacement := decodeJSON[bind](t, jsonCall(t, a, "POST", "/settings/telegram/bind-code", "", s, true, 200))
	sensitive = append(sensitive, replacement.Code)
	fake.add("message", t20Message(t20Chat, "private", "/start "+replacement.Code))
	t20Wait(t, func() bool { return config()["binding"] != nil }, "重新绑定")
	newTicket := decodeJSON[struct{ Ticket string }](t, jsonCall(t, a, "POST", startURL, startBody(t20InitData(time.Now(), t20Chat), htmlMail.ID), nil, false, 200)).Ticket
	query = "?ticket=" + url.QueryEscape(newTicket)

	b = jsonCall(t, a, "PUT", "/settings/telegram", bodyJSON(t, map[string]string{"botToken": t20NextToken}), s, true, 200)
	noSecret(b)
	if obj(b)["binding"] != nil {
		t.Error("换 Token 未撤销绑定")
	}
	errorCode(jsonCall(t, a, "GET", endpoint+query, "", nil, false, 403), "telegram_ticket_invalid")
	jsonCall(t, a, "DELETE", "/settings/telegram/binding", "", s, true, 204)
	noSecret([]byte(a.log.String()))
	if strings.Contains(a.log.String(), "482913") || strings.Contains(a.log.String(), binding.Code) {
		t.Error("日志包含验证码或绑定码")
	}
}
