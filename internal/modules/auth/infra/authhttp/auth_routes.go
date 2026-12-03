package authhttp

import (
	"strconv"

	"golang_boilerplate_module/internal/shared/infra/http/httpauth"
	"golang_boilerplate_module/internal/shared/infra/http/middleware"

	"github.com/gofiber/fiber/v2"
)

// RegisterRoutes registers all authentication HTTP routes on the Fiber app.
// Public routes: register, login, refresh, confirm-email, resend-verification,
// forgot-password, reset-password.
// Protected routes: logout, change-password (require AuthMiddleware).
//
// Every credential route has a budget per client address; the routes that
// name an account also have a budget per account, so a botnet cannot spread
// a password guessing attack over many addresses.
func RegisterRoutes(app *fiber.App, ctrl *AuthController, mw *AuthMiddleware, limits *middleware.RateLimits) {
	byEmail := middleware.ByJSONField("email")

	auth := app.Group("/auth", middleware.NoStore())
	auth.Post("/register", limits.Address("auth.register"), limits.Account("auth.register", byEmail), ctrl.Register)
	auth.Post("/login", limits.Address("auth.login"), limits.Account("auth.login", byEmail), ctrl.Login)
	auth.Post("/refresh", limits.Address("auth.refresh"), ctrl.RefreshToken)
	auth.Post("/confirm-email", limits.Address("auth.confirm_email"), ctrl.ConfirmEmail)
	auth.Get("/confirm-email", ctrl.ConfirmEmailPage)
	auth.Post("/resend-verification", limits.Address("auth.resend_verification"), limits.Account("auth.resend_verification", byEmail), ctrl.ResendVerification)
	auth.Post("/forgot-password", limits.Address("auth.forgot_password"), limits.Account("auth.forgot_password", byEmail), ctrl.ForgotPassword)
	auth.Post("/reset-password", limits.Address("auth.reset_password"), ctrl.ResetPassword)
	auth.Post("/logout", mw.Required(), ctrl.Logout)
	auth.Put("/change-password", mw.Required(), limits.Account("auth.change_password", byPrincipal), ctrl.ChangePassword)
}

// byPrincipal counts against the authenticated user.
func byPrincipal(c *fiber.Ctx) string {
	if p, ok := httpauth.PrincipalFrom(c); ok {
		return strconv.FormatInt(p.UserID, 10)
	}
	return ""
}
