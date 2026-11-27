// Package api 将应用服务映射到 SMail HTTP 契约。
package api

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/netip"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"smail/internal/account"
	"smail/internal/auth"
	"smail/internal/compose"
	"smail/internal/mailintel"
	"smail/internal/oauth"
	"smail/internal/store"
	"smail/internal/telegram"
)

const (
	maxBody     = 1 << 20
	sessionName = "smail_session"
	Version     = "0.1.0"
)

type Options struct {
	Contacts       store.ContactRepository
	Version        string
	SecureCookie   bool
	WebDir         string
	TrustedProxies []netip.Prefix
	Accounts       *account.Service
	OAuth          *oauth.Service
	Mail           *MailOptions
	Compose        *compose.Service
	Realtime       *RealtimeOptions
	Language       *mailintel.Service
	Telegram       *telegram.Service
}

type server struct {
	contacts       store.ContactRepository
	auth           *auth.Service
	providers      *account.Catalog
	accounts       *account.Service
	oauth          *oauth.Service
	mail           *mailEndpoints
	compose        *compose.Service
	realtime       *RealtimeOptions
	language       *mailintel.Service
	telegram       *telegram.Service
	logger         *slog.Logger
	secure         bool
	trustedProxies []netip.Prefix
	limiter        loginLimiter
}

func New(service *auth.Service, providers *account.Catalog, logger *slog.Logger, opts Options) http.Handler {
	s := &server{contacts: opts.Contacts, auth: service, providers: providers, accounts: opts.Accounts, oauth: opts.OAuth, compose: opts.Compose, realtime: opts.Realtime, language: opts.Language, telegram: opts.Telegram, logger: logger, secure: opts.SecureCookie,
		trustedProxies: append([]netip.Prefix(nil), opts.TrustedProxies...),
		limiter:        loginLimiter{ips: make(map[string]*loginBucket), now: time.Now}}
	r := chi.NewRouter()
	r.Use(s.securityHeaders, s.observe)
	r.Route("/api", func(r chi.Router) {
		var uploadLimit int64
		if opts.Compose != nil {
			uploadLimit = opts.Compose.Uploads().MaxBytes() + (256 << 10)
		}
		r.Use(apiHeaderLimits(uploadLimit))
		r.NotFound(notFound)
		r.MethodNotAllowed(methodNotAllowed)
		r.Route("/v1", func(r chi.Router) {
			if s.contacts != nil {
				r.Get("/contacts", s.protected(s.listContacts))
			}
			r.Get("/oauth/config", s.protected(s.oauthConfig))
			r.Get("/oauth/clients", s.protected(s.oauthClients))
			r.Put("/oauth/clients/{provider}", s.protected(s.saveOAuthClient))
			r.Delete("/oauth/clients/{provider}", s.protected(s.deleteOAuthClient))
			r.Get("/oauth/{provider}/start", s.protected(s.oauthStart))
			r.Get("/oauth/{provider}/callback", s.oauthCallback)
			if opts.Realtime != nil {
				s.mountRealtime(r)
			}
			if opts.Compose != nil {
				s.mountCompose(r)
			}
			if opts.Mail != nil {
				s.mountMail(r, opts.Mail)
			}
			if s.language != nil {
				s.mountLanguage(r)
			}
			if s.telegram != nil {
				s.mountTelegram(r)
			}
			r.Get("/health", health(opts.Version))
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
			r.Get("/accounts", s.protected(s.listAccounts))
			r.Post("/accounts", s.protected(s.createAccount))
			r.Post("/accounts/test", s.protected(s.testAccount))
			r.Get("/accounts/{accountId}", s.protected(s.getAccount))
			r.Patch("/accounts/{accountId}", s.protected(s.updateAccount))
			r.Delete("/accounts/{accountId}", s.protected(s.deleteAccount))
			r.Post("/accounts/{accountId}/sync", s.protected(s.syncAccount))
		})
	})
	static := staticHandler{root: opts.WebDir}
	r.Handle("/*", static)
	return r
}

func apiHeaderLimits(uploadLimit int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			limit := int64(maxBody)
			if uploadLimit > 0 && r.Method == http.MethodPost && r.URL.Path == "/api/v1/uploads" {
				limit = uploadLimit
			}
			if r.ContentLength > limit {
				writeError(w, http.StatusRequestEntityTooLarge, "invalid_input", "请求体超过允许的大小")
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, limit)
			next.ServeHTTP(w, r)
		})
	}
}

func readJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	return readJSONMode(w, r, dst, false)
}

func readJSONMode(w http.ResponseWriter, r *http.Request, dst any, strict bool) bool {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		writeError(w, http.StatusBadRequest, "invalid_input", "请求体必须使用 application/json")
		return false
	}
	d := json.NewDecoder(r.Body)
	if strict {
		d.DisallowUnknownFields()
	}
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

func health(version string) http.HandlerFunc {
	if version == "" {
		version = Version
	}
	return func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": version})
	}
}

func (s *server) listProviders(w http.ResponseWriter, _ *http.Request, _ auth.Session, _ string) {
	writeJSON(w, http.StatusOK, s.providers.List())
}

func (s *server) detectProvider(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	result, err := s.providers.Detect(r.Context(), r.URL.Query().Get("email"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}
