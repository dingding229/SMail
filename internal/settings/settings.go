// Package settings 管理跨请求共享的应用设置及默认值。
package settings

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"smail/internal/store"
)

const key = "appSettings"

var ErrInvalid = errors.New("设置参数无效")

type Values struct {
	Theme               string `json:"theme"`
	Language            string `json:"language"`
	BlockRemoteImages   bool   `json:"blockRemoteImages"`
	MarkReadOnOpen      bool   `json:"markReadOnOpen"`
	PageSize            int    `json:"pageSize"`
	SyncIntervalMinutes int    `json:"syncIntervalMinutes"`
	Notifications       bool   `json:"notifications"`
	ListDensity         string `json:"listDensity"`
	ShowSnippet         bool   `json:"showSnippet"`
	OTPExtraction       bool   `json:"otpExtraction"`
	OTPInNotifications  bool   `json:"otpInNotifications"`
	HTMLDarkMode        string `json:"htmlDarkMode"`
}

func Defaults() Values {
	return Values{Theme: "system", Language: "zh-CN", BlockRemoteImages: true, MarkReadOnOpen: true, PageSize: 50, SyncIntervalMinutes: 5, Notifications: true, ListDensity: "comfortable", ShowSnippet: true, OTPExtraction: true, OTPInNotifications: true, HTMLDarkMode: "smart"}
}

func Read(ctx context.Context, repo store.SettingsRepository) (Values, error) {
	value := Defaults()
	raw, err := repo.Setting(ctx, key)
	if errors.Is(err, store.ErrNotFound) {
		// 保留早期版本直接存储在独立键中的轮询设置。
		legacy, err := repo.Setting(ctx, "syncIntervalMinutes")
		if err == nil {
			var n int
			if json.Unmarshal(legacy, &n) == nil && n >= 1 && n <= 1440 {
				value.SyncIntervalMinutes = n
			}
		} else if !errors.Is(err, store.ErrNotFound) {
			return value, err
		}
		return value, nil
	}
	if err != nil {
		return value, err
	}
	err = json.Unmarshal(raw, &value)
	return value, err
}

type Service struct {
	repo     store.SettingsRepository
	mu       sync.Mutex
	onChange func(Values, Values)
}

func New(repo store.SettingsRepository, onChange func(Values, Values)) *Service {
	return &Service{repo: repo, onChange: onChange}
}
func (s *Service) Get(ctx context.Context) (Values, error) { return Read(ctx, s.repo) }

func (s *Service) Update(ctx context.Context, fields map[string]json.RawMessage) (Values, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous, err := s.Get(ctx)
	if err != nil {
		return Values{}, err
	}
	current := previous
	if fields == nil {
		return Values{}, ErrInvalid
	}
	for name, value := range fields {
		var dst any
		switch name {
		case "theme":
			dst = &current.Theme
		case "language":
			dst = &current.Language
		case "blockRemoteImages":
			dst = &current.BlockRemoteImages
		case "markReadOnOpen":
			dst = &current.MarkReadOnOpen
		case "pageSize":
			dst = &current.PageSize
		case "syncIntervalMinutes":
			dst = &current.SyncIntervalMinutes
		case "notifications":
			dst = &current.Notifications
		case "listDensity":
			dst = &current.ListDensity
		case "showSnippet":
			dst = &current.ShowSnippet
		case "otpExtraction":
			dst = &current.OTPExtraction
		case "otpInNotifications":
			dst = &current.OTPInNotifications
		case "htmlDarkMode":
			dst = &current.HTMLDarkMode
		default:
			return Values{}, ErrInvalid
		}
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) || json.Unmarshal(value, dst) != nil {
			return Values{}, fmt.Errorf("%w：%s", ErrInvalid, name)
		}
	}
	if current.HTMLDarkMode != "smart" && current.HTMLDarkMode != "original" {
		return Values{}, fmt.Errorf("%w：htmlDarkMode", ErrInvalid)
	}
	if current.ListDensity != "comfortable" && current.ListDensity != "compact" {
		return Values{}, fmt.Errorf("%w：listDensity", ErrInvalid)
	}
	if current.Theme != "system" && current.Theme != "light" && current.Theme != "dark" {
		return Values{}, fmt.Errorf("%w：theme", ErrInvalid)
	}
	if current.Language != "zh-CN" && current.Language != "en" {
		return Values{}, fmt.Errorf("%w：language", ErrInvalid)
	}
	if current.PageSize < 1 || current.PageSize > 200 {
		return Values{}, fmt.Errorf("%w：pageSize 必须在 1–200 之间", ErrInvalid)
	}
	if current.SyncIntervalMinutes < 1 || current.SyncIntervalMinutes > 1440 {
		return Values{}, fmt.Errorf("%w：syncIntervalMinutes 必须在 1–1440 之间", ErrInvalid)
	}
	if current != previous {
		raw, err := json.Marshal(current)
		if err != nil {
			return Values{}, err
		}
		if err = s.repo.SetSetting(ctx, key, raw); err != nil {
			return Values{}, err
		}
		if s.onChange != nil {
			s.onChange(previous, current)
		}
	}
	return current, nil
}
