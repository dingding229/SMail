package api

import (
	"errors"
	"net/http"
	"time"

	"smail/internal/auth"
	"smail/internal/store"
)

type sessionHandler func(http.ResponseWriter, *http.Request, auth.Session, string)

func (s *server) protected(next sessionHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(sessionName)
		if err != nil {
			s.fail(w, r, auth.ErrSession)
			return
		}
		sess, err := s.auth.Session(r.Context(), cookie.Value)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if r.Method != http.MethodGet && !sess.CheckCSRF(r.Header.Get("X-CSRF-Token")) {
			writeError(w, http.StatusForbidden, "csrf_failed", "缺少或无效的 CSRF 令牌")
			return
		}
		next(w, r, sess, cookie.Value)
	}
}

func (s *server) setSessionCookie(w http.ResponseWriter, token string, expires time.Time, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionName, Value: token, Path: "/api/v1", Expires: expires, MaxAge: maxAge,
		HttpOnly: true, Secure: s.secure, SameSite: http.SameSiteLaxMode,
	})
}

func (s *server) sessionResponse(w http.ResponseWriter, sess auth.Session, token string) {
	s.setSessionCookie(w, token, sess.ExpiresAt, 0)
	writeJSON(w, http.StatusOK, sess)
}

func (s *server) setupStatus(w http.ResponseWriter, r *http.Request) {
	initialized, err := s.auth.Initialized(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"initialized": initialized, "installKeyRequired": true})
}

// 首次设置和登录尚无会话。拒绝跨站浏览器请求及可由 HTML 表单提交的内容类型。
func readPublicJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		writeError(w, http.StatusForbidden, "csrf_failed", "不接受跨站请求")
		return false
	}
	return readJSON(w, r, dst)
}

func (s *server) setup(w http.ResponseWriter, r *http.Request) {
	var body struct {
		InstallKey *string `json:"installKey"`
		Username   *string `json:"username"`
		Password   *string `json:"password"`
		Email      *string `json:"email"`
	}
	if !readPublicJSON(w, r, &body) || !required(w, body.InstallKey, body.Username, body.Password, body.Email) {
		return
	}
	initialized, err := s.auth.Initialized(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if initialized {
		s.fail(w, r, store.ErrConflict)
		return
	}
	finish, retry := s.installLimiter.begin(clientIP(r, s.trustedProxies))
	if finish == nil {
		retryAfter(w, retry)
		writeError(w, 429, "rate_limited", "初始化失败次数过多，请稍后重试")
		return
	}
	sess, token, err := s.auth.Setup(r.Context(), *body.InstallKey, *body.Username, *body.Password, *body.Email)
	finish(errors.Is(err, auth.ErrInstall))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.sessionResponse(w, sess, token)
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username *string `json:"username"`
		Password *string `json:"password"`
		TOTPCode string  `json:"totpCode"`
	}
	if !readPublicJSON(w, r, &body) || !required(w, body.Username, body.Password) {
		return
	}
	finish, retry := s.limiter.begin(clientIP(r, s.trustedProxies))
	if finish == nil {
		retryAfter(w, retry)
		writeError(w, http.StatusTooManyRequests, "rate_limited", "登录失败次数过多，请稍后重试")
		return
	}
	failed := false
	defer func() { finish(failed) }()
	sess, token, err := s.auth.Login(r.Context(), *body.Username, *body.Password, body.TOTPCode)
	if err != nil {
		failed = errors.Is(err, auth.ErrCredentials)
		s.fail(w, r, err)
		return
	}
	s.sessionResponse(w, sess, token)
}

func (s *server) session(w http.ResponseWriter, _ *http.Request, sess auth.Session, token string) {
	s.sessionResponse(w, sess, token)
}

func (s *server) logout(w http.ResponseWriter, r *http.Request, sess auth.Session, token string) {
	if err := s.auth.Logout(r.Context(), sess); err != nil {
		s.fail(w, r, err)
		return
	}
	if s.realtime != nil && s.realtime.Bus != nil {
		s.realtime.Bus.CloseSession(token)
	}
	s.setSessionCookie(w, "", time.Unix(0, 0).UTC(), -1)
	w.WriteHeader(http.StatusNoContent)
}

// confirmCurrentPassword 与登录共用失败计数，避免通过已登录接口绕过限速。
func (s *server) confirmCurrentPassword(w http.ResponseWriter, r *http.Request, confirm func() error) bool {
	finish, retry := s.limiter.begin(clientIP(r, s.trustedProxies))
	if finish == nil {
		retryAfter(w, retry)
		writeError(w, http.StatusTooManyRequests, "rate_limited", "认证失败次数过多，请稍后重试")
		return false
	}
	failed := false
	defer func() { finish(failed) }()
	err := confirm()
	failed = errors.Is(err, auth.ErrCurrentPassword)
	if err != nil {
		s.fail(w, r, err)
		return false
	}
	return true
}

func (s *server) password(w http.ResponseWriter, r *http.Request, sess auth.Session, _ string) {
	var body struct {
		OldPassword *string `json:"oldPassword"`
		NewPassword *string `json:"newPassword"`
	}
	if !readJSON(w, r, &body) || !required(w, body.OldPassword, body.NewPassword) {
		return
	}
	if !s.confirmCurrentPassword(w, r, func() error { return s.auth.ChangePassword(r.Context(), sess, *body.OldPassword, *body.NewPassword) }) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) prepareTOTP(w http.ResponseWriter, r *http.Request, sess auth.Session, _ string) {
	result, err := s.auth.PrepareTOTP(r.Context(), sess)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *server) enableTOTP(w http.ResponseWriter, r *http.Request, sess auth.Session, _ string) {
	var body struct {
		Code *string `json:"code"`
	}
	if !readJSON(w, r, &body) || !required(w, body.Code) {
		return
	}
	if err := s.auth.EnableTOTP(r.Context(), sess, *body.Code); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) disableTOTP(w http.ResponseWriter, r *http.Request, sess auth.Session, _ string) {
	var body struct {
		Password *string `json:"password"`
	}
	if !readJSON(w, r, &body) || !required(w, body.Password) {
		return
	}
	if !s.confirmCurrentPassword(w, r, func() error { return s.auth.DisableTOTP(r.Context(), sess, *body.Password) }) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func required(w http.ResponseWriter, fields ...*string) bool {
	for _, field := range fields {
		if field == nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "请求体缺少必填字符串字段")
			return false
		}
	}
	return true
}
