// Package mailtext 将不可信邮件转成供分析使用的文本，不加载外部资源。
package mailtext

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
)

var reply = regexp.MustCompile(`(?i)^(?:[-_–—\s]*原始邮件|[-_–—\s]*(?:original message|forwarded message)\s*[-_–—]|On\s+.+\s+wrote\s*[:：]|在.+写道\s*[:：]?)`)

func Unquoted(s string) string {
	var out strings.Builder
	for i, line := range strings.Split(strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if reply.MatchString(trimmed) {
			break
		}
		if strings.HasPrefix(trimmed, ">") {
			continue
		}
		if i > 0 && out.Len() > 0 {
			out.WriteByte('\n')
		}
		out.WriteString(line)
	}
	return out.String()
}

func BytePrefix(s string, max int) string {
	if len(s) <= max {
		return s
	}
	for max > 0 && !utf8.RuneStart(s[max]) {
		max--
	}
	return s[:max]
}

func HTML(s string, budget int) string { return htmlText(s, budget, false) }

// HTMLWithLinks 暴露可见锚点的绝对地址，仅作为数据，不访问它们。
func HTMLWithLinks(s string, budget int) string { return htmlText(s, budget, true) }

func htmlText(s string, budget int, links bool) string {
	z := html.NewTokenizer(strings.NewReader(s))
	z.SetMaxBuf(256 << 10)
	var out strings.Builder
	quote := 0
	hidden := ""
	newline := func() {
		if out.Len() != 0 && out.String()[out.Len()-1] != '\n' {
			out.WriteByte('\n')
		}
	}
	for out.Len() < budget {
		kind := z.Next()
		switch kind {
		case html.ErrorToken:
			return BytePrefix(out.String(), budget)
		case html.StartTagToken, html.EndTagToken, html.SelfClosingTagToken:
			raw, hasAttr := z.TagName()
			tag := string(raw)
			if hidden != "" {
				if kind == html.EndTagToken && tag == hidden {
					hidden = ""
				}
				continue
			}
			if links && quote == 0 && tag == "a" && kind == html.StartTagToken {
				for hasAttr {
					key, value, more := z.TagAttr()
					hasAttr = more
					if string(key) == "href" && len(value) <= 2048 && WebURL(string(value)) {
						out.WriteString(" [")
						out.Write(value)
						out.WriteString("] ")
						break
					}
				}
			}
			switch tag {
			case "style", "script", "template", "head", "noscript":
				if kind == html.StartTagToken {
					hidden = tag
				}
			case "blockquote":
				if kind == html.StartTagToken {
					newline()
					quote++
				} else if kind == html.EndTagToken && quote > 0 {
					quote--
				}
			case "br":
				if quote == 0 && kind != html.EndTagToken {
					out.WriteByte('\n')
				}
			case "p", "div", "table", "tr", "td", "th", "li", "ul", "ol", "section", "article", "header", "footer", "pre", "hr", "h1", "h2", "h3", "h4", "h5", "h6", "address", "dl", "dt", "dd":
				if quote == 0 {
					newline()
				}
			}
		case html.TextToken:
			if hidden == "" && quote == 0 {
				text := string(z.Text())
				// HTML 源码中的排版空白不等于正文换行；换行由块元素决定。
				fields := strings.Fields(text)
				if len(fields) == 0 {
					if out.Len() > 0 && out.String()[out.Len()-1] != '\n' {
						out.WriteByte(' ')
					}
					continue
				}
				if strings.IndexFunc(text, func(r rune) bool { return !unicode.IsSpace(r) }) > 0 && out.Len() > 0 && out.String()[out.Len()-1] != '\n' {
					out.WriteByte(' ')
				}
				out.WriteString(strings.Join(fields, " "))
				if strings.TrimRightFunc(text, unicode.IsSpace) != text {
					out.WriteByte(' ')
				}
			}
		}
	}
	return BytePrefix(out.String(), budget)
}

func WebURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil && strings.IndexFunc(s, unicode.IsSpace) < 0
}

// LegacyHTMLText 与早期生成详情纯文本的规则一致，用于辨别旧缓存的 HTML 派生字段。
func LegacyHTMLText(s string, budget int) string {
	z := html.NewTokenizer(strings.NewReader(s))
	z.SetMaxBuf(256 << 10)
	var out strings.Builder
	hidden := ""
	for out.Len() < budget {
		switch z.Next() {
		case html.ErrorToken:
			return BytePrefix(strings.TrimSpace(out.String()), budget)
		case html.TextToken:
			if hidden == "" {
				out.Write(z.Text())
				out.WriteByte(' ')
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			name, _ := z.TagName()
			if string(name) == "script" || string(name) == "style" {
				hidden = string(name)
			}
		case html.EndTagToken:
			if name, _ := z.TagName(); string(name) == hidden {
				hidden = ""
			}
		}
	}
	return BytePrefix(strings.TrimSpace(out.String()), budget)
}

// UnquotedSummary 处理旧摘要压缩掉换行后仍可辨认的转发边界。
func UnquotedSummary(s string) string {
	if index := inlineReply.FindStringIndex(s); index != nil {
		s = s[:index[0]]
	}
	return Unquoted(s)
}

var inlineReply = regexp.MustCompile(`(?i)[ \t](?:[-_–—]+\s*原始邮件|在[^。！？\r\n]{1,160}写道\s*[:：]|On[ \t]+[^.!?\r\n]{1,160}[ \t]+wrote\s*[:：]|[-_–—]+\s*(?:original|forwarded) message)`)
