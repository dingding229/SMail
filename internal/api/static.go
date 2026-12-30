package api

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

const placeholder = `<!doctype html><html lang="zh-CN"><meta charset="utf-8"><title>SMail</title><h1>SMail 后端已运行</h1><p>前端尚未部署。部署后请设置 SMAIL_WEB_DIR。</p></html>`

type staticHandler struct{ root string }

func (s staticHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
		notFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		methodNotAllowed(w, r)
		return
	}
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if isStaticSidecar(name) {
		// Sidecars are representations of another resource, never independent assets.
		w.Header().Set("Cache-Control", "no-store")
		http.NotFound(w, r)
		return
	}
	resolved, err := filepath.EvalSymlinks(s.root)
	if errors.Is(err, fs.ErrNotExist) {
		servePlaceholder(w)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "无法读取前端目录")
		return
	}
	root, err := os.OpenRoot(resolved)
	if err != nil {
		// Keep the placeholder behavior when the configured path isn't a web directory.
		servePlaceholder(w)
		return
	}
	defer root.Close()
	if name != "" && serveStaticFile(w, r, root, name) {
		return
	}
	if !serveStaticFile(w, r, root, "index.html") {
		servePlaceholder(w)
	}
}

func isStaticSidecar(name string) bool {
	ext := strings.ToLower(path.Ext(name))
	return ext == ".br" || ext == ".gz"
}

type staticFile struct {
	*os.File
	info fs.FileInfo
	rel  string
}

// Resolve aliases for caching policy, then open relative to the confined root.
// This also prevents an intervening symlink change from escaping the root.
func openStaticFile(root *os.Root, name string) (staticFile, bool) {
	if !fs.ValidPath(name) || strings.ContainsAny(name, "\\\x00") {
		return staticFile{}, false
	}
	resolved, err := filepath.EvalSymlinks(filepath.Join(root.Name(), filepath.FromSlash(name)))
	if err != nil {
		return staticFile{}, false
	}
	rel, err := filepath.Rel(root.Name(), resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return staticFile{}, false
	}
	if info, err := root.Stat(rel); err != nil || !info.Mode().IsRegular() {
		return staticFile{}, false
	}
	file, err := root.Open(rel)
	if err != nil {
		return staticFile{}, false
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		file.Close()
		return staticFile{}, false
	}
	return staticFile{file, info, rel}, true
}

func serveStaticFile(w http.ResponseWriter, r *http.Request, root *os.Root, name string) bool {
	original, ok := openStaticFile(root, name)
	if !ok {
		return false
	}
	defer original.Close()
	if isStaticSidecar(filepath.ToSlash(original.rel)) {
		return false
	}

	accepted := acceptedEncodings(r.Header.Values("Accept-Encoding"))
	selected, encoding := original, "identity"
	best, explicitIdentity := accepted["identity"]
	wildcard, hasWildcard := accepted["*"]
	// Implicit identity is a fallback, not a preference over compression.
	identityAllowed := best > 0 || !explicitIdentity && (!hasWildcard || wildcard > 0)
	hasVariant := false
	for _, variant := range [...]struct{ encoding, suffix string }{{"br", ".br"}, {"gzip", ".gz"}} {
		file, found := openStaticFile(root, name+variant.suffix)
		if !found {
			continue
		}
		defer file.Close()
		hasVariant = true
		q, explicit := accepted[variant.encoding]
		if !explicit {
			q = wildcard
		}
		if q > best || q > 0 && q == best && encoding == "identity" {
			selected, encoding, best = file, variant.encoding, q
		}
	}

	h := w.Header()
	if hasVariant {
		h.Add("Vary", "Accept-Encoding")
	}
	if encoding == "identity" && !identityAllowed {
		h.Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNotAcceptable)
		return true
	}
	if hasVariant {
		// A strong validator identifies the actual bytes of the selected representation.
		hash := sha256.New()
		if _, err := io.Copy(hash, selected); err != nil {
			writeError(w, http.StatusInternalServerError, "internal", "无法读取前端目录")
			return true
		}
		if _, err := selected.Seek(0, io.SeekStart); err != nil {
			writeError(w, http.StatusInternalServerError, "internal", "无法读取前端目录")
			return true
		}
		h.Set("ETag", `"`+encoding+`-`+hex.EncodeToString(hash.Sum(nil))+`"`)
	}
	switch {
	case path.Base(name) == "index.html" || path.Base(name) == "sw.js" || filepath.Base(original.rel) == "index.html" || filepath.Base(original.rel) == "sw.js":
		h.Set("Cache-Control", "no-store")
	case strings.HasPrefix(name, "assets/"):
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	default:
		// Stable names (manifest, frame-helper, icons) must be revalidated.
		h.Set("Cache-Control", "no-cache")
	}
	if encoding != "identity" {
		contentType := mime.TypeByExtension(path.Ext(name))
		if contentType == "" {
			var sample [512]byte
			n, _ := original.ReadAt(sample[:], 0)
			contentType = http.DetectContentType(sample[:n])
		}
		h.Set("Content-Type", contentType)
		h.Set("Content-Encoding", encoding)
		h.Set("Content-Length", strconv.FormatInt(selected.info.Size(), 10))
	}
	// Byte ranges apply to the encoded representation. Ignore multi-range requests
	// for encoded files so the multipart envelope is not mislabeled as compressed.
	if r.Header.Get("Range") != "" && (r.Method == http.MethodHead || encoding != "identity" && strings.Contains(r.Header.Get("Range"), ",")) {
		r = r.Clone(r.Context())
		r.Header.Del("Range")
	}
	http.ServeContent(w, r, name, selected.info.ModTime(), selected)
	return true
}

func acceptedEncodings(lines []string) map[string]int {
	qualities := make(map[string]int)
	for _, line := range lines {
		for _, entry := range strings.Split(line, ",") {
			coding, params, hasParams := strings.Cut(entry, ";")
			coding = strings.ToLower(strings.TrimSpace(coding))
			if coding == "" {
				continue
			}
			q := 1000
			if hasParams {
				key, value, ok := strings.Cut(params, "=")
				q = 0
				if ok && strings.EqualFold(strings.TrimSpace(key), "q") {
					q = encodingQuality(strings.TrimSpace(value))
				}
			}
			if old, exists := qualities[coding]; !exists || q < old {
				qualities[coding] = q
			}
		}
	}
	return qualities
}

func encodingQuality(s string) int {
	whole, fraction, _ := strings.Cut(s, ".")
	if (whole != "0" && whole != "1") || len(fraction) > 3 {
		return 0
	}
	q, place := 0, 100
	for _, digit := range fraction {
		if digit < '0' || digit > '9' {
			return 0
		}
		q += int(digit-'0') * place
		place /= 10
	}
	if whole == "1" {
		if q == 0 {
			return 1000
		}
		return 0
	}
	return q
}

func servePlaceholder(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(placeholder))
}
