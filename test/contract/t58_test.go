package contract

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func cleanupComposeMarker(t *testing.T, marker string) {
	t.Helper()
	cmd := exec.Command("python3", "/src/test/contract/mail_counts.py", marker)
	if b, e := cmd.CombinedOutput(); e != nil {
		t.Errorf("定向清理发信测试失败: %s", b)
	}
}
func TestOAuthClientConfig(t *testing.T) {
	a := start(t)
	s := a.setup(t)
	jsonCall(t, a, "GET", "/oauth/clients", "", nil, false, 401)
	jsonCall(t, a, "GET", "/oauth/clients", "", s, false, 200)
	call := func(method, path, body string, status int) []byte {
		return jsonCall(t, a, method, path, body, s, method != "GET", status)
	}
	config := func() bool {
		var c map[string]bool
		json.Unmarshal(call("GET", "/oauth/config", "", 200), &c)
		return c["gmail"]
	}
	if config() {
		t.Error("初始 Gmail OAuth 不应配置")
	}
	call("PUT", "/oauth/clients/gmail", `{"clientId":"example-client"}`, 400)
	b := call("PUT", "/oauth/clients/gmail", `{"clientId":"example-client","clientSecret":"t58-secret-value-unique"}`, 200)
	var v struct {
		HasSecret bool   `json:"hasSecret"`
		Source    string `json:"source"`
	}
	if json.Unmarshal(b, &v) != nil || !v.HasSecret || v.Source != "settings" || !config() {
		t.Error("保存 OAuth 配置未生效")
	}
	b = call("PUT", "/oauth/clients/gmail", `{"clientId":"example-client-2","clientSecret":""}`, 200)
	json.Unmarshal(b, &v)
	if !v.HasSecret || !config() {
		t.Error("空 Secret 未保留原值")
	}
	call("PUT", "/oauth/clients/outlook", `{"clientId":"example-outlook","clientSecret":"t58-secret-value-unique","tenant":"bad tenant"}`, 400)
	a.call(t, "PUT", "/oauth/clients/gmail", `{"clientId":"example-client"}`, "application/json", s, true, map[string]string{"Sec-Fetch-Site": "cross-site"}, 403, false)
	call("DELETE", "/oauth/clients/gmail", "", 204)
	if config() {
		t.Error("删除后 Gmail OAuth 仍配置")
	}
	e := startConfigured(t, true, "SMAIL_GMAIL_CLIENT_ID=t58-env-id", "SMAIL_GMAIL_CLIENT_SECRET=t58-env-secret-value-unique")
	es := e.setup(t)
	clients := decodeJSON[[]struct {
		Provider, Source string
		HasSecret        bool
	}](t, jsonCall(t, e, "GET", "/oauth/clients", "", es, false, 200))
	envFound := false
	for _, c := range clients {
		if c.Provider == "gmail" && c.Source == "env" && c.HasSecret {
			envFound = true
		}
	}
	if !envFound {
		t.Error("缺少环境变量只读配置")
	}
	jsonCall(t, e, "PUT", "/oauth/clients/gmail", `{"clientId":"example-client","clientSecret":"t58-secret-value-unique"}`, es, true, 409)
	jsonCall(t, e, "DELETE", "/oauth/clients/gmail", "", es, true, 409)
}

type otpValue struct {
	Code       string  `json:"code"`
	ExpiresAt  string  `json:"expiresAt"`
	Confidence float64 `json:"confidence"`
}
type otpSummary struct {
	ID      string    `json:"id"`
	Subject string    `json:"subject"`
	Snippet string    `json:"snippet"`
	OTP     *otpValue `json:"otp"`
}

