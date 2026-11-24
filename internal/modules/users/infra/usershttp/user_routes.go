package usershttp

import (
	"golang_boilerplate_module/internal/shared/infra/http/httpauth"

	"github.com/gofiber/fiber/v2"
)

func RegisterRoutes(app *fiber.App, controller *UserController, mw httpauth.Authenticator) {
	api := app.Group("/api")
	// The authenticated user manages their own profile.
	api.Get("/users/me", mw.Required(), controller.GetMe)
	api.Put("/users/me", mw.Required(), controller.UpdateMe)

	// Creating accounts directly and looking up other users are administrative.
	api.Post("/users", mw.Required(), httpauth.RequireAdmin(), controller.Create)
	api.Get("/users/:id", mw.Required(), httpauth.RequireAdmin(), controller.GetByID)
}
