package middleware

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang_boilerplate_module/internal/config"
	"golang_boilerplate_module/internal/shared/domain/providers"

	"github.com/gofiber/fiber/v2"
)

func gzipBytes(t *testing.T, plain []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	writer := gzip.NewWriter(&buf)
	if _, err := writer.Write(plain); err != nil {
		t.Fatalf("gzip write: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}
	return buf.Bytes()
}

func newApp(handlers ...fiber.Handler) *fiber.App {
	app := fiber.New(fiber.Config{ErrorHandler: NewErrorHandler(&recordingLogger{})})
	for _, handler := range handlers {
		app.Use(handler)
	}
	return app
}

func do(t *testing.T, app *fiber.App, req *http.Request) (*http.Response, string) {
	t.Helper()
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp, string(body)
}

// --- BoundedBodyDecode ------------------------------------------------------

func bodyEchoApp(limit int) *fiber.App {
	app := newApp(BoundedBodyDecode(limit))
	app.Post("/echo", func(c *fiber.Ctx) error { return c.Send(c.Body()) })
	return app
}

func TestBoundedBodyDecode_InflatesSmallGzipBody(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/echo", bytes.NewReader(gzipBytes(t, []byte(`{"a":1}`))))
	req.Header.Set("Content-Encoding", "gzip")

	resp, body := do(t, bodyEchoApp(1024), req)
	if resp.StatusCode != http.StatusOK || body != `{"a":1}` {
		t.Fatalf("status = %d, body = %q; want 200 and the inflated body", resp.StatusCode, body)
	}
}

// A few kilobytes of gzip can inflate to gigabytes. The body must be
// rejected once it passes the limit, without being inflated in full.
func TestBoundedBodyDecode_RejectsDecompressionBomb(t *testing.T) {
	const limit = 1 << 20
	bomb := gzipBytes(t, bytes.Repeat([]byte{0}, 64*1024*1024))
	if len(bomb) > limit {
		t.Fatalf("test setup: the compressed bomb (%d bytes) must fit in the body limit", len(bomb))
	}

	req := httptest.NewRequest(http.MethodPost, "/echo", bytes.NewReader(bomb))
	req.Header.Set("Content-Encoding", "gzip")

	resp, _ := do(t, bodyEchoApp(limit), req)
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", resp.StatusCode)
	}
}

func TestBoundedBodyDecode_RejectsOtherEncodings(t *testing.T) {
	for _, encoding := range []string{"br", "deflate", "gzip, gzip", "zstd"} {
		req := httptest.NewRequest(http.MethodPost, "/echo", strings.NewReader("x"))
		req.Header.Set("Content-Encoding", encoding)

		resp, _ := do(t, bodyEchoApp(1024), req)
		if resp.StatusCode != http.StatusUnsupportedMediaType {
			t.Errorf("Content-Encoding %q: status = %d, want 415", encoding, resp.StatusCode)
		}
	}
}

func TestBoundedBodyDecode_RejectsCorruptGzip(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/echo", strings.NewReader("not gzip at all"))
	req.Header.Set("Content-Encoding", "gzip")

	resp, _ := do(t, bodyEchoApp(1024), req)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", resp.StatusCode)
	}
}

// --- SecurityHeaders --------------------------------------------------------

func TestSecurityHeaders(t *testing.T) {
	for _, hsts := range []bool{false, true} {
		app := newApp(SecurityHeaders(hsts))
		app.Get("/", func(c *fiber.Ctx) error { return c.SendString("ok") })

		resp, _ := do(t, app, httptest.NewRequest(http.MethodGet, "/", nil))

		want := map[string]string{
			"X-Content-Type-Options": "nosniff",
			"X-Frame-Options":        "DENY",
			"Referrer-Policy":        "no-referrer",
		}
		for header, value := range want {
			if got := resp.Header.Get(header); got != value {
				t.Errorf("hsts=%v: %s = %q, want %q", hsts, header, got, value)
			}
		}
		gotHSTS := resp.Header.Get("Strict-Transport-Security")
		if hsts && !strings.HasPrefix(gotHSTS, "max-age=31536000") {
			t.Errorf("Strict-Transport-Security = %q, want one year", gotHSTS)
		}
		if !hsts && gotHSTS != "" {
			t.Errorf("Strict-Transport-Security = %q, want it absent outside production", gotHSTS)
		}
	}
}

// --- RequestID --------------------------------------------------------------

func TestRequestID_RejectsUnsafeClientValue(t *testing.T) {
	app := newApp(RequestID(&recordingLogger{}))
	app.Get("/", func(c *fiber.Ctx) error { return c.SendString("ok") })

	safe := httptest.NewRequest(http.MethodGet, "/", nil)
	safe.Header.Set("X-Request-ID", "abc-123_DEF.4")
	resp, _ := do(t, app, safe)
	if got := resp.Header.Get("X-Request-ID"); got != "abc-123_DEF.4" {
		t.Errorf("safe id: echoed %q, want it kept", got)
	}

	for _, unsafe := range []string{"has space", `quote"injection`, "<script>", strings.Repeat("a", 65)} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("X-Request-ID", unsafe)
		resp, _ := do(t, app, req)
		got := resp.Header.Get("X-Request-ID")
		if got == unsafe || got == "" {
			t.Errorf("unsafe id %q: echoed %q, want a generated one", unsafe, got)
		}
	}
}

