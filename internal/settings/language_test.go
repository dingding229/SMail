package settings

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"smail/internal/crypto"
	"smail/internal/netguard"
	"smail/internal/store/sqlite"
)

func TestLanguageKeysAreSealedWithSeparatePurposes(t *testing.T) {
	ctx := context.Background()
	db, err := sqlite.New(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	c, err := crypto.New([32]byte{5})
	if err != nil {
		t.Fatal(err)
	}
	s := NewLanguage(db, c)
	secret := "t19-unit-test-secret"
	url, model := "https://proxy.example.invalid/v1", "fixture"
	ai, err := s.SaveAI(ctx, AIUpdate{APIKey: &secret, BaseURL: &url, Model: &model})
	if err != nil || !ai.APIKeySet {
		t.Fatal("保存 AI 设置失败")
	}
	tr, err := s.SaveTranslation(ctx, TranslationUpdate{DeepLKey: &secret})
	if err != nil || !tr.DeepLKeySet {
		t.Fatal("保存翻译设置失败")
	}
	for _, key := range []string{aiKey, translationKey} {
		raw, err := db.Setting(ctx, key)
		if err != nil || bytes.Contains(raw, []byte(secret)) {
			t.Fatal("设置持久层泄露明文")
		}
		var saved struct {
			Sealed []byte `json:"sealed"`
		}
		if json.Unmarshal(raw, &saved) != nil || len(saved.Sealed) < 16 {
			t.Fatal("缺少 AES-GCM 密文")
		}
		got, err := c.Open(saved.Sealed, key)
		if err != nil || string(got) != secret {
			t.Fatal("密文无法按用途解密")
		}
		if _, err = c.Open(saved.Sealed, key+"/other"); !errors.Is(err, crypto.ErrCiphertext) {
			t.Fatal("密文能跨用途解密")
		}
	}
	if _, got, err := s.AIRuntime(ctx); err != nil || got != secret {
		t.Fatal("AI 运行设置未恢复密钥")
	}
	if _, got, err := s.TranslationRuntime(ctx); err != nil || got != secret {
		t.Fatal("翻译运行设置未恢复密钥")
	}
	empty := ""
	if ai, err := s.SaveAI(ctx, AIUpdate{APIKey: &empty}); err != nil || ai.APIKeySet {
		t.Fatal("无法清除 AI 密钥")
	}
}

func TestNormalizeAIEndpoint(t *testing.T) {
	for _, v := range []struct {
		from, to string
		private  bool
		err      error
	}{
		{"https://proxy.example.invalid", "https://proxy.example.invalid/v1/chat/completions", false, nil},
		{"https://proxy.example.invalid/custom/v1/", "https://proxy.example.invalid/custom/v1/chat/completions", false, nil},
		{"https://proxy.example.invalid/chat/completions", "https://proxy.example.invalid/chat/completions", false, nil},
		{"http://127.0.0.1:11434/v1", "http://127.0.0.1:11434/v1/chat/completions", true, nil},
		{"https://127.0.0.1/v1", "", false, netguard.ErrBlocked},
		{"http://[fd00:ec2::254]/v1", "", true, netguard.ErrBlocked},
		{"http://169.254.169.254/v1", "", true, netguard.ErrBlocked},
		{"https://user:secret@proxy.example.invalid/v1", "", false, ErrInvalid},
		{"https://proxy.example.invalid/v1?key=sensitive", "", false, ErrInvalid},
		{"https://proxy.example.invalid/v1/../", "", false, ErrInvalid},
	} {
		if got, err := NormalizeAIEndpoint(v.from, v.private); got != v.to || !errors.Is(err, v.err) {
			t.Errorf("AI URL 规范化与阻止规则不一致：%v", err)
		}
	}
}
