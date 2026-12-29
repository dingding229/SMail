package sync

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"smail/internal/store"
	"smail/internal/store/sqlite"
)

func TestOTPBackfillAndBodyPreservation(t *testing.T) {
	ctx := context.Background()
	db, err := sqlite.New(ctx, filepath.Join(t.TempDir(), "otp.db"))
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(err)
	defer db.Close()
	must(db.SaveAccount(ctx, store.Account{ID: "a"}))
	for k, r := range map[string]store.FolderRole{"in": store.RoleInbox, "spam": store.RoleSpam, "trash": store.RoleTrash} {
		must(db.SaveFolder(ctx, store.Folder{ID: k, AccountID: "a", Path: k, Role: r}))
	}
	now := time.Now().UTC()
	m := func(id, folder string, uid uint32, days int) store.Message {
		return store.Message{ID: id, AccountID: "a", FolderID: folder, UID: uid, UIDValidity: 1, Date: now.AddDate(0, 0, -days), Subject: "设备验证"}
	}
	a, b, c, d := m("full", "in", 1, 1), m("snippet", "spam", 2, 2), m("old", "in", 3, 31), m("trash", "trash", 4, 1)
	a.Subject = "你的临时 ChatGPT 登录代码"
	a.BodyFetched = true
	a.HTML = "<p>输入此临时验证码以继续：</p><div>726814</div>"
	b.Snippet = "验证码：934278"
	c.Snippet = b.Snippet
	d.Snippet = b.Snippet
	must(db.SaveMessages(ctx, []store.Message{a, b, c, d}))
	mgr := New(ctx, db, nil, Config{}, nil)
	done, err := mgr.backfillOTP(ctx, db)
	must(err)
	if !done {
		t.Fatal("未标记回填完成")
	}
	for id, code := range map[string]string{"full": "726814", "snippet": "934278", "old": "", "trash": ""} {
		got, err := db.Message(ctx, id)
		must(err)
		if code == "" && got.OTP != nil || code != "" && (got.OTP == nil || got.OTP.Code != code || got.OTP.Confidence < .56) {
			t.Errorf("%s 回填结果错误", id)
		}
	}
	fresh := m("new", "in", 5, 1)
	fresh.Snippet = b.Snippet
	must(db.SaveMessage(ctx, fresh))
	_, err = mgr.backfillOTP(ctx, db)
	must(err)
	got, err := db.Message(ctx, fresh.ID)
	must(err)
	if got.OTP != nil {
		t.Fatal("回填不应在设置标记后重跑")
	}

	// 模拟按需抓取启动时摘要尚未提交，写回时摘要已经提交，且正文前缀未识别。
	racing := m("race", "in", 6, 1)
	must(db.SaveMessage(ctx, racing))
	body, err := db.Message(ctx, racing.ID)
	must(err)
	preview := body
	setPreview(&preview, "验证码：294687", true)
	saved, err := db.SavePreview(ctx, preview)
	must(err)
	if !saved {
		t.Fatal("摘要未提交")
	}
	body.BodyFetched = true
	body.HTML = "<div>独立的 HTML，不含码</div>"
	extractBodyOTP(&body, true)
	recorder := &eventRecorder{}
	mgr.cfg.Notifier = recorder
	must(mgr.saveFetchedBody(ctx, body, nil))
	events := recorder.Snapshot()
	if len(events) != 1 || events[0].OTP == nil || events[0].OTP.Code != "294687" {
		t.Fatal("正文事件清空了同期预取的验证码")
	}

	got, err = db.Message(ctx, body.ID)
	must(err)
	if got.OTP == nil || got.OTP.Code != "294687" || !got.BodyFetched {
		t.Fatal("同期预取验证码被清空")
	}
	extractBodyOTP(&got, true)
	if got.OTP == nil || got.OTP.Code != "294687" {
		t.Fatal("完整正文未识别时应保留旧码")
	}
}
