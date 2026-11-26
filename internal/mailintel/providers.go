package mailintel

import (
	"bytes"
	"context"
	"encoding/json"
	"html"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	htmlnode "golang.org/x/net/html"
)

type endpoints struct{ google, bingPage, bing, memory, deepFree, deepPro string }

var productionEndpoints = endpoints{
	google: "https://translate.googleapis.com/translate_a/single", bingPage: "https://www.bing.com/translator", bing: "https://www.bing.com/ttranslatev3",
	memory: "https://api.mymemory.translated.net/get", deepFree: "https://api-free.deepl.com/v2/translate", deepPro: "https://api.deepl.com/v2/translate",
}

func query(endpoint string, v url.Values) string { return endpoint + "?" + v.Encode() }
func (s *Service) webTranslate(ctx context.Context, c *http.Client, engine, text, source, target, email string, bing **bingSession) (string, string, error) {
	switch engine {
	case "google":
		return s.google(ctx, c, text, target)
	case "mymemory":
		return s.memory(ctx, c, text, source, target, email)
	case "bing":
		return s.bing(ctx, c, text, target, bing)
	default:
		return "", "", ErrTranslationDisabled
	}
}
func (s *Service) google(ctx context.Context, c *http.Client, text, target string) (string, string, error) {
	raw, err := exchange(ctx, c, "GET", query(s.publicEndpoints.google, url.Values{"client": {"gtx"}, "sl": {"auto"}, "tl": {target}, "dt": {"t"}, "q": {text}}), "", "", nil)
	if err != nil {
		return "", "", err
	}
	var top []json.RawMessage
	var rows [][]json.RawMessage
	if json.Unmarshal(raw, &top) != nil || len(top) == 0 || json.Unmarshal(top[0], &rows) != nil {
		return "", "", ErrFormat
	}
	var b strings.Builder
	for _, row := range rows {
		var text string
		if len(row) == 0 || bytes.Equal(row[0], []byte("null")) {
			continue
		}
		if json.Unmarshal(row[0], &text) != nil {
			return "", "", ErrFormat
		}
		b.WriteString(text)
	}
	var source string
	if len(top) > 2 {
		_ = json.Unmarshal(top[2], &source)
	}
	if b.Len() == 0 {
		return "", "", ErrFormat
	}
	return b.String(), source, nil
}
func (s *Service) deepL(ctx context.Context, c *http.Client, tier, key, target string, texts []string) ([]string, string, error) {
	addr := s.publicEndpoints.deepFree
	if tier == "pro" {
		addr = s.publicEndpoints.deepPro
	}
	lang := strings.ToUpper(target)
	switch lang {
	case "ZH-CN", "ZH-SG", "ZH-HANS":
		lang = "ZH-HANS"
	case "ZH-TW", "ZH-HK", "ZH-HANT":
		lang = "ZH-HANT"
	}
	raw, err := exchange(ctx, c, "POST", addr, "application/json", "DeepL-Auth-Key "+key, asJSON(map[string]any{"text": texts, "target_lang": lang}))
	if err != nil {
		return nil, "", err
	}
	var reply struct {
		Translations []struct {
			Text   string `json:"text"`
			Source string `json:"detected_source_language"`
		} `json:"translations"`
	}
	if json.Unmarshal(raw, &reply) != nil || len(reply.Translations) != len(texts) {
		return nil, "", ErrFormat
	}
	got := make([]string, len(texts))
	source := ""
	for i, v := range reply.Translations {
		got[i] = v.Text
		if source == "" {
			source = v.Source
		}
	}
	return got, source, nil
}
func (s *Service) memory(ctx context.Context, c *http.Client, text, source, target, email string) (string, string, error) {
	if source == target {
		return text, source, nil
	}
	values := url.Values{"q": {text}, "langpair": {source + "|" + target}}
	if email != "" {
		values.Set("de", email)
	}
	raw, err := exchange(ctx, c, "GET", query(s.publicEndpoints.memory, values), "", "", nil)
	if err != nil {
		return "", "", err
	}
	var reply struct {
		Status json.RawMessage `json:"responseStatus"`
		Quota  bool            `json:"quotaFinished"`
		Data   struct {
			Text string `json:"translatedText"`
		} `json:"responseData"`
	}
	if json.Unmarshal(raw, &reply) != nil {
		return "", "", ErrFormat
	}
	if reply.Quota {
		return "", "", ErrRate
	}
	if status := numericStatus(reply.Status); status != 200 {
		return "", "", statusFailure(status)
	}
	return html.UnescapeString(reply.Data.Text), source, nil
}

