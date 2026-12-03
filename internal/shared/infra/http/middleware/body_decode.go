package middleware

import (
	"bytes"
	"compress/gzip"
	"io"
	"strings"

	"github.com/gofiber/fiber/v2"
)

// BoundedBodyDecode inflates gzip request bodies up to maxBytes and rejects
// every other Content-Encoding.
//
// Without it the framework inflates a compressed body with no ceiling the
// first time a handler reads it, so a few kilobytes can expand into
// gigabytes of memory (a "zip bomb"). After this middleware the body is
// plain and the header is gone, so handlers never decompress.
func BoundedBodyDecode(maxBytes int) fiber.Handler {
	return func(c *fiber.Ctx) error {
		encoding := strings.ToLower(strings.TrimSpace(c.Get(fiber.HeaderContentEncoding)))
		switch encoding {
		case "", "identity":
			return c.Next()
		case "gzip", "x-gzip":
		default:
			return fiber.ErrUnsupportedMediaType
		}

		reader, err := gzip.NewReader(bytes.NewReader(c.BodyRaw()))
		if err != nil {
			return fiber.ErrBadRequest
		}
		defer reader.Close()

		// One byte past the limit is enough to know the body is too large.
		plain, err := io.ReadAll(io.LimitReader(reader, int64(maxBytes)+1))
		if err != nil {
			return fiber.ErrBadRequest
		}
		if len(plain) > maxBytes {
			return fiber.ErrRequestEntityTooLarge
		}

		c.Request().SetBodyRaw(plain)
		c.Request().Header.Del(fiber.HeaderContentEncoding)
		return c.Next()
	}
}
