package contract

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"
)

type probeMessage struct {
	Subject     string `json:"subject"`
	MessageID   string `json:"messageId"`
	From        string `json:"from"`
	To          string `json:"to"`
	BCC         string `json:"bcc"`
	BCCPresent  bool   `json:"bccPresent"`
	Text        string `json:"text"`
	Flags       string `json:"flags"`
	Attachments []struct {
		Filename string `json:"filename"`
		Base64   string `json:"base64"`
	} `json:"attachments"`
}

func probeMail(t *testing.T, user, folder, marker string) []probeMessage {
	t.Helper()
	cmd := exec.Command("python3", "/src/test/seed/compose_probe.py", user, folder, marker)
	cmd.Env = os.Environ()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("读取隔离邮局失败: %v", err)
	}
	return decodeJSON[[]probeMessage](t, out)
}
func waitMail(t *testing.T, user, folder, marker string, count int) []probeMessage {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		v := probeMail(t, user, folder, marker)
		if len(v) == count {
			return v
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatalf("%s/%s 中标记邮件数量未达到 %d", user, folder, count)
	return nil
}
func upload(t *testing.T, a *app, s *session, name string, data []byte, want int) (string, string) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = part.Write(data); err != nil {
		t.Fatal(err)
	}
	if err = writer.Close(); err != nil {
		t.Fatal(err)
	}
	b, _ := a.call(t, "POST", "/uploads", body.String(), writer.FormDataContentType(), s, true, nil, want, false)
	if want != 201 {
		return "", ""
	}
	var r struct {
		UploadID string `json:"uploadId"`
		Filename string `json:"filename"`
	}
	if json.Unmarshal(b, &r) != nil || r.UploadID == "" {
		t.Fatal("上传结果缺少 ID")
	}
	return r.UploadID, r.Filename
}
func composeBody(account, subject string) map[string]any {
	return map[string]any{"accountId": account, "to": []map[string]string{{"address": "bob@test.local"}}, "subject": subject, "text": "中文正文 T55"}
}
func TestComposeContract(t *testing.T) {
	a := startConfigured(t, true, "SMAIL_UPLOAD_MAX_MIB=1", "SMAIL_SEND_MAX_RECIPIENTS=2", "SMAIL_SEND_PER_MINUTE=4")
	s := a.setup(t)
	account := syncAccount(t, a, s)
	a.captureCipher(t, account)
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	marker := "t55-" + hex.EncodeToString(random[:])
	t.Cleanup(func() { cleanupComposeMarker(t, marker) })
	subject := "中文主题 " + marker
	data := []byte("中文附件内容 T55\n")
	uploadID, name := upload(t, a, s, "../dir/中文附件.txt", data, 201)
	if strings.ContainsAny(name, "/\\") || strings.IndexFunc(name, unicode.IsControl) >= 0 || !strings.Contains(name, "中文附件") {
		t.Error("上传文件名没有正确清洗")
	}
	_, controlName := upload(t, a, s, "evil\u202ename.txt", []byte("control"), 201)
	if strings.IndexFunc(controlName, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) >= 0 || strings.ContainsAny(controlName, "/\\") {
		t.Error("上传控制字符未被清理")
	}
	upload(t, a, s, "large.bin", bytes.Repeat([]byte{'x'}, (1<<20)+1), 413)
	draft := composeBody(account, subject+" draft")
	draft["uploadIds"] = []string{uploadID}
	result := decodeJSON[struct {
		DraftID string `json:"draftId"`
	}](t, jsonCall(t, a, "POST", "/drafts", bodyJSON(t, draft), s, true, 201))
	if result.DraftID == "" {
		t.Fatal("创建草稿缺少 ID")
	}
	found := waitMail(t, "alice", "Drafts", marker, 1)
	if len(found[0].Attachments) != 1 || found[0].Attachments[0].Base64 != base64.StdEncoding.EncodeToString(data) {
		t.Error("草稿 MIME 附件不一致")
	}
	reopened := messageDetail(t, a, s, result.DraftID, false)
	if len(reopened.Attachments) != 1 || reopened.Attachments[0].Filename != name {
		t.Error("重新打开草稿未恢复附件")
	} else {
		blob, _ := a.call(t, "GET", "/messages/"+result.DraftID+"/attachments/"+reopened.Attachments[0].ID, "", "", s, false, nil, 200, false)
		if !bytes.Equal(blob, data) {
			t.Error("重新打开草稿附件字节不一致")
		}
	}
	draft["subject"] = subject + " draft updated"
	updated := decodeJSON[struct {
		DraftID string `json:"draftId"`
	}](t, jsonCall(t, a, "PUT", "/drafts/"+result.DraftID, bodyJSON(t, draft), s, true, 200))
	if updated.DraftID == "" {
		t.Fatal("更新草稿缺少 ID")
	}
	found = waitMail(t, "alice", "Drafts", marker, 1)
	if !strings.Contains(found[0].Subject, "updated") || len(found[0].Attachments) != 1 || found[0].Attachments[0].Base64 != base64.StdEncoding.EncodeToString(data) {
		t.Error("更新草稿后 MIME 或附件不正确")
	}
	reopened = messageDetail(t, a, s, updated.DraftID, false)
	if len(reopened.Attachments) != 1 || reopened.Attachments[0].Filename != name {
		t.Error("更新后重新打开草稿未恢复附件")
	} else {
		blob, _ := a.call(t, "GET", "/messages/"+updated.DraftID+"/attachments/"+reopened.Attachments[0].ID, "", "", s, false, nil, 200, false)
		if !bytes.Equal(blob, data) {
			t.Error("更新后草稿附件字节不一致")
		}
	}
	jsonCall(t, a, "DELETE", "/drafts/"+updated.DraftID, "", s, true, 204)
	waitMail(t, "alice", "Drafts", marker, 0)
	first := composeBody(account, subject)
	first["bcc"] = []map[string]string{{"address": "alice@test.local"}}
	first["uploadIds"] = []string{uploadID}
	send1 := decodeJSON[struct{ MessageID, Warning string }](t, jsonCall(t, a, "POST", "/send", bodyJSON(t, first), s, true, 202))
	if send1.MessageID == "" || send1.Warning != "" {
		t.Errorf("首次发信缺少 ID 或产生后续步骤警告")
	}
	received := waitMail(t, "bob", "INBOX", marker, 1)[0]
	blind := waitMail(t, "alice", "INBOX", marker, 1)[0]
	sent := waitMail(t, "alice", "Sent", marker, 1)[0]
	if blind.BCCPresent || blind.BCC != "" || blind.MessageID != send1.MessageID {
		t.Error("密送收件人邮件头包含 Bcc 或 Message-ID 不符")
	}
	if received.Subject != subject || !strings.Contains(received.Text, "中文正文 T55") || !strings.Contains(received.From, "alice@test.local") || !strings.Contains(received.To, "bob@test.local") || received.BCCPresent || received.BCC != "" || received.MessageID != send1.MessageID {
		t.Error("收件 MIME 头、中文主题、正文或 Bcc 不符合预期")
	}
	if len(received.Attachments) != 1 {
		t.Errorf("收件附件数量=%d，期望1", len(received.Attachments))
	} else {
		if received.Attachments[0].Filename != name {
			t.Errorf("收件附件名=%q，期望=%q", received.Attachments[0].Filename, name)
		}
		if received.Attachments[0].Base64 != base64.StdEncoding.EncodeToString(data) {
			t.Errorf("收件附件字节不一致：收到 base64 长度 %d，期望 %d", len(received.Attachments[0].Base64), len(base64.StdEncoding.EncodeToString(data)))
		}
	}
	if sent.MessageID != send1.MessageID {
		t.Error("Sent 邮件 Message-ID 不一致")
	}
	// 回复仅针对本测试由 mail-helper 新建的原始邮件。
	original := ownedMail(t, "send")
	origin := findMarker(t, a, s, original)
	reply := composeBody(account, "Re: "+marker+" reply")
	reply["mode"] = "reply"
	reply["inReplyToMessageId"] = origin.ID
	replyResult := decodeJSON[struct{ MessageID, Warning string }](t, jsonCall(t, a, "POST", "/send", bodyJSON(t, reply), s, true, 202))
	if replyResult.Warning != "" {
		t.Error("回复后续处理出现警告")
	}
	deadline := time.Now().Add(15 * time.Second)
	answered := false
	// 原邮件主题内含唯一标记；只读检查其服务器端 FLAGS。
	for time.Now().Before(deadline) {
		for _, m := range probeMail(t, "alice", "INBOX", original) {
			if strings.Contains(strings.ToLower(m.Flags), "\\answered") {
				answered = true
			}
		}
		if answered {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if !answered {
		t.Error("回复后原邮件没有 Answered 标记")
	}
	// 读取已有样例附件只作为转发源，不对样例执行写操作。
	baseline := messages(t, a, s, nil)
	source := bySubject(t, baseline.Items, "多附件测试")
	detail := messageDetail(t, a, s, source.ID, false)
	var part string
	for _, att := range detail.Attachments {
		if att.Filename == "sample.txt" {
			part = att.ID
		}
	}
	if part == "" {
		t.Fatal("转发源缺少附件")
	}
	forward := composeBody(account, "转发 "+marker+" forward")
	forward["mode"] = "forward"
	forward["inReplyToMessageId"] = source.ID
	forward["forwardAttachments"] = []map[string]string{{"messageId": source.ID, "attachmentId": part}}
	fr := decodeJSON[struct{ MessageID, Warning string }](t, jsonCall(t, a, "POST", "/send", bodyJSON(t, forward), s, true, 202))
	if fr.Warning != "" {
		t.Error("转发出现警告")
	}
	receivedList := waitMail(t, "bob", "INBOX", marker, 3)
	forwardFound := false
	for _, m := range receivedList {
		if m.MessageID == fr.MessageID {
			for _, att := range m.Attachments {
				if att.Filename == "sample.txt" && att.Base64 == base64.StdEncoding.EncodeToString([]byte("fixture text\n")) {
					forwardFound = true
				}
			}
		}
	}
	if !forwardFound {
		t.Error("转发附件内容不一致")
	}
	excess := composeBody(account, subject+" excess")
	excess["to"] = []map[string]string{{"address": "bob@test.local"}, {"address": "alice@test.local"}, {"address": "third@test.local"}}
	jsonCall(t, a, "POST", "/send", bodyJSON(t, excess), s, true, 422)
	// 合法的第四次提交成功，第五次应被限流；此前参数错误不得占用额度。
	jsonCall(t, a, "POST", "/send", bodyJSON(t, composeBody(account, subject+" fourth")), s, true, 202)
	_, limited := a.call(t, "POST", "/send", bodyJSON(t, composeBody(account, subject+" fifth")), "application/json", s, true, nil, 429, false)
	if delay, err := strconv.Atoi(limited.Header.Get("Retry-After")); err != nil || delay < 1 {
		t.Error("发信限流缺少有效 Retry-After")
	}
	sentMessages := waitMail(t, "alice", "Sent", marker, 4)
	copies := 0
	for _, m := range sentMessages {
		if m.MessageID == send1.MessageID {
			copies++
		}
	}
	if copies != 1 {
		t.Errorf("原信已发送副本数量=%d，期望1", copies)
	}
	fmt.Println("发信、草稿及远端 MIME 验证完成")
}
