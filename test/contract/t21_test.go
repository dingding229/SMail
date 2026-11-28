package contract

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"mime/multipart"
	"net"
	"net/mail"
	"net/textproto"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

const t21Pass = "contract-backup-passphrase-21"
const t21Reset = "contract-reset-password-21"
const t21CLI = "contract-cli-password-21"

func t21Error(t *testing.T, b []byte, want string) {
	t.Helper()
	obj := decodeJSON[map[string]any](t, b)
	if obj["code"] != want {
		t.Errorf("错误码不符合预期：期望 %s，得到 %v", want, obj["code"])
	}
}

func TestT21InstallRateLimit(t *testing.T) {
	a := startConfigured(t, true, "SMAIL_SECRET_KEY=", "SMAIL_UPDATE_CHECK=false")
	wrong := strings.Replace(a.setupPayload(password), a.installKey, "wrong-key-fixture", 1)
	if a.installKey == "" {
		t.Fatal("没有安装 Key")
	}
	for range 10 {
		t21Error(t, jsonCall(t, a, "POST", "/setup", wrong, nil, false, 403), "install_key_invalid")
	}
	t21Error(t, jsonCall(t, a, "POST", "/setup", wrong, nil, false, 429), "rate_limited")
}

type resetDelivery struct{ Recipient, Body string }

