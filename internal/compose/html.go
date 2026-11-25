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

func cleanOutgoing(raw, mailID string, parts []Part) string {
	if raw == "" {
		return ""
	}
	clean := outgoingPolicy.Sanitize(raw)
	byCID := make(map[string]int)
	for i, part := range parts {
		kind := mediaType(part.ContentType)
		if !strings.HasPrefix(kind, "image/") || kind == "image/svg+xml" || kind == "image/svg" {
			continue
		}
		for _, key := range []string{part.Ref, strings.Trim(part.ContentID, "<>")} {
			if key != "" {
				key = strings.ToLower(key)
				if _, exists := byCID[key]; !exists {
					byCID[key] = i
				}
			}
		}
	}
	var out bytes.Buffer
	for _, node := range fragments(clean) {
		for n := node; n != nil; {
			if n.Type == html.ElementNode && n.Data == "img" {
				attributes := n.Attr[:0]
				for _, a := range n.Attr {
					if a.Key == "src" && strings.HasPrefix(strings.ToLower(a.Val), "cid:") {
						key, err := url.PathUnescape(a.Val[4:])
						i, exists := byCID[strings.ToLower(strings.Trim(key, " <>"))]
						if err != nil || !exists {
							continue
						}
						if !parts[i].Inline {
							parts[i].Inline = true
							parts[i].ContentID = fmt.Sprintf("part-%d.%s", i+1, mailID)
						}
						a.Val = "cid:" + parts[i].ContentID
					}
					attributes = append(attributes, a)
				}
				n.Attr = attributes
			}
			if n.FirstChild != nil {
				n = n.FirstChild
				continue
			}
			for n != node && n.NextSibling == nil {
				n = n.Parent
			}
			if n == node {
				break
			}
			n = n.NextSibling
		}
		_ = html.Render(&out, node)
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
