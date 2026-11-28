package api

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"smail/internal/about"
	"smail/internal/auth"
)

func (s *server) mountAbout(r chi.Router) {
	r.Get("/about", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, s.about.Info) })
	r.Get("/about/update", s.protected(s.checkUpdate))
	r.Get("/settings/about", s.protected(s.aboutSettings))
	r.Put("/settings/about", s.protected(s.saveAboutSettings))
}
func (s *server) checkUpdate(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	v, err := s.about.Check(r.Context())
	switch {
	case err == nil:
		writeJSON(w, 200, v)
	case errors.Is(err, about.ErrDisabled):
		writeError(w, 403, "update_check_disabled", err.Error())
	case errors.Is(err, about.ErrTimeout):
		writeError(w, 504, "update_check_timeout", err.Error())
	case errors.Is(err, about.ErrUpstream):
		writeError(w, 502, "update_check_failed", err.Error())
	default:
		s.fail(w, r, err)
	}
}
func (s *server) aboutSettings(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	value, err := s.about.Enabled(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"updateCheck": value})
}
func (s *server) saveAboutSettings(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	var in struct {
		Enabled *bool `json:"updateCheck"`
	}
	if !readJSONMode(w, r, &in, true) {
		return
	}
	if in.Enabled == nil {
		writeError(w, 400, "invalid_input", "缺少 updateCheck")
		return
	}
	v, err := s.about.SetEnabled(r.Context(), *in.Enabled)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"updateCheck": v})
}
