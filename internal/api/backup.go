package api

import (
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"smail/internal/auth"
	"smail/internal/backup"
	"smail/internal/store"
	"smail/internal/store/sqlite"
)

func (s *server) mountBackup(r chi.Router) {
	r.Get("/settings/backup", s.protected(s.backupSettings))
	r.Put("/settings/backup", s.protected(s.saveBackupSettings))
	r.Get("/backups", s.backupRead(s.listBackups))
	r.Post("/backups", s.protected(s.createBackup))
	r.Get("/backups/{name}/download", s.backupRead(s.downloadBackup))
	r.Delete("/backups/{name}", s.protected(s.deleteBackup))
	r.Post("/backups/restore", s.protected(s.restoreBackup))
}
func (s *server) backupRead(next sessionHandler) http.HandlerFunc {
	return s.protected(func(w http.ResponseWriter, r *http.Request, sess auth.Session, token string) {
		if !sess.CheckCSRF(r.Header.Get("X-CSRF-Token")) {
			writeError(w, 403, "csrf_failed", "缺少或无效的 CSRF 令牌")
			return
		}
		next(w, r, sess, token)
	})
}
func (s *server) backupError(w http.ResponseWriter, r *http.Request, err error) {
	var tooLarge *http.MaxBytesError
	switch {
	case errors.Is(err, backup.ErrSize), errors.As(err, &tooLarge):
		writeError(w, 413, "backup_too_large", "备份上传超过大小限制")
	case errors.Is(err, backup.ErrPassphrase):
		writeError(w, 400, "backup_passphrase_invalid", err.Error())
	case errors.Is(err, backup.ErrInvalid), errors.Is(err, sqlite.ErrBadSnapshot):
		writeError(w, 400, "backup_invalid", err.Error())
	case errors.Is(err, backup.ErrPending):
		writeError(w, 409, "backup_busy", err.Error())
	case errors.Is(err, backup.ErrRestoreKey):
		writeError(w, 409, "backup_key_mismatch", err.Error())
	case errors.Is(err, sqlite.ErrFutureSnapshot):
		writeError(w, 409, "backup_schema_newer", err.Error())
	case errors.Is(err, os.ErrNotExist):
		writeError(w, 404, "not_found", "备份文件不存在")
	default:
		s.fail(w, r, err)
	}
}
func (s *server) backupSettings(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	out, err := s.backup.Settings(r.Context())
	if err != nil {
		s.backupError(w, r, err)
		return
	}
	writeJSON(w, 200, out)
}
func (s *server) saveBackupSettings(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	var in struct {
		Schedule   *backup.Schedule `json:"schedule"`
		Passphrase *string          `json:"passphrase"`
		Password   *string          `json:"currentPassword"`
	}
	if !readJSONMode(w, r, &in, true) {
		return
	}
	if in.Passphrase != nil {
		if !required(w, in.Password) {
			return
		}
		if !s.confirmCurrentPassword(w, r, func() error { _, err := s.auth.VerifyPassword(r.Context(), *in.Password); return err }) {
			return
		}
	}
	out, err := s.backup.Update(r.Context(), in.Schedule, in.Passphrase)
	if err != nil {
		s.backupError(w, r, err)
		return
	}
	writeJSON(w, 200, out)
}
func (s *server) listBackups(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	out, err := s.backup.List()
	if err != nil {
		s.backupError(w, r, err)
		return
	}
	writeJSON(w, 200, out)
}
func (s *server) createBackup(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(20 * time.Minute))
	out, err := s.backup.Manual(r.Context())
	if err != nil {
		s.backupError(w, r, err)
		return
	}
	writeJSON(w, 201, out)
}
func (s *server) deleteBackup(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	if err := s.backup.Delete(chi.URLParam(r, "name")); err != nil {
		s.backupError(w, r, err)
		return
	}
	w.WriteHeader(204)
}
func (s *server) downloadBackup(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	f, info, err := s.backup.Open(chi.URLParam(r, "name"))
	if err != nil {
		s.backupError(w, r, err)
		return
	}
	defer f.Close()
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(20 * time.Minute))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+info.Name+`"`)
	http.ServeContent(w, r, info.Name, info.CreatedAt, f)
}
func (s *server) restoreBackup(w http.ResponseWriter, r *http.Request, _ auth.Session, token string) {
	ctl := http.NewResponseController(w)
	deadline := time.Now().Add(20 * time.Minute)
	_ = ctl.SetReadDeadline(deadline)
	_ = ctl.SetWriteDeadline(deadline)
	if r.ContentLength > s.backup.MaxBytes()+8192 {
		s.backupError(w, r, backup.ErrSize)
		return
	}
	reader, err := r.MultipartReader()
	if err != nil {
		s.backupError(w, r, backup.ErrInvalid)
		return
	}
	fields := map[string]string{}
	for range 2 {
		part, err := reader.NextPart()
		if err != nil {
			s.backupError(w, r, multipartError(err))
			return
		}
		key := part.FormName()
		if part.FileName() != "" || key != "currentPassword" && key != "passphrase" {
			s.backupError(w, r, backup.ErrInvalid)
			return
		}
		if _, ok := fields[key]; ok {
			s.backupError(w, r, backup.ErrInvalid)
			return
		}
		raw, err := io.ReadAll(io.LimitReader(part, 1025))
		if err != nil || len(raw) > 1024 {
			s.backupError(w, r, multipartError(err))
			return
		}
		fields[key] = string(raw)
	}
	var state store.AuthState
	if !s.confirmCurrentPassword(w, r, func() error { state, err = s.auth.VerifyPassword(r.Context(), fields["currentPassword"]); return err }) {
		return
	}
	part, err := reader.NextPart()
	if err != nil {
		s.backupError(w, r, multipartError(err))
		return
	}
	if part.FormName() != "file" || !strings.HasSuffix(part.FileName(), ".smailbak") {
		s.backupError(w, r, backup.ErrInvalid)
		return
	}
	limited := &io.LimitedReader{R: part, N: s.backup.MaxBytes() + 1}
	src := &restoreStream{body: limited, noMore: func() error { _, err := reader.NextPart(); return err }}
	old, err := s.backup.Restore(r.Context(), src, fields["passphrase"], func() error {
		if _, err := s.auth.Session(r.Context(), token); err != nil {
			return err
		}
		current, err := s.auth.State(r.Context())
		if err == nil && current.Revision != state.Revision {
			return auth.ErrSession
		}
		return err
	})
	if err != nil {
		if limited.N == 0 {
			err = backup.ErrSize
		}
		s.backupError(w, r, err)
		return
	}
	writeJSON(w, 202, map[string]any{"restartRequired": true, "preRestoreBackup": old})
	_ = ctl.Flush()
	if s.restart != nil {
		s.restart()
	}
}
func multipartError(err error) error {
	var m *http.MaxBytesError
	if errors.As(err, &m) {
		return m
	}
	return backup.ErrInvalid
}

type restoreStream struct {
	body   *io.LimitedReader
	noMore func() error
	done   bool
}

func (s *restoreStream) Read(p []byte) (int, error) {
	if s.done {
		return 0, io.EOF
	}
	n, err := s.body.Read(p)
	if s.body.N == 0 {
		return n, backup.ErrSize
	}
	if errors.Is(err, io.EOF) {
		if e := s.noMore(); e != io.EOF {
			return n, backup.ErrInvalid
		}
		s.done = true
	}
	return n, err
}