// --- ResolveClientIP --------------------------------------------------------

func TestParseTrustedProxies(t *testing.T) {
	networks, err := ParseTrustedProxies([]string{"10.0.0.0/8", "192.168.1.7", "::1"})
	if err != nil || len(networks) != 3 {
		t.Fatalf("ParseTrustedProxies = %v, %v; want 3 networks", networks, err)
	}
	if !isTrusted(net.ParseIP("192.168.1.7"), networks) || isTrusted(net.ParseIP("192.168.1.8"), networks) {
		t.Error("a single address must trust exactly that address")
	}
	for _, bad := range []string{"not-an-ip", "10.0.0.0/99"} {
		if _, err := ParseTrustedProxies([]string{bad}); err == nil {
			t.Errorf("ParseTrustedProxies(%q) must fail", bad)
		}
	}
}

func TestResolveClientIP(t *testing.T) {
	// app.Test connects from 0.0.0.0.
	const peer = "0.0.0.0"
	trustPeer, _ := ParseTrustedProxies([]string{peer, "10.0.0.0/8"})

	cases := []struct {
		name      string
		trusted   []*net.IPNet
		forwarded string
		want      string
	}{
		{"header ignored when the peer is not a trusted proxy", nil, "1.2.3.4", peer},
		{"single hop from a trusted proxy", trustPeer, "203.0.113.9", "203.0.113.9"},
		{"spoofed left-most entry is ignored", trustPeer, "6.6.6.6, 203.0.113.9", "203.0.113.9"},
		{"trusted hops are skipped from the right", trustPeer, "203.0.113.9, 10.1.2.3", "203.0.113.9"},
		{"malformed chain falls back to the peer", trustPeer, "garbage", peer},
		{"no header falls back to the peer", trustPeer, "", peer},
	}
	for _, tc := range cases {
		app := newApp(ResolveClientIP(tc.trusted))
		app.Get("/", func(c *fiber.Ctx) error { return c.SendString(ClientIP(c)) })

		req := httptest.NewRequest(http.MethodGet, "/", nil)
		if tc.forwarded != "" {
			req.Header.Set("X-Forwarded-For", tc.forwarded)
		}
		_, body := do(t, app, req)
		if body != tc.want {
			t.Errorf("%s: client ip = %q, want %q", tc.name, body, tc.want)
		}
	}
}

// --- RateLimit --------------------------------------------------------------

type countingLimiter struct {
	hits map[string]int
	err  error
}

func (l *countingLimiter) Allow(_ context.Context, key string, limit int, window time.Duration) (providers.RateLimitResult, error) {
	if l.err != nil {
		return providers.RateLimitResult{}, l.err
	}
	if l.hits == nil {
		l.hits = map[string]int{}
	}
	l.hits[key]++
	if l.hits[key] > limit {
		return providers.RateLimitResult{Allowed: false, RetryAfter: window}, nil
	}
	return providers.RateLimitResult{Allowed: true}, nil
}

func limitedApp(limiter providers.RateLimiter, rule RateLimitRule, key RateLimitKey) *fiber.App {
	app := newApp(RateLimit(limiter, &recordingLogger{}, rule, key))
	app.Post("/login", func(c *fiber.Ctx) error { return c.SendString("ok") })
	return app
}

func loginRequest(email string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(`{"email":"`+email+`","password":"x"}`))
	req.Header.Set("Content-Type", "application/json")
	return req
}

func TestRateLimit_RejectsOverBudgetWithRetryAfter(t *testing.T) {
	limiter := &countingLimiter{}
	app := limitedApp(limiter, RateLimitRule{Name: "auth.login.ip", Limit: 2, Window: time.Minute}, ByClientIP)

	for i := 1; i <= 2; i++ {
		if resp, _ := do(t, app, loginRequest("a@example.com")); resp.StatusCode != http.StatusOK {
			t.Fatalf("request %d: status = %d, want 200", i, resp.StatusCode)
		}
	}
	resp, body := do(t, app, loginRequest("a@example.com"))
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("request 3: status = %d, want 429", resp.StatusCode)
	}
	if resp.Header.Get("Retry-After") != "60" {
		t.Errorf("Retry-After = %q, want 60", resp.Header.Get("Retry-After"))
	}
	if !strings.Contains(body, "Too Many Requests") {
		t.Errorf("body = %s, want the 429 error body", body)
	}
}

