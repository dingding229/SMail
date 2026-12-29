package contract

import (
	"bytes"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func operationKey(method, path string) string {
	path = strings.TrimPrefix(path, "/api/v1")
	for pattern, methods := range spec.Paths {
		if _, ok := methods[strings.ToLower(method)]; !ok {
			continue
		}
		a, b := strings.Split(pattern, "/"), strings.Split(path, "/")
		if len(a) != len(b) {
			continue
		}
		match := true
		for i := range a {
			if a[i] != b[i] && !(strings.HasPrefix(a[i], "{") && strings.HasSuffix(a[i], "}") && b[i] != "") {
				match = false
				break
			}
		}
		if match {
			return method + " " + pattern
		}
	}
	return ""
}
func (a *app) assertSafe(t *testing.T, b []byte) {
	t.Helper()
	// 密码按原样匹配；忽略大小写会把临时目录 TestPassword 误判为 testpass。
	for _, secret := range []string{"testpass", "invalid-mail-password"} {
		if bytes.Contains(b, []byte(secret)) {
			t.Error("账户响应或日志包含测试密码")
		}
	}
	for _, field := range []string{"sealed_credentials", "sealedCredentials", "ciphertext"} {
		if bytes.Contains(bytes.ToLower(b), bytes.ToLower([]byte(field))) {
			t.Error("账户响应或日志包含禁止暴露的凭据字段")
		}
	}
	for _, c := range a.ciphertext {
		for _, v := range [][]byte{c, []byte(base64.StdEncoding.EncodeToString(c)), []byte(base64.RawStdEncoding.EncodeToString(c)), []byte(base64.URLEncoding.EncodeToString(c)), []byte(base64.RawURLEncoding.EncodeToString(c)), []byte(hex.EncodeToString(c))} {
			if len(v) > 0 && bytes.Contains(b, v) {
				t.Error("账户响应或日志包含存储密文")
			}
		}
	}
}
func (a *app) assertCapturedSafe(t *testing.T) {
	t.Helper()
	a.assertSafe(t, []byte(a.log.String()))
	for _, b := range a.responses {
		a.assertSafe(t, b)
	}
}
func (a *app) captureCipher(t *testing.T, id string) []byte {
	t.Helper()
	db, err := sql.Open("sqlite", a.dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var b []byte
	if err = db.QueryRow("SELECT sealed_credentials FROM accounts WHERE id = ?", id).Scan(&b); err != nil {
		t.Fatal(err)
	}
	if len(b) < 16 {
		t.Fatal("未找到预期的加密凭据")
	}
	a.ciphertext = append(a.ciphertext, append([]byte(nil), b...))
	a.assertCapturedSafe(t)
	return b
}
func contractMailHost() string {
	if host := os.Getenv("SMAIL_T54_MAIL_HOST"); host != "" {
		return host
	}
	return "mail.smail.test"
}

func accountInput() map[string]any {
	return map[string]any{"email": "alice@test.local", "label": "Alice", "color": "#3B82F6", "authType": "password", "username": "alice@test.local", "password": "testpass", "imap": map[string]any{"host": contractMailHost(), "port": 993, "security": "tls", "skipTlsVerify": true}, "smtp": map[string]any{"host": contractMailHost(), "port": 465, "security": "tls", "skipTlsVerify": true}}
}
func bodyJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
func decodeResult(t *testing.T, b []byte) struct {
	OK   bool `json:"ok"`
	IMAP struct {
		OK   bool    `json:"ok"`
		Code *string `json:"code"`
	} `json:"imap"`
	SMTP struct {
		OK   bool    `json:"ok"`
		Code *string `json:"code"`
	} `json:"smtp"`
} {
	t.Helper()
	var v struct {
		OK   bool `json:"ok"`
		IMAP struct {
			OK   bool    `json:"ok"`
			Code *string `json:"code"`
		} `json:"imap"`
		SMTP struct {
			OK   bool    `json:"ok"`
			Code *string `json:"code"`
		} `json:"smtp"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}
func TestProvidersAndAccounts(t *testing.T) {
	a := start(t)
	s := a.setup(t)
	b, _ := a.call(t, "GET", "/providers", "", "", s, false, nil, 200, false)
	var providers []map[string]any
	if json.Unmarshal(b, &providers) != nil || len(providers) < 3 {
		t.Error("服务商列表不完整")
	}
	for _, tc := range []struct{ email, id string }{{"u@gmail.com", "gmail"}, {"u@qq.com", "qq"}, {"u@163.com", "netease163"}, {"u@unknown.invalid", ""}} {
		t.Run("识别_"+tc.email, func(t *testing.T) {
			b, _ := a.call(t, "GET", "/providers/detect?email="+tc.email, "", "", s, false, nil, 200, false)
			var r struct {
				Provider *struct {
					ID string `json:"id"`
				} `json:"provider"`
			}
			if json.Unmarshal(b, &r) != nil {
				t.Fatal("服务商响应无效")
			}
			if tc.id == "" {
				if r.Provider != nil {
					t.Error("未知域名误识别")
				}
			} else if r.Provider == nil || r.Provider.ID != tc.id {
				t.Errorf("服务商识别错误: %s", tc.email)
			}
		})
	}
	in := accountInput()
	res := decodeResult(t, jsonCall(t, a, "POST", "/accounts/test", bodyJSON(t, in), s, true, 200))
	if !res.OK || !res.IMAP.OK || !res.SMTP.OK {
		t.Error("测试邮局连接失败")
	}
	in["password"] = "invalid-mail-password"
	res = decodeResult(t, jsonCall(t, a, "POST", "/accounts/test", bodyJSON(t, in), s, true, 200))
	if res.OK || res.IMAP.Code == nil || *res.IMAP.Code != "auth_failed" || res.SMTP.Code == nil || *res.SMTP.Code != "auth_failed" {
		t.Error("错误密码未按认证失败处理")
	}
	in = accountInput()
	in["imap"].(map[string]any)["port"] = 1
	in["smtp"].(map[string]any)["port"] = 1
	res = decodeResult(t, jsonCall(t, a, "POST", "/accounts/test", bodyJSON(t, in), s, true, 200))
	if res.OK || res.IMAP.OK || res.SMTP.OK {
		t.Error("无服务端口误报连接成功")
	}
	res = decodeResult(t, jsonCall(t, a, "POST", "/accounts", bodyJSON(t, in), s, true, 422))
	if res.OK {
		t.Error("不通地址错误创建成功")
	}
	in = accountInput()
	in["authType"] = "oauth2"
	jsonCall(t, a, "POST", "/accounts", bodyJSON(t, in), s, true, 422)
	for _, tc := range []struct {
		name   string
		change func(map[string]any)
	}{
		{"邮箱", func(m map[string]any) { m["email"] = "not-an-email" }},
		{"端口", func(m map[string]any) { m["imap"].(map[string]any)["port"] = 0 }},
		{"主机", func(m map[string]any) { m["imap"].(map[string]any)["host"] = "bad host" }},
		{"颜色", func(m map[string]any) { m["color"] = "not-a-color" }},
	} {
		t.Run("无效"+tc.name, func(t *testing.T) {
			v := accountInput()
			tc.change(v)
			invalidSchema := tc.name == "邮箱"
			a.call(t, "POST", "/accounts", bodyJSON(t, v), "application/json", s, true, nil, 400, invalidSchema)
		})
	}
	in = accountInput()
	b = jsonCall(t, a, "POST", "/accounts", bodyJSON(t, in), s, true, 201)
	var account struct{ ID, Label, Color string }
	if json.Unmarshal(b, &account) != nil || account.ID == "" {
		t.Fatal("创建响应没有账户 ID")
	}
	id := account.ID
	before := a.captureCipher(t, id)
	b = jsonCall(t, a, "GET", "/accounts", "", s, false, 200)
	var list []json.RawMessage
	if json.Unmarshal(b, &list) != nil || len(list) != 1 {
		t.Error("账户列表错误")
	}
	path := "/accounts/" + id
	jsonCall(t, a, "GET", path, "", s, false, 200)
	a.call(t, "GET", "/accounts/not-found", "", "", s, false, nil, 404, false)
	monitor := newPacketWatch(t)
	defer monitor.Close()
	target, err := net.ResolveIPAddr("ip4", contractMailHost())
	if err != nil {
		t.Fatal(err)
	}
	// 正向对照：真实连通性测试一定会向 SMTP 建连。
	jsonCall(t, a, "POST", "/accounts/test", bodyJSON(t, accountInput()), s, true, 200)
	for i := 0; i < 50 && monitor.count(target.IP, 465) == 0; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if monitor.count(target.IP, 465) == 0 {
		t.Fatal("邮局 SMTP 抓包正向对照失败")
	}
	time.Sleep(300 * time.Millisecond)
	smtpBefore := monitor.count(target.IP, 465)
	b = jsonCall(t, a, "PATCH", path, `{"label":"Updated","color":"#112233"}`, s, true, 200)
	time.Sleep(300 * time.Millisecond)
	if monitor.count(target.IP, 465) != smtpBefore {
		t.Error("只改 label/color 时触发 SMTP 连通性测试")
	}
	if json.Unmarshal(b, &account) != nil || account.Label != "Updated" || account.Color != "#112233" {
		t.Error("label/color 未更新")
	}
	var priorConfig map[string]json.RawMessage
	if json.Unmarshal(b, &priorConfig) != nil {
		t.Fatal("无法读取原配置")
	}
	b = jsonCall(t, a, "PATCH", path, `{"password":"invalid-mail-password"}`, s, true, 422)
	if decodeResult(t, b).OK {
		t.Error("错误密码的 patch 不应成功")
	}
	b = jsonCall(t, a, "GET", path, "", s, false, 200)
	var after struct{ Label, Color string }
	if json.Unmarshal(b, &after) != nil || after.Label != "Updated" || after.Color != "#112233" {
		t.Error("失败更新改变原账户")
	}
	var afterConfig map[string]json.RawMessage
	if json.Unmarshal(b, &afterConfig) != nil {
		t.Fatal("无法读取更新后配置")
	}
	for _, field := range []string{"email", "username", "imap", "smtp", "providerId", "authType"} {
		if !bytes.Equal(priorConfig[field], afterConfig[field]) {
			t.Errorf("失败更新改变字段 %s", field)
		}
	}
	if !bytes.Equal(before, a.captureCipher(t, id)) {
		t.Error("失败更新改变密文")
	}
	jsonCall(t, a, "POST", path+"/sync", "", s, true, 202)
	jsonCall(t, a, "DELETE", path, "", s, true, 204)
	a.call(t, "GET", path, "", "", s, false, nil, 404, false)
}

func TestZCoverageProbe(t *testing.T) {
	a := start(t)
	for path, item := range spec.Paths {
		for method := range item {
			m := strings.ToUpper(method)
			switch m {
			case "GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "HEAD", "TRACE":
			default:
				continue
			}
			op := m + " " + path
			probe := path
			for {
				i := strings.Index(probe, "{")
				if i < 0 {
					break
				}
				j := strings.Index(probe[i:], "}")
				if j < 0 {
					break
				}
				probe = probe[:i] + "probe-invalid" + probe[i+j+1:]
			}
			req, err := http.NewRequest(m, a.base+"/api/v1"+probe, strings.NewReader(""))
			if err != nil {
				t.Errorf("探测请求: %s", op)
				continue
			}
			resp, err := a.client.Do(req)
			if err != nil {
				t.Errorf("无法探测 %s", op)
				continue
			}
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			probeStatus[op] = resp.StatusCode
		}
	}
}
