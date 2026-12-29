package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"smail/internal/auth"
	"smail/internal/events"
	"smail/internal/push"
	"smail/internal/settings"
	"smail/internal/store"
)

type RealtimeOptions struct {
	Bus      *events.Bus
	Push     *push.Service
	Settings *settings.Service
	// Heartbeat 与 SessionCheck 的零值为生产默认间隔。
	Heartbeat, SessionCheck time.Duration
}

func (s *server) mountRealtime(r chi.Router) {
	if s.realtime.Bus != nil {
		r.Get("/events", s.protected(s.sse))
	}
	if s.realtime.Push != nil {
		r.Get("/push/vapid-key", s.protected(s.vapidKey))
		r.Post("/push/subscriptions", s.protected(s.registerPush))
		r.Delete("/push/subscriptions", s.protected(s.unregisterPush))
	}
	if s.realtime.Settings != nil {
		r.Get("/settings", s.protected(s.getSettings))
		r.Put("/settings", s.protected(s.updateSettings))
	}
}

func (s *server) sse(w http.ResponseWriter, r *http.Request, session auth.Session, token string) {
	controller := http.NewResponseController(w)
	if err := controller.SetWriteDeadline(time.Time{}); err != nil && !errors.Is(err, http.ErrNotSupported) {
		s.fail(w, r, err)
		return
	}
	var cursor events.Cursor
	if last := r.Header.Get("Last-Event-ID"); last != "" {
		cursor.Provided = true
		var err error
		cursor.ID, err = strconv.ParseUint(last, 10, 64)
		cursor.Invalid = err != nil
	}
	stream, err := s.realtime.Bus.Open(token, cursor)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "internal", "实时事件服务正在关闭")
		return
	}
	defer stream.Close()
	// 防止在鉴权与注册连接之间发生退出登录。
	if _, err := s.auth.Session(r.Context(), token); err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	write := func(format string, args ...any) bool {
		// 不使用全局 50 秒写期限，但给每次写入独立期限，慢连接不能拖住退出。
		_ = controller.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if _, err := fmt.Fprintf(w, format, args...); err != nil {
			return false
		}
		if err := controller.Flush(); err != nil {
			return false
		}
		_ = controller.SetWriteDeadline(time.Time{})
		return true
	}
	if !write(": connected\n\n") {
		return
	}
	heartbeat, check := s.realtime.Heartbeat, s.realtime.SessionCheck
	if heartbeat <= 0 {
		heartbeat = 25 * time.Second
	}
	if check <= 0 {
		check = 2 * time.Second
	}
	pulse := time.NewTicker(heartbeat)
	defer pulse.Stop()
	authPoll := time.NewTicker(check)
	defer authPoll.Stop()
	expires := time.NewTimer(time.Until(session.ExpiresAt))
	defer expires.Stop()
	for {
		batch, updated := stream.Read()
		allowOTP := true
		if len(batch) > 0 && s.realtime.Settings != nil {
			prefs, err := s.realtime.Settings.Get(r.Context())
			allowOTP = err == nil && prefs.OTPExtraction
		}
		for _, item := range batch {
			select {
			case <-stream.Done():
				return
			case <-r.Context().Done():
				return
			case <-expires.C:
				return
			default:
			}
			data := item.Data
			if !allowOTP && (item.Name == "message.updated" || item.Name == "message.new") {
				data = hideEventOTP(data)
			}
			if !write("id: %d\nevent: %s\ndata: %s\n\n", item.ID, item.Name, data) {
				return
			}
		}
		select {
		case <-stream.Done():
			return
		case <-r.Context().Done():
			return
		case <-expires.C:
			return
		case <-authPoll.C:
			if _, err := s.auth.Session(r.Context(), token); err != nil {
				return
			}
		case <-pulse.C:
			if !write(": heartbeat\n\n") {
				return
			}
		case <-updated:
		}
	}
}

func (s *server) vapidKey(w http.ResponseWriter, _ *http.Request, _ auth.Session, _ string) {
	writeJSON(w, http.StatusOK, struct {
		PublicKey string `json:"publicKey"`
	}{s.realtime.Push.PublicKey()})
}
func (s *server) registerPush(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	var input *struct {
		Endpoint   string `json:"endpoint"`
		DeviceName string `json:"deviceName"`
		Keys       struct {
			P256DH string `json:"p256dh"`
			Auth   string `json:"auth"`
		} `json:"keys"`
	}
	if !readJSONObject(w, r, &input, false) {
		return
	}
	if err := s.realtime.Push.Register(r.Context(), store.PushSubscription{Endpoint: input.Endpoint, P256DH: input.Keys.P256DH, Auth: input.Keys.Auth, DeviceName: input.DeviceName}); err != nil {
		s.pushError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusCreated)
}
func (s *server) unregisterPush(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	var input *struct {
		Endpoint string `json:"endpoint"`
	}
	if !readJSONObject(w, r, &input, false) {
		return
	}
	if err := s.realtime.Push.Unregister(r.Context(), input.Endpoint); err != nil {
		s.pushError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func (s *server) pushError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, push.ErrSubscription) {
		writeError(w, http.StatusBadRequest, "invalid_input", push.ErrSubscription.Error())
		return
	}
	s.fail(w, r, err)
}
func (s *server) getSettings(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	values, err := s.realtime.Settings.Get(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, values)
}
func (s *server) updateSettings(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	var fields map[string]json.RawMessage
	if !readJSON(w, r, &fields) {
		return
	}
	values, err := s.realtime.Settings.Update(r.Context(), fields)
	if errors.Is(err, settings.ErrInvalid) {
		writeError(w, http.StatusBadRequest, "invalid_input", err.Error())
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, values)
}

// 关闭提取后，断线重放也不能发送先前缓存在总线中的验证码字段。
func hideEventOTP(data json.RawMessage) json.RawMessage {
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil {
		return json.RawMessage(`{}`)
	}
	if _, ok := fields["otp"]; !ok {
		return data
	}
	fields["otp"] = json.RawMessage(`null`)
	raw, _ := json.Marshal(fields)
	return raw
}
