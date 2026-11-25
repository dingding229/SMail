package mailview

import (
	"errors"
	"io"
	"regexp"
	"slices"
	"strings"

	"github.com/tdewolff/parse/v2"
	"github.com/tdewolff/parse/v2/css"
	"golang.org/x/net/html"
)

const maxMailCSS = 64 << 10
const mailScope = "[data-smail-mail]"

var (
	styleClass = regexp.MustCompile(`^[a-zA-Z0-9_\-\s]{1,512}$`)
	// 仅支持普通排版选择器，不接受属性、转义、函数或伪元素。
	styleSelector = regexp.MustCompile(`^[a-zA-Z0-9#_.:*+~> \t\-]{1,512}$`)
	leadingRoot   = regexp.MustCompile(`(?i)^(?:html|body|:root)(?: +| *>|$)`)
	pseudo        = regexp.MustCompile(`:[a-zA-Z_-]+`)
	mediaWidth    = regexp.MustCompile(`^(?:(?:only )?screen and )?\((?:(?:min|max)-)?width: ?[0-9]{1,5}(?:\.[0-9]{1,3})?(?:px|em|rem)\)(?: and \((?:(?:min|max)-)?width: ?[0-9]{1,5}(?:\.[0-9]{1,3})?(?:px|em|rem)\))*$`)
	cssColor      = regexp.MustCompile(`(?i)^(?:rgb|rgba|hsl|hsla)\([0-9,.% /+\-]{1,100}\)$`)
)

func safeStyleNode(n *html.Node) bool {
	if n.Data != "style" || n.Namespace != "" {
		return false
	}
	for p := n.Parent; p != nil; p = p.Parent {
		if p.Namespace != "" || slices.Contains([]string{"script", "iframe", "object", "form", "template", "noscript", "video", "audio"}, p.Data) {
			return false
		}
	}
	return true
}

func joinCSSTokens(tokens []css.Token) string {
	var out strings.Builder
	for _, t := range tokens {
		out.Write(t.Data)
	}
	return strings.TrimSpace(out.String())
}

func scopedSelectors(raw string) (normal, root []string) {
	for _, candidate := range strings.Split(raw, ",") {
		s := strings.Join(strings.Fields(candidate), " ")
		if !styleSelector.MatchString(s) {
			continue
		}
		wrappedRoot := false
		for {
			prefix := leadingRoot.FindString(s)
			if prefix == "" {
				break
			}
			s = strings.TrimSpace(s[len(prefix):])
			wrappedRoot = true
		}
		if s == "" && wrappedRoot {
			root = append(root, mailScope)
			continue
		}
		if s == "" || strings.ContainsAny(s[:1], ">+~") {
			continue
		}
		valid := true
		for _, p := range pseudo.FindAllString(strings.ToLower(s), -1) {
			if !slices.Contains([]string{":hover", ":focus", ":active", ":first-child", ":last-child"}, p) {
				valid = false
				break
			}
		}
		if valid && !strings.Contains(s, "::") {
			normal = append(normal, mailScope+" "+s)
		}
	}
	return normal, root
}

func safeDeclaration(property string, tokens []css.Token) (value string, remote bool) {
	unsafe := false
	for _, t := range tokens {
		switch t.TokenType {
		case css.URLToken, css.BadURLToken:
			remote = true
		case css.FunctionToken:
			name := strings.ToLower(string(t.Data))
			if name == "url(" || strings.Contains(name, "\\") {
				remote = true
			}
			if !slices.Contains([]string{"rgb(", "rgba(", "hsl(", "hsla("}, name) {
				unsafe = true
			}
		}
	}
	if unsafe || remote {
		return "", remote
	}
	if !slices.Contains(safeStyles, property) && !slices.Contains([]string{"display", "max-height", "min-width", "min-height", "border-collapse", "border-spacing", "table-layout", "margin-top", "margin-bottom", "margin-left", "margin-right", "padding-top", "padding-bottom", "padding-left", "padding-right", "word-break", "overflow-wrap"}, property) {
		return "", false
	}
	if len(tokens) == 0 {
		return "", false
	}
	v := joinCSSTokens(tokens)
	important := ""
	if end := strings.LastIndexByte(v, '!'); end >= 0 && strings.EqualFold(strings.TrimSpace(v[end+1:]), "important") {
		v = strings.TrimSpace(v[:end])
		important = " !important"
	}
	// 重新序列化时绝不允许反斜线、标签边界、分号或任意 CSS 函数。
	if !plainStyleValue.MatchString(v) && !cssColor.MatchString(v) {
		return "", false
	}
	if strings.Contains(v, "/*") || strings.Contains(v, "*/") || strings.Contains(strings.ToLower(v), "expression") {
		return "", false
	}
	return v + important, false
}

func cleanStylesheet(raw string) (string, bool) {
	p := css.NewParser(parse.NewInputString(raw), false)
	var out strings.Builder
	var media []bool
	var normal, root, decls, rootDecls []string
	inRule := false
	remote := false
	allowed := func() bool { return len(media) == 0 || media[len(media)-1] }
	writeRules := func(selectors, declarations []string) {
		if len(selectors) > 0 && len(declarations) > 0 {
			out.WriteString(strings.Join(selectors, ","))
			out.WriteByte('{')
			out.WriteString(strings.Join(declarations, ";"))
			out.WriteByte('}')
		}
	}
	for step := 0; step <= maxMailCSS; step++ {
		kind, _, data := p.Next()
		switch kind {
		case css.ErrorGrammar:
			if !errors.Is(p.Err(), io.EOF) || len(media) > 0 || inRule {
				return "", remote
			}
			return out.String(), remote
		case css.AtRuleGrammar, css.BeginAtRuleGrammar:
			name := strings.ToLower(string(data))
			if name == "@import" {
				remote = true
			}
			if kind == css.BeginAtRuleGrammar {
				keep := false
				query := strings.ToLower(strings.Join(strings.Fields(joinCSSTokens(p.Values())), " "))
				if name == "@media" && !inRule && len(media) == 0 && len(query) <= 240 && mediaWidth.MatchString(query) {
					keep = true
					out.WriteString("@media ")
					out.WriteString(query)
					out.WriteByte('{')
				}
				media = append(media, keep)
			}
		case css.EndAtRuleGrammar:
			if len(media) == 0 {
				return "", remote
			}
			m := media[len(media)-1]
			media = media[:len(media)-1]
			if m {
				out.WriteByte('}')
			}
		case css.BeginRulesetGrammar:
			normal, root, decls, rootDecls = nil, nil, nil, nil
			inRule = true
			if allowed() {
				normal, root = scopedSelectors(joinCSSTokens(p.Values()))
			}
		case css.DeclarationGrammar:
			property := strings.ToLower(string(data))
			value, blocked := safeDeclaration(property, p.Values())
			remote = remote || blocked
			if inRule && allowed() && value != "" {
				decls = append(decls, property+":"+value)
				// 根规则仅保留文字与背景颜色，不保留尺寸、边距和显示模式。
				if slices.Contains([]string{"color", "background-color", "font-family", "font-size", "font-style", "font-weight", "line-height", "text-align"}, property) {
					rootDecls = append(rootDecls, property+":"+value)
				}
			}
		case css.EndRulesetGrammar:
			if allowed() {
				writeRules(normal, decls)
				writeRules(root, rootDecls)
			}
			inRule = false
		}
		if out.Len() > maxMailCSS {
			return "", remote
		}
	}
	return "", remote
}
