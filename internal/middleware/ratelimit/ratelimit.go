package ratelimit

import (
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// KeyedLimiter hands out one *rate.Limiter per key and garbage-collects
// entries that have been idle for longer than ttl. Safe for concurrent use.
type KeyedLimiter struct {
	mu       sync.Mutex
	limiters map[string]*entry
	limit    rate.Limit
	burst    int
	ttl      time.Duration
}

type entry struct {
	lim      *rate.Limiter
	lastSeen time.Time
}

func NewKeyedLimiter(limit rate.Limit, burst int, ttl time.Duration) *KeyedLimiter {
	k := &KeyedLimiter{
		limiters: make(map[string]*entry),
		limit:    limit,
		burst:    burst,
		ttl:      ttl,
	}
	go k.reap()
	return k
}

// Allow reports whether an event may happen now for key, consuming one token.
func (k *KeyedLimiter) Allow(key string) bool {
	return k.AllowN(key, 1)
}

// AllowN is Allow with a cost (e.g., AllowN(ip, 5) for "5 requests at once").
func (k *KeyedLimiter) AllowN(key string, n int) bool {
	now := time.Now()

	k.mu.Lock()
	e, ok := k.limiters[key]
	if !ok {
		e = &entry{lim: rate.NewLimiter(k.limit, k.burst)}
		k.limiters[key] = e
	}
	e.lastSeen = now
	lim := e.lim
	k.mu.Unlock()

	// Check outside the lock — Allow is concurrency-safe on *rate.Limiter.
	return lim.AllowN(now, n)
}

// Reserve is the "delay instead of deny" variant if you ever need it.
// Not used by the middlewares below, but handy for background jobs.
func (k *KeyedLimiter) Reserve(key string) *rate.Reservation {
	k.mu.Lock()
	e, ok := k.limiters[key]
	if !ok {
		e = &entry{lim: rate.NewLimiter(k.limit, k.burst)}
		k.limiters[key] = e
	}
	e.lastSeen = time.Now()
	lim := e.lim
	k.mu.Unlock()
	return lim.Reserve()
}

func (k *KeyedLimiter) reap() {
	t := time.NewTicker(k.ttl)
	defer t.Stop()
	for range t.C {
		cutoff := time.Now().Add(-k.ttl)
		k.mu.Lock()
		for key, e := range k.limiters {
			// Evict idle buckets. If a key comes back after eviction it
			// gets a fresh full bucket — acceptable, since it means the
			// client was idle longer than ttl anyway.
			if e.lastSeen.Before(cutoff) {
				delete(k.limiters, key)
			}
		}
		k.mu.Unlock()
	}
}
