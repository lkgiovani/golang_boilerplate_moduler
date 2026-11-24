package securityhttp

import (
	"strconv"

	"golang_boilerplate_module/internal/modules/security/application/securityusecases"
	"golang_boilerplate_module/internal/modules/security/securitydomain"
	"golang_boilerplate_module/internal/shared/application/usecase"
	"golang_boilerplate_module/internal/shared/infra/http/httpauth"

	"github.com/gofiber/fiber/v2"
)

// SecurityController exposes the administrative security endpoints.
type SecurityController struct {
	unblockUser usecase.UseCase[securityusecases.UnblockUserInput, usecase.None]
}

func NewSecurityController(unblockUser usecase.UseCase[securityusecases.UnblockUserInput, usecase.None]) *SecurityController {
	return &SecurityController{unblockUser: unblockUser}
}

// UnblockUser handles POST /api/security/users/:id/unblock (admin only).
func (ctrl *SecurityController) UnblockUser(c *fiber.Ctx) error {
	principal, ok := httpauth.PrincipalFrom(c)
	if !ok {
		return httpauth.Unauthenticated()
	}

	userID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return securitydomain.InvalidUserID()
	}

	if _, err := ctrl.unblockUser.Execute(c.UserContext(), securityusecases.UnblockUserInput{
		UserID:      userID,
		UnblockedBy: principal.UserID,
	}); err != nil {
		return err
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"message": "user unblocked"})
}

// RegisterRoutes registers the security routes.
func RegisterRoutes(app *fiber.App, ctrl *SecurityController, auth httpauth.Authenticator) {
	admin := app.Group("/api/security", auth.Required(), httpauth.RequireAdmin())
	admin.Post("/users/:id/unblock", ctrl.UnblockUser)
}
