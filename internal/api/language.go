package api

import (
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"

	"smail/internal/auth"
	"smail/internal/mailintel"
	"smail/internal/netguard"
	"smail/internal/settings"
	"smail/internal/store"
)

func readLanguageBody[T any](w http.ResponseWriter, r *http.Request, dst **T) bool {
	if !readJSONMode(w, r, dst, true) {
		return false
	}
	if *dst == nil {
		writeError(w, 400, "invalid_input", "请求体必须是一个 JSON 对象")
		return false
	}
	return true
}

func (s *server) mountLanguage(r chi.Router) {
	r.Get("/settings/translation", s.protected(s.getTranslationSettings))
	r.Put("/settings/translation", s.protected(s.putTranslationSettings))
	r.Get("/settings/ai", s.protected(s.getAISettings))
	r.Put("/settings/ai", s.protected(s.putAISettings))
	r.Post("/settings/ai/test", s.protected(s.testAI))
	if s.mail != nil {
		r.Post("/messages/{messageId}/translate", s.protected(s.translateMessage))
		r.Post("/messages/{messageId}/ai/summary", s.protected(s.summarizeMessage))
		r.Post("/messages/{messageId}/ai/extract", s.protected(s.extractMessage))
	}
}
func (s *server) languageError(w http.ResponseWriter, r *http.Request, err error) {
	var failure *mailintel.Failure
	switch {
	case errors.As(err, &failure):
		if failure == mailintel.ErrBusy {
			retryAfter(w, time.Second)
		}
		writeError(w, failure.Status, failure.Code, failure.Message)
	case errors.Is(err, settings.ErrInvalid):
		writeError(w, 400, "invalid_input", "设置或语言参数无效")
	case errors.Is(err, netguard.ErrBlocked):
		writeError(w, 400, mailintel.ErrBlocked.Code, mailintel.ErrBlocked.Message)
	default:
		s.fail(w, r, err)
	}
}
func (s *server) getTranslationSettings(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	v, err := s.language.Settings().Translation(r.Context())
	if err != nil {
		s.languageError(w, r, err)
		return
	}
	writeJSON(w, 200, v)
}
func (s *server) putTranslationSettings(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	var in *settings.TranslationUpdate
	if !readLanguageBody(w, r, &in) {
		return
	}
	v, err := s.language.Settings().SaveTranslation(r.Context(), *in)
	if err != nil {
		s.languageError(w, r, err)
		return
	}
	writeJSON(w, 200, v)
}
func (s *server) getAISettings(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	v, err := s.language.Settings().AI(r.Context())
	if err != nil {
		s.languageError(w, r, err)
		return
	}
	writeJSON(w, 200, v)
}
func (s *server) putAISettings(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	var in *settings.AIUpdate
	if !readLanguageBody(w, r, &in) {
		return
	}
	v, err := s.language.Settings().SaveAI(r.Context(), *in)
	if err != nil {
		s.languageError(w, r, err)
		return
	}
	writeJSON(w, 200, v)
}
func languageWriteDeadline(w http.ResponseWriter) {
	// 限时上游请求可能长于常规写超时，另留正文按需读取的时间。
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(175 * time.Second))
}
func (s *server) testAI(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	languageWriteDeadline(w)
	v, err := s.language.TestAI(r.Context())
	if err != nil {
		s.languageError(w, r, err)
		return
	}
	writeJSON(w, 200, v)
}
func (s *server) languageMessage(w http.ResponseWriter, r *http.Request) (store.Message, bool) {
	id := chi.URLParam(r, "messageId")
	m, err := s.mail.Repo.Message(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			s.mailError(w, r, err)
		} else {
			s.fail(w, r, err)
		}
		return m, false
	}
	if !m.BodyFetched {
		m, err = s.mail.Sync.FetchBody(r.Context(), id)
		if err != nil {
			s.mailError(w, r, err)
			return m, false
		}
	}
	return m, true
}
func (s *server) translateMessage(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	s.translateMail(w, r, time.Time{})
}

func (s *server) translateMail(w http.ResponseWriter, r *http.Request, expires time.Time) {
	var in *struct {
		Target string `json:"targetLang"`
		Engine string `json:"engine"`
		// 与详情接口的 allowRemoteImages 对应；省略时按全局“拦截外部图片”设置。
		AllowRemoteImages *bool `json:"allowRemoteImages"`
	}
	if !readLanguageBody(w, r, &in) {
		return
	}
	if in.Target != "auto" {
		if _, err := settings.Lang(in.Target); err != nil {
			s.languageError(w, r, err)
			return
		}
	}
	if in.Engine != "" && !settings.IsEngine(in.Engine) {
		s.languageError(w, r, settings.ErrInvalid)
		return
	}
	policy, err := s.language.Settings().Translation(r.Context())
	if err != nil {
		s.languageError(w, r, err)
		return
	}
	if in.Engine == "" {
		in.Engine = policy.DefaultEngine
	}
	if !slices.Contains(policy.EnabledEngines, in.Engine) {
		s.languageError(w, r, mailintel.ErrTranslationDisabled)
		return
	}
	languageWriteDeadline(w)
	m, ok := s.languageMessage(w, r)
	if !ok {
		return
	}
	prefs, err := s.mailSettings(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out, err := s.language.Translate(r.Context(), m, in.Target, in.Engine, prefs.Language)
	if err != nil {
		s.languageError(w, r, err)
		return
	}
	if out.HTML != "" {
		parts, err := s.mail.Repo.Attachments(r.Context(), m.ID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		allow := expires.IsZero() && !prefs.BlockRemoteImages
		if in.AllowRemoteImages != nil {
			allow = *in.AllowRemoteImages
		}
		// 连缓存命中也按本次的图片策略重新过滤并签名，不复用旧的代理链接。
		out.HTML, _ = s.mail.renderer.Until(expires).Render(m.ID, out.HTML, parts, allow, s.mail.now())
	}
	writeJSON(w, 200, out)
}

type analysisRequest struct {
	Lang    string `json:"lang"`
	Refresh bool   `json:"refresh"`
}

func (s *server) analyzeMessage(w http.ResponseWriter, r *http.Request, summary bool) {
	in := &analysisRequest{}
	if r.ContentLength != 0 {
		if !readLanguageBody(w, r, &in) {
			return
		}
	}
	if in.Lang == "" {
		prefs, err := s.mailSettings(r.Context())
		if err != nil {
			s.fail(w, r, err)
			return
		}
		in.Lang = prefs.Language
	}
	lang, err := settings.Lang(in.Lang)
	if err != nil {
		s.languageError(w, r, err)
		return
	}
	cfg, err := s.language.Settings().AI(r.Context())
	if err != nil {
		s.languageError(w, r, err)
		return
	}
	if !cfg.Enabled {
		s.languageError(w, r, mailintel.ErrAIUnavailable)
		return
	}
	languageWriteDeadline(w)
	m, ok := s.languageMessage(w, r)
	if !ok {
		return
	}
	var out any
	if summary {
		out, err = s.language.Summarize(r.Context(), m, lang, in.Refresh)
	} else {
		out, err = s.language.Extract(r.Context(), m, lang, in.Refresh)
	}
	if err != nil {
		s.languageError(w, r, err)
		return
	}
	writeJSON(w, 200, out)
}
func (s *server) summarizeMessage(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	s.analyzeMessage(w, r, true)
}
func (s *server) extractMessage(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	s.analyzeMessage(w, r, false)
}
