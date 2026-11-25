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

	"smail/internal/netguard"
)

const MaxImageBytes = 10 << 20

var ErrBlockedAddress = errors.New("不允许代理该图片地址")
var ErrImage = errors.New("上游响应不是支持的图片，或超过 10 MiB")
var ErrProxyUpstream = errors.New("无法从外部服务器获取图片")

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
	if ip, err := netip.ParseAddr(u.Hostname()); err == nil && !netguard.PublicIP(ip) {
		return nil, ErrBlockedAddress
	}
	return u, nil
}

type addressResolver = netguard.Resolver

type ImageProxy struct {
	resolver addressResolver
	dial     func(context.Context, string, string) (net.Conn, error)
}

func NewImageProxy() *ImageProxy {
	return &ImageProxy{resolver: net.DefaultResolver, dial: (&net.Dialer{Timeout: 5 * time.Second}).DialContext}
}

func (p *ImageProxy) dialPublic(ctx context.Context, network, address string) (net.Conn, error) {
	conn, err := (netguard.Dialer{Resolver: p.resolver, Dial: p.dial}).DialContext(ctx, network, address)
	if errors.Is(err, netguard.ErrBlocked) {
		return nil, ErrBlockedAddress
	}
	if err != nil {
		return nil, ErrProxyUpstream
	}
	return conn, nil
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
