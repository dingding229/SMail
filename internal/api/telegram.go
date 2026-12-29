package api

import (
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/go-chi/chi/v5"

	"smail/internal/auth"
	"smail/internal/store"
	"smail/internal/telegram"
)

func (s *server) mountTelegram(r chi.Router) {
	r.Get("/settings/telegram", s.protected(s.getTelegramSettings))
	r.Put("/settings/telegram", s.protected(s.putTelegramSettings))
	r.Post("/settings/telegram/test", s.protected(s.testTelegram))
	r.Post("/settings/telegram/bind-code", s.protected(s.telegramBindCode))
	r.Delete("/settings/telegram/binding", s.protected(s.telegramUnbind))
	if s.mail == nil {
		return
	}
	r.Post("/telegram/webapp/session", s.telegramSession)
	r.Get("/telegram/webapp/messages/{messageId}", s.tma(func(w http.ResponseWriter, r *http.Request, until time.Time) { s.serveMessageDetail(w, r, until) }))
	if s.language != nil {
		r.Post("/telegram/webapp/messages/{messageId}/translate", s.tma(s.translateMail))
		r.Post("/telegram/webapp/messages/{messageId}/ai/summary", s.tma(func(w http.ResponseWriter, r *http.Request, _ time.Time) { s.analyzeMessage(w, r, true) }))
	}
}
func (s *server) telegramError(w http.ResponseWriter, r *http.Request, err error) {
	var p *telegram.Problem
	if errors.As(err, &p) {
		if p.RetryAfter > 0 {
			retryAfter(w, time.Duration(p.RetryAfter)*time.Second)
		}
		writeError(w, p.Status, p.Code, p.Message)
		return
	}
	if errors.Is(err, store.ErrNotFound) {
		s.mailError(w, r, err)
		return
	}
	s.fail(w, r, err)
}
func (s *server) getTelegramSettings(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	out, err := s.telegram.Config(r.Context())
	if err != nil {
		s.telegramError(w, r, err)
		return
	}
	writeJSON(w, 200, out)
}
func (s *server) putTelegramSettings(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	var in *telegram.Update
	if !readJSONObject(w, r, &in, true) {
		return
	}
	out, err := s.telegram.Update(r.Context(), *in)
	if err != nil {
		s.telegramError(w, r, err)
		return
	}
	writeJSON(w, 200, out)
}
func (s *server) testTelegram(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	out, err := s.telegram.Test(r.Context())
	if err != nil {
		s.telegramError(w, r, err)
		return
	}
	writeJSON(w, 200, out)
}
func (s *server) telegramBindCode(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	out, err := s.telegram.BindCode(r.Context())
	if err != nil {
		s.telegramError(w, r, err)
		return
	}
	writeJSON(w, 200, out)
}
func (s *server) telegramUnbind(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	if err := s.telegram.Unbind(r.Context()); err != nil {
		s.telegramError(w, r, err)
		return
	}
	w.WriteHeader(204)
}
func (s *server) telegramSession(w http.ResponseWriter, r *http.Request) {
	var in *struct {
		InitData string `json:"initData"`
		ID       string `json:"messageId"`
	}
	if !readJSONObject(w, r, &in, true) {
		return
	}
	out, err := s.telegram.Issue(r.Context(), in.InitData, in.ID)
	if err != nil {
		s.telegramError(w, r, err)
		return
	}
	writeJSON(w, 200, out)
}
func (s *server) tma(next func(http.ResponseWriter, *http.Request, time.Time)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil || len(q["ticket"]) != 1 {
			s.telegramError(w, r, telegram.ErrTicket)
			return
		}
		ctx, expires, cancel, err := s.telegram.Scope(r.Context(), chi.URLParam(r, "messageId"), q.Get("ticket"))
		if err != nil {
			s.telegramError(w, r, err)
			return
		}
		defer cancel()
		next(w, r.WithContext(ctx), expires)
	}
}
