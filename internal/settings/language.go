package settings

import (
	"context"
	"encoding/json"
	"errors"
	"net/mail"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/text/language"

	"smail/internal/crypto"
	"smail/internal/netguard"
	"smail/internal/store"
)

const (
	translationKey = "translation.v1"
	aiKey          = "ai.v1"
	DefaultTimeout = 30
)

type Translation struct {
	EnabledEngines    []string `json:"enabledEngines"`
	DefaultEngine     string   `json:"defaultEngine"`
	DefaultTargetLang string   `json:"defaultTargetLang"`
	DeepLTier         string   `json:"deeplTier"`
	MyMemoryEmail     string   `json:"myMemoryEmail"`
	MaxChars          int      `json:"maxChars"`
	DailyMaxChars     int      `json:"dailyMaxChars"`
	Timeout           int      `json:"timeout"`
	DeepLKeySet       bool     `json:"deeplKeySet"`
}
type TranslationUpdate struct {
	EnabledEngines    *[]string `json:"enabledEngines"`
	DefaultEngine     *string   `json:"defaultEngine"`
	DefaultTargetLang *string   `json:"defaultTargetLang"`
	DeepLTier         *string   `json:"deeplTier"`
	MyMemoryEmail     *string   `json:"myMemoryEmail"`
	MaxChars          *int      `json:"maxChars"`
	DailyMaxChars     *int      `json:"dailyMaxChars"`
	Timeout           *int      `json:"timeout"`
	DeepLKey          *string   `json:"deeplKey"`
}
type AI struct {
	Enabled             bool   `json:"enabled"`
	BaseURL             string `json:"baseUrl"`
	Model               string `json:"model"`
	APIKeySet           bool   `json:"apiKeySet"`
	AllowPrivateNetwork bool   `json:"allowPrivateNetwork"`
	Timeout             int    `json:"timeout"`
}
type AIUpdate struct {
	Enabled             *bool   `json:"enabled"`
	BaseURL             *string `json:"baseUrl"`
	Model               *string `json:"model"`
	APIKey              *string `json:"apiKey"`
	AllowPrivateNetwork *bool   `json:"allowPrivateNetwork"`
	Timeout             *int    `json:"timeout"`
}
type translationRecord struct {
	Translation
	Sealed []byte `json:"sealed,omitempty"`
}
type aiRecord struct {
	AI
	Sealed []byte `json:"sealed,omitempty"`
}

type LanguageService struct {
	repo   store.SettingsRepository
	cipher *crypto.Cipher
	mu     sync.Mutex
}

func NewLanguage(repo store.SettingsRepository, cipher *crypto.Cipher) *LanguageService {
	return &LanguageService{repo: repo, cipher: cipher}
}

func (s *LanguageService) read(ctx context.Context, key string, dst any) error {
	raw, err := s.repo.Setting(ctx, key)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, dst)
}
func (s *LanguageService) save(ctx context.Context, key string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return s.repo.SetSetting(ctx, key, raw)
}
func (s *LanguageService) translation(ctx context.Context) (translationRecord, error) {
	v := translationRecord{Translation: Translation{EnabledEngines: []string{}, DefaultEngine: "google", DefaultTargetLang: "auto", DeepLTier: "free", MaxChars: 20000, DailyMaxChars: 200000, Timeout: DefaultTimeout}}
	err := s.read(ctx, translationKey, &v)
	v.DeepLKeySet = len(v.Sealed) > 0
	return v, err
}
func (s *LanguageService) ai(ctx context.Context) (aiRecord, error) {
	v := aiRecord{AI: AI{Timeout: DefaultTimeout}}
	err := s.read(ctx, aiKey, &v)
	v.APIKeySet = len(v.Sealed) > 0
	return v, err
}
func (s *LanguageService) Translation(ctx context.Context) (Translation, error) {
	v, err := s.translation(ctx)
	return v.Translation, err
}
func (s *LanguageService) AI(ctx context.Context) (AI, error) { v, err := s.ai(ctx); return v.AI, err }
func (s *LanguageService) TranslationRuntime(ctx context.Context) (Translation, string, error) {
	v, err := s.translation(ctx)
	if err != nil {
		return v.Translation, "", err
	}
	key, err := s.open(v.Sealed, translationKey)
	return v.Translation, key, err
}
func (s *LanguageService) AIRuntime(ctx context.Context) (AI, string, error) {
	v, err := s.ai(ctx)
	if err != nil {
		return v.AI, "", err
	}
	key, err := s.open(v.Sealed, aiKey)
	return v.AI, key, err
}
func (s *LanguageService) open(raw []byte, purpose string) (string, error) {
	if len(raw) == 0 {
		return "", nil
	}
	key, err := s.cipher.Open(raw, purpose)
	return string(key), err
}
func (s *LanguageService) updateSecret(dst *[]byte, src *string, purpose string) error {
	if src == nil {
		return nil
	}
	plain := strings.TrimSpace(*src)
	if plain == "" {
		*dst = nil
		return nil
	}
	if len(plain) > 4096 || strings.IndexFunc(plain, func(r rune) bool { return r < 33 || r > 126 }) >= 0 {
		return ErrInvalid
	}
	raw, err := s.cipher.Seal([]byte(plain), purpose)
	if err == nil {
		*dst = raw
	}
	return err
}
func apply[T any](dst *T, src *T) {
	if src != nil {
		*dst = *src
	}
}
func IsEngine(s string) bool {
	switch s {
	case "google", "bing", "mymemory", "deepl", "ai":
		return true
	}
	return false
}