func TestRateLimit_AccountKeyIgnoresCaseAndPadding(t *testing.T) {
	limiter := &countingLimiter{}
	app := limitedApp(limiter, RateLimitRule{Name: "auth.login.account", Limit: 1, Window: time.Minute}, ByJSONField("email"))

	if resp, _ := do(t, app, loginRequest("Victim@Example.com")); resp.StatusCode != http.StatusOK {
		t.Fatalf("first request: status = %d, want 200", resp.StatusCode)
	}
	if resp, _ := do(t, app, loginRequest("  victim@example.COM ")); resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("same account in another spelling: status = %d, want 429", resp.StatusCode)
	}
	if resp, _ := do(t, app, loginRequest("other@example.com")); resp.StatusCode != http.StatusOK {
		t.Fatalf("another account: status = %d, want 200", resp.StatusCode)
	}
	for key := range limiter.hits {
		if strings.Contains(key, "victim") || strings.Contains(key, "example.com") {
			t.Errorf("counter key %q holds the email in clear", key)
		}
	}
}

func TestRateLimit_StoreFailure(t *testing.T) {
	down := &countingLimiter{err: errors.New("store down")}

	closed := limitedApp(down, RateLimitRule{Name: "auth.login.ip", Limit: 1, Window: time.Minute}, ByClientIP)
	if resp, _ := do(t, closed, loginRequest("a@example.com")); resp.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("credential rule with the store down: status = %d, want 503 (fail closed)", resp.StatusCode)
	}

	open := limitedApp(down, RateLimitRule{Name: "global.ip", Limit: 1, Window: time.Minute, FailOpen: true}, ByClientIP)
	if resp, _ := do(t, open, loginRequest("a@example.com")); resp.StatusCode != http.StatusOK {
		t.Errorf("flood guard with the store down: status = %d, want 200 (fail open)", resp.StatusCode)
	}
}

func TestRateLimits_DisabledByConfig(t *testing.T) {
	limiter := &countingLimiter{}
	limits := NewRateLimits(&config.Config{RateLimit: config.RateLimitConfig{Enabled: false, AuthMax: 1, GlobalMax: 1, AccountMax: 1}}, limiter, &recordingLogger{})

	app := newApp(limits.Global(), limits.Address("auth.login"), limits.Account("auth.login", ByJSONField("email")))
	app.Post("/login", func(c *fiber.Ctx) error { return c.SendString("ok") })

	for i := 0; i < 5; i++ {
		if resp, _ := do(t, app, loginRequest("a@example.com")); resp.StatusCode != http.StatusOK {
			t.Fatalf("request %d: status = %d, want 200 with the limiter disabled", i, resp.StatusCode)
		}
	}
	if len(limiter.hits) != 0 {
		t.Error("a disabled limiter must not count")
	}
}

func TestRateLimits_EnabledEnforcesAuthBudget(t *testing.T) {
	limits := NewRateLimits(&config.Config{RateLimit: config.RateLimitConfig{Enabled: true, AuthMax: 2, GlobalMax: 100, AccountMax: 100}}, &countingLimiter{}, &recordingLogger{})

	app := newApp(limits.Global())
	app.Post("/login", limits.Address("auth.login"), func(c *fiber.Ctx) error { return c.SendString("ok") })

	statuses := []int{}
	for i := 0; i < 3; i++ {
		resp, _ := do(t, app, loginRequest("a@example.com"))
		statuses = append(statuses, resp.StatusCode)
	}
	if statuses[0] != 200 || statuses[1] != 200 || statuses[2] != 429 {
		t.Errorf("statuses = %v, want [200 200 429]", statuses)
	}
}

// --- HTTPMetrics labels -----------------------------------------------------

func TestMethodLabel_IsBounded(t *testing.T) {
	if got := methodLabel("GET"); got != "GET" {
		t.Errorf("methodLabel(GET) = %q", got)
	}
	for _, method := range []string{"FOO", "get", "", "PROPFIND"} {
		if got := methodLabel(method); got != otherMethod {
			t.Errorf("methodLabel(%q) = %q, want %q", method, got, otherMethod)
		}
	}
}

// --- RedactedURLAttributes --------------------------------------------------

func TestRedactedURLAttributes_DropQueryValues(t *testing.T) {
	app := newApp()
	app.Get("/auth/confirm-email", func(c *fiber.Ctx) error {
		var parts []string
		for _, attr := range RedactedURLAttributes(c) {
			parts = append(parts, string(attr.Key)+"="+attr.Value.AsString())
		}
		return c.SendString(strings.Join(parts, "\n"))
	})

	_, body := do(t, app, httptest.NewRequest(http.MethodGet, "/auth/confirm-email?token=s3cr3tvalue&x=1", nil))
	if strings.Contains(body, "s3cr3tvalue") {
		t.Fatalf("token value reached the span attributes:\n%s", body)
	}
	if !strings.Contains(body, "url.query=token=REDACTED&x=REDACTED") {
		t.Errorf("attributes = %q, want the parameter names with redacted values", body)
	}
	if !strings.Contains(body, "url.full=/auth/confirm-email?token=REDACTED&x=REDACTED") {
		t.Errorf("attributes = %q, want url.full without values", body)
	}
}
