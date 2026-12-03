package middleware

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"golang_boilerplate_module/internal/config"
	"golang_boilerplate_module/internal/shared/domain/errs"
	"golang_boilerplate_module/internal/shared/domain/providers"

	"github.com/gofiber/fiber/v2"
)

// TooManyRequests is returned when a request budget is exhausted.
func TooManyRequests() *errs.Error {
	return errs.Errorf(errs.ERATELIMIT, "too many requests, try again later")
}

// RateLimiterUnavailable is returned when a budget that must be enforced
// cannot be checked.
func RateLimiterUnavailable(cause error) *errs.Error {
	e := errs.Wrap(errs.EUNAVAILABLE, cause, "service temporarily unavailable")
	e.Reportable = true
	return e
}

// RateLimitRule is one request budget.
type RateLimitRule struct {
	// Name scopes the counters of this rule (e.g. "auth.login.ip").
	Name   string
	Limit  int
	Window time.Duration
	// FailOpen lets requests through when the counter store is unreachable.
	// Leave it false on credential routes: an attacker must not be able to
	// lift the limit by degrading the store.
	FailOpen bool
}

// RateLimitKey extracts what a budget is counted against. An empty string
// means the request is not subject to the rule.
type RateLimitKey func(c *fiber.Ctx) string

// ByClientIP counts against the client address. Behind a proxy it is only
// meaningful when the proxy is listed in TRUSTED_PROXIES.
func ByClientIP(c *fiber.Ctx) string { return ClientIP(c) }

// ByJSONField counts against a string field of the JSON body (e.g. the
// email of a login), trimmed and lower-cased so that case and padding do not
// open a fresh budget. Requests without the field are not counted by this
// rule: the per-address rule still applies to them.
func ByJSONField(field string) RateLimitKey {
	return func(c *fiber.Ctx) string {
		var body map[string]json.RawMessage
		if err := json.Unmarshal(c.BodyRaw(), &body); err != nil {
			return ""
		}
		var value string
		if err := json.Unmarshal(body[field], &value); err != nil {
			return ""
		}
		return strings.ToLower(strings.TrimSpace(value))
	}
}

// RateLimit enforces rule, counting against key. A nil limiter disables it.
func RateLimit(limiter providers.RateLimiter, rootLogger providers.LoggerProvider, rule RateLimitRule, key RateLimitKey) fiber.Handler {
	return func(c *fiber.Ctx) error {
		if limiter == nil || rule.Limit <= 0 {
			return c.Next()
		}
		subject := key(c)
		if subject == "" {
			return c.Next()
		}

		result, err := limiter.Allow(c.UserContext(), rule.Name+":"+digest(subject), rule.Limit, rule.Window)
		if err != nil {
			if rule.FailOpen {
				LoggerFromLocals(c, rootLogger).Warn("rate limiter unavailable, request let through", "rule", rule.Name, "error", err.Error())
				return c.Next()
			}
			return RateLimiterUnavailable(err)
		}
		if !result.Allowed {
			retryAfter := int(result.RetryAfter.Seconds())
			if retryAfter < 1 {
				retryAfter = 1
			}
			c.Set(fiber.HeaderRetryAfter, strconv.Itoa(retryAfter))
			return TooManyRequests()
		}
		return c.Next()
	}
}

// digest keeps addresses and emails out of the counter store keys (and out
// of the traces that record them).
func digest(subject string) string {
	sum := sha256.Sum256([]byte(subject))
	return hex.EncodeToString(sum[:16])
}

// Windows of the request budgets.
const (
	addressWindow = time.Minute
	accountWindow = 15 * time.Minute
)

// RateLimits builds the rate limit middlewares of the application from its
// configuration.
type RateLimits struct {
	limiter providers.RateLimiter
	logger  providers.LoggerProvider
	cfg     config.RateLimitConfig
}

func NewRateLimits(cfg *config.Config, limiter providers.RateLimiter, logger providers.LoggerProvider) *RateLimits {
	if !cfg.RateLimit.Enabled {
		limiter = nil
	}
	return &RateLimits{limiter: limiter, logger: logger, cfg: cfg.RateLimit}
}

// Global is the budget of one address over every route. It is a flood
// guard, so it lets requests through when the counter store is down.
func (r *RateLimits) Global() fiber.Handler {
	return RateLimit(r.limiter, r.logger, RateLimitRule{
		Name: "global.ip", Limit: r.cfg.GlobalMax, Window: addressWindow, FailOpen: true,
	}, ByClientIP)
}

// Address is the budget of one address on the credential route name.
func (r *RateLimits) Address(name string) fiber.Handler {
	return RateLimit(r.limiter, r.logger, RateLimitRule{
		Name: name + ".ip", Limit: r.cfg.AuthMax, Window: addressWindow,
	}, ByClientIP)
}

// Account is the budget of one account on the credential route name, no
// matter how many addresses the requests come from. key extracts the
// account (e.g. ByJSONField("email")).
func (r *RateLimits) Account(name string, key RateLimitKey) fiber.Handler {
	return RateLimit(r.limiter, r.logger, RateLimitRule{
		Name: name + ".account", Limit: r.cfg.AccountMax, Window: accountWindow,
	}, key)
}
