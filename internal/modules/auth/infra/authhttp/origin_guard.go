package authhttp

import (
	"net/url"
	"strings"

	"golang_boilerplate_module/internal/config"
	"golang_boilerplate_module/internal/shared/domain/errs"

	"github.com/gofiber/fiber/v2"
)

// originGuard protects cookie-authenticated requests against cross-site
// request forgery.
//
// A browser attaches cookies to requests that other sites trigger. SameSite
// = Lax stops most of them, but not those from sibling subdomains. So a
// state-changing request authenticated by cookie must also come from an
// origin of ours. Requests authenticated by a Bearer header are not
// affected: a foreign site cannot set that header.
type originGuard struct {
	allowed map[string]bool
}

func newOriginGuard(cfg *config.Config) originGuard {
	allowed := make(map[string]bool)
	for _, origin := range cfg.HTTP.CORSAllowedOrigins {
		allowed[origin] = true
	}
	for _, raw := range []string{cfg.App.BaseURL, cfg.App.FrontendURL} {
		if origin, ok := originOf(raw); ok {
			allowed[origin] = true
		}
	}
	return originGuard{allowed: allowed}
}

// CrossSiteRequest is returned for a cookie-authenticated request that does
// not come from an allowed origin.
func CrossSiteRequest() *errs.Error {
	return errs.Errorf(errs.EFORBIDDEN, "cross-site request rejected")
}

// check passes safe methods and requests from an allowed origin. The Origin
// header is used, then the Referer; a request with neither is rejected.
func (g originGuard) check(c *fiber.Ctx) error {
	switch c.Method() {
	case fiber.MethodGet, fiber.MethodHead, fiber.MethodOptions:
		return nil
	}
	source := c.Get(fiber.HeaderOrigin)
	if source == "" || source == "null" {
		source = c.Get(fiber.HeaderReferer)
	}
	origin, ok := originOf(source)
	if !ok || !g.allowed[origin] {
		return CrossSiteRequest()
	}
	return nil
}

func originOf(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", false
	}
	return strings.ToLower(u.Scheme + "://" + u.Host), true
}
