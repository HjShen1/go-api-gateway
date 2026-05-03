// Package ratelimiter implements token bucket rate limiting backed by either
// local memory (single instance) or Redis (distributed, multi-instance).
package ratelimiter

// Limiter decides whether a request identified by key is allowed through.
type Limiter interface {
	Allow(key string) (bool, error)
}
