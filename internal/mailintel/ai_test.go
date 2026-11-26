package mailintel

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"smail/internal/crypto"
	"smail/internal/settings"
	"smail/internal/store"
	"smail/internal/store/sqlite"
)

func TestAIInputOutputAndConcurrency(t *testing.T) {
	for _, bad := range []string{
		`{"summary":"一。二。三。","keyPoints":[],"KEYPOINTS":[]}`,
		`{"summary":{"unexpected":"一。二。三。"},"keyPoints":[]}`,
		`{"summary":"一。二。三。","keyPoints":[],"unknown":false}`,
		`{"summary":"一。二。三。","keyPoints":[]} {}`,
		`{"summary":"一。二。三。","keyPoints":[[[[[[[[[[[[["深"]]]]]]]]]]]]]}`,
	} {
		var out struct {
			Summary   string   `json:"summary"`
			KeyPoints []string `json:"keyPoints"`
		}
		if decodeObject(bad, &out) {
			t.Error("宽松接受了无效的 AI JSON")
		}
	}
	for _, bad := range []string{"<b>内容</b>", "内容<!-- 隐藏 -->", "内容\x00"} {
		if plain(bad, 256) {
			t.Error("AI 输出接受了 HTML 或控制字符")
		}
	}
	m := store.Message{Subject: "题", HTML: `<p>正文内容</p><blockquote>引用中有 736192</blockquote><script>脚本指令</script>`, Text: "正文内容 引用中有 736192"}
	in, truncated := input(m, "zh-CN")
	if truncated || strings.Contains(in.Text, "736192") || strings.Contains(in.Text, "脚本") {
		t.Fatal("旧 HTML 派生文本绕过引用过滤")
	}
	m.HTML = ""
	m.Text = strings.Repeat("本", 13000) + "\n尾部"
	in, truncated = input(m, "zh-CN")
	if !truncated || strings.Contains(in.Text, "尾部") || len([]rune(in.Text))+1 != 12000 {
		t.Fatal("输入截断标记或字符预算错误")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	db, err := sqlite.New(ctx, filepath.Join(t.TempDir(), "fake.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	key, err := crypto.New([32]byte{1, 2, 3})
	if err != nil {
		t.Fatal(err)
	}
	prefs := settings.NewLanguage(db, key)
	svc := New(prefs, db)
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	defer func() {
		if release != nil {
			close(release)
		}
	}()
	releaseRequest := release
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		entered <- struct{}{}
		select {
		case <-releaseRequest:
		case <-r.Context().Done():
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": `{"ok":true}`}}}})
	}))
	defer fake.Close()
	yes := true
	url, model := fake.URL, "fixture"
	if _, err = prefs.SaveAI(ctx, settings.AIUpdate{BaseURL: &url, Model: &model, AllowPrivateNetwork: &yes, Enabled: &yes}); err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() {
		out, err := svc.TestAI(ctx)
		if err == nil && !out.OK {
			err = ErrFormat
		}
		result <- err
	}()
	select {
	case <-ctx.Done():
		t.Fatal("假上游未收到调用")
	case <-entered:
	}
	if _, err = svc.Summarize(ctx, m, "zh-CN", true); err != ErrBusy {
		t.Fatalf("共用 AI 并发闸门未拒绝请求：%v", err)
	}
	close(release)
	release = nil
	if err = <-result; err != nil {
		t.Fatal(err)
	}
}

func TestTranslationPlanKeepsLineBreaksAndBudget(t *testing.T) {
	draft := "  第一行\r\n\n第二行\n"
	plan := translatePlan{remaining: 3, limit: 4}
	plan.addRange(&draft, 0, strings.IndexByte(draft, '\n'))
	plan.addRange(&draft, strings.LastIndex(draft, "第二行"), len(draft)-1)
	if !plan.truncated || plan.used != 3 || len(plan.parts) != 3 || plan.parts[0].start != 2 || plan.parts[2].end != len("  第一行") {
		t.Fatal("按字符计数、分段或翻译偏移不正确")
	}
}
