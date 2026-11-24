// Package httpauth is the contract between the module that authenticates
// HTTP requests and every module that only needs to know who is calling.
// Modules depend on this package instead of importing the auth module.
package httpauth

import (
	"time"

	"golang_boilerplate_module/internal/shared/domain/errs"

	"github.com/gofiber/fiber/v2"
)

// Principal is the authenticated caller of a request.
type Principal struct {
	UserID         int64
	Email          string
	Admin          bool
	TokenID        string
	TokenExpiresAt time.Time
}

// Authenticator produces the middlewares that authenticate a request and
// attach its Principal. It is implemented by the auth module.
type Authenticator interface {
	// Required rejects unauthenticated requests.
	Required() fiber.Handler
	// Optional attaches the Principal when a valid token is present.
	Optional() fiber.Handler
}

const principalKey = "httpauth.principal"

// SetPrincipal attaches the authenticated caller to the request.
func SetPrincipal(c *fiber.Ctx, p Principal) {
	c.Locals(principalKey, p)
}

// PrincipalFrom returns the authenticated caller, if any.
func PrincipalFrom(c *fiber.Ctx) (Principal, bool) {
	p, ok := c.Locals(principalKey).(Principal)
	if !ok || p.UserID == 0 {
		return Principal{}, false
	}
	return p, true
}

// Unauthenticated is returned when a handler needs a Principal and none is attached.
func Unauthenticated() *errs.Error {
	return errs.Errorf(errs.EUNAUTHORIZED, "authentication required")
}

// AdminRequired is returned when the caller is not an administrator.
func AdminRequired() *errs.Error {
	return errs.Errorf(errs.EFORBIDDEN, "admin access required")
}

// RequireAdmin rejects callers that are not administrators. It must run
// after Authenticator.Required.
func RequireAdmin() fiber.Handler {
	return func(c *fiber.Ctx) error {
		p, ok := PrincipalFrom(c)
		if !ok || !p.Admin {
			return AdminRequired()
		}
		return c.Next()
	}
}