// MyMemory 要求显式源语言；先按字形/常见词判断，不额外把邮件交给另一个服务。
func guessLanguage(parts []translatePart) string {
	var han, kana, hangul, cyrillic, arabic, deva, thai int
	var sample strings.Builder
	for _, p := range parts {
		for _, r := range p.text {
			switch {
			case unicode.In(r, unicode.Hiragana, unicode.Katakana):
				kana++
			case unicode.Is(unicode.Han, r):
				han++
			case unicode.Is(unicode.Hangul, r):
				hangul++
			case unicode.Is(unicode.Cyrillic, r):
				cyrillic++
			case unicode.Is(unicode.Arabic, r):
				arabic++
			case unicode.Is(unicode.Devanagari, r):
				deva++
			case unicode.Is(unicode.Thai, r):
				thai++
			}
			if sample.Len() < 4096 {
				sample.WriteRune(unicode.ToLower(r))
			}
		}
		if sample.Len() < 4096 {
			sample.WriteByte(' ')
		}
	}
	switch {
	case kana > 0:
		return "ja"
	case hangul > 0:
		return "ko"
	case han > 0:
		return "zh-CN"
	case cyrillic > 0:
		return "ru"
	case arabic > 0:
		return "ar"
	case deva > 0:
		return "hi"
	case thai > 0:
		return "th"
	}
	words := map[string]int{}
	for _, word := range strings.FieldsFunc(sample.String(), func(r rune) bool { return !unicode.IsLetter(r) }) {
		words[word]++
	}
	best, score := "en", 0
	for _, group := range []struct{ lang, words string }{{"fr", "bonjour avec vous votre merci pour dans veuillez"}, {"es", "hola gracias para usted correo favor estimado"}, {"de", "hallo danke ihr bitte mit diese eine und"}, {"pt", "olá você obrigado uma sua não com"}, {"it", "ciao grazie della questo sono della per"}} {
		sum := 0
		for _, word := range strings.Fields(group.words) {
			sum += words[word]
		}
		if sum > score {
			best, score = group.lang, sum
		}
	}
	return best
}

type bingSession struct {
	ig, iid, key, token string
	client              *http.Client
	counter             int
}

var (
	bingIG        = regexp.MustCompile(`\bIG\b["']?\s*[:=]\s*["']([a-zA-Z0-9_-]{1,128})["']`)
	bingID        = regexp.MustCompile(`^translator\.[0-9]+(?:\.[0-9]+)*$`)
	bingChallenge = regexp.MustCompile(`\bparams_AbusePreventionHelper\s*=\s*\[\s*["']?([0-9]{1,20})["']?\s*,\s*["']([a-zA-Z0-9+/_=.:~%-]+)["']\s*,`)
)

func (s *Service) openBing(ctx context.Context, c *http.Client) (*bingSession, error) {
	copy := *c
	copy.Jar, _ = cookiejar.New(nil)
	raw, err := exchange(ctx, &copy, "GET", s.publicEndpoints.bingPage, "", "", nil)
	if err != nil {
		return nil, err
	}
	state := &bingSession{client: &copy}
	tokenizer := htmlnode.NewTokenizer(bytes.NewReader(raw))
	inScript := false
	for kind := tokenizer.Next(); kind != htmlnode.ErrorToken; kind = tokenizer.Next() {
		switch kind {
		case htmlnode.StartTagToken:
			tag := tokenizer.Token()
			inScript = tag.Data == "script"
			for _, attr := range tag.Attr {
				if attr.Key == "data-iid" && bingID.MatchString(attr.Val) && state.iid == "" {
					state.iid = attr.Val
				}
			}
		case htmlnode.EndTagToken:
			inScript = false
		case htmlnode.TextToken:
			if inScript {
				script := tokenizer.Text()
				if m := bingIG.FindSubmatch(script); m != nil {
					state.ig = string(m[1])
				}
				if m := bingChallenge.FindSubmatch(script); m != nil && len(m[2]) <= 2048 {
					state.key, state.token = string(m[1]), string(m[2])
				}
			}
		}
		if state.ig != "" && state.iid != "" && state.token != "" {
			return state, nil
		}
	}
	return nil, ErrFormat
}
func (s *Service) bing(ctx context.Context, c *http.Client, text, target string, holder **bingSession) (string, string, error) {
	switch target {
	case "zh-CN", "zh-SG":
		target = "zh-Hans"
	case "zh-TW", "zh-HK":
		target = "zh-Hant"
	}
	for range 2 {
		if *holder == nil {
			session, err := s.openBing(ctx, c)
			if err != nil {
				return "", "", err
			}
			*holder = session
		}
		state := *holder
		state.counter++
		addr := query(s.publicEndpoints.bing, url.Values{"isVertical": {"1"}, "IG": {state.ig}, "IID": {state.iid + "." + strconv.Itoa(state.counter)}})
		form := url.Values{"fromLang": {"auto-detect"}, "to": {target}, "text": {text}, "key": {state.key}, "token": {state.token}}
		raw, err := exchange(ctx, state.client, "POST", addr, "application/x-www-form-urlencoded", "", strings.NewReader(form.Encode()))
		if err == ErrAuth {
			*holder = nil
			continue
		}
		if err != nil {
			return "", "", err
		}
		var data []struct {
			Translations []struct {
				Text string `json:"text"`
			} `json:"translations"`
			Detected struct {
				Language string `json:"language"`
			} `json:"detectedLanguage"`
		}
		if json.Unmarshal(raw, &data) == nil && len(data) == 1 && len(data[0].Translations) == 1 {
			return data[0].Translations[0].Text, data[0].Detected.Language, nil
		}
		var fault struct {
			Status json.RawMessage `json:"statusCode"`
		}
		if json.Unmarshal(raw, &fault) == nil {
			err = statusFailure(numericStatus(fault.Status))
			if err == ErrAuth {
				*holder = nil
				continue
			}
			return "", "", err
		}
		return "", "", ErrFormat
	}
	return "", "", ErrAuth
}
func numericStatus(v json.RawMessage) int {
	n, _ := strconv.Atoi(strings.Trim(string(v), `"`))
	return n
}
