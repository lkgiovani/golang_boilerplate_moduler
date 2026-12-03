// Package providerstest holds test doubles for the shared ports.
package providerstest

import (
	"context"
	"time"

	"golang_boilerplate_module/internal/shared/domain/providers"
)

// NopLogger discards everything.
type NopLogger struct{}

func (NopLogger) Info(string, ...any)                                    {}
func (NopLogger) Warn(string, ...any)                                    {}
func (NopLogger) Error(string, ...any)                                   {}
func (NopLogger) Debug(string, ...any)                                   {}
func (l NopLogger) With(...any) providers.LoggerProvider                 { return l }
func (l NopLogger) WithContext(context.Context) providers.LoggerProvider { return l }
func (NopLogger) Sync() error                                            { return nil }

// InlineTx is a TxManager that simply runs fn, for use case unit tests.
type InlineTx struct{}

func (InlineTx) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return fn(ctx)
}

// InlineRunner is a BackgroundRunner that runs the task before returning, so
// use case unit tests can assert on its effects.
type InlineRunner struct{}

func (InlineRunner) Go(ctx context.Context, _ string, task func(ctx context.Context) error) {
	_ = task(ctx)
}

// OpenLimiter is a RateLimiter that never rejects.
type OpenLimiter struct{}

func (OpenLimiter) Allow(context.Context, string, int, time.Duration) (providers.RateLimitResult, error) {
	return providers.RateLimitResult{Allowed: true}, nil
}

var (
	_ providers.LoggerProvider   = NopLogger{}
	_ providers.TxManager        = InlineTx{}
	_ providers.BackgroundRunner = InlineRunner{}
	_ providers.RateLimiter      = OpenLimiter{}
)
