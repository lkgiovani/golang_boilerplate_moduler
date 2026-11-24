package health

import "github.com/gofiber/fiber/v2"

// Controller serves the probes.
type Controller struct {
	checks []Check
}

func NewController(checks []Check) *Controller {
	return &Controller{checks: checks}
}

// Liveness handles GET /healthz: the process is up.
func (ctrl *Controller) Liveness(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{"status": StatusHealthy})
}

// Readiness handles GET /readyz: the dependencies are reachable.
func (ctrl *Controller) Readiness(c *fiber.Ctx) error {
	report, err := Readiness(c.UserContext(), ctrl.checks)
	if err != nil {
		return err
	}
	return c.JSON(report)
}

// RegisterRoutes registers the probe routes.
func RegisterRoutes(app *fiber.App, ctrl *Controller) {
	app.Get("/healthz", ctrl.Liveness)
	app.Get("/readyz", ctrl.Readiness)
}
