package contract

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"
)

type folder struct {
	ID        string `json:"id"`
	AccountID string `json:"accountId"`
	Path      string `json:"path"`
	Role      string `json:"role"`
}
type message struct {
	ID             string `json:"id"`
	AccountID      string `json:"accountId"`
	FolderID       string `json:"folderId"`
	Subject        string `json:"subject"`
	HasAttachments bool   `json:"hasAttachments"`
	Flags          struct {
		Seen    bool `json:"seen"`
		Flagged bool `json:"flagged"`
	} `json:"flags"`
}
type pageResult struct {
	Items []message `json:"items"`
	Next  *string   `json:"nextCursor"`
}
type detail struct {
	HTML        *string `json:"html"`
	Text        *string `json:"text"`
	Attachments []struct {
		ID          string `json:"id"`
		Filename    string `json:"filename"`
		ContentType string `json:"contentType"`
	} `json:"attachments"`
}

func mailCommand(args ...string) (string, error) {
	cmd := exec.Command("/src/test/scripts/mail-helper.sh", args...)
	cmd.Env = append(os.Environ(), "SMAIL_MAIL_DIRECT=1", "SMAIL_MAIL_HOST="+os.Getenv("SMAIL_T54_MAIL_HOST"), "SMAIL_MAIL_HELPER=/src/test/seed/mail_helper.py")
	b, e := cmd.CombinedOutput()
	return strings.TrimSpace(string(b)), e
}
func ownedMail(t *testing.T, kind string) string {
	t.Helper()
	m, e := mailCommand(kind)
	if e != nil {
		t.Fatalf("投递标记邮件失败: %s", m)
	}
	t.Cleanup(func() {
		for _, f := range []string{"INBOX", "Trash"} {
			if out, e := mailCommand("clean", m, f); e != nil && !(f == "Trash" && strings.Contains(out, "无法打开目标文件夹")) {
				t.Errorf("清理标记邮件 %s 失败：%s", f, out)
			}
		}
	})
	return m
}
func expectMail(t *testing.T, marker, folder, state string) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if _, e := mailCommand("assert", marker, folder, state); e == nil {
			return
		}
		time.Sleep(300 * time.Millisecond)
	}
	t.Errorf("远端邮件状态未达到 %s/%s", folder, state)
}
func decodeJSON[T any](t *testing.T, b []byte) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}
func messages(t *testing.T, a *app, s *session, q url.Values) pageResult {
	t.Helper()
	p := "/messages"
	if len(q) > 0 {
		p += "?" + q.Encode()
	}
	return decodeJSON[pageResult](t, jsonCall(t, a, "GET", p, "", s, false, 200))
}
func findMarker(t *testing.T, a *app, s *session, marker string) message {
	t.Helper()
	deadline := time.Now().Add(45 * time.Second)
	for time.Now().Before(deadline) {
		p := messages(t, a, s, url.Values{"q": {marker}})
		for _, m := range p.Items {
			if strings.Contains(m.Subject, marker) {
				return m
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Fatalf("没有同步到测试标记 %s", marker)
	return message{}
}
func messageDetail(t *testing.T, a *app, s *session, id string, remote bool) detail {
	t.Helper()
	p := "/messages/" + id
	if remote {
		p += "?allowRemoteImages=true"
	}
	return decodeJSON[detail](t, jsonCall(t, a, "GET", p, "", s, false, 200))
}
func syncAccount(t *testing.T, a *app, s *session) string {
	t.Helper()
	input := accountInput()
	host := os.Getenv("SMAIL_T54_MAIL_HOST")
	if host == "" {
		t.Fatal("未提供隔离邮局")
		return ""
	}
	for _, p := range []string{"imap", "smtp"} {
		input[p].(map[string]any)["host"] = host
	}
	b := jsonCall(t, a, "POST", "/accounts", bodyJSON(t, input), s, true, 201)
	var v struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(b, &v) != nil || v.ID == "" {
		t.Fatal("创建测试账户失败")
	}
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		b = jsonCall(t, a, "GET", "/accounts/"+v.ID, "", s, false, 200)
		var state struct {
			Last *string `json:"lastSyncAt"`
		}
		json.Unmarshal(b, &state)
		if state.Last != nil {
			return v.ID
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Fatal("账户首次同步超时")
	return ""
}
func bySubject(t *testing.T, all []message, fragment string) message {
	t.Helper()
	for _, m := range all {
		if strings.Contains(m.Subject, fragment) {
			return m
		}
	}
	t.Fatalf("未找到样例主题 %s", fragment)
	return message{}
}
func TestMessagesAndSecurity(t *testing.T) {
	a := start(t)
	a.call(t, "GET", "/health", "", "", nil, false, nil, 200, false)
	s := a.setup(t)
	account := syncAccount(t, a, s)
	folders := decodeJSON[[]folder](t, jsonCall(t, a, "GET", "/folders", "", s, false, 200))
	filtered := decodeJSON[[]folder](t, jsonCall(t, a, "GET", "/folders?accountId="+account, "", s, false, 200))
	if len(folders) == 0 || len(filtered) == 0 {
		t.Fatal("未同步文件夹")
	}
	inbox := ""
	for _, f := range filtered {
		if f.AccountID != account {
			t.Error("文件夹账户过滤无效")
		}
		if f.Role == "inbox" {
			inbox = f.ID
		}
	}
	if inbox == "" {
		t.Fatal("未找到收件箱")
	}
	baseline := messages(t, a, s, url.Values{"role": {"inbox"}, "limit": {"200"}})
	if len(baseline.Items) < 12 {
		t.Fatalf("首轮同步邮件不足：%d", len(baseline.Items))
	}
	for _, q := range []url.Values{{"accountId": {account}}, {"folderId": {inbox}}, {"role": {"all"}}, {"role": {"starred"}}, {"unread": {"true"}}, {"starred": {"true"}}, {"hasAttachments": {"true"}}, {"limit": {"200"}}} {
		result := messages(t, a, s, q)
		if q.Get("accountId") != "" || q.Get("folderId") != "" || q.Get("role") == "all" {
			if len(result.Items) < len(baseline.Items) {
				t.Error("账户、文件夹或 all 过滤遗漏邮件")
			}
		}
		if q.Get("hasAttachments") == "true" && len(result.Items) == 0 {
			t.Error("附件过滤未返回已知附件")
		}
		for _, m := range result.Items {
			if q.Get("accountId") != "" && m.AccountID != account {
				t.Error("账户过滤错误")
			}
			if q.Get("folderId") != "" && m.FolderID != inbox {
				t.Error("文件夹过滤错误")
			}
			if q.Get("unread") == "true" && m.Flags.Seen {
				t.Error("未读过滤返回已读邮件")
			}
			if (q.Get("starred") == "true" || q.Get("role") == "starred") && !m.Flags.Flagged {
				t.Error("星标过滤返回未加星邮件")
			}
			if q.Get("hasAttachments") == "true" && !m.HasAttachments {
				t.Error("附件过滤返回无附件邮件")
			}
		}
	}
	// 上限以契约 schema 与真实服务共同检查，不豁免未声明错误。
	a.call(t, "GET", "/messages?limit=201", "", "", s, false, nil, 400, true)
	for _, q := range []string{"纯", "纯文", "测试", "HTML"} {
		p := messages(t, a, s, url.Values{"q": {q}})
		if len(p.Items) == 0 {
			t.Errorf("搜索 %q 未找到样例", q)
		}
	}
	all := map[string]bool{}
	cursor := ""
	for steps := 0; steps < 100; steps++ {
		q := url.Values{"role": {"inbox"}, "limit": {"3"}}
		if cursor != "" {
			q.Set("cursor", cursor)
		}
		p := messages(t, a, s, q)
		for _, m := range p.Items {
			if all[m.ID] {
				t.Error("游标结果重复")
			}
			all[m.ID] = true
		}
		if p.Next == nil || *p.Next == "" {
			break
		}
		if *p.Next == cursor {
			t.Fatal("游标没有推进")
		}
		cursor = *p.Next
	}
	if len(all) != len(baseline.Items) {
		t.Errorf("游标分页数量 %d != %d", len(all), len(baseline.Items))
	}
	plain := bySubject(t, baseline.Items, "纯文本测试")
	d := messageDetail(t, a, s, plain.ID, false)
	if d.Text == nil || *d.Text == "" {
		t.Error("纯文本详情缺失")
	}
	htmlMail := bySubject(t, baseline.Items, "HTML 与外链图片")
	hd := messageDetail(t, a, s, htmlMail.ID, false)
	if hd.HTML == nil || strings.Contains(*hd.HTML, "https://example.invalid/tracker.png") {
		t.Error("默认未拦截外链图片")
	}
	a.call(t, "GET", "/messages/not-exist", "", "", s, false, nil, 404, false)
	raw, rr := a.call(t, "GET", "/messages/"+plain.ID+"/raw", "", "", s, false, nil, 200, false)
	if !strings.HasPrefix(rr.Header.Get("Content-Type"), "message/rfc822") || rr.Header.Get("Content-Disposition") == "" || !bytes.Contains(raw, []byte("Message-ID:")) {
		t.Error("原文响应头或内容不正确")
	}
	threadRoot := bySubject(t, baseline.Items, "讨论：测试线程")
	thread := decodeJSON[[]message](t, jsonCall(t, a, "GET", "/messages/"+threadRoot.ID+"/thread", "", s, false, 200))
	// 契约返回“其他邮件”，不包含当前邮件本身。
	counterpart := ""
	for _, m := range baseline.Items {
		if m.ID != threadRoot.ID && strings.Contains(m.Subject, "讨论：测试线程") {
			counterpart = m.ID
		}
	}
	foundCounterpart := false
	for _, m := range thread {
		if m.ID == counterpart {
			foundCounterpart = true
		}
	}
	if counterpart == "" || !foundCounterpart {
		t.Error("回复链缺少另一封样例邮件")
	}
	attachmentMail := bySubject(t, baseline.Items, "多附件测试")
	ad := messageDetail(t, a, s, attachmentMail.ID, false)
	if len(ad.Attachments) < 2 {
		t.Fatal("多附件样例未解析")
	}
	var attachID string
	for _, att := range ad.Attachments {
		if att.Filename == "sample.txt" {
			attachID = att.ID
		}
	}
	if attachID == "" {
		t.Fatal("缺少文本附件")
	}
	attPath := "/messages/" + attachmentMail.ID + "/attachments/" + attachID
	_, ar := a.call(t, "GET", attPath+"?inline=true", "", "", s, false, nil, 200, false)
	disp := ar.Header.Get("Content-Disposition")
	if !strings.Contains(strings.ToLower(disp), "attachment") || !strings.Contains(strings.ToLower(disp), "filename*=") || ar.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("非图片附件响应头错误: %s", disp)
	}
	owned := ownedMail(t, "send")
	om := findMarker(t, a, s, owned)
	jsonCall(t, a, "PATCH", "/messages/"+om.ID, `{"seen":true,"flagged":true}`, s, true, 204)
	expectMail(t, owned, "INBOX", "seen")
	star := messages(t, a, s, url.Values{"role": {"starred"}})
	found := false
	for _, m := range star.Items {
		if m.ID == om.ID {
			found = true
		}
	}
	if !found {
		t.Error("星标视图未找到自建邮件")
	}
	batch := bodyJSON(t, map[string]any{"ids": []string{om.ID}, "action": "markUnread"})
	br := decodeJSON[struct {
		Succeeded []string `json:"succeeded"`
		Failed    []any    `json:"failed"`
	}](t, jsonCall(t, a, "POST", "/messages/batch", batch, s, true, 200))
	if len(br.Succeeded) != 1 || len(br.Failed) != 0 {
		t.Error("批量标记未读失败")
	}
	expectMail(t, owned, "INBOX", "unseen")
	xss := ownedMail(t, "send-xss")
	xm := findMarker(t, a, s, xss)
	xd := messageDetail(t, a, s, xm.ID, false)
	if xd.HTML == nil {
		t.Fatal("XSS 样例无 HTML")
	}
	checkSanitized(t, *xd.HTML, false)
	xr := messageDetail(t, a, s, xm.ID, true)
	if xr.HTML == nil {
		t.Fatal("XSS 样例无远程图片 HTML")
	}
	checkSanitized(t, *xr.HTML, true)
	signed := extractURL(t, *xr.HTML, "/attachments/")
	proxy := extractURL(t, *xr.HTML, "/proxy/image")
	testSigned(t, a, s, signed, proxy)
	testSSRFProxy(t, a)
	jsonCall(t, a, "DELETE", "/messages/"+om.ID, "", s, true, 204)
	expectMail(t, owned, "Trash", "unseen")
}

func checkSanitized(t *testing.T, value string, remote bool) {
	t.Helper()
	lower := strings.ToLower(value)
	for _, bad := range []string{"<script", "javascript:", "<base", "<meta", "<iframe", "<form", "<svg", "data:text/html", "expression(", "onerror=", "onload=", "onloadstart="} {
		if strings.Contains(lower, bad) {
			t.Errorf("清洗后保留危险内容：%s", bad)
		}
	}
	if strings.Contains(lower, "https://example.invalid/") {
		t.Error("HTML 暴露外链原始 URL")
	}
	if remote && !strings.Contains(value, "/api/v1/proxy/image?") {
		t.Error("允许外链后缺少签名代理 URL")
	}
	if !strings.Contains(value, "/attachments/") || !strings.Contains(value, "sig=") || !strings.Contains(value, "exp=") {
		t.Error("CID 图片未改写为带签名的附件 URL")
	}
	doc, e := html.Parse(strings.NewReader(value))
	if e != nil {
		t.Fatal(e)
	}
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode {
			for _, a := range n.Attr {
				key := strings.ToLower(a.Key)
				val := strings.ToLower(a.Val)
				if key == "srcset" {
					for _, candidate := range strings.Split(a.Val, ",") {
						fields := strings.Fields(candidate)
						if len(fields) == 0 || !remote || !strings.HasPrefix(fields[0], "/api/v1/proxy/image?") || !strings.Contains(fields[0], "sig=") || !strings.Contains(fields[0], "exp=") {
							t.Error("srcset 包含未签名或未代理来源")
						}
					}
				}
				if strings.HasPrefix(key, "on") || strings.Contains(val, "javascript:") || strings.Contains(val, "data:text/html") || key == "style" && (strings.Contains(val, "expression") || strings.Contains(val, "url(")) {
					t.Errorf("清洗后保留危险属性：%s", key)
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			visit(c)
		}
	}
	visit(doc)
}
func extractURL(t *testing.T, value, part string) string {
	t.Helper()
	doc, e := html.Parse(strings.NewReader(value))
	if e != nil {
		t.Fatal(e)
	}
	var found string
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		for _, a := range n.Attr {
			if strings.Contains(a.Val, part) {
				found = a.Val
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			visit(c)
		}
	}
	visit(doc)
	if found == "" {
		t.Fatalf("找不到媒体 URL %s", part)
	}
	return found
}
func signURL(a *app, path string, params url.Values, expiry int64) string {
	zero := make([]byte, 32)
	extract := hmac.New(sha256.New, zero)
	extract.Write(a.secret[:])
	expand := hmac.New(sha256.New, extract.Sum(nil))
	expand.Write([]byte("smail/media-url/v1"))
	expand.Write([]byte{1})
	key := expand.Sum(nil)
	exp := fmt.Sprint(expiry)
	mac := hmac.New(sha256.New, key)
	fmt.Fprintf(mac, "GET\n%s\n%s\n%s", path, params.Encode(), exp)
	v := url.Values{}
	for k, vv := range params {
		v[k] = append([]string(nil), vv...)
	}
	v.Set("exp", exp)
	v.Set("sig", base64.RawURLEncoding.EncodeToString(mac.Sum(nil)))
	return path + "?" + v.Encode()
}
func testSigned(t *testing.T, a *app, s *session, attachment, proxy string) {
	t.Helper()
	att, e := url.Parse(attachment)
	if e != nil {
		t.Fatal(e)
	}
	ap := strings.TrimPrefix(att.Path, "/api/v1")
	p, e := url.Parse(proxy)
	if e != nil {
		t.Fatal(e)
	}
	_, r := a.call(t, "GET", ap+"?"+att.RawQuery, "", "", nil, false, nil, 200, false)
	if r.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Error("签名附件缺少 nosniff")
	}
	a.call(t, "GET", ap, "", "", nil, false, nil, 401, false)
	q := att.Query()
	q.Set("sig", strings.Repeat("A", 43))
	a.call(t, "GET", ap+"?"+q.Encode(), "", "", nil, false, nil, 403, false)
	expired := signURL(a, att.Path, url.Values{"inline": {"true"}}, time.Now().Unix()-1)
	a.call(t, "GET", strings.TrimPrefix(expired, "/api/v1"), "", "", nil, false, nil, 403, false)
	// 无 Cookie 的有效代理签名进入获取上游阶段，example.invalid 无法解析，预期 502，不等价于公网图片 200。
	a.call(t, "GET", strings.TrimPrefix(p.Path, "/api/v1")+"?"+p.RawQuery, "", "", nil, false, nil, 502, false)
	pq := p.Query()
	pq.Set("sig", strings.Repeat("A", 43))
	a.call(t, "GET", "/proxy/image?"+pq.Encode(), "", "", nil, false, nil, 403, false)
	pq = p.Query()
	pq.Set("url", "http://127.0.0.1/")
	a.call(t, "GET", "/proxy/image?"+pq.Encode(), "", "", nil, false, nil, 403, false)
	pq = p.Query()
	pq.Set("sig", att.Query().Get("sig"))
	a.call(t, "GET", "/proxy/image?"+pq.Encode(), "", "", nil, false, nil, 403, false)
	eq := signURL(a, p.Path, url.Values{"url": {p.Query().Get("url")}}, time.Now().Unix()-1)
	a.call(t, "GET", strings.TrimPrefix(eq, "/api/v1"), "", "", nil, false, nil, 403, false)
	_ = s
}
func testSSRFProxy(t *testing.T, a *app) {
	t.Helper()
	w := newPacketWatch(t)
	defer w.Close()
	ip, err := net.ResolveIPAddr("ip4", contractMailHost())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		target string
		ip     net.IP
	}{{"http://127.0.0.1:24681/", net.ParseIP("127.0.0.1")}, {"http://169.254.169.254:24681/", net.ParseIP("169.254.169.254")}, {"http://" + net.JoinHostPort(contractMailHost(), "24681") + "/", ip.IP}, {"file:///etc/passwd", nil}} {
		t.Run("SSRF_"+tc.target, func(t *testing.T) {
			before := w.count(tc.ip, 24681)
			signed := signURL(a, "/api/v1/proxy/image", url.Values{"url": {tc.target}}, time.Now().Unix()+300)
			a.call(t, "GET", strings.TrimPrefix(signed, "/api/v1"), "", "", nil, false, nil, 403, false)
			time.Sleep(100 * time.Millisecond)
			if tc.ip != nil && w.count(tc.ip, 24681) != before {
				t.Error("受限地址收到 TCP SYN")
			}
		})
	}
}
func TestProxyRedirectToPrivate(t *testing.T) {
	t.Skip("需要可控公网重定向源；当前环境无法安全证明已经访问并跟随重定向")
}
