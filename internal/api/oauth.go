package api

import (
	"errors"
	"net/http"
	"net/url"

	"github.com/go-chi/chi/v5"

	"smail/internal/account"
	"smail/internal/auth"
	"smail/internal/oauth"
	"smail/internal/store"
)

func (s *server) oauthConfig(w http.ResponseWriter, _ *http.Request, _ auth.Session, _ string) {
	writeJSON(w, http.StatusOK, map[string]bool{"gmail": s.oauth.Configured("gmail"), "outlook": s.oauth.Configured("outlook")})
}

func (s *server) oauthStart(w http.ResponseWriter, r *http.Request, _ auth.Session, session string) {
	w.Header().Set("Referrer-Policy", "no-referrer")
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		writeError(w, http.StatusForbidden, "csrf_failed", "不接受跨站发起 OAuth 授权")
		return
	}
	provider := chi.URLParam(r, "provider")
	if s.accounts == nil || !s.oauth.Configured(provider) {
		writeError(w, http.StatusBadRequest, "invalid_input", oauth.ErrUnavailable.Error())
		return
	}
	id := r.URL.Query().Get("accountId")
	if id != "" {
		if err := s.accounts.CheckReauthorization(r.Context(), provider, id); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "无法对指定邮箱账户执行重新授权")
			return
		}
	}
	destination, err := s.oauth.Start(provider, session, id)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input", "无法开始 OAuth 授权，请稍后重试")
		return
	}
	// 不生成含服务商 URL 的 HTML 响应体。
	w.Header().Set("Location", destination)
	w.WriteHeader(http.StatusFound)
}

func (s *server) oauthCallback(w http.ResponseWriter, r *http.Request) {
	// 顶层跨站 GET 可携带 SameSite=Lax Cookie；必须再验证一次性的会话绑定 state。
	w.Header().Set("Referrer-Policy", "no-referrer")
	redirect := func(id, reason string) {
		query := url.Values{"oauth": {"success"}, "accountId": {id}}
		if reason != "" {
			query = url.Values{"oauth": {"error"}, "reason": {reason}}
		}
		w.Header().Set("Location", "/accounts?"+query.Encode())
		w.WriteHeader(http.StatusFound)
	}
	provider := chi.URLParam(r, "provider")
	if !s.oauth.Configured(provider) || s.accounts == nil {
		redirect("", "not_configured")
		return
	}
	cookie, err := r.Cookie(sessionName)
	if err != nil {
		redirect("", "invalid_state")
		return
	}
	ctx := r.Context()
	if _, err := s.auth.Session(ctx, cookie.Value); err != nil {
		redirect("", "invalid_state")
		return
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(q["state"]) != 1 {
		redirect("", "invalid_state")
		return
	}
	flow, err := s.oauth.Consume(provider, cookie.Value, q.Get("state"))
	if err != nil {
		redirect("", "invalid_state")
		return
	}
	if q.Has("error") {
		redirect("", "authorization_denied")
		return
	}
	if len(q["code"]) != 1 {
		redirect("", "exchange_failed")
		return
	}
	token, identity, err := s.oauth.Exchange(ctx, flow, q.Get("code"))
	switch {
	case errors.Is(err, oauth.ErrIdentity):
		redirect("", "invalid_identity")
		return
	case err != nil:
		redirect("", "exchange_failed")
		return
	}
	if _, err := s.auth.Session(ctx, cookie.Value); err != nil {
		redirect("", "invalid_state")
		return
	}
	id, err := s.accounts.AuthorizeOAuth(ctx, provider, flow.AccountID, identity, token)
	switch {
	case errors.Is(err, account.ErrOAuthMismatch), errors.Is(err, store.ErrNotFound):
		redirect("", "account_mismatch")
	case errors.Is(err, account.ErrOAuthExists):
		redirect("", "account_exists")
	case errors.Is(err, account.ErrOAuthConnection):
		redirect("", "connection_failed")
	case errors.Is(err, oauth.ErrIdentity):
		redirect("", "invalid_identity")
	case err != nil:
		redirect("", "internal")
	default:
		redirect(id, "")
	}
}
