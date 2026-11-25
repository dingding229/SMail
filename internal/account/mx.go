package account

import (
	"context"
	"errors"
	"net"
	"sort"
	"strings"
	"time"
)

const (
	mxTimeout   = 3 * time.Second
	mxTTL       = time.Hour
	mxCacheSize = 2048
)

type mxResolver interface {
	LookupMX(context.Context, string) ([]*net.MX, error)
}

type mxEntry struct {
	provider int
	expires  time.Time
}

func (c *Catalog) inferMX(ctx context.Context, domain string) int {
	c.mxMu.Lock()
	entry, found := c.mxCache[domain]
	c.mxMu.Unlock()
	if found && c.now().Before(entry.expires) {
		return entry.provider
	}
	ctx, cancel := context.WithTimeout(ctx, mxTimeout)
	defer cancel()
	select {
	case c.mxJobs <- struct{}{}:
		defer func() { <-c.mxJobs }()
	case <-ctx.Done():
		return -1
	}
	// 附加根标签，避免解析器拼接本地搜索域。
	records, err := c.resolver.LookupMX(ctx, domain+".")
	var dnsErr *net.DNSError
	if ctx.Err() != nil || err != nil && !(errors.As(err, &dnsErr) && dnsErr.IsNotFound) {
		return -1
	}
	provider := c.matchMX(records)
	now := c.now()
	c.mxMu.Lock()
	defer c.mxMu.Unlock()
	if len(c.mxCache) >= mxCacheSize {
		for key, entry := range c.mxCache {
			if !now.Before(entry.expires) {
				delete(c.mxCache, key)
			}
		}
		if len(c.mxCache) >= mxCacheSize {
			for key := range c.mxCache {
				delete(c.mxCache, key)
				break
			}
		}
	}
	c.mxCache[domain] = mxEntry{provider: provider, expires: now.Add(mxTTL)}
	return provider
}

func (c *Catalog) matchMX(records []*net.MX) int {
	records = append([]*net.MX(nil), records...)
	sort.SliceStable(records, func(i, j int) bool { return records[i].Pref < records[j].Pref })
	for _, mx := range records {
		host := strings.ToLower(strings.TrimSuffix(mx.Host, "."))
		best, length := -1, 0
		for i, provider := range c.providers {
			for _, suffix := range provider.MX {
				if len(suffix) > length && (host == suffix || strings.HasSuffix(host, "."+suffix)) {
					best, length = i, len(suffix)
				}
			}
		}
		if best >= 0 {
			return best
		}
	}
	return -1
}
