package api

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"smail/internal/auth"
	"smail/internal/oauth"
)

func (s *server) oauthClients(w http.ResponseWriter, _ *http.Request, _ auth.Session, _ string) {
	writeJSON(w, http.StatusOK, s.oauth.Clients())
}

func (s *server) oauthSameOrigin(w http.ResponseWriter, r *http.Request) bool {
	site := r.Header.Get("Sec-Fetch-Site")
	origins := r.Header.Values("Origin")
	if site == "cross-site" || site == "same-site" || len(origins) > 1 || (len(origins) == 1 && origins[0] != s.oauth.Origin()) {
		writeError(w, http.StatusForbidden, "csrf_failed", "不接受跨站 OAuth 配置修改")
		return false
	}
	return true
}

func (s *server) saveOAuthClient(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	if !s.oauthSameOrigin(w, r) {
		return
	}
	var in *oauth.ClientInput
	if !readJSONObject(w, r, &in, false) {
		return
	}
	out, err := s.oauth.SaveClient(r.Context(), chi.URLParam(r, "provider"), *in)
	if err != nil {
		s.oauthClientError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) deleteOAuthClient(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	if !s.oauthSameOrigin(w, r) {
		return
	}
	if err := s.oauth.DeleteClient(r.Context(), chi.URLParam(r, "provider")); err != nil {
		s.oauthClientError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) oauthClientError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, oauth.ErrClientInput):
		writeError(w, http.StatusBadRequest, "invalid_input", oauth.ErrClientInput.Error())
	case errors.Is(err, oauth.ErrClientEnv):
		writeError(w, http.StatusConflict, "conflict", oauth.ErrClientEnv.Error())
	default:
		s.fail(w, r, err)
	}
}
