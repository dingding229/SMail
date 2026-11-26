package imap

import (
	"bytes"
	"log/slog"
	"strings"
	"sync/atomic"
	"unicode"

	"smail/internal/otp"
)

type wireTrace struct {
	log          *slog.Logger
	auth         atomic.Bool
	out          []byte
	overflow     bool
	remaining    int64
	continuation bool
}

func (t *wireTrace) write(direction, line string) {
	line = otp.Redact(line)
	line = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, line)
	runes := []rune(line)
	if len(runes) > 300 {
		line = string(runes[:299]) + "…"
	}
	t.log.Debug("IMAP 协议追踪", "direction", direction, "line", line)
}
func (t *wireTrace) literal(direction string, n int64) {
	t.log.Debug("IMAP literal 已隐藏", "direction", direction, "bytes", n)
}
func (t *wireTrace) received(line []byte, n int64, lit, continuation bool) {
	v := strings.TrimRight(string(line), "\r\n")
	// 状态说明和 SASL challenge 均不可信，可能回显凭据。
	upper := strings.ToUpper(v)
	if t.auth.Load() || continuation || statusLine(line) || strings.Contains(upper, "ENVELOPE") || strings.Contains(upper, "BODY[") || strings.Contains(upper, "BINARY[") || strings.Contains(upper, "RFC822 ") || strings.Contains(upper, "RFC822.TEXT") || strings.Contains(upper, "RFC822.HEADER") {
		v = "[REDACTED]"
	}
	t.write("receive", v)
	if lit {
		t.literal("receive", n)
	}
}
func (t *wireTrace) sent(data []byte) {
	for len(data) > 0 {
		if t.remaining > 0 {
			n := min(int64(len(data)), t.remaining)
			t.remaining -= n
			data = data[int(n):]
			continue
		}
		end := bytes.IndexByte(data, '\n')
		part := data
		if end >= 0 {
			part = data[:end+1]
		}
		// 超长发送行仅留最后一段用于判断 literal 标记，不输出截断行内容。
		if len(part) > maxWireLine || len(t.out)+len(part) > maxWireLine {
			t.overflow = true
			if len(part) > 128 {
				part = part[len(part)-128:]
			}
			t.out = t.out[:0]
		}
		t.out = append(t.out, part...)
		if end < 0 {
			return
		}
		v := strings.TrimRight(string(t.out), "\r\n")
		_, rest, _ := strings.Cut(v, " ")
		command, _, _ := strings.Cut(rest, " ")
		switch strings.ToUpper(command) {
		case "LOGIN", "AUTHENTICATE":
			v = strings.ToUpper(command) + " [REDACTED]"
		default:
			if t.auth.Load() || t.overflow || !t.continuation && command == "" {
				v = "[REDACTED]"
			}
		}
		t.write("send", v)
		n, lit := literalMarker(t.out)
		t.continuation = lit
		if lit {
			t.remaining = n
			t.literal("send", n)
		}
		t.out = t.out[:0]
		t.overflow = false
		data = data[end+1:]
	}
}
