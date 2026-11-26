// Package otp 从合成的邮件文本提取短期验证码，不访问外部服务。
package otp

import (
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const TextLimit = 4096

type Otp struct {
	Code      string    `json:"code"`
	ExpiresAt time.Time `json:"expiresAt"`
}

var (
	keyword   = regexp.MustCompile(`(?i)验证码|校验码|动态密码|动态码|确认码|安全码|登录码|认证码|\b(?:verification\s+code|security\s+code|one[- ]time(?:\s+(?:verification\s+code|passcode|password|code|pin))?|otp|passcode|login\s+code|sign[- ]in\s+code|confirmation\s+code|your\s+code|pin)\b`)
	unrelated = regexp.MustCompile(`(?i)订单(?:号|编号)?|单号|邮编|邮政编码|发票(?:号|编号)?|运单|流水号|交易号|\b(?:order|invoice|tracking|shipment|postal\s+code|zip(?:\s+code)?|reference\s+(?:number|no)|phone|mobile)\b`)
	token     = regexp.MustCompile(`[A-Za-z0-9_]+(?:-[A-Za-z0-9_]+)*`)
	excluded  = regexp.MustCompile(`(?i)(?:[a-z][a-z0-9+.-]*://|www\.|mailto:)[^\s<>"'，。；、）]+|(?:[\pL0-9.!#$%&'*+/=?^_` + "`" + `{|}~-]+)@[\pL0-9.-]+|(?:[$¥￥€£]|\b(?:USD|CNY|RMB|EUR)\b)\s*[0-9][0-9.,]*|[0-9][0-9.,]*\s*(?:元|美元|\b(?:USD|CNY|RMB|EUR)\b)|[0-9]+(?:[.,:/][0-9]+)+|[0-9]{2,4}[-/][0-9]{1,2}[-/][0-9]{1,4}|\([0-9]{2,4}\)\s*[0-9]{3,4}[- ]?[0-9]{4}|\b[0-9]{3}[- ][0-9]{3,4}[- ][0-9]{4}\b`)
	duration  = regexp.MustCompile(`(?i)([0-9]{1,8})\s*分钟\s*(?:内有效|后过期)|\b(?:valid\s+for|expires\s+in)\s+([0-9]{1,8})\s+minutes?\b`)
)

// Prefix 保留固定字节预算内的完整 Unicode 字符。
func Prefix(s string) string {
	if len(s) <= TextLimit {
		return s
	}
	n := TextLimit
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

func codeShape(s string) bool {
	length, hyphens, letters, digits := 0, 0, 0, 0
	for _, c := range s {
		switch {
		case c == '-':
			hyphens++
			continue
		case c >= '0' && c <= '9':
			digits++
		case c >= 'A' && c <= 'Z':
			letters++
		default:
			return false
		}
		length++
	}
	return hyphens <= 1 && length <= 8 && digits > 0 && (letters == 0 && length >= 4 || letters > 0 && length >= 6)
}

// Extract 只取主题和有限前缀；等距离的不同验证码不做猜测。
func Extract(subject, text string, received time.Time) (*Otp, bool) {
	text = Prefix(text)
	best, bestDistance, ambiguous := "", 61, false
	value := Prefix(subject) + "\n" + text
	labels := keyword.FindAllStringIndex(value, -1)
	if len(labels) == 0 {
		return nil, false
	}
	blocks := excluded.FindAllStringIndex(value, -1)
	validity := duration.FindAllStringIndex(value, -1)
	noise := unrelated.FindAllStringIndex(value, -1)
	for _, idx := range token.FindAllStringIndex(value, -1) {
		code := value[idx[0]:idx[1]]
		if !codeShape(code) || dateNumber(value, idx, code) || overlaps(idx, blocks) || overlaps(idx, labels) || overlaps(idx, validity) {
			continue
		}
		d := nearest(value, idx, labels)
		if d > 60 || nearest(value, idx, noise) <= d {
			continue
		}
		if d < bestDistance {
			best, bestDistance, ambiguous = code, d, false
		} else if d == bestDistance && code != best {
			ambiguous = true
		}
	}
	if best == "" || ambiguous {
		return nil, false
	}
	minutes := 10
	if m := duration.FindStringSubmatch(text); len(m) > 0 {
		n, _ := strconv.Atoi(m[1] + m[2])
		if n > 0 {
			minutes = min(n, 60)
		}
	}
	return &Otp{Code: best, ExpiresAt: received.UTC().Add(time.Duration(minutes) * time.Minute)}, true
}

func overlaps(idx []int, ranges [][]int) bool {
	for _, r := range ranges {
		if r[0] >= idx[1] {
			break
		}
		if idx[0] < r[1] {
			return true
		}
	}
	return false
}

func nearest(s string, idx []int, ranges [][]int) int {
	best := 61
	for _, r := range ranges {
		var gap string
		switch {
		case r[1] <= idx[0]:
			gap = s[r[1]:idx[0]]
		case idx[1] <= r[0]:
			gap = s[idx[1]:r[0]]
		default:
			return 0
		}
		if len(gap) <= 240 {
			best = min(best, utf8.RuneCountInString(gap))
		}
	}
	return best
}

func dateNumber(s string, idx []int, code string) bool {
	if len(code) == 4 {
		if n, err := strconv.Atoi(code); err == nil && n >= 1900 && n <= 2099 {
			return true
		}
	}
	prefix, suffix := s[:idx[0]], s[idx[1]:]
	for _, suffixDate := range []string{"年", "月", "日", "分钟"} {
		if strings.HasPrefix(strings.TrimLeft(suffix, " \t"), suffixDate) {
			return true
		}
	}
	for _, prefixDate := range []string{"年", "月", "日"} {
		if strings.HasSuffix(strings.TrimRight(prefix, " \t"), prefixDate) {
			return true
		}
	}
	return false
}

// Redact 移除外发通知元数据中的潜在验证码，即使提取被关闭也不会复制代码进 payload。
func Redact(s string) string {
	return token.ReplaceAllStringFunc(s, func(candidate string) string {
		// 长复合词或标识符也可能包含已识别过的短码，不按提取格式放宽外发。
		if len(candidate) >= 4 && strings.ContainsAny(candidate, "0123456789") {
			return "•••"
		}
		return candidate
	})
}
