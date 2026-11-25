package account

import (
	"context"
	"net"
	"testing"
	"time"
)

type mxFunc func(context.Context, string) ([]*net.MX, error)

func (f mxFunc) LookupMX(ctx context.Context, domain string) ([]*net.MX, error) {
	return f(ctx, domain)
}

func TestDetectMXAndCache(t *testing.T) {
	catalog, err := LoadProviders()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	catalog.now = func() time.Time { return now }
	calls := 0
	catalog.resolver = mxFunc(func(ctx context.Context, domain string) ([]*net.MX, error) {
		calls++
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > mxTimeout || domain != "business.test." {
			t.Fatal("MX 未使用绝对域名或期限")
		}
		if calls == 1 {
			return []*net.MX{{Host: "smtp.google.com.", Pref: 40}, {Host: "MX.EXMAIL.QQ.COM.", Pref: 10}}, nil
		}
		// 这些主机名不能按裸后缀或前缀匹配。
		return []*net.MX{{Host: "fakeqq.com."}, {Host: "exmail.qq.com.business.test."}}, nil
	})
	assert := func(email, id string) Detection {
		t.Helper()
		result, err := catalog.Detect(context.Background(), email)
		if err != nil {
			t.Fatal(err)
		}
		if id == "" && result.Provider != nil || id != "" && (result.Provider == nil || result.Provider.ID != id) {
			t.Fatalf("未匹配预期服务商：%s", id)
		}
		return result
	}
	assert("demo@163.COM", "netease163")
	if calls != 0 {
		t.Fatal("精确域名命中时不应发 DNS 请求")
	}
	assert("a@business.test", "exmail")
	now = now.Add(59 * time.Minute)
	assert("b@Business.Test", "exmail")
	if calls != 1 {
		t.Fatal("未复用同域名缓存")
	}
	now = now.Add(time.Minute)
	result := assert("a@business.test", "")
	assert("b@business.test", "")
	if calls != 2 || result.IMAP.Host != "imap.business.test" || result.IMAP.Port != 993 || result.SMTP.Host != "smtp.business.test" || result.SMTP.Port != 465 {
		t.Fatal("未知结果未被缓存或猜测配置错误")
	}
}

func TestMXTimeoutFallsBackWithoutCaching(t *testing.T) {
	catalog, err := LoadProviders()
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	catalog.resolver = mxFunc(func(context.Context, string) ([]*net.MX, error) {
		calls++
		return nil, &net.DNSError{IsTimeout: true}
	})
	for i := 0; i < 2; i++ {
		result, err := catalog.Detect(context.Background(), "a@business.test")
		if err != nil || result.Provider != nil || result.IMAP.Host != "imap.business.test" {
			t.Fatal("临时 DNS 错误未回落到猜测配置")
		}
	}
	if calls != 2 {
		t.Fatal("不应缓存瞬时错误")
	}
}
