package ratelimit

import (
	"context"
	"errors"
	"testing"
	"time"

	"golang_boilerplate_module/internal/shared/domain/providers"
	"golang_boilerplate_module/internal/shared/domain/providers/providerstest"
)

func TestMemoryRateLimiter_BlocksAfterLimitAndRecovers(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	limiter := NewMemoryRateLimiter()
	limiter.now = func() time.Time { return now }

	for i := 1; i <= 3; i++ {
		result, err := limiter.Allow(context.Background(), "k", 3, time.Minute)
		if err != nil || !result.Allowed {
			t.Fatalf("hit %d: allowed=%v err=%v, want allowed", i, result.Allowed, err)
		}
	}

	result, _ := limiter.Allow(context.Background(), "k", 3, time.Minute)
	if result.Allowed {
		t.Fatal("hit 4 must be rejected")
	}
	if result.RetryAfter <= 0 || result.RetryAfter > time.Minute {
		t.Errorf("RetryAfter = %v, want within the window", result.RetryAfter)
	}

	other, _ := limiter.Allow(context.Background(), "other", 3, time.Minute)
	if !other.Allowed {
		t.Error("a different key must have its own budget")
	}

	now = now.Add(time.Minute)
	result, _ = limiter.Allow(context.Background(), "k", 3, time.Minute)
	if !result.Allowed {
		t.Error("the budget must be available again after the window")
	}
}

func TestMemoryRateLimiter_TableIsBounded(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	limiter := NewMemoryRateLimiter()
	limiter.now = func() time.Time { return now }

	for i := 0; i < maxMemoryKeys+10; i++ {
		_, _ = limiter.Allow(context.Background(), string(rune(i)), 1, time.Minute)
	}
	if len(limiter.windows) > maxMemoryKeys {
		t.Errorf("table holds %d keys, want at most %d", len(limiter.windows), maxMemoryKeys)
	}
}

type failingLimiter struct{}

func (failingLimiter) Allow(context.Context, string, int, time.Duration) (providers.RateLimitResult, error) {
	return providers.RateLimitResult{}, errors.New("redis down")
}

func TestResilient_KeepsEnforcingWhenPrimaryFails(t *testing.T) {
	limiter := NewResilient(failingLimiter{}, NewMemoryRateLimiter(), providerstest.NopLogger{})

	first, err := limiter.Allow(context.Background(), "k", 1, time.Minute)
	if err != nil || !first.Allowed {
		t.Fatalf("first hit: allowed=%v err=%v, want allowed", first.Allowed, err)
	}
	second, err := limiter.Allow(context.Background(), "k", 1, time.Minute)
	if err != nil {
		t.Fatalf("second hit: %v", err)
	}
	if second.Allowed {
		t.Error("the fallback must still enforce the budget: a store outage must not lift the limit")
	}
}
