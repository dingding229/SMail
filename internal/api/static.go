package api

import (
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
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
	root, err := filepath.EvalSymlinks(s.root)
	if errors.Is(err, fs.ErrNotExist) {
		servePlaceholder(w)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "无法读取前端目录")
		return
	}
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if name != "" && serveStaticFile(w, r, root, name) {
		return
	}
	if !serveStaticFile(w, r, root, "index.html") {
		servePlaceholder(w)
	}
}

// 只托管构建目录中的常规文件，不列目录，也不跟随指向构建目录外的符号链接。
func serveStaticFile(w http.ResponseWriter, r *http.Request, root, name string) bool {
	if !fs.ValidPath(name) || strings.ContainsAny(name, "\\\x00") {
		return false
	}
	resolved, err := filepath.EvalSymlinks(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(root, resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	file, err := os.Open(resolved)
	if err != nil {
		return false
	}
	defer file.Close()
	switch {
	case path.Base(name) == "index.html" || path.Base(name) == "sw.js" || filepath.Base(resolved) == "index.html" || filepath.Base(resolved) == "sw.js":
		w.Header().Set("Cache-Control", "no-store")
	case strings.HasPrefix(name, "assets/"):
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	default:
		// frame-helper.js、manifest、图标等文件名不带内容哈希，必须每次向服务器验证，
		// 否则浏览器启发式缓存会让新版本迟迟不生效。
		w.Header().Set("Cache-Control", "no-cache")
	}
	http.ServeContent(w, r, name, info.ModTime(), file)
	return true
}

func servePlaceholder(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(placeholder))
}
