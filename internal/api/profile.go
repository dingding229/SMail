package api

import (
	"context"
	"net/http"
	"time"

	"smail/internal/auth"
	"smail/internal/store"
)

type PasswordMailer interface {
	Available(context.Context, string) bool
	SendReset(context.Context, store.AuthState, string) error
}
type profileView struct {
	Username        string `json:"username"`
	Email           string `json:"email"`
	NotifyAccountID string `json:"notifyAccountId,omitempty"`
	ResetAvailable  bool   `json:"resetAvailable"`
}

func (s *server) profileView(ctx context.Context, st store.AuthState) profileView {
	return profileView{st.Username, st.Email, st.NotifyAccountID, auth.ValidEmail(st.Email) && s.passwordMailer != nil && s.passwordMailer.Available(ctx, st.NotifyAccountID)}
}
func (s *server) profile(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	st, err := s.auth.State(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, s.profileView(r.Context(), st))
}
func (s *server) saveProfile(w http.ResponseWriter, r *http.Request, sess auth.Session, _ string) {
	var in struct {
		Username *string `json:"username"`
		Email    *string `json:"email"`
		Notify   *string `json:"notifyAccountId"`
		Password *string `json:"currentPassword"`
	}
	if !readJSONMode(w, r, &in, true) || !required(w, in.Username, in.Email, in.Password) {
		return
	}
	st, err := s.auth.State(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	notify := st.NotifyAccountID
	if in.Notify != nil {
		notify = *in.Notify
		if notify != "" && (s.passwordMailer == nil || !s.passwordMailer.Available(r.Context(), notify)) {
			s.fail(w, r, auth.ErrProfile)
			return
		}
	}
	if !s.confirmCurrentPassword(w, r, func() error {
		st, err = s.auth.Profile(r.Context(), sess, *in.Password, *in.Username, *in.Email, notify)
		return err
	}) {
		return
	}
	writeJSON(w, 200, s.profileView(r.Context(), st))
}

type resetIdentity struct {
	Username *string `json:"username"`
	Email    *string `json:"email"`
}

func (i resetIdentity) value() string {
	if i.Username != nil && i.Email == nil {
		return *i.Username
	}
	if i.Email != nil && i.Username == nil {
		return *i.Email
	}
	return ""
}
func (s *server) requestReset(w http.ResponseWriter, r *http.Request) {
	var in resetIdentity
	if !readPublicJSON(w, r, &in) {
		return
	}
	// 合法 JSON 始终先给一致的响应；邮箱匹配和网络请求都不阻塞客户端。
	w.WriteHeader(202)
	id := in.value()
	if id == "" || len(id) > 254 || s.passwordMailer == nil || !s.resetLimiter.take(clientIP(r, s.trustedProxies)) {
		return
	}
	select {
	case s.resetJobs <- struct{}{}:
	default:
		return
	}
	go func() {
		defer func() { <-s.resetJobs }()
		root := s.workerContext
		if root == nil {
			root = context.Background()
		}
		ctx, cancel := context.WithTimeout(root, 35*time.Second)
		defer cancel()
		st, err := s.auth.State(ctx)
		if err != nil || !auth.Matches(st, id) || !auth.ValidEmail(st.Email) || !s.resetUserLimiter.take("single-user") || !s.passwordMailer.Available(ctx, st.NotifyAccountID) {
			return
		}
		code, err := s.auth.NewReset(ctx, st)
		if err == nil && s.auth.ResetCurrent(ctx, st, code) {
			if err = s.passwordMailer.SendReset(ctx, st, code); err != nil {
				s.logger.Warn("无法发送密码找回邮件")
			}
		}
	}()
}
func (s *server) confirmReset(w http.ResponseWriter, r *http.Request) {
	var in struct {
		resetIdentity
		Code     *string `json:"code"`
		Password *string `json:"newPassword"`
	}
	if !readPublicJSON(w, r, &in) || !required(w, in.Code, in.Password) {
		return
	}
	if err := s.auth.ConfirmReset(r.Context(), in.value(), *in.Code, *in.Password); err != nil {
		s.fail(w, r, err)
		return
	}
	if s.realtime != nil && s.realtime.Bus != nil {
		s.realtime.Bus.RevokeSessions()
	}
	s.setSessionCookie(w, "", time.Unix(0, 0), -1)
	w.WriteHeader(204)
}
