package persistence

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
)

var repositoryTracer = otel.Tracer("persistence")

// Trace opens a span for one repository operation. Typical use, with a named
// error result:
//
//	ctx, end := persistence.Trace(ctx, "users.UserRepository.GetByEmail")
//	defer end(&err)
func Trace(ctx context.Context, operation string) (context.Context, func(err *error)) {
	ctx, span := repositoryTracer.Start(ctx, operation)
	return ctx, func(err *error) {
		if err != nil && *err != nil {
			span.SetStatus(codes.Error, (*err).Error())
			span.RecordError(*err)
		}
		span.End()
	}
}
