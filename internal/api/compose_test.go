package api

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os"
	"path/filepath"
	"testing"

	"smail/internal/account"
	"smail/internal/auth"
	"smail/internal/compose"
	"smail/internal/crypto"
	"smail/internal/mail/transport"
	"smail/internal/mailview"
	"smail/internal/store/sqlite"
)

type composeTestParts struct {
	key      [32]byte
	cipher   *crypto.Cipher
	accounts *account.Service
	catalog  *account.Catalog
	logger   *slog.Logger
}

func composeDependencies(t *testing.T, db *sqlite.DB) composeTestParts {
	t.Helper()
	key := [32]byte{3, 0}
	cipher, err := crypto.New(key)
	mustMail(t, err)
	catalog, err := account.LoadProviders()
	mustMail(t, err)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	accounts := account.NewService(db, cipher, catalog, transport.Dialer{}, Version, logger)
	return composeTestParts{key, cipher, accounts, catalog, logger}
}

func newComposeFixture(t *testing.T, db *sqlite.DB, dep composeTestParts, service *compose.Service, mail *MailOptions) *httpMailFixture {
	t.Helper()
	f := &httpMailFixture{Handler: New(fixtureAuth(t, db, dep.cipher, dep.key), dep.catalog, dep.logger,
		Options{Accounts: dep.accounts, Compose: service, Mail: mail, WebDir: t.TempDir()})}
	resp := f.call(t, "POST", "/api/v1/setup", fixtureSetup(`{"password":"fixture-admin-2026"}`), false, 200)
	f.cookie = resp.Result().Cookies()[0]
	var session auth.Session
	mustMail(t, json.Unmarshal(resp.Body.Bytes(), &session))
	f.csrf = session.CSRFToken
	return f
}

type uploadResponse struct {
	UploadID    string `json:"uploadId"`
	Filename    string `json:"filename"`
	ContentType string `json:"contentType"`
	Size        int64  `json:"size"`
}

func httpUpload(t *testing.T, f *httpMailFixture, name, kind string, data []byte, withCSRF, extra bool, want int) uploadResponse {
	t.Helper()
	var encoded bytes.Buffer
	multi := multipart.NewWriter(&encoded)
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", `form-data; name="file"; filename="`+name+`"`)
	header.Set("Content-Type", kind)
	part, err := multi.CreatePart(header)
	mustMail(t, err)
	_, err = part.Write(data)
	mustMail(t, err)
	if extra {
		mustMail(t, multi.WriteField("unexpected", "foo"))
	}
	mustMail(t, multi.Close())
	request := httptest.NewRequest(http.MethodPost, "/api/v1/uploads", &encoded)
	request.Header.Set("Content-Type", multi.FormDataContentType())
	request.AddCookie(f.cookie)
	if withCSRF {
		request.Header.Set("X-CSRF-Token", f.csrf)
	}
	response := httptest.NewRecorder()
	f.ServeHTTP(response, request)
	if response.Code != want {
		t.Fatalf("上传状态 %d，预期 %d：%s", response.Code, want, response.Body.String())
	}
	var result uploadResponse
	if want == http.StatusCreated {
		mustMail(t, json.Unmarshal(response.Body.Bytes(), &result))
	}
	return result
}

func TestMultipartUploadBoundaryAndCSRF(t *testing.T) {
	db := testMailDB(t)
	dep := composeDependencies(t, db)
	root := t.TempDir()
	u, err := compose.NewUploads(db, root, 2<<20)
	mustMail(t, err)
	cache, err := mailview.NewCache(filepath.Join(t.TempDir(), "cache"), 1<<20)
	mustMail(t, err)
	service, err := compose.NewService(db, dep.accounts, nil, u, cache, compose.Options{SpoolDir: root}, dep.logger)
	mustMail(t, err)
	f := newComposeFixture(t, db, dep, service, nil)
	httpUpload(t, f, "no-csrf.txt", "text/plain", []byte("abc"), false, false, 403)
	httpUpload(t, f, "many.txt", "text/plain", []byte("abc"), true, true, 400)
	httpUpload(t, f, "big.txt", "text/plain", bytes.Repeat([]byte{'a'}, (2<<20)+1), true, false, 413)
	file := httpUpload(t, f, "示例.txt", "image/png", bytes.Repeat([]byte{'a'}, (1<<20)+1), true, false, 201)
	if file.Filename != "示例.txt" || file.Size != (1<<20)+1 || file.ContentType != "text/plain" || file.UploadID == "" {
		t.Fatal("上传单文件响应不正确")
	}
	files, err := os.ReadDir(root)
	mustMail(t, err)
	if len(files) != 1 || files[0].Name() != file.UploadID {
		t.Fatal("被拒绝的上传留下了文件")
	}
	f.call(t, "POST", "/api/v1/send", `{"accountId":"missing","to":[{"address":"bob@test.local"}],"subject":"测试"}`, true, 422)
}
