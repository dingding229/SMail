package contract

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/mail"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pb33f/libopenapi"
	validator "github.com/pb33f/libopenapi-validator"
	"github.com/pb33f/libopenapi-validator/config"
	"go.yaml.in/yaml/v4"
)

var binaryPath string
var specDocument []byte
var spec struct {
	OpenAPI string                    `yaml:"openapi"`
	Paths   map[string]map[string]any `yaml:"paths"`
}
var validate, validateWithoutCookie validator.Validator
var covered = map[string]bool{}
var knownGaps = map[string]bool{}
var probeStatus = map[string]int{}
var sensitive = []string{password, newPassword, "secret-test-value", "wrong-password", "bad-password", "testpass", "invalid-mail-password", "t58-secret-value-unique", "t58-env-secret-value-unique"}

const password = "example-initial-123"
const newPassword = "example-updated-456"

func TestMain(m *testing.M) {
	root, err := filepath.Abs("../..")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	data, err := os.ReadFile(filepath.Join(root, "api/openapi.yaml"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	specDocument = data
	if err = yaml.Unmarshal(data, &spec); err != nil || !strings.HasPrefix(spec.OpenAPI, "3.1.") {
		fmt.Fprintln(os.Stderr, "无法加载 OpenAPI 3.1:", err)
		os.Exit(1)
	}
	document, err := libopenapi.NewDocument(data)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var errs []error
	validate, errs = validator.NewValidator(document)
	if len(errs) > 0 {
		fmt.Fprintln(os.Stderr, errs)
		os.Exit(1)
	}
	validateWithoutCookie, errs = validator.NewValidator(document, func(opts *config.ValidationOptions) {
		opts.SecurityValidation = false
	})
	if len(errs) > 0 {
		fmt.Fprintln(os.Stderr, errs)
		os.Exit(1)
	}
	dir, err := os.MkdirTemp("", "smail-contract-bin-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	binaryPath = filepath.Join(dir, "smail")
	// T-12 并行工作树可能缺少校验和。只在临时副本补全 go.sum，严禁改动根模块。
	snapshot := filepath.Join(dir, "src")
	if err = os.Mkdir(snapshot, 0700); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	copyCmd := exec.Command("cp", "-a", filepath.Join(root, "cmd"), filepath.Join(root, "internal"), filepath.Join(root, "go.mod"), filepath.Join(root, "go.sum"), snapshot)
	if out, e := copyCmd.CombinedOutput(); e != nil {
		fmt.Fprintln(os.Stderr, "复制构建快照失败:", string(out))
		os.Exit(1)
	}
	originalMod, err := os.ReadFile(filepath.Join(snapshot, "go.mod"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	build := exec.Command("go", "build", "-mod=mod", "-o", binaryPath, "./cmd/smail")
	build.Dir = snapshot
	build.Stdout = os.Stderr
	build.Stderr = os.Stderr
	if err = build.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "构建后端失败:", err)
		os.RemoveAll(dir)
		os.Exit(1)
	}
	afterMod, err := os.ReadFile(filepath.Join(snapshot, "go.mod"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.RemoveAll(dir)
		os.Exit(1)
	}
	if !bytes.Equal(originalMod, afterMod) {
		fmt.Fprintln(os.Stderr, "注意：并行开发的根模块依赖声明不完整，仅在临时快照中解析依赖；根文件未改动")
	}
	code := m.Run()
	var missing []string
	for path, item := range spec.Paths {
		for method := range item {
			switch strings.ToLower(method) {
			case "get", "post", "put", "patch", "delete", "options", "head", "trace":
				key := strings.ToUpper(method) + " " + path
				if !covered[key] {
					missing = append(missing, key)
				}
			}
		}
	}
	sort.Strings(missing)
	fmt.Printf("\n契约覆盖率：%d/%d\n", len(covered), len(covered)+len(missing))
	for _, category := range []string{"未实现（无凭据探测返回 404/501）", "已实现但无测试（其他状态）", "未能判断（探测失败）"} {
		fmt.Println(category + "：")
		for _, op := range missing {
			status := probeStatus[op]
			match := category == "未实现（无凭据探测返回 404/501）" && (status == 404 || status == 501) || category == "已实现但无测试（其他状态）" && status != 0 && status != 404 && status != 501 || category == "未能判断（探测失败）" && status == 0
			if match {
				fmt.Printf("  %s [HTTP %d]\n", op, status)
			}
		}
	}
	var gaps []string
	for gap := range knownGaps {
		gaps = append(gaps, gap)
	}
	sort.Strings(gaps)
	fmt.Println("已知契约缺口（精确状态，错误体仍须符合 Error）：")
	for _, gap := range gaps {
		fmt.Println("  " + gap)
	}
	os.RemoveAll(dir)
	os.Exit(code)
}

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}
func (b *lockedBuffer) String() string { b.mu.Lock(); defer b.mu.Unlock(); return b.b.String() }

type app struct {
	base       string
	client     *http.Client
	dbPath     string
	log        *lockedBuffer
	responses  [][]byte
	ciphertext [][]byte
	secret     [32]byte
	installKey string
	done       chan error
}
type session struct {
	cookie *http.Cookie
	csrf   string
}

func start(t *testing.T) *app                         { return startWithLoopback(t, true) }
func startWithLoopback(t *testing.T, allow bool) *app { return startConfigured(t, allow) }
func startConfigured(t *testing.T, allow bool, extra ...string) *app {
	t.Helper()
	return startInDirectory(t, t.TempDir(), allow, extra...)
}
func startInDirectory(t *testing.T, dir string, allow bool, extra ...string) *app {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	var key [32]byte
	if _, err = rand.Read(key[:]); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(binaryPath)
	cmd.Env = append(os.Environ(), "SMAIL_LISTEN="+addr, "SMAIL_BASE_URL=http://"+addr, "SMAIL_DATA_DIR="+dir, "SMAIL_SECRET_KEY="+hex.EncodeToString(key[:]), "SMAIL_WEB_DIR="+filepath.Join(dir, "missing"), "SMAIL_DB_DSN="+filepath.Join(dir, "test.db"), fmt.Sprintf("SMAIL_ALLOW_LOOPBACK_MAIL=%t", allow))
	cmd.Env = append(cmd.Env, extra...)
	output := &lockedBuffer{}
	cmd.Stdout = output
	cmd.Stderr = output
	a := &app{base: "http://" + addr, client: &http.Client{Timeout: 40 * time.Second}, dbPath: filepath.Join(dir, "test.db"), log: output, secret: key, done: make(chan error, 1)}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { a.done <- cmd.Wait(); close(a.done) }()
	t.Cleanup(func() {
		_ = cmd.Process.Signal(os.Interrupt)
		select {
		case <-a.done:
		case <-time.After(5 * time.Second):
			_ = cmd.Process.Kill()
			<-a.done
		}
		a.assertCapturedSafe(t)
	})
	for i := 0; i < 100; i++ {
		resp, err := a.client.Get(a.base + "/api/v1/health")
		if err == nil {
			resp.Body.Close()
			if key, err := os.ReadFile(filepath.Join(dir, "install-key.txt")); err == nil {
				a.installKey = strings.TrimSpace(string(key))
				sensitive = append(sensitive, a.installKey)
			}
			return a
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("服务未就绪: %s", redact(output.String()))
	return nil
}

// 契约暂未声明的错误状态豁免；仅允许精确的 method/path/status。当前为空。
var allowed = map[string]bool{}

func (a *app) call(t *testing.T, method, path, body, contentType string, s *session, csrf bool, headers map[string]string, want int, invalidRequest bool) ([]byte, *http.Response) {
	t.Helper()
	url := a.base + "/api/v1" + path
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if s != nil {
		req.AddCookie(s.cookie)
		if csrf {
			req.Header.Set("X-CSRF-Token", s.csrf)
		}
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	// 不把包含签名的查询串写入测试日志。
	key := method + " " + strings.TrimPrefix(req.URL.Path, "/api/v1")
	if signature := req.URL.Query().Get("sig"); signature != "" {
		sensitive = append(sensitive, signature)
	}
	operation := operationKey(method, req.URL.Path)
	// 库验证会消费 body；对拷贝进行验证并显式重置。
	copyReq := req.Clone(context.Background())
	copyReq.Body = io.NopCloser(strings.NewReader(body))
	requestValidator := validate
	query := req.URL.Query()
	signedAttachment := operation == "GET /messages/{messageId}/attachments/{attachmentId}" &&
		(query.Has("sig") || query.Has("exp"))
	if s == nil && (want == http.StatusUnauthorized || signedAttachment) {
		// Cookie presence is not part of request shape for negative authentication
		// cases and the documented signed-attachment alternative. Keep validating
		// all parameters and bodies; the actual HTTP call asserts auth outcomes.
		requestValidator = validateWithoutCookie
	}
	ok, problems := requestValidator.ValidateHttpRequest(copyReq)
	// format: email 是 OpenAPI 3.1 的格式标注；显式落实格式断言。
	if method == "POST" && (req.URL.Path == "/api/v1/accounts" || req.URL.Path == "/api/v1/accounts/test") {
		var value struct {
			Email string `json:"email"`
		}
		if json.Unmarshal([]byte(body), &value) == nil && value.Email != "" {
			address, err := mail.ParseAddress(value.Email)
			if err != nil || address.Address != value.Email || !strings.Contains(value.Email, "@") {
				ok = false
			}
		}
	}
	if invalidRequest {
		if ok {
			t.Errorf("%s: 无效请求未被 schema 检出", key)
		}
	} else if !ok {
		t.Errorf("%s: 请求契约错误: %s", key, redact(fmt.Sprint(problems)))
	}
	resp, err := a.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte("t58-secret-value-unique")) || bytes.Contains(data, []byte("t58-env-secret-value-unique")) {
		t.Error("响应泄露 OAuth 测试 Secret")
	}
	if bytes.Contains(data, []byte("testpass")) {
		t.Error("响应泄露测试 SMTP 密码")
	}
	if resp.StatusCode != want {
		var e struct {
			Code string `json:"code"`
		}
		_ = json.Unmarshal(data, &e)
		t.Fatalf("%s 状态码=%d，期望=%d，错误码=%s", key, resp.StatusCode, want, redact(e.Code))
	}
	if operation != "" {
		covered[operation] = true
	}
	validationResp := *resp
	validationResp.Body = io.NopCloser(bytes.NewReader(data))
	validationResp.Request = req
	valid, issues, validationErr := validateResponse(req, &validationResp, data)
	if validationErr != nil {
		t.Errorf("响应校验器错误: %v", validationErr)
	}
	gap := fmt.Sprintf("%s %d", key, want)
	if allowed[gap] {
		knownGaps[gap] = true
		if valid {
			t.Errorf("%s: 已知契约缺口现在已声明或校验器未检测到，请检查并移除豁免", gap)
		}
		// 用契约声明的 Error 响应验证同一错误体，不放宽内容或结构校验。
		errorReq, _ := http.NewRequest("GET", a.base+"/api/v1/auth/session", nil)
		errorResp := *resp
		errorResp.StatusCode = 401
		errorResp.Body = io.NopCloser(bytes.NewReader(data))
		errorResp.Request = errorReq
		errorOK, errorIssues := validate.ValidateHttpResponse(errorReq, &errorResp)
		if !errorOK {
			t.Errorf("%s: Error schema 不符合契约: %v", gap, redact(fmt.Sprint(errorIssues)))
		}
	} else if !valid {
		t.Errorf("%s: 响应契约错误: %v", gap, redact(fmt.Sprint(issues)))
	}
	if len(data) > 0 && want != 204 && want != 202 && !(want == 200 && (strings.HasSuffix(req.URL.Path, "/raw") || strings.HasSuffix(req.URL.Path, "/download") || strings.Contains(req.URL.Path, "/attachments/") || req.URL.Path == "/api/v1/proxy/image")) {
		media, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
		if err != nil || media != "application/json" {
			t.Errorf("%s: Content-Type=%q", key, resp.Header.Get("Content-Type"))
		}
	}
	if strings.HasPrefix(path, "/accounts") {
		a.responses = append(a.responses, append([]byte(nil), data...))
		a.assertSafe(t, data)
	}
	if want >= 400 {
		var obj map[string]json.RawMessage
		_ = json.Unmarshal(data, &obj)
		if _, ok := obj["ok"]; !ok {
			checkError(t, data, resp.Header.Get("Content-Type"))
		}
	}
	return data, resp
}
func redact(s string) string {
	for _, v := range sensitive {
		if v != "" {
			s = strings.ReplaceAll(s, v, "[已隐藏]")
		}
	}
	return s
}
func checkError(t *testing.T, b []byte, contentType string) {
	t.Helper()
	// 未定义路由也使用已声明的 401 Error schema 检查响应体。
	req, _ := http.NewRequest("GET", "http://localhost/api/v1/auth/session", nil)
	res := &http.Response{StatusCode: 401, Header: http.Header{"Content-Type": []string{contentType}}, Body: io.NopCloser(bytes.NewReader(b)), Request: req}
	if ok, issues := validate.ValidateHttpResponse(req, res); !ok {
		t.Errorf("Error schema 不符合契约: %s", redact(fmt.Sprint(issues)))
	}
	if !strings.HasPrefix(contentType, "application/json") {
		t.Errorf("错误响应 Content-Type=%q", contentType)
	}
	var e struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if json.Unmarshal(b, &e) != nil || e.Code == "" || e.Message == "" {
		t.Error("错误体不符合 Error")
	}
	for _, secret := range sensitive {
		if bytes.Contains(b, []byte(secret)) {
			t.Error("错误响应泄露敏感值")
		}
	}
}
func (a *app) setup(t *testing.T) *session {
	t.Helper()
	b, r := a.call(t, "POST", "/setup", a.setupPayload(password), "application/json", nil, false, nil, 200, false)
	var result struct {
		CSRF string `json:"csrfToken"`
	}
	if json.Unmarshal(b, &result) != nil || result.CSRF == "" {
		t.Fatal("setup 缺少 CSRF")
	}
	for _, c := range r.Cookies() {
		if c.Name == "smail_session" {
			if !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Path != "/api/v1" {
				t.Fatal("session cookie 属性不正确")
			}
			sensitive = append(sensitive, c.Value, result.CSRF)
			return &session{c, result.CSRF}
		}
	}
	t.Fatal("setup 缺少 session cookie")
	return nil
}
func (a *app) login(t *testing.T, pass, code string, want int) *session {
	t.Helper()
	b, r := a.call(t, "POST", "/auth/login", fmt.Sprintf(`{"username":"AdMiN","password":%q,"totpCode":%q}`, pass, code), "application/json", nil, false, nil, want, false)
	if want != 200 {
		return nil
	}
	var v struct {
		CSRF string `json:"csrfToken"`
	}
	if json.Unmarshal(b, &v) != nil || v.CSRF == "" {
		t.Fatal("登录无 CSRF")
	}
	for _, c := range r.Cookies() {
		if c.Name == "smail_session" {
			sensitive = append(sensitive, c.Value, v.CSRF)
			return &session{c, v.CSRF}
		}
	}
	t.Fatal("登录无 cookie")
	return nil
}
func jsonCall(t *testing.T, a *app, method, path, body string, s *session, csrf bool, want int) []byte {
	t.Helper()
	b, _ := a.call(t, method, path, body, "application/json", s, csrf, nil, want, false)
	return b
}

func TestSetupAndSession(t *testing.T) {
	a := start(t)
	b, _ := a.call(t, "GET", "/setup", "", "", nil, false, nil, 200, false)
	if !bytes.Contains(b, []byte(`"initialized":false`)) {
		t.Fatal("首次 setup 状态错误")
	}
	a.call(t, "POST", "/setup", a.setupPayload("short"), "application/json", nil, false, nil, 400, true)
	s := a.setup(t)
	a.call(t, "POST", "/setup", a.setupPayload(password), "application/json", nil, false, nil, 409, false)
	a.call(t, "GET", "/auth/session", "", "", nil, false, nil, 401, false)
	a.call(t, "GET", "/auth/session", "", "", s, false, nil, 200, false)
	a.call(t, "POST", "/auth/logout", "", "", s, false, nil, 403, false)
	a.call(t, "POST", "/auth/logout", "", "", s, true, nil, 204, false)
	a.call(t, "GET", "/auth/session", "", "", s, false, nil, 401, false)
}
func TestLoginAndBody(t *testing.T) {
	a := start(t)
	a.setup(t)
	a.login(t, "wrong-password", "", 401)
	a.login(t, password, "", 200)
	a.call(t, "POST", "/auth/login", `{"username":"admin","password":"`+password+`"}`, "application/json", nil, false, map[string]string{"Sec-Fetch-Site": "cross-site"}, 403, false)
	a.call(t, "POST", "/auth/login", "password=secret-test-value", "text/plain", nil, false, nil, 400, true)
	huge := `{"username":"admin","password":"` + strings.Repeat("x", (1<<20)+1) + `"}`
	a.call(t, "POST", "/auth/login", huge, "application/json", nil, false, nil, 413, false)
}
func TestRateLimit(t *testing.T) {
	a := start(t)
	a.setup(t)
	for i := 0; i < 5; i++ {
		a.login(t, "wrong-password", "", 401)
	}
	_, r := a.call(t, "POST", "/auth/login", `{"username":"admin","password":"bad-password"}`, "application/json", nil, false, nil, 429, false)
	if r.Header.Get("Retry-After") == "" {
		t.Error("429 缺少 Retry-After")
	}
}
func TestPassword(t *testing.T) {
	a := start(t)
	owner := a.setup(t)
	other := a.login(t, password, "", 200)
	assertCurrentPasswordError(t, jsonCall(t, a, "PUT", "/auth/password", `{"oldPassword":"bad-password","newPassword":"`+newPassword+`"}`, owner, true, 403))
	jsonCall(t, a, "GET", "/auth/session", "", owner, false, 200)
	jsonCall(t, a, "PUT", "/auth/password", `{"oldPassword":"`+password+`","newPassword":"`+newPassword+`"}`, owner, true, 204)
	a.call(t, "GET", "/auth/session", "", "", other, false, nil, 401, false)
	t.Log("修改密码后其他会话失效；当前会话保留")
	a.call(t, "GET", "/auth/session", "", "", owner, false, nil, 200, false)
	a.login(t, password, "", 401)
	a.login(t, newPassword, "", 200)
}
func otpCode(t *testing.T, secret string, at time.Time) string {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(secret))
	if err != nil {
		t.Fatal(err)
	}
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(at.Unix()/30))
	mac := hmac.New(sha1.New, key)
	mac.Write(counter[:])
	hash := mac.Sum(nil)
	off := hash[len(hash)-1] & 15
	n := binary.BigEndian.Uint32(hash[off:off+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", n%1000000)
}
func TestTOTP(t *testing.T) {
	a := start(t)
	s := a.setup(t)
	b := jsonCall(t, a, "POST", "/auth/totp", "", s, true, 200)
	var v struct {
		Secret string `json:"secret"`
		URI    string `json:"otpauthUri"`
	}
	if json.Unmarshal(b, &v) != nil || v.Secret == "" || !strings.HasPrefix(v.URI, "otpauth://") {
		t.Fatal("TOTP 响应无效")
	}
	sensitive = append(sensitive, v.Secret)
	// 避开时间窗口切换；服务端允许下一时间步，便于无等待验证重放。
	now := time.Now()
	if now.Unix()%30 > 24 {
		time.Sleep(time.Duration(31-now.Unix()%30) * time.Second)
	}
	now = time.Now()
	code := otpCode(t, v.Secret, now)
	next := otpCode(t, v.Secret, now.Add(30*time.Second))
	sensitive = append(sensitive, code, next)
	jsonCall(t, a, "POST", "/auth/totp/enable", fmt.Sprintf(`{"code":%q}`, code), s, true, 204)
	a.login(t, password, "", 401)
	logged := a.login(t, password, next, 200)
	a.login(t, password, next, 401)
	assertCurrentPasswordError(t, jsonCall(t, a, "DELETE", "/auth/totp", `{"password":"bad-password"}`, logged, true, 403))
	jsonCall(t, a, "GET", "/auth/session", "", logged, false, 200)
	jsonCall(t, a, "DELETE", "/auth/totp", `{"password":"`+password+`"}`, logged, true, 204)
}
func TestStaticAndUnknownAPI(t *testing.T) {
	a := start(t)
	resp, err := a.client.Get(a.base + "/inbox/x")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(data), "SMail") {
		t.Fatal("静态回退错误")
	}
	resp, err = a.client.Get(a.base + "/api/v1/不存在")
	if err != nil {
		t.Fatal(err)
	}
	data, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Fatalf("未知 API 状态码=%d", resp.StatusCode)
	}
	checkError(t, data, resp.Header.Get("Content-Type"))
}

func TestValidatorRejectsInvalid(t *testing.T) {
	req, err := http.NewRequest("GET", "http://127.0.0.1/api/v1/auth/session", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"缺少必填 Error 字段", 401, `{"code":"bad"}`},
		{"未声明状态", 418, `{"code":"bad","message":"bad"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &http.Response{StatusCode: tc.status, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(tc.body)), Request: req}
			if ok, _ := validate.ValidateHttpResponse(req, r); ok {
				t.Errorf("校验器错误接受无效响应")
			}
		})
	}
}

func (a *app) setupPayload(pass string) string {
	return fmt.Sprintf(`{"installKey":%q,"username":"admin","password":%q,"email":"owner@example.invalid"}`, a.installKey, pass)
}

func assertCurrentPasswordError(t *testing.T, response []byte) {
	t.Helper()
	var detail struct{ Code, Message string }
	if json.Unmarshal(response, &detail) != nil || detail.Code != "current_password_invalid" || detail.Message != "当前密码错误" {
		t.Fatal("当前密码错误响应与契约不一致")
	}
}
