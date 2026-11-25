package contract

import (
	"bufio"
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

// 并行开发的实时接口若尚未挂载则保留为未实现；一旦挂载即执行真实鉴权与响应契约检查。
func TestRealtimeIfImplemented(t *testing.T) {
	if probeStatus["GET /settings"] == 404 && probeStatus["GET /events"] == 404 && probeStatus["GET /push/vapid-key"] == 404 {
		t.Skip("实时接口尚未挂载")
	}
	a := start(t)
	s := a.setup(t)
	if probeStatus["GET /settings"] != 404 {
		b := jsonCall(t, a, "GET", "/settings", "", s, false, 200)
		var old map[string]any
		if err := json.Unmarshal(b, &old); err != nil {
			t.Fatal(err)
		}
		b = jsonCall(t, a, "PUT", "/settings", `{"theme":"dark","pageSize":25}`, s, true, 200)
		var updated map[string]any
		if json.Unmarshal(b, &updated) != nil || updated["theme"] != "dark" || updated["pageSize"] != float64(25) {
			t.Error("设置更新不符合预期")
		}
		b = jsonCall(t, a, "GET", "/settings", "", s, false, 200)
		if !bytes.Contains(b, []byte(`"theme":"dark"`)) {
			t.Error("设置未持久化")
		}
	}
	if probeStatus["GET /push/vapid-key"] != 404 {
		b := jsonCall(t, a, "GET", "/push/vapid-key", "", s, false, 200)
		var k struct {
			PublicKey string `json:"publicKey"`
		}
		if json.Unmarshal(b, &k) != nil || k.PublicKey == "" {
			t.Error("VAPID 公钥为空")
		}
		key, err := ecdh.P256().GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		auth := make([]byte, 16)
		if _, err = rand.Read(auth); err != nil {
			t.Fatal(err)
		}
		endpoint := "https://1.1.1.1/smail-test-subscription" // 仅保存和删除，服务不会发送推送。
		input := map[string]any{"endpoint": endpoint, "keys": map[string]string{"p256dh": base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()), "auth": base64.RawURLEncoding.EncodeToString(auth)}}
		jsonCall(t, a, "POST", "/push/subscriptions", bodyJSON(t, input), s, true, 201)
		jsonCall(t, a, "DELETE", "/push/subscriptions", bodyJSON(t, map[string]string{"endpoint": endpoint}), s, true, 204)
	}
	if probeStatus["GET /events"] != 404 {
		req, err := http.NewRequest("GET", a.base+"/api/v1/events", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(s.cookie)
		if ok, problems := validate.ValidateHttpRequest(req); !ok {
			t.Errorf("SSE 请求契约错误: %v", problems)
		}
		resp, err := a.client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("SSE 状态码=%d", resp.StatusCode)
		}
		if !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
			t.Error("SSE 内容类型错误")
		}
		line, err := bufio.NewReader(io.LimitReader(resp.Body, 4096)).ReadString('\n')
		if err != nil || !strings.HasPrefix(line, ":") {
			t.Error("SSE 未返回初始注释")
		}
		body := []byte(line + "\n")
		cloned := *resp
		cloned.Body = io.NopCloser(bytes.NewReader(body))
		if ok, issues, err := validateResponse(req, &cloned, body); err != nil || !ok {
			t.Errorf("SSE 响应契约错误: %v %v", err, issues)
		}
		covered["GET /events"] = true
	}
}
