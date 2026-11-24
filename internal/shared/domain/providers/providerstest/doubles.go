// Package providerstest holds test doubles for the shared ports.
package providerstest

import (
	"context"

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

var (
	_ providers.LoggerProvider = NopLogger{}
	_ providers.TxManager      = InlineTx{}
)
