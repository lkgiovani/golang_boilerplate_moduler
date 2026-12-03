// Package ratelimit implements providers.RateLimiter on Redis, so the budgets
// are shared by every instance of the API, with an in-memory fallback for
// when Redis is unreachable.
package ratelimit

import (
	"context"
	"fmt"
	"time"

	"golang_boilerplate_module/internal/shared/domain/providers"

	"github.com/redis/go-redis/v9"
)

const keyPrefix = "ratelimit:"

// hit counts one request in a fixed window. The counter and its expiry are
// set in one script so a crash between the two cannot leave a key that never
// expires (a permanent lockout).
var hit = redis.NewScript(`
local count = redis.call('INCR', KEYS[1])
if count == 1 then
  redis.call('PEXPIRE', KEYS[1], ARGV[1])
end
local ttl = redis.call('PTTL', KEYS[1])
if ttl < 0 then
  redis.call('PEXPIRE', KEYS[1], ARGV[1])
  ttl = tonumber(ARGV[1])
end
return {count, ttl}
`)

// RedisRateLimiter is a fixed-window counter.
type RedisRateLimiter struct {
	client *redis.Client
}

func NewRedisRateLimiter(client *redis.Client) *RedisRateLimiter {
	return &RedisRateLimiter{client: client}
}

// Resilient counts on primary and, when primary fails, on fallback. A Redis
// outage therefore neither lifts the limits (fail open) nor locks everyone
// out (fail closed): each instance keeps enforcing its own budget.
type Resilient struct {
	primary  providers.RateLimiter
	fallback providers.RateLimiter
	logger   providers.LoggerProvider
}

// NewRateLimiter is the limiter of the application: Redis, with a
// per-instance in-memory fallback.
func NewRateLimiter(client *redis.Client, logger providers.LoggerProvider) providers.RateLimiter {
	return NewResilient(NewRedisRateLimiter(client), NewMemoryRateLimiter(), logger)
}

func NewResilient(primary, fallback providers.RateLimiter, logger providers.LoggerProvider) *Resilient {
	return &Resilient{primary: primary, fallback: fallback, logger: logger}
}

func (l *Resilient) Allow(ctx context.Context, key string, limit int, window time.Duration) (providers.RateLimitResult, error) {
	result, err := l.primary.Allow(ctx, key, limit, window)
	if err == nil {
		return result, nil
	}
	l.logger.WithContext(ctx).Warn("rate limit store unavailable, using the in-memory fallback", "error", err.Error())
	return l.fallback.Allow(ctx, key, limit, window)
}

func (l *RedisRateLimiter) Allow(ctx context.Context, key string, limit int, window time.Duration) (providers.RateLimitResult, error) {
	values, err := hit.Run(ctx, l.client, []string{keyPrefix + key}, window.Milliseconds()).Int64Slice()
	if err != nil {
		return providers.RateLimitResult{}, fmt.Errorf("rate limit counter: %w", err)
	}
	if len(values) != 2 {
		return providers.RateLimitResult{}, fmt.Errorf("rate limit counter: unexpected reply")
	}
	count, ttl := values[0], time.Duration(values[1])*time.Millisecond
	if count > int64(limit) {
		return providers.RateLimitResult{Allowed: false, RetryAfter: ttl}, nil
	}
	return providers.RateLimitResult{Allowed: true}, nil
}
