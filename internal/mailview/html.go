package mailview

import (
	"bytes"
	"mime"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/microcosm-cc/bluemonday"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"smail/internal/store"
)

const pixel = "data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7"

var sizeDescriptor = regexp.MustCompile(`^(?:[1-9][0-9]{0,4}w|(?:[0-9]+\.)?[0-9]+x)$`)
var dimension = regexp.MustCompile(`^[0-9]{1,5}$`)

// 表格类老式排版属性：营销与系统通知邮件大量依赖它们居中和排版，只放行安全取值。
var sizeAttr = regexp.MustCompile(`^[0-9]{1,5}(?:\.[0-9]{1,2})?(?:%|px)?$`)
var alignValue = regexp.MustCompile(`^(?i:left|right|center|justify)$`)
var valignValue = regexp.MustCompile(`^(?i:top|middle|bottom|baseline)$`)
var htmlColor = regexp.MustCompile(`^(?:#[0-9a-fA-F]{3}|#[0-9a-fA-F]{6}|[a-zA-Z]{3,20})$`)
var smallNumber = regexp.MustCompile(`^[0-9]{1,3}$`)

type Renderer struct {
	signer *Signer
	policy *bluemonday.Policy
}

func NewRenderer(signer *Signer) *Renderer {
	p := bluemonday.NewPolicy()
	p.AllowElements("a", "abbr", "article", "aside", "b", "blockquote", "br", "caption", "center", "code", "col", "colgroup", "dd", "del", "details", "div", "dl", "dt", "em", "figure", "figcaption", "h1", "h2", "h3", "h4", "h5", "h6", "hr", "i", "img", "ins", "kbd", "li", "main", "mark", "ol", "p", "pre", "q", "s", "samp", "section", "small", "span", "strong", "sub", "summary", "sup", "table", "tbody", "td", "tfoot", "th", "thead", "tr", "u", "ul", "wbr")
	p.SkipElementsContent("script", "style", "iframe", "object", "form", "svg", "math", "template", "noscript", "video", "audio")
	p.AllowAttrs("href", "title", "target", "rel").OnElements("a")
	p.AllowAttrs("src", "srcset", "alt", "title", "referrerpolicy").OnElements("img")
	p.AllowAttrs("width", "height").Matching(sizeAttr).OnElements("img", "table", "td", "th", "col", "colgroup")
	p.AllowAttrs("align").Matching(alignValue).OnElements("table", "thead", "tbody", "tfoot", "tr", "td", "th", "col", "colgroup", "caption", "div", "p", "center", "h1", "h2", "h3", "h4", "h5", "h6", "hr", "img")
	p.AllowAttrs("valign").Matching(valignValue).OnElements("thead", "tbody", "tfoot", "tr", "td", "th", "col", "colgroup")
	p.AllowAttrs("bgcolor").Matching(htmlColor).OnElements("table", "tr", "td", "th")
	p.AllowAttrs("cellpadding", "cellspacing").Matching(smallNumber).OnElements("table")
	p.AllowAttrs("border").Matching(smallNumber).OnElements("table", "img")
	p.AllowAttrs("colspan", "rowspan").Matching(dimension).OnElements("td", "th")
	p.AllowAttrs("dir", "lang", "title").Globally()
	p.AllowAttrs("class", "id").Matching(styleClass).Globally()
	p.AllowAttrs("data-smail-style").Globally()
	p.RequireParseableURLs(true)
	p.AllowRelativeURLs(true)
	p.AllowURLSchemes("http", "https", "mailto")
	p.AllowDataURIImages()
	return &Renderer{signer: signer, policy: p}
}

type rewrite struct {
	r             *Renderer
	id            string
	cid           map[string]string
	allow, remote bool
	now           time.Time
}

// Until 重用 HTML 过滤策略，同时为本次展示生成更短时效的媒体链接。
func (r *Renderer) Until(expiry time.Time) *Renderer {
	if expiry.IsZero() {
		return r
	}
	copy := *r
	copy.signer = r.signer.Until(expiry)
	return &copy
}

