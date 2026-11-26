package transport

import (
	"context"
	"errors"
	"io"
	"net"
	"strconv"
	"strings"
	"syscall"
	"unicode"

	"github.com/emersion/go-imap/v2"
	smtp "github.com/emersion/go-smtp"
)

// UpstreamCause 只输出状态码和固定的解析错误分类。上游自由文本可能回显凭据或正文。
func UpstreamCause(err error) string {
	var classified *diagnosedFailure
	var failure *Failure
	var imapErr *imap.Error
	var smtpErr *smtp.SMTPError
	var netErr net.Error
	var cause string
	switch {
	case err == nil:
		return "unknown"
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		cause = "timeout"
	case errors.Is(err, context.Canceled):
		cause = "canceled"
	case errors.As(err, &classified):
		cause = classified.cause
	case errors.As(err, &failure):
		switch failure.Code {
		case AuthFailed, ConnectFailed, TLSFailed, TimedOut:
			cause = string(failure.Code)
		default:
			cause = "transport_failure"
		}
	case errors.As(err, &imapErr):
		cause = "imap status"
		switch imapErr.Type {
		case imap.StatusResponseTypeNo, imap.StatusResponseTypeBad, imap.StatusResponseTypeBye:
			cause += " " + string(imapErr.Type)
		}
		switch string(imapErr.Code) {
		case "AUTHENTICATIONFAILED", "AUTHORIZATIONFAILED", "UNAVAILABLE", "NONEXISTENT", "NOPERM", "OVERQUOTA", "SERVERBUG", "CLIENTBUG", "ALERT", "TRYCREATE", "LIMIT":
			cause += " [" + string(imapErr.Code) + "]"
		}
	case errors.As(err, &smtpErr):
		if smtpErr.Code < 100 || smtpErr.Code > 599 {
			cause = "smtp status"
		} else {
			cause = "smtp " + strconv.Itoa(smtpErr.Code)
		}
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, net.ErrClosed), errors.Is(err, syscall.ECONNRESET), errors.Is(err, syscall.EPIPE):
		cause = "connection_closed"
	default:
		// 解析器错误含有来自远端的 got 值；只保留已知语法分类。
		text := err.Error()
		switch {
		case strings.Contains(text, `imapwire: expected msg-att name, got ")"`):
			cause = `in response-data: imapwire: expected msg-att name, got ")"`
		case strings.Contains(text, "imapwire:"):
			cause = "imapwire: malformed response"
		default:
			cause = "upstream_failure"
		}
	}
	return clipCause(cause)
}

type diagnosedFailure struct {
	error
	cause string
}

func (e *diagnosedFailure) Unwrap() error { return e.error }

// ClassifyIMAP 保存可安全记录的解析分类，不保留服务器原文或原始错误。
func ClassifyIMAP(err error, code Code) error {
	classified := Classify(err, code)
	cause := UpstreamCause(err)
	if strings.HasPrefix(cause, "imapwire:") || strings.HasPrefix(cause, "in response-data:") || strings.HasPrefix(cause, "imap status") {
		return &diagnosedFailure{classified, cause}
	}
	return classified
}

func clipCause(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	runes := []rune(s)
	if len(runes) > 200 {
		return string(runes[:199]) + "…"
	}
	return s
}
