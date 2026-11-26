package api

import (
	"net/http"
	"net/netip"
	"strings"
)

const spaCSP = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; connect-src 'self'; frame-src 'self'; worker-src 'self'; manifest-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"
const apiCSP = "default-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
const permissionsPolicy = "camera=(), microphone=(), geolocation=(), display-capture=(), payment=(), usb=(), serial=(), hid=(), bluetooth=(), accelerometer=(), gyroscope=(), magnetometer=(), autoplay=(), browsing-topics=()"

func (s *server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", permissionsPolicy)
		if s.secure {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Content-Security-Policy", apiCSP)
			h.Set("Cache-Control", "no-store")
		} else {
			h.Set("Content-Security-Policy", spaPolicy(r, s.trustedProxies))
		}
		next.ServeHTTP(w, r)
	})
}

// spaPolicy 在 script-src 中额外写明阅读页辅助脚本的完整地址。
// 邮件正文 iframe 是无 allow-same-origin 的沙箱（opaque origin），会继承本页 CSP；
// WebKit 在 opaque origin 下不把 'self' 匹配到任何地址，必须用完整 URL 才能放行
// /frame-helper.js。只增加同源的这一个文件，不放宽其他来源。
func spaPolicy(r *http.Request, trusted []netip.Prefix) string {
	hosts := []string{r.Host}
	if trustedPeer(r, trusted) {
		for _, v := range r.Header.Values("X-Forwarded-Host") {
			if first, _, _ := strings.Cut(v, ","); strings.TrimSpace(first) != "" {
				hosts = append(hosts, strings.TrimSpace(first))
			}
		}
	}
	var extra []string
	seen := map[string]bool{}
	for _, host := range hosts {
		if !validCSPHost(host) || seen[host] {
			continue
		}
		seen[host] = true
		extra = append(extra, "http://"+host+frameHelperPath, "https://"+host+frameHelperPath)
	}
	if len(extra) == 0 {
		return spaCSP
	}
	return strings.Replace(spaCSP, "script-src 'self'", "script-src 'self' "+strings.Join(extra, " "), 1)
}

const frameHelperPath = "/frame-helper.js"

func trustedPeer(r *http.Request, trusted []netip.Prefix) bool {
	port, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	peer := port.Addr().WithZone("").Unmap()
	for _, prefix := range trusted {
		if prefix.Contains(peer) {
			return true
		}
	}
	return false
}

// validCSPHost 只接受主机名、IPv4、带方括号的 IPv6 和端口，防止注入分号、空格或引号。
func validCSPHost(host string) bool {
	if host == "" || len(host) > 255 {
		return false
	}
	for _, c := range host {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case c == '.', c == '-', c == ':', c == '[', c == ']':
		default:
			return false
		}
	}
	return true
}
