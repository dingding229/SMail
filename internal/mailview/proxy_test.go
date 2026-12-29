package mailview

import (
	"context"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

type resolverFunc func(context.Context, string, string) ([]netip.Addr, error)

func (f resolverFunc) LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error) {
	return f(ctx, network, host)
}

func TestProxyPinsDNSAndChecksRedirects(t *testing.T) {
	png, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/l2sAAAAASUVORK5CYII=")
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" || r.Header.Get("Referer") != "" {
			t.Error("转发了 Cookie 或 Referer")
		}
		switch r.URL.Path {
		case "/blocked":
			http.Redirect(w, r, "http://inside.example.test/pixel", http.StatusFound)
		case "/public":
			http.Redirect(w, r, "http://public.example.test/pixel", http.StatusFound)
		case "/loop":
			http.Redirect(w, r, "/loop", http.StatusFound)
		case "/svg":
			w.Header().Set("Content-Type", "image/svg+xml")
			_, _ = w.Write([]byte("<svg/>"))
		case "/bad":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte("<html>not an image</html>"))
		case "/large":
			w.Header().Set("Content-Type", "image/png")
			w.Header().Set("Content-Length", "10485761")
			w.WriteHeader(200)
		default:
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(png)
		}
	}))
	defer upstream.Close()
	resolves, dials := 0, 0
	proxy := &ImageProxy{resolver: resolverFunc(func(_ context.Context, _ string, host string) ([]netip.Addr, error) {
		resolves++
		switch host {
		case "inside.example.test":
			return []netip.Addr{netip.MustParseAddr("10.0.0.7")}, nil
		case "mixed.example.test":
			return []netip.Addr{netip.MustParseAddr("93.184.216.34"), netip.MustParseAddr("169.254.169.254")}, nil
		default:
			return []netip.Addr{netip.MustParseAddr("93.184.216.34")}, nil
		}
	}), dial: func(ctx context.Context, network, address string) (net.Conn, error) {
		dials++
		if address != "93.184.216.34:80" {
			t.Errorf("拨号未锁定已验证的 IP：%s", address)
			return nil, ErrBlockedAddress
		}
		return (&net.Dialer{}).DialContext(ctx, network, upstream.Listener.Addr().String())
	}}
	ctx := context.Background()
	if _, _, err := proxy.Fetch(ctx, "http://public.example.test/blocked"); !errors.Is(err, ErrBlockedAddress) || dials != 1 || resolves != 2 {
		t.Fatalf("跳转到私网未被严格拦截：%v，拨号=%d，解析=%d", err, dials, resolves)
	}
	if _, _, err := proxy.Fetch(ctx, "http://mixed.example.test/pixel"); !errors.Is(err, ErrBlockedAddress) || dials != 1 {
		t.Fatal("混合 DNS 结果被放行")
	}
	for _, raw := range []string{"http://127.1.2.3/x", "http://[::ffff:127.0.0.1]/x", "http://169.254.169.254/x", "http://100.100.100.200/x", "http://[fd00:ec2::254]/x", "http://[64:ff9b::a9fe:a9fe]/x", "http://localhost:0/x", "file:///tmp/file", "http://alice@public.example.test/x"} {
		if _, _, err := proxy.Fetch(ctx, raw); !errors.Is(err, ErrBlockedAddress) {
			t.Errorf("未拦截地址 %s：%v", raw, err)
		}
	}
	data, kind, err := proxy.Fetch(ctx, "http://public.example.test/public")
	if err != nil || kind != "image/png" || string(data) != string(png) {
		t.Fatalf("公开跳转未正常返回图片：%v", err)
	}
	before := dials
	if _, _, err := proxy.Fetch(ctx, "http://public.example.test/loop"); !errors.Is(err, ErrProxyUpstream) || dials-before != 4 {
		t.Fatal("没有限制最多三跳")
	}
	for _, path := range []string{"svg", "bad", "large"} {
		if _, _, err := proxy.Fetch(ctx, "http://public.example.test/"+path); !errors.Is(err, ErrImage) {
			t.Errorf("应拒绝 %s：%v", path, err)
		}
	}
	if !strings.HasPrefix(kind, "image/") {
		t.Fatal("成功响应不是图片类型")
	}
}
