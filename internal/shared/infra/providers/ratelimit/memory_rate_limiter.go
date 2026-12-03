package ratelimit

import (
	"context"
	"sync"
	"time"

	"golang_boilerplate_module/internal/shared/domain/providers"
)

// maxMemoryKeys bounds the memory an attacker can make the limiter use by
// rotating keys. When the table is full the expired windows are dropped
// and, if that is not enough, the whole table is reset.
const maxMemoryKeys = 100_000

type memoryWindow struct {
	count     int
	expiresAt time.Time
}

// MemoryRateLimiter is a fixed-window counter held in process memory. Its
// budgets are per instance, so it is only the fallback for when Redis is
// unreachable (and the limiter of unit tests).
type MemoryRateLimiter struct {
	mu      sync.Mutex
	windows map[string]*memoryWindow
	now     func() time.Time
}

func NewMemoryRateLimiter() *MemoryRateLimiter {
	return &MemoryRateLimiter{windows: make(map[string]*memoryWindow), now: time.Now}
}

func (l *MemoryRateLimiter) Allow(_ context.Context, key string, limit int, window time.Duration) (providers.RateLimitResult, error) {
	now := l.now()

	l.mu.Lock()
	defer l.mu.Unlock()

	current, ok := l.windows[key]
	if !ok || !now.Before(current.expiresAt) {
		if !ok && len(l.windows) >= maxMemoryKeys {
			l.evict(now)
		}
		current = &memoryWindow{expiresAt: now.Add(window)}
		l.windows[key] = current
	}

	current.count++
	if current.count > limit {
		return providers.RateLimitResult{Allowed: false, RetryAfter: current.expiresAt.Sub(now)}, nil
	}
	return providers.RateLimitResult{Allowed: true}, nil
}

// evict must be called with the lock held.
func (l *MemoryRateLimiter) evict(now time.Time) {
	for key, window := range l.windows {
		if !now.Before(window.expiresAt) {
			delete(l.windows, key)
		}
	}
	if len(l.windows) >= maxMemoryKeys {
		l.windows = make(map[string]*memoryWindow)
	}
}
