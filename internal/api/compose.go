package api

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"smail/internal/auth"
	"smail/internal/compose"
	"smail/internal/store"
	mailsync "smail/internal/sync"
)

func (s *server) mountCompose(r chi.Router) {
	r.Post("/uploads", s.protected(s.createUpload))
	r.Post("/send", s.protected(s.sendMail))
	r.Post("/drafts", s.protected(s.createDraft))
	r.Put("/drafts/{draftId}", s.protected(s.updateDraft))
	r.Delete("/drafts/{draftId}", s.protected(s.deleteDraft))
}

func (s *server) createUpload(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	control := http.NewResponseController(w)
	deadline := time.Now().Add(2 * time.Minute)
	_ = control.SetReadDeadline(deadline)
	_ = control.SetWriteDeadline(deadline)
	if media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || media != "multipart/form-data" {
		writeError(w, http.StatusBadRequest, "invalid_input", "附件必须以 multipart/form-data 上传")
		return
	}
	reader, err := r.MultipartReader()
	if err != nil {
		s.uploadError(w, err)
		return
	}
	part, err := reader.NextPart()
	if err != nil {
		s.uploadError(w, err)
		return
	}
	if part.FormName() != "file" || part.FileName() == "" {
		writeError(w, http.StatusBadRequest, "invalid_input", "必须上传一个 file 字段")
		return
	}
	item, err := s.compose.Uploads().Save(r.Context(), part.FileName(), part.Header.Get("Content-Type"), part)
	if err != nil {
		s.uploadError(w, err)
		return
	}
	if _, err := reader.NextPart(); !errors.Is(err, io.EOF) {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
		defer cancel()
		if e := s.compose.Uploads().Discard(cleanup, item); e != nil {
			s.logger.Warn("清理无效附件上传失败")
		}
		if err == nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "每次只能上传一个文件")
			return
		}
		s.uploadError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		UploadID    string `json:"uploadId"`
		Filename    string `json:"filename"`
		Size        int64  `json:"size"`
		ContentType string `json:"contentType"`
	}{item.ID, item.Filename, item.Size, item.ContentType})
}

func (s *server) uploadError(w http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	if errors.Is(err, compose.ErrSize) || errors.As(err, &tooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, "invalid_input", "上传超过配置的单文件大小限制")
		return
	}
	writeError(w, http.StatusBadRequest, "invalid_input", "无法读取或保存上传，请检查 multipart 请求")
}

func (s *server) sendMail(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(115 * time.Second))
	var in *compose.Input
	if !readJSONObject(w, r, &in, false) {
		return
	}
	result, err := s.compose.Send(r.Context(), *in)
	if err != nil {
		s.composeError(w, err, false)
		return
	}
	writeJSON(w, http.StatusAccepted, result)
}

func (s *server) createDraft(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	s.saveDraft(w, r, "", http.StatusCreated)
}
func (s *server) updateDraft(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	s.saveDraft(w, r, chi.URLParam(r, "draftId"), http.StatusOK)
}
func (s *server) saveDraft(w http.ResponseWriter, r *http.Request, id string, status int) {
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(65 * time.Second))
	var in *compose.Input
	if !readJSONObject(w, r, &in, false) {
		return
	}
	draftID, err := s.compose.SaveDraft(r.Context(), *in, id)
	if err != nil {
		s.composeError(w, err, true)
		return
	}
	writeJSON(w, status, struct {
		DraftID string `json:"draftId"`
	}{draftID})
}
func (s *server) deleteDraft(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	cmd, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	if err := s.compose.DeleteDraft(cmd, chi.URLParam(r, "draftId")); err != nil {
		s.composeError(w, err, true)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) composeError(w http.ResponseWriter, err error, draft bool) {
	var smtp *compose.SMTPError
	var rate *compose.RateError
	switch {
	case errors.As(err, &rate):
		retryAfter(w, rate.RetryAfter)
		writeError(w, http.StatusTooManyRequests, "rate_limited", rate.Error())
	case errors.As(err, &smtp):
		writeError(w, http.StatusBadGateway, "upstream_error", smtp.Error())
	case draft && (errors.Is(err, compose.ErrDraft) || errors.Is(err, store.ErrNotFound) || errors.Is(err, mailsync.ErrNotDraft)):
		writeError(w, http.StatusNotFound, "not_found", compose.ErrDraft.Error())
	case errors.Is(err, compose.ErrInput), errors.Is(err, compose.ErrInlineImage), errors.Is(err, compose.ErrAccount), errors.Is(err, compose.ErrDraft), errors.Is(err, compose.ErrUpload),
		errors.Is(err, compose.ErrRecipients), errors.Is(err, compose.ErrSize), errors.Is(err, store.ErrInvalid):
		writeError(w, http.StatusUnprocessableEntity, "invalid_input", err.Error())
	default:
		writeError(w, http.StatusBadGateway, "upstream_error", "无法完成邮件或草稿操作，请检查邮件服务器状态")
	}
}
