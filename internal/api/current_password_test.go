package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"smail/internal/auth"
	"smail/internal/backup"
	"smail/internal/config"
	"smail/internal/crypto"
	"smail/internal/store/sqlite"
)

func TestCurrentPasswordFailuresKeepSessionAndShareLoginLimit(t *testing.T) {
	dir := t.TempDir()
	db, err := sqlite.New(context.Background(), filepath.Join(dir, "fixture.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	key := [32]byte{1}
	cipher, err := crypto.New(key)
	if err != nil {
		t.Fatal(err)
	}
	service, err := backup.New(db, config.Config{DataDir: dir, BackupUploadBytes: 32 << 20}, "test")
	if err != nil {
		t.Fatal(err)
	}
	h := New(fixtureAuth(t, db, cipher, key), nil, slog.New(slog.NewTextHandler(io.Discard, nil)), Options{Backup: service})
	var cookie *http.Cookie
	var csrf string
	request := func(method, path, body, contentType string, authenticate bool, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", contentType)
		if authenticate {
			r.AddCookie(cookie)
			r.Header.Set("X-CSRF-Token", csrf)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s 状态 %d，期望 %d", method, path, w.Code, want)
		}
		return w
	}
	const applicationJSON = "application/json"
	init := request("POST", "/setup", fixtureSetup(`{"password":"synthetic-correct-password"}`), applicationJSON, false, 200)
	cookie = init.Result().Cookies()[0]
	var logged auth.Session
	if err = json.Unmarshal(init.Body.Bytes(), &logged); err != nil || logged.CSRFToken == "" {
		t.Fatal("测试会话无效")
	}
	csrf = logged.CSRFToken
	var upload bytes.Buffer
	fields := multipart.NewWriter(&upload)
	if fields.WriteField("currentPassword", "synthetic-wrong-password") != nil || fields.WriteField("passphrase", "synthetic-backup-phrase") != nil || fields.Close() != nil {
		t.Fatal("构造测试上传失败")
	}
	for _, tc := range []struct{ method, path, body, kind string }{
		{"PUT", "/settings/profile", `{"username":"admin","email":"owner@example.invalid","currentPassword":"synthetic-wrong-password"}`, applicationJSON},
		{"PUT", "/settings/backup", `{"passphrase":"synthetic-backup-phrase","currentPassword":"synthetic-wrong-password"}`, applicationJSON},
		{"POST", "/backups/restore", upload.String(), fields.FormDataContentType()},
		{"PUT", "/auth/password", `{"oldPassword":"synthetic-wrong-password","newPassword":"synthetic-next-password"}`, applicationJSON},
		{"DELETE", "/auth/totp", `{"password":"synthetic-wrong-password"}`, applicationJSON},
	} {
		failed := request(tc.method, tc.path, tc.body, tc.kind, true, 403)
		var e struct{ Code, Message string }
		if json.Unmarshal(failed.Body.Bytes(), &e) != nil || e.Code != "current_password_invalid" || e.Message != "当前密码错误" {
			t.Errorf("%s 返回了不一致的认证错误", tc.path)
		}
		request("GET", "/auth/session", "", applicationJSON, true, 200)
	}
	blocked := request("POST", "/auth/login", fixtureLogin(`{"password":"synthetic-correct-password"}`), applicationJSON, false, 429)
	if blocked.Header().Get("Retry-After") == "" {
		t.Error("共享认证限速没有 Retry-After")
	}
	request("PUT", "/settings/backup", `{"currentPassword":"synthetic-wrong-password"}`, applicationJSON, false, 401)
}