func Lang(s string) (string, error) {
	if len(s) > 35 || s == "" || strings.IndexFunc(s, func(r rune) bool {
		return !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-')
	}) >= 0 {
		return "", ErrInvalid
	}
	tag, err := language.Parse(s)
	if err != nil || tag == language.Und {
		return "", ErrInvalid
	}
	return tag.String(), nil
}

func (s *LanguageService) SaveTranslation(ctx context.Context, u TranslationUpdate) (Translation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, err := s.translation(ctx)
	if err != nil {
		return v.Translation, err
	}
	apply(&v.EnabledEngines, u.EnabledEngines)
	apply(&v.DefaultEngine, u.DefaultEngine)
	apply(&v.DefaultTargetLang, u.DefaultTargetLang)
	apply(&v.DeepLTier, u.DeepLTier)
	apply(&v.MyMemoryEmail, u.MyMemoryEmail)
	apply(&v.MaxChars, u.MaxChars)
	apply(&v.DailyMaxChars, u.DailyMaxChars)
	apply(&v.Timeout, u.Timeout)
	if v.DefaultTargetLang != "auto" {
		v.DefaultTargetLang, err = Lang(v.DefaultTargetLang)
		if err != nil {
			return v.Translation, err
		}
	}
	if !IsEngine(v.DefaultEngine) || v.DeepLTier != "free" && v.DeepLTier != "pro" || v.MaxChars < 1 || v.MaxChars > 100000 || v.DailyMaxChars < 1 || v.DailyMaxChars > 10000000 || v.Timeout < 1 || v.Timeout > 120 {
		return v.Translation, ErrInvalid
	}
	seen := map[string]bool{}
	for _, e := range v.EnabledEngines {
		if seen[e] || !IsEngine(e) {
			return v.Translation, ErrInvalid
		}
		seen[e] = true
	}
	if len(seen) > 0 && !seen[v.DefaultEngine] {
		return v.Translation, ErrInvalid
	}
	if v.MyMemoryEmail != "" {
		a, e := mail.ParseAddress(v.MyMemoryEmail)
		if e != nil || a.Address != v.MyMemoryEmail || len(v.MyMemoryEmail) > 254 {
			return v.Translation, ErrInvalid
		}
	}
	if err = s.updateSecret(&v.Sealed, u.DeepLKey, translationKey); err != nil {
		return v.Translation, err
	}
	v.DeepLKeySet = len(v.Sealed) > 0
	return v.Translation, s.save(ctx, translationKey, v)
}

func NormalizeAIEndpoint(raw string, private bool) (string, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) > 2048 || strings.ContainsAny(raw, "#?\\") {
		return "", ErrInvalid
	}
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.User != nil || u.RawPath != "" || u.Host == "" || u.Scheme != "https" && !(private && u.Scheme == "http") {
		return "", ErrInvalid
	}
	ip, numeric := netip.ParseAddr(u.Hostname())
	if !netguard.AllowedHost(u.Hostname(), private) || u.Scheme == "http" && numeric == nil && netguard.PublicIP(ip) {
		return "", netguard.ErrBlocked
	}
	u.Path = strings.TrimRight(u.Path, "/")
	for _, part := range strings.Split(u.Path, "/") {
		if part == "." || part == ".." {
			return "", ErrInvalid
		}
	}
	switch {
	case strings.HasSuffix(u.Path, "/chat/completions"):
	case u.Path == "":
		u.Path = "/v1/chat/completions"
	default:
		u.Path += "/chat/completions"
	}
	return u.String(), nil
}

func (s *LanguageService) SaveAI(ctx context.Context, u AIUpdate) (AI, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, err := s.ai(ctx)
	if err != nil {
		return v.AI, err
	}
	apply(&v.Enabled, u.Enabled)
	apply(&v.BaseURL, u.BaseURL)
	apply(&v.Model, u.Model)
	apply(&v.AllowPrivateNetwork, u.AllowPrivateNetwork)
	apply(&v.Timeout, u.Timeout)
	v.Model = strings.TrimSpace(v.Model)
	if v.Timeout < 1 || v.Timeout > 120 || len(v.Model) > 256 || strings.IndexFunc(v.Model, unicode.IsControl) >= 0 || v.Enabled && (v.Model == "" || v.BaseURL == "") {
		return v.AI, ErrInvalid
	}
	if v.BaseURL != "" {
		v.BaseURL, err = NormalizeAIEndpoint(v.BaseURL, v.AllowPrivateNetwork)
		if err != nil {
			return v.AI, err
		}
	}
	if err = s.updateSecret(&v.Sealed, u.APIKey, aiKey); err != nil {
		return v.AI, err
	}
	v.APIKeySet = len(v.Sealed) > 0
	return v.AI, s.save(ctx, aiKey, v)
}
