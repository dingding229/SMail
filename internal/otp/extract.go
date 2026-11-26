// Package otp 从邮件的主题、正文或摘要提取短期验证码，不访问外部服务。
package otp

import (
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"smail/internal/mailtext"
)

const TextLimit = 4096

const minConfidence = 56

type Otp struct {
	Code       string    `json:"code"`
	ExpiresAt  time.Time `json:"expiresAt"`
	Confidence float64   `json:"confidence"`
}

var (
	keyword       = regexp.MustCompile(`(?i)验证码|校验码|动态密码|动态码|确认码|安全码|登录(?:码|代码)|登陆(?:码|代码)|认证码|取件码|認証(?:コード|番号)|確認コード|ワンタイム(?:コード|パスワード)|인증\s*(?:번호|코드)|확인\s*코드|보안\s*코드|\b(?:verification\s+code|security\s+code|one[- ]time\s+(?:verification\s+code|passcode|password|code|pin)|otp|2fa|passcode|login\s+code|sign[- ]in\s+code|confirmation\s+code|your\s+code|pin)\b`)
	strong        = regexp.MustCompile(`(?i)验证码|登录(?:码|代码)|登陆(?:码|代码)|認証コード|인증\s*번호|\b(?:verification\s+code|one[- ]time\s+(?:code|password|passcode)|login\s+code|sign[- ]in\s+code|security\s+code)\b`)
	unrelated     = regexp.MustCompile(`(?i)过期|失效|有效期|订单|单号|邮编|邮政编码|发票|运单|流水号|交易号|金额|扣款|电话|手机|\b(?:expir\w*|minutes?|order|invoice|tracking|shipment|postal\s+code|zip(?:\s+code)?|reference\s+(?:number|no)|phone|mobile|payment|amount)\b`)
	noiseSuffix   = regexp.MustCompile(`(?i)^\s*(?:订单号|运单号|手机号|电话号码|金额|\b(?:order|tracking|phone)\s+(?:number|no\.?)\b)`)
	minuteSuffix  = regexp.MustCompile(`(?i)^\s*(?:分钟|分以内|분(?:간|\s|$)|minutes?\b)`)
	sentenceBreak = regexp.MustCompile(`[。！？!?；;.]`)
	token         = regexp.MustCompile(`[A-Za-z0-9_]+(?:-[A-Za-z0-9_]+)*`)
	excluded      = regexp.MustCompile(`(?i)(?:[a-z][a-z0-9+.-]*://|www\.|mailto:)[^\s<>"'，。；、）]+|(?:[\pL0-9.!#$%&'*+/=?^_` + "`" + `{|}~-]+)@[\pL0-9.-]+|(?:[$¥￥€£]|\b(?:USD|CNY|RMB|EUR)\b)\s*[0-9][0-9.,]*|[0-9][0-9.,]*\s*(?:元|美元|\b(?:USD|CNY|RMB|EUR)\b)|[0-9]+(?:[.,:/][0-9]+)+|\b(?:19[0-9]{2}|20[0-9]{2})(?:0[1-9]|1[0-2])(?:0[1-9]|[12][0-9]|3[01])\b|[0-9]{2,4}[-/][0-9]{1,2}[-/][0-9]{1,4}|\([0-9]{2,4}\)\s*[0-9]{3,4}[- ]?[0-9]{4}|\b[0-9]{3}[- ][0-9]{3,4}[- ][0-9]{4}\b|\b[0-9]{3,4}-[0-9]{4}\b`)
	duration      = regexp.MustCompile(`(?i)([0-9]{1,8})\s*分钟\s*(?:内有效|后过期|内失效)|\b(?:valid\s+for|expires\s+in)\s+([0-9]{1,8})\s+minutes?\b`)
)

// Prefix 保留固定字节预算内的完整 Unicode 字符。
func Prefix(s string) string {
	return mailtext.BytePrefix(s, TextLimit)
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
	return hyphens <= 1 && length <= 8 && digits > 0 && (letters == 0 && length >= 4 || letters > 0 && (hyphens == 0 && length >= 4 && digits >= 2 || length >= 6))
}

