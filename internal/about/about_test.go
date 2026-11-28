package about

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"smail/internal/store/sqlite"
)

func TestChangelogAndFakeUpdateCheck(t *testing.T) {
	entries := Parse("# 更新日志\n## [未发布]\n### 新增\n- <a>数据</a>\n## [1.0.0] - 2026-11-28\n### 修复\n- 说明\n")
	if len(entries) != 2 || entries[0].Sections[0].Items[0] != "<a>数据</a>" || entries[1].Date != "2026-11-28" {
		t.Fatal("结构化解析失败")
	}
	var count, mode atomic.Int32
	sha := strings.Repeat("b", 40)
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		if mode.Load() == 2 {
			<-r.Context().Done()
			return
		}
		if strings.HasSuffix(r.URL.Path, "/releases/latest") {
			if mode.Load() == 1 {
				http.NotFound(w, r)
				return
			}
			_, _ = fmt.Fprint(w, `{"tag_name":"v1.2.3","html_url":"https://github.com/example/smail/releases/tag/v1.2.3","body":"更新","published_at":"2026-11-28T12:00:00Z"}`)
			return
		}
		_, _ = fmt.Fprintf(w, `{"sha":%q}`, sha)
	}))
	defer fake.Close()
	ctx := context.Background()
	db, err := sqlite.New(ctx, filepath.Join(t.TempDir(), "about.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	svc, err := New(db, "example/smail", true, Info{Version: "v1.2.2", Commit: strings.Repeat("a", 40)})
	if err != nil {
		t.Fatal(err)
	}
	svc.base, svc.client = fake.URL, fake.Client()
	now := time.Now()
	svc.now = func() time.Time { return now }
	v, err := svc.Check(ctx)
	if err != nil || v.LatestVersion != "v1.2.3" || !v.UpdateAvailable || v.ReleaseURL == "" {
		t.Fatal("Release 更新检查错误")
	}
	mode.Store(1)
	now = now.Add(5 * time.Hour)
	_, err = svc.Check(ctx)
	if err != nil || count.Load() != 1 {
		t.Fatal("6 小时内未使用缓存")
	}
	now = now.Add(time.Hour)
	v, err = svc.Check(ctx)
	if err != nil || v.LatestCommit != sha || !v.UpdateAvailable || count.Load() != 3 {
		t.Fatal("main 提交回退错误")
	}
	if _, err = svc.SetEnabled(ctx, false); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Check(ctx); !errors.Is(err, ErrDisabled) || count.Load() != 3 {
		t.Fatal("设置关闭后联网")
	}
	svc.hardEnabled = false
	if enabled, err := svc.SetEnabled(ctx, true); err != nil || enabled {
		t.Fatal("设置覆盖了环境变量禁用")
	}
	mode.Store(2)
	short, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	if _, err = svc.query(short, now); !errors.Is(err, ErrTimeout) {
		t.Fatalf("超时分类错误：%v", err)
	}
}
