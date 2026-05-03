package ratelimiter

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// luaTokenBucket atomically refills and consumes one token from a Redis-backed bucket.
// KEYS[1]: Redis hash key  ARGV[1]: capacity  ARGV[2]: rate (tokens/sec)  ARGV[3]: now (ms)
// Returns 1 if allowed, 0 if rejected.
const luaTokenBucket = `
local key         = KEYS[1]
local capacity    = tonumber(ARGV[1])
local rate        = tonumber(ARGV[2])
local now_ms      = tonumber(ARGV[3])

local vals        = redis.call('HMGET', key, 'tokens', 'last_refill')
local tokens      = tonumber(vals[1]) or capacity
local last_refill = tonumber(vals[2]) or now_ms

local elapsed_sec = (now_ms - last_refill) / 1000.0
local new_tokens  = math.min(capacity, tokens + elapsed_sec * rate)

local allowed = 0
if new_tokens >= 1 then
    new_tokens = new_tokens - 1
    allowed = 1
end

local ttl = math.ceil(capacity / rate) + 1
redis.call('HMSET', key, 'tokens', new_tokens, 'last_refill', now_ms)
redis.call('EXPIRE', key, ttl)

return allowed
`

// RedisLimiter is a distributed token bucket backed by Redis.
// All gateway instances share the same bucket state, ensuring consistent rate limiting.
type RedisLimiter struct {
	client   *redis.Client
	script   *redis.Script
	capacity float64
	rate     float64
}

func NewRedisLimiter(addr string, capacity float64, rate float64) (*RedisLimiter, error) {
	client := redis.NewClient(&redis.Options{Addr: addr})

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("redis connect failed: %w", err)
	}

	return &RedisLimiter{
		client:   client,
		script:   redis.NewScript(luaTokenBucket),
		capacity: capacity,
		rate:     rate,
	}, nil
}

func (l *RedisLimiter) Allow(key string) (bool, error) {
	ctx := context.Background()
	redisKey := "rate:" + key
	nowMs := time.Now().UnixMilli()

	result, err := l.script.Run(ctx, l.client,
		[]string{redisKey},
		l.capacity, l.rate, nowMs,
	).Int()
	if err != nil {
		return false, fmt.Errorf("lua script error: %w", err)
	}

	return result == 1, nil
}
