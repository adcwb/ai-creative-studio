package iamapp

import (
	"sync"
	"time"
)

type rateBucket struct {
	count   int
	resetAt time.Time
}

type rateLimiter struct {
	mu          sync.Mutex
	window      time.Duration
	maxAttempts int
	buckets     map[string]rateBucket
}

func newRateLimiter(window time.Duration, maxAttempts int) *rateLimiter {
	if window <= 0 {
		window = time.Minute
	}
	if maxAttempts <= 0 {
		maxAttempts = 30
	}
	return &rateLimiter{
		window:      window,
		maxAttempts: maxAttempts,
		buckets:     make(map[string]rateBucket),
	}
}

func (l *rateLimiter) Allow(key string, now time.Time) bool {
	if key == "" {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	if len(l.buckets) > 4096 {
		for k, b := range l.buckets {
			if !now.Before(b.resetAt) {
				delete(l.buckets, k)
			}
		}
	}

	b, ok := l.buckets[key]
	if !ok || !now.Before(b.resetAt) {
		l.buckets[key] = rateBucket{count: 1, resetAt: now.Add(l.window)}
		return true
	}
	if b.count >= l.maxAttempts {
		return false
	}
	b.count++
	l.buckets[key] = b
	return true
}
