package api

import (
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

const (
	loginFailures = 5
	loginWindow   = time.Minute
	maxLoginIPs   = 10000
)

type loginBucket struct {
	failures []time.Time
	pending  int
}

type loginLimiter struct {
	mu        sync.Mutex
	ips       map[string]*loginBucket
	now       func() time.Time
	nextSweep time.Time
	maximum   int
	window    time.Duration
}

func (l *loginLimiter) begin(ip string) (finish func(failed bool), retry time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	maximum, window := l.maximum, l.window
	if maximum <= 0 {
		maximum = loginFailures
		window = loginWindow
	}
	if !now.Before(l.nextSweep) {
		for key, bucket := range l.ips {
			bucket.expire(now, window)
			if len(bucket.failures) == 0 && bucket.pending == 0 {
				delete(l.ips, key)
			}
		}
		l.nextSweep = now.Add(window)
	}
	b := l.ips[ip]
	if b == nil {
		if len(l.ips) >= maxLoginIPs {
			return nil, time.Second
		}
		b = &loginBucket{}
		l.ips[ip] = b
	}
	b.expire(now, window)
	if len(b.failures)+b.pending >= maximum {
		if len(b.failures) == maximum {
			return nil, b.failures[0].Add(window).Sub(now)
		}
		return nil, time.Second
	}
	// 先占用尝试名额，防止多个并行请求同时通过检查。
	b.pending++
	return func(failed bool) {
		l.mu.Lock()
		defer l.mu.Unlock()
		b.pending--
		if failed {
			b.failures = append(b.failures, l.now())
		} else if len(b.failures) == 0 && b.pending == 0 {
			delete(l.ips, ip)
		}
	}, 0
}

func (b *loginBucket) expire(now time.Time, window time.Duration) {
	for len(b.failures) > 0 && !b.failures[0].Add(window).After(now) {
		b.failures = b.failures[1:]
	}
}

// clientIP 只沿着明确受信任的代理链回溯，不采信客户端自行添加的头部。
func clientIP(r *http.Request, trusted []netip.Prefix) string {
	port, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return "未知"
	}
	peer := port.Addr().WithZone("").Unmap()
	isTrusted := func(ip netip.Addr) bool {
		for _, prefix := range trusted {
			if prefix.Contains(ip) {
				return true
			}
		}
		return false
	}
	if !isTrusted(peer) {
		return peer.String()
	}
	lines := r.Header.Values("X-Forwarded-For")
	for i := len(lines) - 1; i >= 0; i-- {
		for rest := lines[i]; ; {
			cut := strings.LastIndexByte(rest, ',')
			ip, err := netip.ParseAddr(strings.TrimSpace(rest[cut+1:]))
			if err != nil || ip.Zone() != "" {
				return peer.String()
			}
			if ip = ip.Unmap(); !isTrusted(ip) {
				return ip.String()
			}
			if cut < 0 {
				break
			}
			rest = rest[:cut]
		}
	}
	return peer.String()
}

func windowLimiter(maximum int, window time.Duration) loginLimiter {
	return loginLimiter{ips: make(map[string]*loginBucket), now: time.Now, maximum: maximum, window: window}
}
func (l *loginLimiter) take(key string) bool {
	finish, _ := l.begin(key)
	if finish == nil {
		return false
	}
	finish(true)
	return true
}
