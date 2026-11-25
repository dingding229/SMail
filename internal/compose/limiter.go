package compose

import (
	"sync"
	"time"
)

type sendLimiter struct {
	mu        sync.Mutex
	byAccount map[string][]time.Time
	nextSweep time.Time
}

func (l *sendLimiter) reserve(account string, now time.Time, limit int) (time.Duration, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.byAccount == nil {
		l.byAccount = make(map[string][]time.Time)
	}
	cutoff := now.Add(-time.Minute)
	if !now.Before(l.nextSweep) {
		for id, history := range l.byAccount {
			if !history[len(history)-1].After(cutoff) {
				delete(l.byAccount, id)
			}
		}
		l.nextSweep = now.Add(time.Minute)
	}
	history := l.byAccount[account]
	for len(history) > 0 && !history[0].After(cutoff) {
		history = history[1:]
	}
	if len(history) >= limit {
		return history[0].Add(time.Minute).Sub(now), false
	}
	l.byAccount[account] = append(history, now)
	return 0, true
}
