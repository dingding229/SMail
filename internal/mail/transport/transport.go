// Package transport 提供邮件客户端共享的拨号约束、阶段超时和脱敏错误。
package transport

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/netip"
	"strconv"
	"syscall"
	"time"

	"smail/internal/store"
)

const Timeout = 15 * time.Second

type Code string

const (
	ConnectFailed Code = "connect_failed"
	TLSFailed     Code = "tls_failed"
	AuthFailed    Code = "auth_failed"
	TimedOut      Code = "timeout"
)

type Failure struct {
	Code    Code
	Message string
}

func (e *Failure) Error() string { return e.Message }

var errBlocked = errors.New("目标地址受限")

// Classify 仅返回固定中文说明，不保留任何服务器原始响应或网络错误文本。
func Classify(err error, code Code) error {
	if err == nil {
		return nil
	}
	var failure *Failure
	if errors.As(err, &failure) {
		return failure
	}
	var netErr net.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		return &Failure{TimedOut, "连接或登录邮件服务器超时"}
	case errors.Is(err, errBlocked):
		return &Failure{ConnectFailed, "不允许连接该邮件服务器地址"}
	}
	switch code {
	case AuthFailed:
		return &Failure{code, "邮件服务器拒绝认证，请检查用户名、密码或授权码"}
	case TLSFailed:
		return &Failure{code, "无法建立 TLS 连接，请检查加密模式和服务器证书"}
	default:
		return &Failure{ConnectFailed, "无法连接邮件服务器，请检查地址、端口和服务器状态"}
	}
}

type Resolver interface {
	LookupNetIP(context.Context, string, string) ([]netip.Addr, error)
}

type Dialer struct {
	AllowLoopback bool
	Resolver      Resolver
}

var nat64Prefix = netip.MustParsePrefix("64:ff9b::/96")

func (d Dialer) allowed(addr netip.Addr) bool {
	addr = addr.Unmap()
	if nat64Prefix.Contains(addr) {
		// 通用 NAT64 前缀中的 IPv4 地址也要应用同一策略。
		bytes := addr.As16()
		addr = netip.AddrFrom4([4]byte(bytes[12:]))
	}
	if !addr.IsValid() || addr.Zone() != "" || addr.IsUnspecified() || addr.IsMulticast() || addr.IsLinkLocalUnicast() || addr == netip.AddrFrom4([4]byte{255, 255, 255, 255}) {
		return false
	}
	return !addr.IsLoopback() || d.AllowLoopback
}

func (d Dialer) Dial(ctx context.Context, s store.ServerConfig) (net.Conn, error) {
	var ips []netip.Addr
	if ip, err := netip.ParseAddr(s.Host); err == nil {
		ips = []netip.Addr{ip}
	} else {
		resolver := d.Resolver
		if resolver == nil {
			resolver = net.DefaultResolver
		}
		ips, err = resolver.LookupNetIP(ctx, "ip", s.Host)
		if err != nil {
			return nil, Classify(err, ConnectFailed)
		}
	}
	for _, ip := range ips {
		if !d.allowed(ip) {
			return nil, Classify(errBlocked, ConnectFailed)
		}
	}
	var dial net.Dialer
	lastErr := errors.New("目标没有地址")
	for i, ip := range ips {
		attemptCtx := ctx
		cancel := func() {}
		if deadline, ok := ctx.Deadline(); ok && i < len(ips)-1 {
			// 给其余已核验地址留出机会，但仍受整个连接阶段的期限约束。
			share := max(time.Until(deadline)/time.Duration(len(ips)-i), 2*time.Second)
			attemptCtx, cancel = context.WithTimeout(ctx, share)
		}
		// 只拨号已校验的 IP，不能把原主机名交回拨号器再次解析。
		conn, err := dial.DialContext(attemptCtx, "tcp", net.JoinHostPort(ip.Unmap().String(), strconv.Itoa(s.Port)))
		cancel()
		if err == nil {
			return conn, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			lastErr = ctx.Err()
			break
		}
	}
	return nil, Classify(lastErr, ConnectFailed)
}

func TLSConfig(s store.ServerConfig) *tls.Config {
	return &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12, InsecureSkipVerify: s.SkipTLSVerify}
}

// Interruptible 在协议库阻塞等待时关闭连接以执行上下文期限，不依赖协议库自己的超时。
func Interruptible(ctx context.Context, conn net.Conn, call func() error) error {
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	if err := ctx.Err(); err != nil {
		_ = conn.Close()
		return err
	}
	err := call()
	if ctx.Err() != nil {
		_ = conn.Close()
		return ctx.Err()
	}
	return err
}

// StartTLSFailure 区分连接中断或拨号故障与协议明确拒绝升级、TLS 握手失败。
func StartTLSFailure(err error) Code {
	if errors.Is(err, net.ErrClosed) || errors.Is(err, io.EOF) || errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.EPIPE) {
		return ConnectFailed
	}
	return TLSFailed
}
