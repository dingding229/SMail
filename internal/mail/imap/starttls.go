package imap

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"strings"
)

type readingConn struct {
	net.Conn
	reader io.Reader
}

func (c readingConn) Read(b []byte) (int, error) { return c.reader.Read(b) }

// 只在这里执行明文 STARTTLS 握手。协议读取层随后包住 TLS 明文，
// 而不是改写加密记录；明文 CAPABILITY 绝不沿用到已加密会话。
func startTLS(ctx context.Context, raw net.Conn, cfg *tls.Config, trace *wireTrace) (net.Conn, error) {
	reader := bufio.NewReader(raw)
	line, err := wireLine(reader)
	if err != nil {
		return nil, err
	}
	if trace != nil {
		trace.received(line, 0, false, false)
	}
	fields := strings.Fields(string(line))
	if len(fields) < 2 || fields[0] != "*" || !strings.EqualFold(fields[1], "OK") {
		return nil, errors.New("IMAP STARTTLS 明文问候无效")
	}
	const command = "smailTLS STARTTLS\r\n"
	if _, err := io.WriteString(raw, command); err != nil {
		return nil, err
	}
	if trace != nil {
		trace.sent([]byte(command))
	}
	for i := 0; i < 32; i++ {
		line, err = wireLine(reader)
		if err != nil {
			return nil, err
		}
		if trace != nil {
			trace.received(line, 0, false, false)
		}
		fields = strings.Fields(string(line))
		if len(fields) < 2 {
			break
		}
		if fields[0] == "*" && (strings.EqualFold(fields[1], "OK") || strings.EqualFold(fields[1], "CAPABILITY")) {
			continue
		}
		if fields[0] != "smailTLS" || !strings.EqualFold(fields[1], "OK") {
			break
		}
		conn := tls.Client(readingConn{raw, reader}, cfg)
		if err := conn.HandshakeContext(ctx); err != nil {
			return nil, err
		}
		return readingConn{conn, io.MultiReader(bytes.NewReader([]byte("* OK STARTTLS completed\r\n")), conn)}, nil
	}
	return nil, errors.New("IMAP 服务器拒绝 STARTTLS")
}
