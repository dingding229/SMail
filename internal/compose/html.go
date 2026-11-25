package compose

import (
	"bytes"
	"fmt"
	"net/url"
	"strings"

	"github.com/microcosm-cc/bluemonday"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

var outgoingPolicy = func() *bluemonday.Policy {
	p := bluemonday.UGCPolicy()
	p.AllowURLSchemes("cid")
	p.SkipElementsContent("script", "style", "svg", "iframe", "object", "form", "template")
	p.AllowStyles("color", "background-color", "font-size", "font-family", "font-style", "font-weight", "line-height", "text-align",
		"text-decoration", "vertical-align", "white-space", "border", "border-style", "border-color", "border-width", "padding", "margin", "width", "height", "max-width").Globally()
	return p
}()

func fragments(raw string) []*html.Node {
	nodes, _ := html.ParseFragment(strings.NewReader(raw), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	return nodes
}

func nodeAttr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Namespace == "" && a.Key == key {
			return a.Val
		}
	}
	return ""
}

// draftPartRef 只将本草稿的本地附件 URL 作为部件引用，绝不请求 URL。
func draftPartRef(raw, draftID string) string {
	if draftID == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.IsAbs() || u.Host != "" || u.Fragment != "" || u.Query().Get("inline") != "true" {
		return ""
	}
	key, ok := strings.CutPrefix(u.Path, "/api/v1/messages/"+draftID+"/attachments/")
	if !ok || key == "" || strings.Contains(key, "/") {
		return ""
	}
	return key
}

func cidReference(src string) string {
	if !strings.HasPrefix(strings.ToLower(src), "cid:") {
		return ""
	}
	key, err := url.PathUnescape(src[4:])
	if err != nil {
		return ""
	}
	return strings.ToLower(strings.Trim(key, " <>"))
}

func walkImages(raw string, visit func(*html.Node)) []*html.Node {
	nodes := fragments(raw)
	for _, root := range nodes {
		for n := root; n != nil; {
			if n.Type == html.ElementNode && n.Namespace == "" && n.Data == "img" {
				visit(n)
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
	return nodes
}

func isInlineImage(kind string) bool {
	kind = mediaType(kind)
	return strings.HasPrefix(kind, "image/") && kind != "image/svg+xml" && kind != "image/svg"
}

func cleanOutgoing(raw, mailID, draftID string, parts []Part) string {
	byCID := make(map[string]int)
	byPart := make(map[string]int)
	reserved := make(map[string]int)
	for i := range parts {
		p := &parts[i]
		p.Inline = false
		if !isInlineImage(p.ContentType) {
			continue
		}
		if p.Ref != "" {
			byPart[p.Ref] = i
			if _, ok := byCID[strings.ToLower(p.Ref)]; !ok {
				byCID[strings.ToLower(p.Ref)] = i
			}
		}
	}
	// 声明的 CID 优先于兼容旧客户端的上传 ID 引用。
	for i, p := range parts {
		key := strings.ToLower(strings.Trim(p.ContentID, "<>"))
		if !isInlineImage(p.ContentType) || key == "" {
			continue
		}
		if _, ok := reserved[key]; !ok {
			reserved[key], byCID[key] = i, i
		}
	}
	clean := outgoingPolicy.Sanitize(raw)
	nodes := walkImages(clean, func(n *html.Node) {
		attributes := n.Attr[:0]
		for _, a := range n.Attr {
			if a.Key == "src" {
				src := strings.TrimSpace(a.Val)
				i, ok := 0, false
				if strings.HasPrefix(strings.ToLower(src), "cid:") {
					i, ok = byCID[cidReference(src)]
					if !ok {
						continue
					}
				} else if key := draftPartRef(src, draftID); key != "" {
					i, ok = byPart[key]
					if !ok {
						continue
					}
				}
				if ok {
					p := &parts[i]
					if !p.Inline {
						id := strings.Trim(p.ContentID, "<>")
						owner, claimed := reserved[strings.ToLower(id)]
						if !contentIDRE.MatchString(id) || (claimed && owner != i) {
							id = fmt.Sprintf("part-%d.%s", i+1, mailID)
							for n := 1; ; n++ {
								if _, used := reserved[strings.ToLower(id)]; !used {
									break
								}
								id = fmt.Sprintf("part-%d-%d.%s", i+1, n, mailID)
							}
						}
						p.Inline, p.ContentID = true, id
						reserved[strings.ToLower(id)] = i
					}
					a.Val = "cid:" + p.ContentID
				}
			}
			attributes = append(attributes, a)
		}
		n.Attr = attributes
	})
	var out bytes.Buffer
	for _, n := range nodes {
		_ = html.Render(&out, n)
	}
	return out.String()
}

type plainText struct {
	out   strings.Builder
	start bool
	space bool
	quote int
	lists []int
}

func htmlText(raw string) string {
	p := plainText{start: true}
	for _, node := range fragments(raw) {
		p.visit(node)
	}
	return strings.TrimSpace(p.out.String())
}
func (p *plainText) line() {
	if !p.start {
		p.out.WriteByte('\n')
	}
	p.start = true
	p.space = false
}
func (p *plainText) text(s string) {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		if len(s) > 0 && !p.start {
			p.space = true
		}
		return
	}
	if p.start {
		p.out.WriteString(strings.Repeat("> ", p.quote))
		p.start = false
	} else if p.space || s[0] == ' ' || s[0] == '\n' || s[0] == '\t' {
		p.out.WriteByte(' ')
	}
	p.out.WriteString(strings.Join(fields, " "))
	p.space = len(strings.TrimRight(s, " \r\n\t")) < len(s)
}
func (p *plainText) visit(n *html.Node) {
	if n.Type == html.TextNode {
		p.text(n.Data)
		return
	}
	tag := n.Data
	switch tag {
	case "br", "hr":
		p.line()
		return
	case "blockquote":
		p.line()
		p.quote++
		defer func() { p.line(); p.quote-- }()
	case "ol", "ul":
		p.line()
		index := -1
		if tag == "ol" {
			index = 1
		}
		p.lists = append(p.lists, index)
		defer func() { p.line(); p.lists = p.lists[:len(p.lists)-1] }()
	case "li":
		p.line()
		indent := max(len(p.lists)-1, 0)
		marker := "- "
		if len(p.lists) > 0 && p.lists[len(p.lists)-1] > 0 {
			marker = fmt.Sprintf("%d. ", p.lists[len(p.lists)-1])
			p.lists[len(p.lists)-1]++
		}
		if p.start {
			p.out.WriteString(strings.Repeat("> ", p.quote))
			p.start = false
		}
		p.out.WriteString(strings.Repeat("  ", indent) + marker)
		defer p.line()
	case "p", "div", "section", "h1", "h2", "h3", "h4", "h5", "h6", "pre", "tr":
		p.line()
		defer p.line()
	}
	before := p.out.Len()
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		p.visit(c)
	}
	if tag == "a" {
		if href := nodeAttr(n, "href"); href != "" && !strings.HasPrefix(href, "#") && !strings.EqualFold(strings.TrimSpace(p.out.String()[before:]), href) {
			p.text(" (" + href + ")")
		}
	}
	if tag == "img" {
		if alt := nodeAttr(n, "alt"); alt != "" {
			p.text(" [" + alt + "]")
		}
	}
}
