package mailintel

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"smail/internal/mailtext"
	"smail/internal/settings"
	"smail/internal/store"
)

type Translation struct {
	Subject    string `json:"subject"`
	HTML       string `json:"html,omitempty"`
	Text       string `json:"text,omitempty"`
	Engine     string `json:"engine"`
	SourceLang string `json:"sourceLang,omitempty"`
	TargetLang string `json:"targetLang"`
	Cached     bool   `json:"cached"`
	Truncated  bool   `json:"truncated"`
}
type translatePart struct {
	text       string
	dest       *string
	start, end int
}
type translatePlan struct {
	remaining, used, limit int
	truncated              bool
	parts                  []translatePart
}

func (p *translatePlan) add(dest *string) { p.addRange(dest, 0, len(*dest)) }

// 可见链接文本包含地址本身时也保留，不仅保护 HTML href 属性。
var visibleAddress = regexp.MustCompile(`(?i)(?:https?://|mailto:|www\.)[^\s<>"'，。；）]+`)

func (p *translatePlan) addRange(dest *string, start, end int) {
	raw := (*dest)[start:end]
	offset := 0
	for _, match := range visibleAddress.FindAllStringIndex(raw, -1) {
		p.addSpan(dest, start+offset, start+match[0])
		offset = match[1]
	}
	p.addSpan(dest, start+offset, end)
}

func (p *translatePlan) addSpan(dest *string, start, end int) {
	raw := (*dest)[start:end]
	body := strings.TrimSpace(raw)
	if strings.IndexFunc(body, unicode.IsLetter) < 0 {
		return
	}
	start += strings.Index(raw, body)
	for offset := 0; offset < len(body); {
		if p.remaining == 0 || len(p.parts) >= 160 {
			p.truncated = true
			return
		}
		end, n := 0, 0
		for tail := body[offset:]; len(tail) > 0; {
			_, size := utf8.DecodeRuneInString(tail)
			tail = tail[size:]
			if n >= p.remaining || end+size > p.limit {
				break
			}
			end += size
			n++
		}
		if end == 0 {
			p.truncated = true
			return
		}
		// 尽量在空白处切分长节点，不把原有间隔送给引擎改写。
		if offset+end < len(body) && n < p.remaining {
			if at := strings.LastIndexAny(body[offset:offset+end], " \t\r\n"); at >= end/2 {
				end = at
			}
		}
		fragment := strings.TrimRightFunc(body[offset:offset+end], unicode.IsSpace)
		if fragment != "" {
			p.parts = append(p.parts, translatePart{fragment, dest, start + offset, start + offset + len(fragment)})
			chars := utf8.RuneCountInString(fragment)
			p.used += chars
			p.remaining -= chars
		}
		offset += end
		for offset < len(body) {
			r, size := utf8.DecodeRuneInString(body[offset:])
			if !unicode.IsSpace(r) {
				break
			}
			offset += size
		}
	}
}

