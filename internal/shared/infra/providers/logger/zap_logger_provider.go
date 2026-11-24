package logger

import (
	"context"

	"golang_boilerplate_module/internal/config"
	"golang_boilerplate_module/internal/shared/domain/providers"
	"golang_boilerplate_module/internal/shared/infra/observability"
	"golang_boilerplate_module/internal/shared/infra/telemetry"

	"go.opentelemetry.io/contrib/bridges/otelzap"
	otellog "go.opentelemetry.io/otel/log/global"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

type ZapLoggerProvider struct {
	logger *zap.SugaredLogger
}

func NewZapLoggerProvider(cfg *config.Config) (providers.LoggerProvider, error) {
	level, err := zapcore.ParseLevel(cfg.Logger.Level)
	if err != nil {
		level = zapcore.ErrorLevel
	}

	var zapCfg zap.Config
	if cfg.App.Env == "development" {
		zapCfg = zap.NewDevelopmentConfig()
	} else {
		zapCfg = zap.NewProductionConfig()
	}
	zapCfg.Level = zap.NewAtomicLevelAt(level)
	zapCfg.InitialFields = map[string]any{
		"service": cfg.App.ServiceName,
		"version": cfg.App.Version,
	}

	base, err := zapCfg.Build()
	if err != nil {
		return nil, err
	}

	otelCore := otelzap.NewCore(
		cfg.App.ServiceName,
		otelzap.WithLoggerProvider(otellog.GetLoggerProvider()),
	)

	teeLogger := zap.New(
		zapcore.NewTee(base.Core(), otelCore),
		zap.WithCaller(true),
		zap.AddCallerSkip(1),
	).With(
		zap.String("service", cfg.App.ServiceName),
		zap.String("version", cfg.App.Version),
	)

	return &ZapLoggerProvider{logger: teeLogger.Sugar()}, nil
}

func (z *ZapLoggerProvider) Info(msg string, fields ...any) {
	z.logger.Infow(msg, fields...)
}

func (z *ZapLoggerProvider) Warn(msg string, fields ...any) {
	z.logger.Warnw(msg, fields...)
}

func (z *ZapLoggerProvider) Error(msg string, fields ...any) {
	z.logger.Errorw(msg, fields...)
}

func (z *ZapLoggerProvider) Debug(msg string, fields ...any) {
	z.logger.Debugw(msg, fields...)
}

func (z *ZapLoggerProvider) With(args ...any) providers.LoggerProvider {
	return &ZapLoggerProvider{logger: z.logger.With(args...)}
}

// WithContext adds the trace, span and request ids carried by ctx.
func (z *ZapLoggerProvider) WithContext(ctx context.Context) providers.LoggerProvider {
	logger := observability.LoggerWithTrace(ctx, z)
	if reqID, ok := ctx.Value(telemetry.RequestIDContextKey).(string); ok && reqID != "" {
		logger = logger.With("requestId", reqID)
	}
	return logger
}

func (z *ZapLoggerProvider) Sync() error {
	return z.logger.Sync()
}
