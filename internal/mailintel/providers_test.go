package mailintel

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTranslationProviderProtocols(t *testing.T) {
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/google":
			q := r.URL.Query()
			if q.Get("q") != "hello" || q.Get("tl") != "fr" || q.Get("sl") != "auto" || q.Get("client") != "gtx" {
				t.Error("Google 请求参数错误")
			}
			_, _ = io.WriteString(w, `[[["bon","hel"],["jour","lo"]],null,"en"]`)
		case "/bing-page":
			http.SetCookie(w, &http.Cookie{Name: "marker", Value: "local-mock"})
			_, _ = io.WriteString(w, `<div data-iid="translator.5010"></div><script>var IG = "mock"; var params_AbusePreventionHelper = [123456,"fake-token",3600000];</script>`)
		case "/bing-translate":
			_ = r.ParseForm()
			c, e := r.Cookie("marker")
			if e != nil || c.Value != "local-mock" || r.Form.Get("key") != "123456" || r.Form.Get("token") != "fake-token" || r.Form.Get("text") != "hello" || r.Form.Get("to") != "zh-Hans" || r.URL.Query().Get("IID") != "translator.5010.1" {
				t.Error("Bing 请求参数错误")
			}
			_, _ = io.WriteString(w, `[{"detectedLanguage":{"language":"en"},"translations":[{"text":"你好"}]}]`)
		case "/memory":
			q := r.URL.Query()
			if q.Get("q") != "hello" || q.Get("langpair") != "en|fr" || q.Get("de") != "tester@example.invalid" {
				t.Error("MyMemory 请求参数错误")
			}
			_, _ = io.WriteString(w, `{"responseStatus":"200","responseData":{"translatedText":"bon &amp; jour"}}`)
		case "/free", "/pro":
			var in struct {
				Text   []string `json:"text"`
				Target string   `json:"target_lang"`
			}
			if r.Header.Get("Authorization") != "DeepL-Auth-Key fake-deepl" || json.NewDecoder(r.Body).Decode(&in) != nil || len(in.Text) != 2 || in.Target != "ZH-HANT" {
				t.Error("DeepL 请求参数错误")
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"translations": []any{map[string]string{"text": r.URL.Path, "detected_source_language": "EN"}, map[string]string{"text": "完成"}}})
		default:
			t.Error("请求到未知假服务路径")
			w.WriteHeader(404)
		}
	}))
	defer fake.Close()
	c := client(true)
	ctx := context.Background()
	s := &Service{publicEndpoints: endpoints{fake.URL + "/google", fake.URL + "/bing-page", fake.URL + "/bing-translate", fake.URL + "/memory", fake.URL + "/free", fake.URL + "/pro"}}
	for _, v := range []struct{ engine, target, targetText string }{{"google", "fr", "bonjour"}, {"bing", "zh-CN", "你好"}, {"mymemory", "fr", "bon & jour"}} {
		t.Run(v.engine, func(t *testing.T) {
			var state *bingSession
			got, lang, err := s.webTranslate(ctx, c, v.engine, "hello", "en", v.target, "tester@example.invalid", &state)
			if err != nil || got != v.targetText || lang != "en" {
				t.Errorf("假服务解析失败：%v", err)
			}
		})
	}
	for _, tier := range []string{"free", "pro"} {
		got, lang, err := s.deepL(ctx, c, tier, "fake-deepl", "zh-TW", []string{"Hello", "World"})
		if err != nil || len(got) != 2 || got[0] != "/"+tier || lang != "EN" {
			t.Errorf("DeepL %s 档位错误：%v", tier, err)
		}
	}
}

func TestGuardedHTTPClassifications(t *testing.T) {
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "http://169.254.169.254/", http.StatusFound)
		case "/oversize":
			_, _ = io.WriteString(w, strings.Repeat("x", maxUpstreamBody+1))
		case "/timeout":
			<-r.Context().Done()
		default:
			var code int
			_, _ = fmt.Sscanf(r.URL.Path, "/%d", &code)
			w.WriteHeader(code)
		}
	}))
	defer fake.Close()
	for path, want := range map[string]error{"/redirect": ErrBlocked, "/oversize": ErrFormat, "/timeout": ErrTimeout, "/401": ErrAuth, "/429": ErrRate, "/456": ErrRate, "/502": ErrConnect, "/422": ErrFormat} {
		t.Run(path, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
			defer cancel()
			if _, err := exchange(ctx, client(true), http.MethodGet, fake.URL+path, "", "", nil); err != want {
				t.Errorf("错误分类失败：%v", err)
			}
		})
	}
	if _, err := exchange(context.Background(), client(false), http.MethodGet, fake.URL+"/200", "", "", nil); err != ErrBlocked {
		t.Fatal("默认访问了环回接口")
	}
}