// Extract 兼容纯文本调用；主题与各 MIME 正文独立评分，避免跨字段误配。
func Extract(subject, text string, received time.Time) (*Otp, bool) {
	return ExtractParts(subject, text, "", received)
}

func ExtractParts(subject, text, rawHTML string, received time.Time) (*Otp, bool) {
	subject = Prefix(subject)
	sources := []string{subject, mailtext.Unquoted(Prefix(text)), mailtext.Unquoted(mailtext.HTML(mailtext.BytePrefix(rawHTML, 128<<10), TextLimit))}
	best, score, ambiguous := "", 0, false
	consider := func(code string, s int) {
		if s > score {
			best, score, ambiguous = code, s, false
		} else if s == score && code != best {
			ambiguous = true
		}
	}
	for i, source := range sources {
		labels := keyword.FindAllStringIndex(source, -1)
		blocks := excluded.FindAllStringIndex(source, -1)
		for _, idx := range token.FindAllStringIndex(source, -1) {
			code := source[idx[0]:idx[1]]
			if !codeShape(code) || dateNumber(source, idx, code) || overlaps(idx, blocks) || overlaps(idx, labels) {
				continue
			}
			for _, label := range labels {
				before := idx[1] <= label[0]
				start, end := label[1], idx[0]
				if before {
					start, end = idx[1], label[0]
				}
				if start > end || end-start > 160 {
					continue
				}
				gap := source[start:end]
				if sentenceBreak.MatchString(gap) || unrelated.MatchString(gap) {
					continue
				}
				distance := utf8.RuneCountInString(gap)
				if distance > 44 {
					continue
				}
				lines := strings.Count(gap, "\n")
				if lines > 0 && (before || lines > 3 || !strings.HasSuffix(strings.TrimRight(gap, " \t\n"), ":") && !strings.HasSuffix(strings.TrimRight(gap, " \t\n"), "：") || strings.TrimSpace(strings.SplitN(source[idx[1]:], "\n", 2)[0]) != "" || strings.TrimSpace(strings.Split(gap, "\n")[lines]) != "") {
					continue
				}
				// 前置关键词更常见；紧邻且反向的 Google 等格式亦可命中。
				rank := 96 - distance
				if before {
					rank -= 12
				}
				if i == 0 {
					rank += 2
				}
				consider(code, rank)
			}
		}
	}
	if score < minConfidence && strong.MatchString(subject) {
		first, second := isolated(sources[1]), isolated(sources[2])
		// 同一码在两个 MIME 表示中各出现一次仍属于同一个候选。
		switch {
		case len(first) == 1 && (len(second) == 0 || len(second) == 1 && second[0] == first[0]):
			consider(first[0], 62)
		case len(first) == 0 && len(second) == 1:
			consider(second[0], 62)
		}
	}
	if score < minConfidence || ambiguous {
		return nil, false
	}
	minutes := 10
	for _, source := range sources[1:] {
		if m := duration.FindStringSubmatch(source); len(m) > 0 {
			n, _ := strconv.Atoi(m[1] + m[2])
			if n > 0 {
				minutes = min(n, 60)
				break
			}
		}
	}
	return &Otp{Code: best, ExpiresAt: received.UTC().Add(time.Duration(minutes) * time.Minute), Confidence: float64(score) / 100}, true
}

func isolated(source string) (result []string) {
	offset := 0
	blocks := excluded.FindAllStringIndex(source, -1)
	previous := ""
	for _, line := range strings.Split(source, "\n") {
		value := strings.TrimSpace(line)
		if codeShape(value) {
			start := offset + strings.Index(line, value)
			idx := []int{start, start + len(value)}
			if !dateNumber(source, idx, value) && !overlaps(idx, blocks) && !unrelated.MatchString(previous) {
				result = append(result, value)
			}
		}
		if value != "" {
			previous = value
		}
		offset += len(line) + 1
	}
	return result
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

func dateNumber(s string, idx []int, code string) bool {
	if len(code) == 4 {
		if n, err := strconv.Atoi(code); err == nil && n >= 1900 && n <= 2099 {
			return true
		}
	}
	prefix, suffix := s[:idx[0]], s[idx[1]:]
	if minuteSuffix.MatchString(suffix) || noiseSuffix.MatchString(suffix) {
		return true
	}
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