func fakeResetSMTP(t *testing.T) (int, <-chan resetDelivery) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	seen := make(chan resetDelivery, 10)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				_ = c.SetDeadline(time.Now().Add(8 * time.Second))
				r := textproto.NewReader(bufio.NewReader(c))
				w := bufio.NewWriter(c)
				reply := func(line string) { _, _ = w.WriteString(line + "\r\n"); _ = w.Flush() }
				reply("220 mock.example.invalid ESMTP")
				recipient := ""
				for {
					line, err := r.ReadLine()
					if err != nil {
						return
					}
					upper := strings.ToUpper(line)
					switch {
					case strings.HasPrefix(upper, "EHLO "):
						reply("250-mock.example.invalid\r\n250 AUTH PLAIN")
					case strings.HasPrefix(upper, "AUTH PLAIN"):
						if len(strings.Fields(line)) == 2 {
							reply("334 ")
							if _, err = r.ReadLine(); err != nil {
								return
							}
						}
						reply("235 已验证")
					case strings.HasPrefix(upper, "MAIL FROM:"):
						reply("250 OK")
					case strings.HasPrefix(upper, "RCPT TO:"):
						recipient = strings.Trim(strings.TrimSpace(line[len("RCPT TO:"):]), "<>")
						reply("250 OK")
					case upper == "DATA":
						reply("354 continue")
						raw, err := r.ReadDotBytes()
						if err != nil {
							return
						}
						msg, err := mail.ReadMessage(bytes.NewReader(raw))
						if err != nil {
							reply("550 bad format")
							return
						}
						if !strings.Contains(msg.Header.Get("Content-Type"), "text/plain") || msg.Header.Get("Content-Transfer-Encoding") != "base64" {
							t.Error("找回邮件不是中文纯文本 MIME")
						}
						body, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, msg.Body))
						if err != nil {
							reply("550 bad format")
							return
						}
						seen <- resetDelivery{recipient, string(body)}
						reply("250 queued")
					case upper == "QUIT":
						reply("221 bye")
						return
					default:
						reply("250 OK")
					}
				}
			}()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port, seen
}
func TestT21PasswordRecoveryAndCLI(t *testing.T) {
	sensitive = append(sensitive, t21Reset, t21CLI)
	a := startConfigured(t, true, "SMAIL_UPDATE_CHECK=false")
	s := a.setup(t)
	next := a.login(t, password, "", 200)
	if _, err := os.Stat(filepath.Join(filepath.Dir(a.dbPath), "install-key.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("初始化后未删除安装 Key 文件")
	}
	p := decodeJSON[map[string]any](t, jsonCall(t, a, "GET", "/settings/profile", "", s, false, 200))
	if p["resetAvailable"] != false {
		t.Fatal("没有发信账户却可找回")
	}
	request := "/auth/password-reset/request"
	jsonCall(t, a, "POST", request, `{"email":"missing@example.invalid"}`, nil, false, 202)
	jsonCall(t, a, "POST", request, `{"username":"AdMiN"}`, nil, false, 202)
	// 等无发信账户的异步检查结束后再接入假 SMTP。
	time.Sleep(200 * time.Millisecond)
	port, delivered := fakeResetSMTP(t)
	input := accountInput()
	host := os.Getenv("SMAIL_T54_MAIL_HOST")
	if host == "" {
		t.Fatal("未提供隔离邮局")
	}
	input["imap"].(map[string]any)["host"] = host
	input["smtp"] = map[string]any{"host": "127.0.0.1", "port": port, "security": "none", "skipTlsVerify": false}
	account := decodeJSON[map[string]any](t, jsonCall(t, a, "POST", "/accounts", bodyJSON(t, input), s, true, 201))
	profile := map[string]any{"username": "Owner_21", "email": "owner21@example.invalid", "notifyAccountId": account["id"], "currentPassword": password}
	p = decodeJSON[map[string]any](t, jsonCall(t, a, "PUT", "/settings/profile", bodyJSON(t, profile), s, true, 200))
	if p["resetAvailable"] != true {
		t.Fatal("未识别已配置的发信账户")
	}
	bad := jsonCall(t, a, "POST", "/login", `{"username":"not-owner","password":"`+password+`"}`, nil, false, 401)
	other := jsonCall(t, a, "POST", "/auth/login", `{"username":"Owner_21","password":"wrong-password"}`, nil, false, 401)
	if !bytes.Equal(bad, other) {
		t.Fatal("登录响应区分未知用户名或密码错误")
	}
	getCode := func() string {
		t.Helper()
		select {
		case msg := <-delivered:
			if msg.Recipient != "owner21@example.invalid" || strings.Contains(msg.Body, "://") || !strings.Contains(msg.Body, "10 分钟") {
				t.Fatal("找回邮件的收件人或无链接模板错误")
			}
			code := regexp.MustCompile(`[0-9]{6}`).FindString(msg.Body)
			if code == "" {
				t.Fatal("没有六码验证码")
			}
			return code
		case <-time.After(5 * time.Second):
			t.Fatal("未收到本地假 SMTP 投递")
		}
		return ""
	}
	jsonCall(t, a, "POST", request, `{"username":"oWnEr_21"}`, nil, false, 202)
	code1 := getCode()
	time.Sleep(150 * time.Millisecond)
	jsonCall(t, a, "POST", request, `{"email":"OWNER21@example.invalid"}`, nil, false, 202)
	code2 := getCode()
	if code1 == code2 {
		t.Fatal("没有轮换验证码")
	}
	time.Sleep(150 * time.Millisecond)
	jsonCall(t, a, "POST", request, `{"username":"Owner_21"}`, nil, false, 202)
	code3 := getCode()
	time.Sleep(150 * time.Millisecond)
	jsonCall(t, a, "POST", request, `{"username":"Owner_21"}`, nil, false, 202)
	select {
	case <-delivered:
		t.Fatal("超出请求限速仍发送邮件")
	case <-time.After(250 * time.Millisecond):
	}
	confirm := "/auth/password-reset/confirm"
	payload := func(code string) string {
		return bodyJSON(t, map[string]string{"email": "owner21@example.invalid", "code": code, "newPassword": t21Reset})
	}
	t21Error(t, jsonCall(t, a, "POST", confirm, payload(code2), nil, false, 400), "reset_code_invalid")
	jsonCall(t, a, "POST", confirm, payload(code3), nil, false, 204)
	for _, old := range []*session{s, next} {
		jsonCall(t, a, "GET", "/auth/session", "", old, false, 401)
	}
	body := func(pass string) string {
		return bodyJSON(t, map[string]string{"username": "OWNER_21", "password": pass})
	}
	b, response := a.call(t, "POST", "/login", body(t21Reset), "application/json", nil, false, nil, 200, false)
	info := decodeJSON[struct{ CSRFToken string }](t, b)
	current := &session{cookie: response.Cookies()[0], csrf: info.CSRFToken}
	cmd := exec.CommandContext(context.Background(), binaryPath, "reset-password", "--username", "owner_21", "--password-stdin")
	cmd.Env = append(os.Environ(), "SMAIL_DATA_DIR="+filepath.Dir(a.dbPath), "SMAIL_DB_DSN="+a.dbPath, "SMAIL_SECRET_KEY=")
	cmd.Stdin = strings.NewReader(t21CLI + "\n")
	if out, err := cmd.CombinedOutput(); err != nil || bytes.Contains(out, []byte(t21CLI)) {
		t.Fatal("容器密码重置命令失败或输出了密码")
	}
	jsonCall(t, a, "GET", "/auth/session", "", current, false, 401)
	jsonCall(t, a, "POST", "/login", body(t21CLI), nil, false, 200)
	for _, value := range []string{code1, code2, code3, t21Reset, t21CLI} {
		if strings.Contains(a.log.String(), value) {
			t.Error("服务日志泄露验证码或密码")
		}
	}
}

func TestT21BackupsAboutAndRestore(t *testing.T) {
	sensitive = append(sensitive, t21Pass)
	dir := t.TempDir()
	a := startInDirectory(t, dir, true, "SMAIL_SECRET_KEY=", "SMAIL_UPDATE_CHECK=false")
	b := jsonCall(t, a, "GET", "/about", "", nil, false, 200)
	if !bytes.Contains(b, []byte("未发布")) {
		t.Fatal("未提供内置更新日志")
	}
	s := a.setup(t)
	if v := decodeJSON[map[string]any](t, jsonCall(t, a, "GET", "/settings/about", "", s, false, 200)); v["updateCheck"] != false {
		t.Fatal("环境变量未关闭版本检查")
	}
	if v := decodeJSON[map[string]any](t, jsonCall(t, a, "PUT", "/settings/about", `{"updateCheck":true}`, s, true, 200)); v["updateCheck"] != false {
		t.Fatal("设置胜过环境变量")
	}
	t21Error(t, jsonCall(t, a, "GET", "/about/update", "", s, false, 403), "update_check_disabled")
	key, err := os.ReadFile(filepath.Join(dir, "secret.key"))
	if err != nil {
		t.Fatal("没有自动密钥")
	}
	t21Error(t, jsonCall(t, a, "POST", "/backups", "", s, true, 400), "backup_passphrase_invalid")
	b = jsonCall(t, a, "GET", "/settings/backup", "", s, false, 200)
	if bytes.Contains(b, []byte(t21Pass)) {
		t.Error("备份设置回显了口令")
	}
	assertCurrentPasswordError(t, jsonCall(t, a, "PUT", "/settings/profile", `{"username":"admin","email":"owner@example.invalid","currentPassword":"bad-password"}`, s, true, 403))
	jsonCall(t, a, "GET", "/auth/session", "", s, false, 200)
	assertCurrentPasswordError(t, jsonCall(t, a, "PUT", "/settings/backup", bodyJSON(t, map[string]string{"passphrase": t21Pass, "currentPassword": "bad-password"}), s, true, 403))
	jsonCall(t, a, "GET", "/auth/session", "", s, false, 200)
	input := bodyJSON(t, map[string]string{"passphrase": t21Pass, "currentPassword": password})
	b = jsonCall(t, a, "PUT", "/settings/backup", input, s, true, 200)
	if bytes.Contains(b, []byte(t21Pass)) || !bytes.Contains(b, []byte(`"passphraseSet":true`)) {
		t.Error("没有保存备份设置或回显了口令")
	}
	backupInfo := func() string {
		return decodeJSON[struct{ Name string }](t, jsonCall(t, a, "POST", "/backups", "", s, true, 201)).Name
	}
	name := backupInfo()
	unused := backupInfo()
	b = jsonCall(t, a, "GET", "/backups", "", s, true, 200)
	if !bytes.Contains(b, []byte(name)) {
		t.Fatal("备份未进入列表")
	}
	denied, _ := a.call(t, "GET", "/backups", "", "", s, false, nil, 403, true)
	t21Error(t, denied, "csrf_failed")
	t21Error(t, jsonCall(t, a, "GET", "/backups/not-a-backup/download", "", s, true, 400), "backup_invalid")
	archive, _ := a.call(t, "GET", "/backups/"+name+"/download", "", "", s, true, nil, 200, false)
	if !bytes.HasPrefix(archive, []byte("SMAILBK1")) || bytes.Contains(archive, key) {
		t.Fatal("下载不是加密备份")
	}
	jsonCall(t, a, "DELETE", "/backups/"+unused, "", s, true, 204)
	// 备份后再改资料，恢复应回到快照中的原用户名。
	jsonCall(t, a, "PUT", "/settings/profile", `{"username":"after-backup","email":"new@example.invalid","currentPassword":"`+password+`"}`, s, true, 200)
	restore := func(current, phrase string, raw []byte, want int) []byte {
		t.Helper()
		var b bytes.Buffer
		w := multipart.NewWriter(&b)
		if w.WriteField("currentPassword", current) != nil || w.WriteField("passphrase", phrase) != nil {
			t.Fatal("无法构造恢复请求")
		}
		f, err := w.CreateFormFile("file", name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write(raw); err != nil {
			t.Fatal(err)
		}
		if err = w.Close(); err != nil {
			t.Fatal(err)
		}
		response, _ := a.call(t, "POST", "/backups/restore", b.String(), w.FormDataContentType(), s, true, nil, want, false)
		return response
	}
	assertCurrentPasswordError(t, restore("bad-password", t21Pass, archive, 403))
	jsonCall(t, a, "GET", "/auth/session", "", s, false, 200)
	t21Error(t, restore(password, "incorrect-phrase-21", archive, 400), "backup_passphrase_invalid")
	b = restore(password, t21Pass, archive, 202)
	if !bytes.Contains(b, []byte(`"restartRequired":true`)) || !bytes.Contains(b, []byte("pre-restore")) {
		t.Fatal("恢复没有先备份或未提示重启")
	}
	select {
	case err = <-a.done:
		if err != nil {
			t.Fatal("恢复未正常退出")
		}
	case <-time.After(12 * time.Second):
		t.Fatal("恢复未触发退出")
	}
	restarted := startInDirectory(t, dir, true, "SMAIL_SECRET_KEY=", "SMAIL_UPDATE_CHECK=false")
	if after, err := os.ReadFile(filepath.Join(dir, "secret.key")); err != nil || !bytes.Equal(after, key) {
		t.Fatal("没有恢复原实例密钥")
	}
	jsonCall(t, restarted, "GET", "/auth/session", "", s, false, 401)
	restored := restarted.login(t, password, "", 200)
	p := decodeJSON[map[string]any](t, jsonCall(t, restarted, "GET", "/settings/profile", "", restored, false, 200))
	if p["username"] != "admin" || p["email"] != "owner@example.invalid" {
		t.Fatal("恢复的资料不属于原快照")
	}
	if strings.Contains(a.log.String(), t21Pass) {
		t.Error("日志泄露备份口令")
	}
}
