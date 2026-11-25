package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"smail/internal/account"
	"smail/internal/auth"
	"smail/internal/store"
)

// accountResponse 是输出字段的允许列表，不序列化存储模型或凭据。
type accountResponse struct {
	ID          string             `json:"id"`
	Email       string             `json:"email"`
	Label       string             `json:"label"`
	DisplayName string             `json:"displayName"`
	Color       string             `json:"color,omitempty"`
	Signature   string             `json:"signature"`
	ProviderID  *string            `json:"providerId"`
	AuthType    string             `json:"authType"`
	Username    string             `json:"username"`
	IMAP        store.ServerConfig `json:"imap"`
	SMTP        store.ServerConfig `json:"smtp"`
	Enabled     bool               `json:"enabled"`
	Status      string             `json:"status"`
	LastError   *string            `json:"lastError"`
	LastSyncAt  *time.Time         `json:"lastSyncAt"`
	CreatedAt   time.Time          `json:"createdAt"`
}

func responseAccount(a store.Account) accountResponse {
	out := accountResponse{ID: a.ID, Email: a.Email, Label: a.Label, DisplayName: a.DisplayName, Color: a.Color,
		Signature: a.Signature, AuthType: a.AuthType, Username: a.Username, IMAP: a.IMAP, SMTP: a.SMTP,
		Enabled: a.Enabled, Status: a.Status, CreatedAt: a.CreatedAt.UTC()}
	if out.Status == "error" {
		out.Status = "connect_error"
	}
	if a.ProviderID != "" {
		out.ProviderID = &a.ProviderID
	}
	if a.LastError != "" {
		out.LastError = &a.LastError
	}
	if a.LastSyncAt != nil {
		utc := a.LastSyncAt.UTC()
		out.LastSyncAt = &utc
	}
	return out
}

func (s *server) listAccounts(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	items, err := s.accounts.List(r.Context())
	if err != nil {
		s.accountError(w, r, err)
		return
	}
	out := make([]accountResponse, 0, len(items))
	for _, a := range items {
		out = append(out, responseAccount(a))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) getAccount(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	a, err := s.accounts.Get(r.Context(), chi.URLParam(r, "accountId"))
	if err != nil {
		s.accountError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, responseAccount(a))
}

func (s *server) testAccount(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	var body *account.Input
	if !readAccountBody(w, r, &body) {
		return
	}
	result, err := s.accounts.Test(r.Context(), *body)
	if err != nil {
		s.accountError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *server) createAccount(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	var body *account.Input
	if !readAccountBody(w, r, &body) {
		return
	}
	a, result, err := s.accounts.Create(r.Context(), *body)
	s.writeAccountChange(w, r, http.StatusCreated, a, result, err)
}

func (s *server) updateAccount(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	var body *account.Patch
	if !readAccountBody(w, r, &body) {
		return
	}
	a, result, err := s.accounts.Update(r.Context(), chi.URLParam(r, "accountId"), *body)
	s.writeAccountChange(w, r, http.StatusOK, a, result, err)
}

func (s *server) deleteAccount(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	if err := s.accounts.Delete(r.Context(), chi.URLParam(r, "accountId")); err != nil {
		s.accountError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) syncAccount(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	if err := s.accounts.RequestSync(r.Context(), chi.URLParam(r, "accountId")); err != nil {
		s.accountError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func readAccountBody[T any](w http.ResponseWriter, r *http.Request, dst **T) bool {
	if !readJSON(w, r, dst) {
		return false
	}
	if *dst == nil {
		writeError(w, http.StatusBadRequest, "invalid_input", "请求体必须是一个 JSON 对象")
		return false
	}
	return true
}

func (s *server) writeAccountChange(w http.ResponseWriter, r *http.Request, status int, a store.Account, result *account.TestResult, err error) {
	switch {
	case err != nil:
		s.accountError(w, r, err)
	case result != nil:
		writeJSON(w, http.StatusUnprocessableEntity, result)
	default:
		writeJSON(w, status, responseAccount(a))
	}
}

func (s *server) accountError(w http.ResponseWriter, r *http.Request, err error) {
	var input account.InputError
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "邮箱账户不存在")
	case errors.Is(err, account.ErrOAuth):
		writeError(w, http.StatusUnprocessableEntity, "invalid_input", err.Error())
	case errors.As(err, &input):
		writeError(w, http.StatusBadRequest, "invalid_input", input.Error())
	default:
		s.fail(w, r, err)
	}
}