func (r *Renderer) Render(id, raw string, attachments []store.Attachment, allow bool, now time.Time) (string, bool) {
	w := rewrite{r: r, id: id, allow: allow, now: now, cid: make(map[string]string)}
	for _, part := range attachments {
		if InlineType(part.ContentType) && strings.HasPrefix(strings.ToLower(part.ContentType), "image/") && part.ContentID != "" {
			w.cid[strings.ToLower(strings.Trim(part.ContentID, " <>"))] = part.ID
		}
	}
	nodes := parseHTML(raw)
	var prepared, styles bytes.Buffer
	cssBudget := maxMailCSS
	for _, node := range nodes {
		walkHTML(node, func(n *html.Node) {
			if safeStyleNode(n) {
				var raw strings.Builder
				for child := n.FirstChild; child != nil; child = child.NextSibling {
					cssBudget -= len(child.Data)
					if cssBudget < 0 {
						break
					}
					raw.WriteString(child.Data)
				}
				if cssBudget >= 0 {
					clean, remote := cleanStylesheet(raw.String())
					w.remote = w.remote || remote
					if len(clean) <= maxMailCSS-styles.Len() {
						styles.WriteString(clean)
					}
				}
			}
			style := removeAttr(n, "style")
			removeAttr(n, "data-smail-style")
			cssBudget -= len(style)
			if cssBudget >= 0 {
				clean, remote := cleanInlineStyle(style)
				w.remote = w.remote || remote
				if clean != "" {
					setAttr(n, "data-smail-style", clean)
				}
			}
			w.element(n)
		})
		_ = html.Render(&prepared, node)
	}
	clean := r.policy.SanitizeBytes(prepared.Bytes())
	// 只恢复由服务端白名单生成的样式属性。
	var result bytes.Buffer
	for _, node := range parseHTML(string(clean)) {
		walkHTML(node, func(n *html.Node) {
			if style := removeAttr(n, "data-smail-style"); style != "" {
				setAttr(n, "style", style)
			}
			if n.Data == "a" && attr(n, "href") != "" {
				setAttr(n, "target", "_blank")
				setAttr(n, "rel", "noopener noreferrer")
			}
		})
		_ = html.Render(&result, node)
	}
	if styles.Len() > 0 {
		// CSS 与作用域根都由服务端生成，邮件不能自行注入作用域属性。
		return `<style>` + styles.String() + `</style><div data-smail-mail="">` + result.String() + `</div>`, w.remote
	}
	return result.String(), w.remote
}

func parseHTML(raw string) []*html.Node {
	nodes, _ := html.ParseFragment(strings.NewReader(raw), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	return nodes
}

func walkHTML(root *html.Node, f func(*html.Node)) {
	// 迭代遍历，避免长邮件把递归栈推得过深。
	for n := root; n != nil; {
		if n.Type == html.ElementNode {
			f(n)
		}
		if n.FirstChild != nil {
			n = n.FirstChild
			continue
		}
		for n != root && n.NextSibling == nil {
			n = n.Parent
		}
		if n == root {
			break
		}
		n = n.NextSibling
	}
}

func attr(node *html.Node, key string) string {
	for _, a := range node.Attr {
		if a.Namespace == "" && a.Key == key {
			return a.Val
		}
	}
	return ""
}

func removeAttr(node *html.Node, key string) string {
	value := attr(node, key)
	out := node.Attr[:0]
	for _, a := range node.Attr {
		if a.Key != key {
			out = append(out, a)
		}
	}
	node.Attr = out
	return value
}
func setAttr(node *html.Node, key, value string) {
	removeAttr(node, key)
	node.Attr = append(node.Attr, html.Attribute{Key: key, Val: value})
}

func (w *rewrite) source(raw string) string {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(strings.ToLower(raw), "cid:") {
		key, err := url.PathUnescape(raw[4:])
		if err != nil {
			return ""
		}
		id := w.cid[strings.ToLower(strings.Trim(key, " <>"))]
		if id != "" {
			return w.r.signer.Attachment(w.id, id, w.now)
		}
		return ""
	}
	if strings.HasPrefix(raw, "//") {
		raw = "https:" + raw
	}
	lower := strings.ToLower(raw)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		w.remote = true
		if !w.allow {
			return ""
		}
		u, err := imageURL(raw)
		if err == nil {
			u.Fragment = ""
			u.RawFragment = ""
			return w.r.signer.Proxy(u.String(), w.now)
		}
	}
	return ""
}

func (w *rewrite) element(n *html.Node) {
	src, set := removeAttr(n, "src"), removeAttr(n, "srcset")
	if n.Data == "img" {
		resolved := w.source(src)
		var variants []string
		for _, candidate := range strings.SplitN(set, ",", 21) {
			fields := strings.Fields(candidate)
			if len(fields) == 0 {
				continue
			}
			signed := w.source(fields[0])
			if signed == "" || len(fields) > 2 {
				continue
			}
			if len(fields) == 2 {
				if !sizeDescriptor.MatchString(fields[1]) {
					continue
				}
				signed += " " + fields[1]
			}
			variants = append(variants, signed)
		}
		if resolved == "" {
			resolved = pixel
		}
		setAttr(n, "src", resolved)
		if len(variants) > 0 {
			setAttr(n, "srcset", strings.Join(variants, ", "))
		}
		setAttr(n, "referrerpolicy", "no-referrer")
	}
	if n.Data == "a" {
		keep := strings.TrimSpace(attr(n, "href"))
		parsed, err := url.Parse(keep)
		if err != nil || !(strings.HasPrefix(keep, "#") || parsed.Scheme == "mailto" || ((parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != "" && parsed.User == nil)) {
			removeAttr(n, "href")
		}
	}
}

func InlineType(kind string) bool {
	kind, _, _ = mime.ParseMediaType(kind)
	return kind == "application/pdf" || (strings.HasPrefix(kind, "image/") && kind != "image/svg+xml" && kind != "image/svg")
}
