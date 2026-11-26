package imap

import (
	"bufio"
	"bytes"
	"errors"
	"net"
	"strconv"
	"strings"
)

const maxWireLine = 1 << 20

var errWireLine = errors.New("IMAP 协议行超过限制")

func wireLine(r *bufio.Reader) ([]byte, error) {
	line, err := r.ReadSlice('\n')
	if !errors.Is(err, bufio.ErrBufferFull) {
		return line, err
	}
	out := append([]byte(nil), line...)
	for errors.Is(err, bufio.ErrBufferFull) {
		line, err = r.ReadSlice('\n')
		if len(out)+len(line) > maxWireLine {
			return nil, errWireLine
		}
		out = append(out, line...)
	}
	return out, err
}

// literalMarker 仅识别行尾且位于引号之外的 literal 标记。
func literalMarker(line []byte) (int64, bool) {
	v := bytes.TrimRight(line, "\r\n")
	if len(v) < 3 || v[len(v)-1] != '}' {
		return 0, false
	}
	i := bytes.LastIndexByte(v, '{')
	if i < 0 {
		return 0, false
	}
	// 防止把普通 atom 的 {数字} 后缀误当成 literal，例如自定义扩展名称。
	boundary := i
	if boundary > 0 && v[boundary-1] == '~' {
		boundary--
	}
	if boundary > 0 && !bytes.ContainsRune([]byte(" (\t"), rune(v[boundary-1])) {
		return 0, false
	}
	quoted, escaped := false, false
	for _, c := range v[:i] {
		if escaped {
			escaped = false
			continue
		}
		if quoted && c == '\\' {
			escaped = true
		} else if c == '"' {
			quoted = !quoted
		}
	}
	if quoted {
		return 0, false
	}
	n := bytes.TrimSuffix(v[i+1:len(v)-1], []byte("+"))
	if len(n) == 0 {
		return 0, false
	}
	for _, c := range n {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	count, err := strconv.ParseInt(string(n), 10, 64)
	return count, err == nil
}

func fetchList(line []byte) (int, bool) {
	if !bytes.HasPrefix(line, []byte("* ")) {
		return 0, false
	}
	i := 2
	for i < len(line) && line[i] >= '0' && line[i] <= '9' {
		i++
	}
	if i == 2 || len(line) < i+8 || !bytes.EqualFold(line[i:i+8], []byte(" FETCH (")) {
		return 0, false
	}
	return i + 8, true
}

func statusLine(line []byte) bool {
	first, tail, ok := bytes.Cut(line, []byte(" "))
	if !ok || bytes.Equal(first, []byte("+")) {
		return true
	}
	if !bytes.Equal(first, []byte("*")) {
		return true
	}
	field, _, _ := bytes.Cut(tail, []byte(" "))
	switch strings.ToUpper(string(bytes.TrimRight(field, "\r\n"))) {
	case "OK", "NO", "BAD", "BYE", "PREAUTH":
		return true
	}
	return false
}

type wireConn struct {
	net.Conn
	in                  *bufio.Reader
	trace               *wireTrace
	remaining           int64
	continuation, fetch bool
	pending             []byte
}

func newWireConn(conn net.Conn, trace *wireTrace) *wireConn {
	return &wireConn{Conn: conn, in: bufio.NewReaderSize(conn, 16<<10), trace: trace}
}

func (c *wireConn) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for len(c.pending) == 0 {
		if c.remaining > 0 {
			if int64(len(p)) > c.remaining {
				p = p[:int(c.remaining)]
			}
			n, err := c.in.Read(p)
			c.remaining -= int64(n)
			return n, err
		}
		line, err := wireLine(c.in)
		if err != nil {
			return 0, err
		}
		first := !c.continuation
		start, isFetch := fetchList(line)
		if first {
			c.fetch = isFetch
		}
		n, lit := literalMarker(line)
		lit = lit && (!first || !statusLine(line))
		if c.trace != nil {
			c.trace.received(line, n, lit, !first)
		}
		c.continuation = lit
		if lit {
			c.remaining = n
		}
		if c.fetch {
			// 空 FETCH 不携带任何更新，也不能冒充一条有 UID 的查询结果。
			if first && bytes.Equal(bytes.TrimSpace(line[start:]), []byte(")")) {
				continue
			}
			line = trimFetchClosers(line)

		}
		c.pending = line
	}
	n := copy(p, c.pending)
	c.pending = c.pending[n:]
	return n, nil
}

func (c *wireConn) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	if c.trace != nil && n > 0 {
		c.trace.sent(p[:n])
	}
	return n, err
}

// 规范化 FETCH 语法内的多余分隔空白，不触碰带引号的值。
func trimFetchClosers(line []byte) []byte {
	if !bytes.Contains(line, []byte(" )")) && !bytes.Contains(line, []byte("\t)")) {
		return line
	}
	quoted, escaped := false, false
	out := line[:0]
	for _, ch := range line {
		if escaped {
			escaped = false
		} else if quoted && ch == '\\' {
			escaped = true
		} else if ch == '"' {
			quoted = !quoted
		}
		if !quoted && ch == ')' {
			out = bytes.TrimRight(out, " \t")
		}
		out = append(out, ch)
	}
	return out
}
