package middleware

import (
	"sort"
	"strings"

	"github.com/gofiber/fiber/v2"
	"go.opentelemetry.io/otel/attribute"
)

const redactedValue = "REDACTED"

// RedactedURLAttributes replaces the URL attributes of the request span.
//
// Query strings carry secrets (one-time tokens of email links, OAuth codes),
// so the span keeps the parameter names and drops every value. The
// attributes returned here override the ones the tracing middleware
// recorded from the raw URL.
func RedactedURLAttributes(c *fiber.Ctx) []attribute.KeyValue {
	path := string(c.Request().URI().Path())
	query := redactQuery(c)

	full := path
	if query != "" {
		full += "?" + query
	}
	return []attribute.KeyValue{
		attribute.String("url.query", query),
		attribute.String("url.full", full),
	}
}

func redactQuery(c *fiber.Ctx) string {
	var names []string
	c.Request().URI().QueryArgs().VisitAll(func(key, _ []byte) {
		names = append(names, string(key))
	})
	if len(names) == 0 {
		return ""
	}
	sort.Strings(names)
	parts := make([]string, 0, len(names))
	for _, name := range names {
		parts = append(parts, name+"="+redactedValue)
	}
	return strings.Join(parts, "&")
}
