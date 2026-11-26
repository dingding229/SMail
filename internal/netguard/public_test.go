package netguard

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"testing"
)

type staticResolver []netip.Addr

func (s staticResolver) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	return s, nil
}

func TestGuardPinsDNSAndRejectsMixedAnswers(t *testing.T) {
	ctx := context.Background()
	resolver := staticResolver{netip.MustParseAddr("8.8.8.8"), netip.MustParseAddr("127.0.0.1")}
	dialed := ""
	d := Dialer{Resolver: resolver, Dial: func(_ context.Context, _, address string) (net.Conn, error) {
		dialed = address
		return nil, ErrUnavailable
	}}
	if _, e := d.DialContext(ctx, "tcp", "fixture.invalid:443"); !errors.Is(e, ErrBlocked) || dialed != "" {
		t.Fatal("混合 DNS 解析应在拨号前拒绝")
	}
	d.Resolver = resolver[:1]
	if _, e := d.DialContext(ctx, "tcp", "fixture.invalid:443"); !errors.Is(e, ErrUnavailable) || dialed != "8.8.8.8:443" {
		t.Fatal("拨号时未固定已验证的数字 IP")
	}
	d.AllowPrivate = true
	d.RequirePrivate = true
	if _, e := d.Resolve(ctx, "fixture.invalid"); !errors.Is(e, ErrBlocked) {
		t.Fatal("明文 HTTP 不得拨号到公网")
	}
	for _, bad := range []string{"169.254.169.254", "100.100.100.200", "168.63.129.16", "fd00:ec2::254", "fd20:ce::254", "::ffff:169.254.169.254", "metadata.google.internal."} {
		if AllowedHost(bad, true) {
			t.Errorf("私网允许设置不应放行元数据目标 %s", bad)
		}
	}
	d.Resolver = staticResolver{netip.MustParseAddr("fd00:ec2::254")}
	if _, e := d.Resolve(ctx, "rebound.invalid"); !errors.Is(e, ErrBlocked) {
		t.Fatal("DNS 解析不得绕过元数据 IPv6 限制")
	}
	d.Resolver = staticResolver{netip.MustParseAddr("192.168.2.3")}
	if result, e := d.Resolve(ctx, "private.invalid"); e != nil || len(result) != 1 {
		t.Fatal("显式私网设置未放行安全本地地址")
	}
}