func translationDOM(raw string, p *translatePlan) ([]*html.Node, error) {
	nodes, err := html.ParseFragment(strings.NewReader(raw), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil {
		return nil, ErrFormat
	}
	for _, root := range nodes {
		stack := []*html.Node{root}
		for len(stack) > 0 {
			n := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if n.Type == html.ElementNode {
				switch n.Data {
				case "pre", "code", "script", "style", "iframe", "object", "form", "svg", "math", "template", "noscript", "audio", "video":
					continue
				}
			}
			if n.Type == html.TextNode {
				p.add(&n.Data)
			}
			for child := n.LastChild; child != nil; child = child.PrevSibling {
				stack = append(stack, child)
			}
		}
	}
	return nodes, nil
}

func (s *Service) Translate(ctx context.Context, m store.Message, target, engine, uiLang string) (out Translation, err error) {
	prefs, secret, err := s.prefs.TranslationRuntime(ctx)
	if err != nil {
		return out, err
	}
	if engine == "" {
		engine = prefs.DefaultEngine
	}
	if !settings.IsEngine(engine) {
		return out, settings.ErrInvalid
	}
	if !slices.Contains(prefs.EnabledEngines, engine) {
		return out, ErrTranslationDisabled
	}
	if engine == "deepl" && secret == "" {
		return out, ErrAuth
	}
	if target == "" || target == "auto" {
		target = prefs.DefaultTargetLang
	}
	target, err = langOr(target, uiLang)
	if err != nil {
		return out, err
	}
	var ai settings.AI
	var aiSecret string
	var options []string
	switch engine {
	case "ai":
		ai, aiSecret, err = s.activeAI(ctx)
		if err != nil {
			return out, err
		}
		options = []string{ai.BaseURL, ai.Model}
	case "deepl":
		options = []string{prefs.DeepLTier}
	case "mymemory":
		options = []string{prefs.MyMemoryEmail}
	}
	k := cacheKey(m, "translate", engine, target, append(options, strconv.Itoa(prefs.MaxChars))...)
	if found, err := s.cached(ctx, k, &out); err != nil {
		return out, err
	} else if found {
		out.Cached = true
		return out, nil
	}
	out = Translation{Subject: m.Subject, Engine: engine, TargetLang: target}
	timeout := prefs.Timeout
	if engine == "ai" {
		timeout = min(timeout, ai.Timeout)
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Second)
	defer cancel()
	limit := 3500
	switch engine {
	case "mymemory":
		limit = 450
	case "bing", "deepl":
		limit = 8000
	}
	plan := translatePlan{remaining: prefs.MaxChars, limit: limit}
	plan.add(&out.Subject)
	var nodes []*html.Node
	// 除字符预算外还限制解析体积；过大邮件只解析安全的前缀。
	const bodyLimit = 384 << 10
	if m.HTML != "" {
		nodes, err = translationDOM(mailtext.BytePrefix(m.HTML, bodyLimit), &plan)
		if err != nil {
			return out, err
		}
		plan.truncated = plan.truncated || len(m.HTML) > bodyLimit
	} else {
		// 以原始偏移逐行排程；不为任意数量的换行分配切片，也不丢弃未翻译的行。
		out.Text = m.Text
		for from := 0; from < len(out.Text); {
			if plan.remaining == 0 || len(plan.parts) >= 160 {
				plan.truncated = plan.truncated || strings.TrimSpace(out.Text[from:]) != ""
				break
			}
			to := strings.IndexByte(out.Text[from:], '\n')
			if to < 0 {
				to = len(out.Text)
			} else {
				to += from
			}
			if to-from > bodyLimit {
				plan.truncated = true
				plan.addRange(&out.Text, from, from+len(mailtext.BytePrefix(out.Text[from:to], bodyLimit)))
			} else {
				plan.addRange(&out.Text, from, to)
			}
			from = to + 1
		}
	}

	if plan.used > 0 {
		if engine == "ai" {
			release, e := s.takeAI()
			if e != nil {
				return out, e
			}
			defer release()
		}
		allowed, e := s.repo.ReserveTranslation(ctx, time.Now().UTC().Format(time.DateOnly), plan.used, prefs.DailyMaxChars)
		if e != nil {
			return out, e
		}
		if !allowed {
			return out, ErrQuota
		}
		if e = s.translatePlan(ctx, &plan, &out, prefs, secret, ai, aiSecret); e != nil {
			return out, e
		}
	}
	if nodes != nil {
		var b strings.Builder
		for _, node := range nodes {
			if err := html.Render(&b, node); err != nil {
				return out, ErrFormat
			}
		}
		out.HTML = b.String()
	}
	out.Truncated = plan.truncated
	return out, s.cache(ctx, k, out)
}

func (s *Service) translatePlan(ctx context.Context, p *translatePlan, out *Translation, prefs settings.Translation, key string, ai settings.AI, aiKey string) error {
	client := client(false)
	if out.Engine == "ai" {
		client = aiClient(ai)
	}
	var translated []string
	translatedBytes := 0
	var bing *bingSession
	source := ""
	if out.Engine == "mymemory" {
		source = guessLanguage(p.parts)
	}
	for i := 0; i < len(p.parts); {
		j, total := i, 0
		// 网页接口用行分隔批量提交，结果行数不匹配时逐段重试；数组接口直接核对项数。
		for j < len(p.parts) && j-i < 32 && total+len(p.parts[j].text)+1 <= p.limit+1 {
			total += len(p.parts[j].text) + 1
			j++
		}
		input := make([]string, j-i)
		for at := range input {
			input[at] = p.parts[i+at].text
		}
		var got []string
		var detected string
		var err error
		switch out.Engine {
		case "ai":
			got, err = s.aiTranslate(ctx, client, ai, aiKey, out.TargetLang, input)
		case "deepl":
			got, detected, err = s.deepL(ctx, client, prefs.DeepLTier, key, out.TargetLang, input)
		default:
			call := func(text string) (string, string, error) {
				return s.webTranslate(ctx, client, out.Engine, text, source, out.TargetLang, prefs.MyMemoryEmail, &bing)
			}
			got, detected, err = webBatch(input, call)
		}
		if err != nil {
			return err
		}
		if len(got) != len(input) {
			return ErrFormat
		}
		if out.SourceLang == "" && detected != "" {
			out.SourceLang, _ = settings.Lang(strings.ReplaceAll(detected, "_", "-"))
		}
		for _, line := range got {
			translatedBytes += len(line)
			if strings.TrimSpace(line) == "" || len(line) > 48<<10 || translatedBytes > 512<<10 {
				return ErrFormat
			}
			// 节点原本可能跨行，但翻译一个纯文本行绝不能增加输出行。
			translated = append(translated, strings.TrimSpace(strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ").Replace(line)))
		}
		i = j
	}
	// 每个目标的原始偏移固定；依序拷贝，同时避免长节点反复分配。
	for i := 0; i < len(p.parts); {
		dest := p.parts[i].dest
		var b strings.Builder
		from := 0
		for i < len(p.parts) && p.parts[i].dest == dest {
			part := p.parts[i]
			b.WriteString((*dest)[from:part.start])
			b.WriteString(translated[i])
			from = part.end
			i++
		}
		b.WriteString((*dest)[from:])
		*dest = b.String()
	}
	return nil
}

func webBatch(in []string, call func(string) (string, string, error)) ([]string, string, error) {
	if len(in) > 1 {
		// 原始节点内部若有换行，不能把它们和节点边界混淆。
		hasNewline := slices.ContainsFunc(in, func(v string) bool { return strings.ContainsAny(v, "\r\n") })
		if !hasNewline {
			out, lang, err := call(strings.Join(in, "\n"))
			if err != nil {
				return nil, "", err
			}
			lines := strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n")
			if len(lines) == len(in) && !slices.ContainsFunc(lines, func(v string) bool { return strings.TrimSpace(v) == "" }) {
				return lines, lang, nil
			}
		}
	}
	result := make([]string, len(in))
	lang := ""
	for i, txt := range in {
		v, src, e := call(txt)
		if e != nil {
			return nil, "", e
		}
		result[i] = v
		if lang == "" {
			lang = src
		}
	}
	return result, lang, nil
}
