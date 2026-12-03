package middleware

import "github.com/gofiber/fiber/v2"

// hstsMaxAge is one year, the minimum browsers accept for preloading.
const hstsMaxAge = "max-age=31536000; includeSubDomains"

// SecurityHeaders sets the response headers that harden a JSON API against
// content sniffing, framing and referrer leaks. HSTS is only sent when the
// deployment is known to be served over HTTPS.
func SecurityHeaders(hsts bool) fiber.Handler {
	return func(c *fiber.Ctx) error {
		c.Set(fiber.HeaderXContentTypeOptions, "nosniff")
		c.Set(fiber.HeaderXFrameOptions, "DENY")
		c.Set(fiber.HeaderReferrerPolicy, "no-referrer")
		c.Set(fiber.HeaderContentSecurityPolicy, "default-src 'none'; frame-ancestors 'none'")
		c.Set("Cross-Origin-Opener-Policy", "same-origin")
		c.Set(fiber.HeaderPermissionsPolicy, "geolocation=(), camera=(), microphone=()")
		if hsts {
			c.Set(fiber.HeaderStrictTransportSecurity, hstsMaxAge)
		}
		return c.Next()
	}
}

// NoStore forbids caches from keeping a response. Use it on routes whose
// responses carry tokens.
func NoStore() fiber.Handler {
	return func(c *fiber.Ctx) error {
		c.Set(fiber.HeaderCacheControl, "no-store")
		c.Set(fiber.HeaderPragma, "no-cache")
		return c.Next()
	}
}
