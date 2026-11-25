package api

import (
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

func TestTrustedProxyClientIP(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/24"), netip.MustParsePrefix("2001:db8:1::/48")}
	for _, tc := range []struct {
		name, remote, want string
		xff                []string
	}{
		{"直连不能伪造", "192.0.2.1:54321", "192.0.2.1", []string{"198.51.100.1"}},
		{"忽略链左侧伪造项", "10.0.0.1:54321", "198.51.100.2", []string{"198.51.100.1, 198.51.100.2, 10.0.0.2"}},
		{"多个头与 IPv6", "[2001:db8:1::1]:54321", "2001:db8:2::3", []string{"198.51.100.1, 2001:db8:2::3", "10.0.0.2, 2001:db8:1::2"}},
		{"映射 IPv4", "[::ffff:10.0.0.1]:54321", "198.51.100.3", []string{"::ffff:198.51.100.3"}},
		{"无效链回退", "10.0.0.1:54321", "10.0.0.1", []string{"198.51.100.1, invalid, 10.0.0.2"}},
		{"全可信回退", "10.0.0.1:54321", "10.0.0.1", []string{"10.0.0.2"}},
		{"无头回退", "10.0.0.1:54321", "10.0.0.1", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
			r.RemoteAddr = tc.remote
			for _, value := range tc.xff {
				r.Header.Add("X-Forwarded-For", value)
			}
			if got := clientIP(r, trusted); got != tc.want {
				t.Fatalf("客户端地址为 %s，期望 %s", got, tc.want)
			}
		})
	}
}

func TestTrustedProxyLimiterSeparatesClients(t *testing.T) {
	l := loginLimiter{ips: make(map[string]*loginBucket), now: time.Now}
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.1/32")}
	begin := func(forwarded string) func(bool) {
		r := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
		r.RemoteAddr = "10.0.0.1:12345"
		r.Header.Set("X-Forwarded-For", forwarded)
		finish, _ := l.begin(clientIP(r, trusted))
		return finish
	}
	for i := 0; i < loginFailures; i++ {
		finish := begin("192.0.2.10")
		if finish == nil {
			t.Fatal("提前限流")
		}
		finish(true)
	}
	if begin("192.0.2.20, 192.0.2.10") != nil {
		t.Fatal("伪造首项绕过限流")
	}
	if finish := begin("192.0.2.20"); finish == nil {
		t.Fatal("同一代理上的其他客户端被限流")
	} else {
		finish(false)
	}
}
