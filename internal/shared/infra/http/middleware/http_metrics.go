package middleware

import (
	"time"

	"github.com/gofiber/fiber/v2"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

var (
	httpDuration   metric.Float64Histogram
	httpActiveReqs metric.Int64UpDownCounter
	httpBodySize   metric.Int64Histogram
)

func init() {
	meter := otel.Meter("http")

	var err error
	httpDuration, err = meter.Float64Histogram(
		"http.server.request.duration",
		metric.WithDescription("Duration of HTTP server requests"),
		metric.WithUnit("s"),
		metric.WithExplicitBucketBoundaries(0.005, 0.01, 0.025, 0.05, 0.075, 0.1, 0.25, 0.5, 0.75, 1, 2.5, 5, 7.5, 10),
	)
	if err != nil {
		panic("failed to create httpDuration histogram: " + err.Error())
	}

	httpActiveReqs, err = meter.Int64UpDownCounter(
		"http.server.active_requests",
		metric.WithDescription("Number of active HTTP server requests"),
		metric.WithUnit("{request}"),
	)
	if err != nil {
		panic("failed to create httpActiveReqs counter: " + err.Error())
	}

	httpBodySize, err = meter.Int64Histogram(
		"http.server.request.body.size",
		metric.WithDescription("Size of HTTP server request bodies"),
		metric.WithUnit("By"),
		metric.WithExplicitBucketBoundaries(100, 1_000, 10_000, 100_000, 1_000_000, 10_000_000),
	)
	if err != nil {
		panic("failed to create httpBodySize histogram: " + err.Error())
	}
}

// otherMethod is the label of every method that is not a standard one, so a
// client cannot create a time series per made-up method.
const otherMethod = "_OTHER"

var knownMethods = map[string]bool{
	fiber.MethodGet: true, fiber.MethodHead: true, fiber.MethodPost: true, fiber.MethodPut: true,
	fiber.MethodPatch: true, fiber.MethodDelete: true, fiber.MethodOptions: true,
	fiber.MethodConnect: true, fiber.MethodTrace: true,
}

func methodLabel(method string) string {
	if knownMethods[method] {
		return method
	}
	return otherMethod
}

// HTTPMetrics records the request metrics.
//
// Every label has a bounded set of values: the method is one of the standard
// ones and the route is the registered template ("/api/users/:id"), never
// the raw path. A label taken from the request would let any client create
// unlimited time series and exhaust the metrics backend.
func HTTPMetrics() fiber.Handler {
	return func(c *fiber.Ctx) error {
		start := time.Now()
		ctx := c.UserContext()

		methodAttrs := []attribute.KeyValue{
			attribute.String("http.request.method", methodLabel(c.Method())),
		}

		httpActiveReqs.Add(ctx, 1, metric.WithAttributes(methodAttrs...))

		err := c.Next()

		// The route is only known after the router ran. For a request that
		// matched no handler it is the path of the last middleware, which is
		// also a registered template.
		routeAttrs := append(methodAttrs, attribute.String("http.route", c.Route().Path))

		contentLength := c.Request().Header.ContentLength()
		if contentLength > 0 {
			httpBodySize.Record(ctx, int64(contentLength), metric.WithAttributes(routeAttrs...))
		}

		// The error handler runs after this middleware returns, so the
		// status of a failed request is derived from the error.
		status := c.Response().StatusCode()
		if err != nil {
			status = statusOf(err)
		}

		elapsed := time.Since(start).Seconds()
		durationAttrs := append(routeAttrs, attribute.Int("http.response.status_code", status))

		httpDuration.Record(ctx, elapsed, metric.WithAttributes(durationAttrs...))
		httpActiveReqs.Add(ctx, -1, metric.WithAttributes(methodAttrs...))

		return err
	}
}
