package providers

import (
	"context"
	"time"
)

// RateLimitResult is the outcome of counting one hit against a budget.
type RateLimitResult struct {
	Allowed bool
	// RetryAfter is how long until the budget is available again. It is only
	// meaningful when Allowed is false.
	RetryAfter time.Duration
}

// RateLimiter counts hits against a budget shared by every instance of the
// application.
type RateLimiter interface {
	// Allow counts one hit against key and reports whether it fits in a
	// budget of limit hits per window.
	Allow(ctx context.Context, key string, limit int, window time.Duration) (RateLimitResult, error)
}
