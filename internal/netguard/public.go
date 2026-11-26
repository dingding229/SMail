// Package netguard 为出站 HTTP 客户端提供地址验证和固定地址的拨号策略。
package netguard

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strings"
	"time"
)

var ErrBlocked = errors.New("目标地址不允许访问")
var ErrUnavailable = errors.New("无法解析或连接目标地址")

var privateIPv4 = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("169.254.0.0/16"), netip.MustParsePrefix("168.63.129.16/32"), netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("192.168.0.0/16"), netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("224.0.0.0/3"),
}
var ipv6Global = netip.MustParsePrefix("2000::/3")
var specialIPv6 = []netip.Prefix{netip.MustParsePrefix("2001::/23"), netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("3fff::/20")}

func PublicIP(addr netip.Addr) bool {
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

type Resolver interface {
	LookupNetIP(context.Context, string, string) ([]netip.Addr, error)
}

type Dialer struct {
	Resolver       Resolver
	AllowPrivate   bool
	RequirePrivate bool
	Dial           func(context.Context, string, string) (net.Conn, error)
}

func (d Dialer) Resolve(ctx context.Context, host string) ([]netip.Addr, error) {
	if !AllowedHost(host, d.AllowPrivate) {
		return nil, ErrBlocked
	}
	var ips []netip.Addr
	if addr, err := netip.ParseAddr(host); err == nil {
		ips = []netip.Addr{addr}
	} else {
		resolver := d.Resolver
		if resolver == nil {
			resolver = net.DefaultResolver
		}
		ips, err = resolver.LookupNetIP(ctx, "ip", host)
		if err != nil {
			return nil, ErrUnavailable
		}
	}
	if len(ips) == 0 {
		return nil, ErrUnavailable
	}
	for _, addr := range ips {
		if !allowedIP(addr, d.AllowPrivate) || d.RequirePrivate && PublicIP(addr) {
			return nil, ErrBlocked
		}
	}
	return ips, nil
}

func (d Dialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, ErrBlocked
	}
	ips, err := d.Resolve(ctx, host)
	if err != nil {
		return nil, err
	}
	dial := d.Dial
	if dial == nil {
		dial = (&net.Dialer{Timeout: 5 * time.Second}).DialContext
	}
	// 使用已核验的地址而非原始主机名，防止拨号时再次解析。
	for _, ip := range ips {
		conn, err := dial(ctx, network, net.JoinHostPort(ip.Unmap().String(), port))
		if err == nil {
			return conn, nil
		}
		if ctx.Err() != nil {
			break
		}
	}
	return nil, ErrUnavailable
}

var localNetworks = []netip.Prefix{
	netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("172.16.0.0/12"), netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("::1/128"), netip.MustParsePrefix("fc00::/7"),
}
var metadataAddresses = map[netip.Addr]bool{
	netip.MustParseAddr("fd00:ec2::254"): true,
	netip.MustParseAddr("fd20:ce::254"):  true,
}

// AllowedHost 同时供 URL 校验和拨号校验使用；数字别名仍由解析结果验证。
func AllowedHost(host string, allowPrivate bool) bool {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	switch host {
	case "", "metadata", "instance-data", "metadata.google.internal", "metadata.goog", "metadata.azure.internal", "metadata.oraclecloud.com", "instance-data.ec2.internal":
		return false
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		return allowedIP(ip, allowPrivate)
	}
	return !strings.ContainsAny(host, "%/\\")
}

func allowedIP(addr netip.Addr, allowPrivate bool) bool {
	if PublicIP(addr) {
		return true
	}
	if !allowPrivate || !addr.IsValid() || addr.Zone() != "" {
		return false
	}
	addr = addr.Unmap()
	if metadataAddresses[addr] {
		return false
	}
	for _, network := range localNetworks {
		if network.Contains(addr) {
			return true
		}
	}
	return false
}
