package mailview

import (
	"context"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const MaxImageBytes = 10 << 20

var ErrBlockedAddress = errors.New("不允许代理该图片地址")
var ErrImage = errors.New("上游响应不是支持的图片，或超过 10 MiB")
var ErrProxyUpstream = errors.New("无法从外部服务器获取图片")

var privateIPv4 = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("169.254.0.0/16"), netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("192.168.0.0/16"), netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("224.0.0.0/3"),
}
var ipv6Global = netip.MustParsePrefix("2000::/3")
var specialIPv6 = []netip.Prefix{netip.MustParsePrefix("2001::/23"), netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("3fff::/20")}

func publicIP(addr netip.Addr) bool {
	if !addr.IsValid() || addr.Zone() != "" {
		return false
	}
	addr = addr.Unmap()
	if addr.Is4() {
		for _, block := range privateIPv4 {
			if block.Contains(addr) {
				return false
			}
		}
		return true
	}
	if !ipv6Global.Contains(addr) {
		return false
	}
	for _, block := range specialIPv6 {
		if block.Contains(addr) {
			return false
		}
	}
	return true
}

func imageURL(raw string) (*url.URL, error) {
	if len(raw) > 8192 || strings.ContainsAny(raw, "\\\r\n\t") {
		return nil, ErrBlockedAddress
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Opaque != "" || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || strings.Contains(u.Hostname(), "%") {
		return nil, ErrBlockedAddress
	}
	if u.Port() != "" {
		port, err := strconv.Atoi(u.Port())
		if err != nil || port < 1 || port > 65535 {
			return nil, ErrBlockedAddress
		}
	}
	if ip, err := netip.ParseAddr(u.Hostname()); err == nil && !publicIP(ip) {
		return nil, ErrBlockedAddress
	}
	return u, nil
}

type addressResolver interface {
	LookupNetIP(context.Context, string, string) ([]netip.Addr, error)
}
type ImageProxy struct {
	resolver addressResolver
	dial     func(context.Context, string, string) (net.Conn, error)
}

func NewImageProxy() *ImageProxy {
	return &ImageProxy{resolver: net.DefaultResolver, dial: (&net.Dialer{Timeout: 5 * time.Second}).DialContext}
}

func (p *ImageProxy) dialPublic(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, ErrBlockedAddress
	}
	var ips []netip.Addr
	if ip, err := netip.ParseAddr(host); err == nil {
		ips = []netip.Addr{ip}
	} else {
		ips, err = p.resolver.LookupNetIP(ctx, "ip", host)
		if err != nil {
			return nil, ErrProxyUpstream
		}
	}
	if len(ips) == 0 {
		return nil, ErrProxyUpstream
	}
	// 拒绝包含任一私网结果的域名，并且只拨号已校验的字面 IP。
	for _, ip := range ips {
		if !publicIP(ip) {
			return nil, ErrBlockedAddress
		}
	}
	for _, ip := range ips {
		conn, err := p.dial(ctx, network, net.JoinHostPort(ip.Unmap().String(), port))
		if err == nil {
			return conn, nil
		}
		if ctx.Err() != nil {
			break
		}
	}
	return nil, ErrProxyUpstream
}

func (p *ImageProxy) Fetch(ctx context.Context, target string) ([]byte, string, error) {
	u, err := imageURL(target)
	if err != nil {
		return nil, "", err
	}
	transport := &http.Transport{DialContext: p.dialPublic, DisableKeepAlives: true, DisableCompression: true,
		TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: 8 * time.Second, MaxResponseHeaderBytes: 32 << 10}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 10 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 3 {
			return ErrProxyUpstream
		}
		if _, err := imageURL(req.URL.String()); err != nil {
			return err
		}
		req.Header.Del("Referer")
		req.Header.Del("Cookie")
		return nil
	}}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, "", ErrBlockedAddress
	}
	request.Header.Set("Accept", "image/*")
	response, err := client.Do(request)
	if err != nil {
		if errors.Is(err, ErrBlockedAddress) {
			return nil, "", ErrBlockedAddress
		}
		return nil, "", ErrProxyUpstream
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, "", ErrProxyUpstream
	}
	kind, _, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if err != nil || !strings.HasPrefix(kind, "image/") || kind == "image/svg+xml" || response.ContentLength > MaxImageBytes {
		return nil, "", ErrImage
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, MaxImageBytes+1))
	if err != nil {
		return nil, "", ErrProxyUpstream
	}
	if len(data) > MaxImageBytes || !strings.HasPrefix(http.DetectContentType(data), "image/") {
		return nil, "", ErrImage
	}
	return data, kind, nil
}
