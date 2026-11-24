package providers

import "context"

type LoggerProvider interface {
	Info(msg string, fields ...any)
	Warn(msg string, fields ...any)
	Error(msg string, fields ...any)
	Debug(msg string, fields ...any)
	With(args ...any) LoggerProvider
	// WithContext returns a logger enriched with the correlation data carried
	// by ctx (trace, span and request ids).
	WithContext(ctx context.Context) LoggerProvider
	Sync() error
}
