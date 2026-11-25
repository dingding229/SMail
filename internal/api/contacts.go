package api

import (
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"smail/internal/auth"
)

func (s *server) listContacts(w http.ResponseWriter, r *http.Request, _ auth.Session, _ string) {
	params := r.URL.Query()
	q := strings.TrimSpace(params.Get("q"))
	if len(params["q"]) != 1 || q == "" || !utf8.ValidString(q) || utf8.RuneCountInString(params.Get("q")) > 100 || strings.ContainsRune(q, 0) {
		writeError(w, http.StatusBadRequest, "invalid_input", "查询词必须包含 1–100 个字符")
		return
	}
	limit := 10
	if params.Has("limit") {
		var err error
		limit, err = strconv.Atoi(params.Get("limit"))
		if err != nil || len(params["limit"]) != 1 || limit < 1 || limit > 50 {
			writeError(w, http.StatusBadRequest, "invalid_input", "返回条数必须在 1–50 之间")
			return
		}
	}
	items, err := s.contacts.Contacts(r.Context(), q, limit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}
