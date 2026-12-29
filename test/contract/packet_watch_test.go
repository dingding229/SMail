package contract

import (
	"encoding/binary"
	"net"
	"sync"
	"syscall"
	"testing"
	"time"
)

type packetEvent struct {
	dst  net.IP
	port int
}
type packetWatch struct {
	fd     int
	done   chan struct{}
	exited chan struct{}
	mu     sync.Mutex
	events []packetEvent
}

func newPacketWatch(t *testing.T) *packetWatch {
	t.Helper()
	fd, err := syscall.Socket(syscall.AF_PACKET, syscall.SOCK_RAW, int(0x0300))
	if err != nil {
		t.Fatalf("无法观察出口连接（需要容器 CAP_NET_RAW）: %v", err)
	}
	if err = syscall.SetNonblock(fd, true); err != nil {
		syscall.Close(fd)
		t.Fatal(err)
	}
	w := &packetWatch{fd: fd, done: make(chan struct{}), exited: make(chan struct{})}
	go func() {
		defer close(w.exited)
		buf := make([]byte, 65536)
		for {
			select {
			case <-w.done:
				return
			default:
			}
			n, _, err := syscall.Recvfrom(fd, buf, 0)
			if err != nil {
				time.Sleep(2 * time.Millisecond)
				continue
			}
			b := buf[:n]
			if len(b) < 14 {
				continue
			}
			typ := binary.BigEndian.Uint16(b[12:14])
			var dst net.IP
			var tcp []byte
			switch typ {
			case 0x0800:
				if len(b) < 34 || b[23] != 6 {
					continue
				}
				hl := int(b[14]&15) * 4
				if hl < 20 || len(b) < 14+hl+20 {
					continue
				}
				dst = append(net.IP(nil), b[30:34]...)
				tcp = b[14+hl:]
			case 0x86dd:
				if len(b) < 74 || b[20] != 6 {
					continue
				}
				dst = append(net.IP(nil), b[38:54]...)
				tcp = b[54:]
			default:
				continue
			}
			if tcp[13]&2 == 0 || tcp[13]&16 != 0 {
				continue
			}
			port := int(binary.BigEndian.Uint16(tcp[2:4]))
			w.mu.Lock()
			w.events = append(w.events, packetEvent{dst, port})
			w.mu.Unlock()
		}
	}()
	// 正向对照：真实连接本机监听端口，确认监视器确实能观察到 SYN。
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		w.Close()
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	c, err := net.DialTimeout("tcp4", ln.Addr().String(), time.Second)
	if err != nil {
		w.Close()
		t.Fatal(err)
	}
	c.Close()
	for i := 0; i < 50 && w.count(net.ParseIP("127.0.0.1"), port) == 0; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if w.count(net.ParseIP("127.0.0.1"), port) == 0 {
		w.Close()
		t.Fatal("出口监视正向对照失败")
	}
	return w
}
func (w *packetWatch) count(ip net.IP, port int) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := 0
	for _, e := range w.events {
		if e.dst.Equal(ip) && e.port == port {
			n++
		}
	}
	return n
}
func (w *packetWatch) Close() {
	select {
	case <-w.done:
		return
	default:
		close(w.done)
	}
	<-w.exited
	syscall.Close(w.fd)
}

func TestSSRFBlocking(t *testing.T) {
	w := newPacketWatch(t)
	defer w.Close()
	for _, allow := range []bool{false, true} {
		a := startWithLoopback(t, allow)
		s := a.setup(t)
		// 正向对照证明网络接口上的合法 SMTP SYN 可被本次监视捕获。
		mailIP, err := net.ResolveIPAddr("ip4", contractMailHost())
		if err != nil {
			t.Fatal(err)
		}
		beforeMail := w.count(mailIP.IP, 465)
		if r := decodeResult(t, jsonCall(t, a, "POST", "/accounts/test", bodyJSON(t, accountInput()), s, true, 200)); !r.OK {
			t.Fatal("SSRF 正向对照连接失败")
		}
		for i := 0; i < 50 && w.count(mailIP.IP, 465) == beforeMail; i++ {
			time.Sleep(10 * time.Millisecond)
		}
		if w.count(mailIP.IP, 465) == beforeMail {
			t.Fatal("无法观察网络接口的 SMTP SYN")
		}
		cases := []struct {
			host string
			ip   net.IP
			want int
		}{{"169.254.169.254", net.ParseIP("169.254.169.254"), 200}}
		if !allow {
			cases = append(cases, struct {
				host string
				ip   net.IP
				want int
			}{"127.0.0.1", net.ParseIP("127.0.0.1"), 200}, struct {
				host string
				ip   net.IP
				want int
			}{"::1", net.ParseIP("::1"), 200}, struct {
				host string
				ip   net.IP
				want int
			}{"[::1]", net.ParseIP("::1"), 400})
		}
		for _, tc := range cases {
			t.Run(tc.host+"_allow_"+boolName(allow), func(t *testing.T) {
				v := accountInput()
				for _, kind := range []string{"imap", "smtp"} {
					server := v[kind].(map[string]any)
					server["host"] = tc.host
					server["port"] = 24680
				}
				before := w.count(tc.ip, 24680)
				b, _ := a.call(t, "POST", "/accounts/test", bodyJSON(t, v), "application/json", s, true, nil, tc.want, false)
				if tc.want == 200 {
					r := decodeResult(t, b)
					if r.OK || r.IMAP.OK || r.SMTP.OK || r.IMAP.Code == nil || *r.IMAP.Code != "connect_failed" || r.SMTP.Code == nil || *r.SMTP.Code != "connect_failed" {
						t.Error("受限目标未按连接失败处理")
					}
				}
				time.Sleep(100 * time.Millisecond)
				if w.count(tc.ip, 24680) != before {
					t.Error("受限目标产生 TCP 连接尝试")
				}
			})
		}
	}
}
func boolName(b bool) string {
	if b {
		return "true"
	}
	return "false"
}
