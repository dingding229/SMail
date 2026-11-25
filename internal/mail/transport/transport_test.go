package transport

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strconv"
	"testing"
	"time"

	"smail/internal/store"
)

type lookupFunc func(context.Context, string, string) ([]netip.Addr, error)

func (f lookupFunc) LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error) {
	return f(ctx, network, host)
}

func TestMailAddressPolicyAndPinnedDNS(t *testing.T) {
	for _, raw := range []string{"127.0.0.1", "127.255.0.1", "::1", "::ffff:127.0.0.1", "169.254.169.254", "::ffff:169.254.1.2", "64:ff9b::a9fe:a9fe", "fe80::1", "0.0.0.0", "::"} {
		ip := netip.MustParseAddr(raw)
		if (Dialer{}).allowed(ip) {
			t.Fatalf("受限地址被放行：%s", ip)
		}
	}
	allow := Dialer{AllowLoopback: true}
	if !allow.allowed(netip.MustParseAddr("::1")) || allow.allowed(netip.MustParseAddr("169.254.169.254")) {
		t.Fatal("测试开关必须只放开环回地址")
	}
	for _, raw := range []string{"192.168.1.1", "10.2.3.4", "172.16.0.2", "fd00::2"} {
		if !(Dialer{}).allowed(netip.MustParseAddr(raw)) {
			t.Fatalf("自建邮局内网地址不应被拦截：%s", raw)
		}
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	_, portText, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portText)
	count := 0
	resolver := lookupFunc(func(_ context.Context, network, host string) ([]netip.Addr, error) {
		count++
		if network != "ip" || host != "fixture.invalid" {
			t.Fatalf("解析参数不正确：%s %s", network, host)
		}
		return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
	})
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	conf := store.ServerConfig{Host: "fixture.invalid", Port: port}
	if _, err := (Dialer{Resolver: resolver}).Dial(ctx, conf); err == nil {
		t.Fatal("DNS 解析到环回未被拦截")
	}
	allow.Resolver = resolver
	conn, err := allow.Dial(ctx, conf)
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.Close()
	if count != 2 {
		t.Fatalf("每次连接应只解析一次，实际 %d", count)
	}
}

func TestInterruptibleSanitizesAndTimesOut(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	err := Interruptible(ctx, client, func() error {
		var b [1]byte
		_, err := client.Read(b[:])
		return err
	})
	var failure *Failure
	if !errors.As(Classify(err, ConnectFailed), &failure) || failure.Code != TimedOut {
		t.Fatal("未按阶段期限中止连接")
	}
	if err := Classify(errors.New("上游原文含假凭据 fixture-secret"), AuthFailed); err.Error() != "邮件服务器拒绝认证，请检查用户名、密码或授权码" {
		t.Fatal("连接错误包含未脱敏内容")
	}
}
