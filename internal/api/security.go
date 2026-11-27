package api

import (
	"net/http"
	"regexp"
	"strings"
)

const spaCSP = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; connect-src 'self'; frame-src 'self'; worker-src 'self'; manifest-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"
const apiCSP = "default-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
const permissionsPolicy = "camera=(), microphone=(), geolocation=(), display-capture=(), payment=(), usb=(), serial=(), hid=(), bluetooth=(), accelerometer=(), gyroscope=(), magnetometer=(), autoplay=(), browsing-topics=()"

var telegramPage = regexp.MustCompile(`^/tma/mail/[A-Za-z0-9_-]{1,160}$`)
var telegramCSP = strings.NewReplacer("script-src 'self'", "script-src 'self' https://telegram.org/js/telegram-web-app.js", "frame-ancestors 'none'", "frame-ancestors https://web.telegram.org").Replace(spaCSP)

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
		} else if s.telegram != nil && s.secure && telegramPage.MatchString(r.URL.Path) {
			h.Set("Content-Security-Policy", telegramCSP)
		} else {
			h.Set("Content-Security-Policy", spaCSP)
		}
		next.ServeHTTP(w, r)
	})
}
