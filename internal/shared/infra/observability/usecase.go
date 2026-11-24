package observability

import (
	"context"
	"time"

	"golang_boilerplate_module/internal/shared/application/usecase"
	"golang_boilerplate_module/internal/shared/domain/errs"
	"golang_boilerplate_module/internal/shared/domain/providers"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
)

var useCaseTracer = otel.Tracer("usecase")

type instrumented[In, Out any] struct {
	name   string
	next   usecase.UseCase[In, Out]
	logger providers.LoggerProvider
}

// Instrument decorates a use case with the cross-cutting concerns the
// application layer must not know about: a span named after the use case,
// error recording on that span, and one outcome log line.
//
// Expected business rejections are logged here at warn level. Unexpected
// (reportable) failures are left to the boundary that owns the request, so
// each error is logged exactly once.
func Instrument[In, Out any](name string, next usecase.UseCase[In, Out], logger providers.LoggerProvider) usecase.UseCase[In, Out] {
	return instrumented[In, Out]{name: name, next: next, logger: logger}
}

func (d instrumented[In, Out]) Execute(ctx context.Context, in In) (Out, error) {
	ctx, span := useCaseTracer.Start(ctx, d.name)
	defer span.End()

	start := time.Now()
	out, err := d.next.Execute(ctx, in)
	log := d.logger.WithContext(ctx).With("usecase", d.name, "durationMs", time.Since(start).Milliseconds())

	if err != nil {
		RecordError(span, err)
		if !errs.IsReportable(err) {
			log.Warn("use case rejected", "code", string(errs.ErrorCode(err)), "reason", errs.ErrorMessage(err))
		}
		return out, err
	}

	span.SetStatus(codes.Ok, "")
	log.Debug("use case completed")
	return out, nil
}
