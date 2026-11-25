// Package api 将应用服务映射到 SMail HTTP 契约。
package api

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"smail/internal/account"
	"smail/internal/auth"
	"smail/internal/store"
)

const (
	maxBody     = 1 << 20
	sessionName = "smail_session"
	version     = "0.1.0"
)

type server struct {
	auth      *auth.Service
	providers *account.Catalog
	logger    *slog.Logger
	secure    bool
	limiter   loginLimiter
}

func New(service *auth.Service, providers *account.Catalog, logger *slog.Logger, secure bool, webDir string) http.Handler {
	s := &server{auth: service, providers: providers, logger: logger, secure: secure,
		limiter: loginLimiter{ips: make(map[string]*loginBucket), now: time.Now}}
	r := chi.NewRouter()
	r.Use(s.observe)
	r.Route("/api", func(r chi.Router) {
		r.Use(apiHeaders)
		r.NotFound(notFound)
		r.MethodNotAllowed(methodNotAllowed)
		r.Route("/v1", func(r chi.Router) {
			r.Get("/health", health)
			r.Get("/setup", s.setupStatus)
			r.Post("/setup", s.setup)
			r.Post("/auth/login", s.login)
			r.Get("/auth/session", s.protected(s.session))
			r.Post("/auth/logout", s.protected(s.logout))
			r.Put("/auth/password", s.protected(s.password))
			r.Post("/auth/totp", s.protected(s.prepareTOTP))
			r.Post("/auth/totp/enable", s.protected(s.enableTOTP))
			r.Delete("/auth/totp", s.protected(s.disableTOTP))
			r.Get("/providers", s.protected(s.listProviders))
			r.Get("/providers/detect", s.protected(s.detectProvider))
		})
	})
	static := staticHandler{root: webDir}
	r.Handle("/*", static)
	return r
}

func apiHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.ContentLength > maxBody {
			writeError(w, http.StatusRequestEntityTooLarge, "invalid_input", "请求体不能超过 1 MiB")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		next.ServeHTTP(w, r)
	})
}

func readJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		writeError(w, http.StatusBadRequest, "invalid_input", "请求体必须使用 application/json")
		return false
	}
	d := json.NewDecoder(r.Body)
	err = d.Decode(dst)
	if err == nil {
		var extra json.RawMessage
		err = d.Decode(&extra)
		if errors.Is(err, io.EOF) {
			return true
		}
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, "invalid_input", "请求体不能超过 1 MiB")
	} else {
		writeError(w, http.StatusBadRequest, "invalid_input", "请求体不是有效的单个 JSON 对象")
	}
	return false
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}{code, message})
}

func notFound(w http.ResponseWriter, _ *http.Request) {
	writeError(w, http.StatusNotFound, "not_found", "接口不存在")
}

func methodNotAllowed(w http.ResponseWriter, _ *http.Request) {
	writeError(w, http.StatusMethodNotAllowed, "invalid_input", "接口不支持该请求方法")
}

func (s *server) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, auth.ErrSession):
		writeError(w, http.StatusUnauthorized, "unauthorized", err.Error())
	case errors.Is(err, auth.ErrCredentials):
		writeError(w, http.StatusUnauthorized, "auth_failed", err.Error())
	case errors.Is(err, auth.ErrPassword), errors.Is(err, account.ErrEmail):
		writeError(w, http.StatusBadRequest, "invalid_input", err.Error())
	case errors.Is(err, auth.ErrTOTPCode):
		writeError(w, http.StatusUnprocessableEntity, "invalid_input", err.Error())
	case errors.Is(err, store.ErrConflict):
		writeError(w, http.StatusConflict, "conflict", "当前状态已变更或操作已完成")
	case errors.Is(err, auth.ErrBusy):
		retryAfter(w, time.Second)
		writeError(w, http.StatusTooManyRequests, "rate_limited", err.Error())
	default:
		// 不记录底层错误文本：数据库或解析错误可能携带请求数据。
		s.logger.ErrorContext(r.Context(), "接口内部错误", "route", routePattern(r))
		writeError(w, http.StatusInternalServerError, "internal", "服务内部错误")
	}
}

func retryAfter(w http.ResponseWriter, delay time.Duration) {
	w.Header().Set("Retry-After", strconv.FormatInt(int64((delay+time.Second-1)/time.Second), 10))
}

func health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": version})
}

func (s *server) listProviders(w http.ResponseWriter, _ *http.Request, _ auth.Session, _ string) {
	writeJSON(w, http.StatusOK, s.providers.List())
}

func (s *server) detectProvider(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	result, err := s.providers.Detect(r.URL.Query().Get("email"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}