func checkOTP(t *testing.T, v *otpValue, code string) {
	t.Helper()
	if code == "" {
		if v != nil {
			t.Error("非验证码邮件含 otp")
		}
		return
	}
	if v == nil {
		t.Errorf("缺少验证码 %s", code)
		return
	}
	if v.Code != code {
		t.Errorf("验证码=%s 期望=%s", v.Code, code)
	}
	if len(v.Code) < 4 || len(v.Code) > 10 {
		t.Error("验证码长度违反契约")
	}
	if v.Confidence < .56 || v.Confidence > 1 {
		t.Error("验证码置信度超出范围")
	}
	if _, e := time.Parse(time.RFC3339, v.ExpiresAt); e != nil {
		t.Error("验证码过期时间格式错误")
	}
}
func TestSettingsAndOTP(t *testing.T) {
	a := start(t)
	s := a.setup(t)
	settings := decodeJSON[map[string]any](t, jsonCall(t, a, "GET", "/settings", "", s, false, 200))
	for k, want := range map[string]any{"listDensity": "comfortable", "showSnippet": true, "otpExtraction": true, "otpInNotifications": true} {
		if settings[k] != want {
			t.Errorf("设置默认值 %s=%v，期望 %v", k, settings[k], want)
		}
	}
	// 无效枚举为预期拒绝的请求，但错误响应依然必须由原契约声明。
	t.Run("非法设置枚举", func(t *testing.T) {
		a.call(t, "PUT", "/settings", `{"listDensity":"invalid"}`, "application/json", s, true, nil, 400, true)
	})
	syncAccount(t, a, s)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", a.base+"/api/v1/events", nil)
	req.AddCookie(s.cookie)
	if ok, issues := validate.ValidateHttpRequest(req); !ok {
		t.Errorf("SSE 请求契约: %v", issues)
	}
	resp, err := a.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatal("SSE 响应错误")
	}
	lines := make(chan string, 256)
	go func() {
		defer close(lines)
		scan := bufio.NewScanner(resp.Body)
		for scan.Scan() {
			select {
			case lines <- scan.Text():
			case <-ctx.Done():
				return
			}
		}
	}()
	types := []string{"send-otp-zh", "send-otp-en", "send-order"}
	codes := []string{"482913", "G-123456", ""}
	markers := make([]string, 0, 3)
	// 每封分开至少一秒，以便区分 IMAP INTERNALDATE。
	for i, kind := range types {
		if i > 0 {
			time.Sleep(1100 * time.Millisecond)
		}
		markers = append(markers, ownedMail(t, kind))
	}
	found := map[string]otpSummary{}
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		p := decodeJSON[struct {
			Items []otpSummary `json:"items"`
		}](t, jsonCall(t, a, "GET", "/messages?role=inbox&limit=200", "", s, false, 200))
		for _, m := range p.Items {
			for _, marker := range markers {
				if strings.Contains(m.Subject, marker) {
					found[marker] = m
				}
			}
		}
		ready := len(found) == 3
		for i, marker := range markers {
			m, ok := found[marker]
			if !ok || m.Snippet == "" || (codes[i] != "" && (m.OTP == nil || m.OTP.Code != codes[i])) {
				ready = false
			}
		}
		if ready {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	if len(found) != 3 {
		t.Fatalf("预取未返回三封邮件: %d", len(found))
	}
	for i, marker := range markers {
		m := found[marker]
		if m.Snippet == "" {
			t.Errorf("%s 摘要为空", marker)
		}
		checkOTP(t, m.OTP, codes[i])
		expectMail(t, marker, "INBOX", "unseen")
	}
	latest := decodeJSON[struct {
		MessageID string    `json:"messageId"`
		OTP       *otpValue `json:"otp"`
	}](t, jsonCall(t, a, "GET", "/messages/otp/latest", "", s, false, 200))
	if latest.MessageID != found[markers[1]].ID {
		t.Error("最新验证码不是最后一封验证码邮件")
	}
	checkOTP(t, latest.OTP, codes[1])
	// 读取之前建立的 SSE 流，验证每封预取事件，OTP 依据与列表相同的 Otp schema。
	pending := map[string]int{}
	for i, m := range markers {
		pending[found[m].ID] = i
	}
	event := ""
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
loop:
	for len(pending) > 0 {
		select {
		case line, ok := <-lines:
			if !ok {
				break loop
			}
			if strings.HasPrefix(line, "event:") {
				event = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			}
			if event == "message.updated" && strings.HasPrefix(line, "data:") {
				var v struct {
					ID      string          `json:"id"`
					Snippet *string         `json:"snippet"`
					OTP     json.RawMessage `json:"otp"`
				}
				if json.Unmarshal([]byte(strings.TrimSpace(strings.TrimPrefix(line, "data:"))), &v) != nil {
					t.Error("SSE JSON 错误")
					continue
				}
				if i, ok := pending[v.ID]; ok && v.Snippet != nil {
					if *v.Snippet == "" {
						t.Error("SSE 摘要为空")
					}
					if len(v.OTP) == 0 {
						t.Error("SSE 缺少 otp")
					} else {
						var value *otpValue
						if json.Unmarshal(v.OTP, &value) != nil {
							t.Error("SSE otp 类型错误")
						} else {
							checkOTP(t, value, codes[i])
						}
					}
					delete(pending, v.ID)
				}
			}
		case <-timer.C:
			break loop
		}
	}
	if len(pending) > 0 {
		t.Errorf("SSE 缺少 %d 个摘要更新", len(pending))
	}
	jsonCall(t, a, "PUT", "/settings", `{"otpExtraction":false}`, s, true, 200)
	jsonCall(t, a, "GET", "/messages/otp/latest", "", s, false, 204)
	p := decodeJSON[struct {
		Items []otpSummary `json:"items"`
	}](t, jsonCall(t, a, "GET", "/messages?role=inbox&limit=200", "", s, false, 200))
	for _, m := range p.Items {
		if m.OTP != nil {
			t.Error("关闭提取后列表仍有 OTP")
		}
	}
	jsonCall(t, a, "PUT", "/settings", `{"otpExtraction":true}`, s, true, 200)
	latest = decodeJSON[struct {
		MessageID string    `json:"messageId"`
		OTP       *otpValue `json:"otp"`
	}](t, jsonCall(t, a, "GET", "/messages/otp/latest", "", s, false, 200))
	if latest.MessageID != found[markers[1]].ID {
		t.Error("恢复提取后最新邮件不符")
	}
	checkOTP(t, latest.OTP, codes[1])
	p = decodeJSON[struct {
		Items []otpSummary `json:"items"`
	}](t, jsonCall(t, a, "GET", "/messages?role=inbox&limit=200", "", s, false, 200))
	restored := map[string]bool{}
	for _, m := range p.Items {
		for i, marker := range markers {
			if m.ID == found[marker].ID {
				checkOTP(t, m.OTP, codes[i])
				restored[marker] = true
			}
		}
	}
	if len(restored) != 3 {
		t.Error("重新开启后列表缺少测试邮件")
	}
	t.Log("验证码列表、latest、SSE、开关恢复和 IMAP 未读检查完成")
}
