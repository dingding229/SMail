package imap

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strings"
	"testing"
)

func TestWireNormalizationPreservesLiteralsAndTraceRedacts(t *testing.T) {
	var logs bytes.Buffer
	trace := &wireTrace{log: slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))}
	const password = "fixture-private-password"
	const token = "fixture-private-token"
	const otpCode = "482913"
	const body = "fixture-private-body\r\n* 9 FETCH (UID 123 )\r\n)\x00\r\n"
	trace.auth.Store(true)
	trace.sent([]byte("A1 LOGIN \"alice@fixture.test\" "))
	trace.sent([]byte(password + "\r\nA2 AUTHENTICATE XOAUTH2 " + token + "\r\n"))
	trace.sent([]byte(token + "\r\n"))
	trace.received([]byte("+ "+token+"\r\n"), 0, false, false)
	// 同步 literal 形式的 LOGIN，密码中的换行也不是协议行。
	trace.sent([]byte(fmt.Sprintf("A3 LOGIN alice {5}\r\napp\r\n {%d}\r\n", len(password))))
	trace.sent([]byte(password + "\r\n"))
	trace.auth.Store(false)
	trace.sent([]byte(fmt.Sprintf("A4 APPEND INBOX {%d+}\r\n%s\r\n", len(body), body)))
	client, server := net.Pipe()
	defer client.Close()
	go func() {
		defer server.Close()
		_, _ = io.WriteString(server, "* CAPABILITY X-{5}\r\n* 1 FETCH ()\r\n* 2 FETCH (   )\r\n* 1 FETCH (UID 5 )\r\n")
		_, _ = fmt.Fprintf(server, "* 1 FETCH (UID 5 BODY[] {%d}\r\n%s FLAGS (\\Seen ) )\r\n", len(body), body)
		_, _ = io.WriteString(server, "* 1 FETCH (UID 5 BODY[] \"fixture-private-quoted-body\" )\r\n")
		_, _ = io.WriteString(server, "* 1 FETCH (UID 5 ENVELOPE (\""+otpCode+strings.Repeat("甲", 400)+"\" NIL) )\r\nA OK status "+password+" {99}\r\n")
	}()
	data, err := io.ReadAll(newWireConn(client, trace))
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("* CAPABILITY X-{5}\r\n* 1 FETCH (UID 5)\r\n* 1 FETCH (UID 5 BODY[] {%d}\r\n%s FLAGS (\\Seen))\r\n", len(body), body)
	if !bytes.HasPrefix(data, []byte(want)) || !strings.HasSuffix(string(data), "A OK status "+password+" {99}\r\n") {
		t.Fatal("FETCH 修复改变了 literal 或非 FETCH 响应")
	}
	for _, secret := range []string{password, token, otpCode, "fixture-private-body", "fixture-private-quoted-body"} {
		if strings.Contains(logs.String(), secret) {
			t.Fatal("日志泄露凭据或正文")
		}
	}
	if !strings.Contains(logs.String(), "AUTHENTICATE [REDACTED]") || !strings.Contains(logs.String(), "LOGIN [REDACTED]") || !strings.Contains(logs.String(), "IMAP literal 已隐藏") {
		t.Fatal("缺少脱敏诊断")
	}
	for _, line := range strings.Split(strings.TrimSpace(logs.String()), "\n") {
		var row struct {
			Line string `json:"line"`
		}
		if err := json.Unmarshal([]byte(line), &row); err != nil || len([]rune(row.Line)) > 300 {
			t.Fatal("追踪行超过 300 字符")
		}
	}
}
