package ratelimiter

import (
	"sync"
	"time"
)

type bucket struct {
	tokens     float64
	lastRefill time.Time
}

// LocalLimiter is an in-memory token bucket for single-instance use.
type LocalLimiter struct {
	mu       sync.Mutex
	buckets  map[string]*bucket
	capacity float64
	rate     float64 // tokens per second
}

func NewLocalLimiter(capacity float64, rate float64) *LocalLimiter {
	return &LocalLimiter{
		buckets:  make(map[string]*bucket),
		capacity: capacity,
		rate:     rate,
	}
}

func (l *LocalLimiter) Allow(key string) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()

	b, ok := l.buckets[key]
	if !ok {
		b = &bucket{tokens: l.capacity, lastRefill: now}
		l.buckets[key] = b
	}

	elapsed := now.Sub(b.lastRefill).Seconds()
	b.tokens = min(l.capacity, b.tokens+elapsed*l.rate)
	b.lastRefill = now

	if b.tokens >= 1 {
		b.tokens--
		return true, nil
	}
	return false, nil
}

func min(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}
