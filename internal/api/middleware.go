package api

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

func (s *server) observe(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rw := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		rw.Header().Set("X-Content-Type-Options", "nosniff")
		defer func() {
			if p := recover(); p != nil {
				if p == http.ErrAbortHandler {
					panic(p)
				}
				s.logger.ErrorContext(r.Context(), "请求处理异常", "route", routePattern(r))
				if rw.Status() != 0 {
					// 已发送响应头时无法改写状态；中断连接，避免客户端误用残缺响应。
					panic(http.ErrAbortHandler)
				}
				rw.Header().Del("Set-Cookie")
				rw.Header().Set("Cache-Control", "no-store")
				writeError(rw, http.StatusInternalServerError, "internal", "服务内部错误")
			}
			s.logger.InfoContext(r.Context(), "HTTP 请求", "method", r.Method, "route", routePattern(r),
				"status", rw.Status(), "bytes", rw.BytesWritten(), "duration", time.Since(start))
		}()
		next.ServeHTTP(rw, r)
	})
}

func routePattern(r *http.Request) string {
	if route := chi.RouteContext(r.Context()); route != nil {
		return route.RoutePattern()
	}
	return ""
}
