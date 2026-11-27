package api

import (
	"bytes"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"github.com/go-chi/chi/v5"

	"smail/internal/auth"
	"smail/internal/mailview"
)

func mediaHeaders(w http.ResponseWriter) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cross-Origin-Resource-Policy", "cross-origin")
}

func (s *server) rawMessage(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	id := chi.URLParam(r, "messageId")
	started := false
	err := s.mail.Sync.StreamRaw(r.Context(), id, func(src io.Reader, length int64) error {
		mediaHeaders(w)
		w.Header().Set("Content-Type", "message/rfc822")
		w.Header().Set("Content-Disposition", disposition("attachment", "message.eml"))
		w.Header().Set("Content-Length", strconv.FormatInt(length, 10))
		w.WriteHeader(http.StatusOK)
		started = true
		_, err := io.CopyN(w, src, length)
		return err
	})
	if err != nil && !started {
		s.mailError(w, r, err)
	}
}

func (s *server) downloadAttachment(w http.ResponseWriter, r *http.Request) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	id, part := chi.URLParam(r, "messageId"), chi.URLParam(r, "attachmentId")
	if err != nil {
		writeError(w, http.StatusForbidden, "forbidden", "媒体 URL 无效或已过期")
		return
	}
	if q.Has("sig") || q.Has("exp") {
		if !s.mail.Signer.Verify(mailview.AttachmentPath(id, part), q, "inline", s.mail.now()) {
			writeError(w, http.StatusForbidden, "forbidden", "媒体 URL 无效或已过期")
			return
		}
		s.serveAttachment(w, r, id, part, q)
		return
	}
	s.protected(func(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
		s.serveAttachment(w, r, id, part, q)
	})(w, r)
}

func (s *server) serveAttachment(w http.ResponseWriter, r *http.Request, id, part string, q url.Values) {
	inline, err := parseBool(q, "inline")
	if err != nil {
		s.mailError(w, r, err)
		return
	}
	ctx := r.Context()
	m, err := s.mail.Repo.Message(ctx, id)
	if err != nil {
		s.mailError(w, r, err)
		return
	}
	a, err := s.mail.Repo.Attachment(ctx, id, part)
	if err != nil {
		s.mailError(w, r, err)
		return
	}
	if a.Size > mailview.MaxAttachmentBytes {
		s.mailError(w, r, mailview.ErrAttachmentSize)
		return
	}
	file, err := s.mail.Cache.Open(ctx, m.AccountID, id, part, func(dst io.Writer) error {
		return s.mail.Sync.StreamAttachment(ctx, id, part, dst)
	}, func() error {
		_, err := s.mail.Repo.Attachment(ctx, id, part)
		return err
	})
	if err != nil {
		s.mailError(w, r, err)
		return
	}
	defer file.Close()
	kind, _, err := mime.ParseMediaType(a.ContentType)
	if err != nil {
		kind = "application/octet-stream"
	}
	var first [512]byte
	n, err := io.ReadFull(file, first[:])
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		s.mailError(w, r, err)
		return
	}
	mode := "attachment"
	sniff := http.DetectContentType(first[:n])
	if inline != nil && *inline && mailview.InlineType(kind) && ((kind == "application/pdf" && sniff == kind) || (strings.HasPrefix(kind, "image/") && strings.HasPrefix(sniff, "image/"))) {
		mode = "inline"
	}
	mediaHeaders(w)
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Content-Disposition", disposition(mode, a.Filename))
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, io.MultiReader(bytes.NewReader(first[:n]), file))
}

func (s *server) proxyImage(w http.ResponseWriter, r *http.Request) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || !s.mail.Signer.Verify(mailview.ProxyPath, q, "url", s.mail.now()) {
		writeError(w, http.StatusForbidden, "forbidden", "图片代理签名无效或已过期")
		return
	}
	data, kind, err := s.mail.proxy.Fetch(r.Context(), q.Get("url"))
	if err != nil {
		s.mailError(w, r, err)
		return
	}
	mediaHeaders(w)
	w.Header().Set("Content-Type", kind)
	expires, _ := strconv.ParseInt(q.Get("exp"), 10, 64)
	remaining := max(0, expires-s.mail.now().Unix())
	w.Header().Set("Cache-Control", "private, max-age="+strconv.FormatInt(remaining, 10))
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func disposition(mode, name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '/' || r == '\\' || r == 0x202e {
			return '_'
		}
		return r
	}, strings.TrimSpace(name))
	if name == "" || name == "." || name == ".." {
		name = "attachment"
	}
	if len(name) > 255 {
		for offset := range name {
			if offset > 250 {
				name = name[:offset]
				break
			}
		}
	}
	fallback := strings.Map(func(r rune) rune {
		if r >= 127 {
			return '_'
		}
		return r
	}, name)
	var encoded strings.Builder
	const hex = "0123456789ABCDEF"
	for i := 0; i < len(name); i++ {
		b := name[i]
		if b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || strings.ContainsRune("!#$&+-.^_`|~", rune(b)) {
			encoded.WriteByte(b)
		} else {
			encoded.WriteByte('%')
			encoded.WriteByte(hex[b>>4])
			encoded.WriteByte(hex[b&15])
		}
	}
	return mime.FormatMediaType(mode, map[string]string{"filename": fallback}) + "; filename*=UTF-8''" + encoded.String()
}
