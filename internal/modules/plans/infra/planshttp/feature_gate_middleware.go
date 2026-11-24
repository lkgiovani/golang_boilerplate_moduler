package planshttp

import (
	"golang_boilerplate_module/internal/modules/plans/application/plansusecases"
	"golang_boilerplate_module/internal/modules/plans/plansdomain"
	"golang_boilerplate_module/internal/shared/application/usecase"
	"golang_boilerplate_module/internal/shared/infra/http/httpauth"

	"github.com/gofiber/fiber/v2"
)

// FeatureGateMiddleware blocks requests from users whose plan does not
// include a feature. The rule itself lives in the CheckFeatureAccess use case.
type FeatureGateMiddleware struct {
	checkAccess usecase.UseCase[plansusecases.CheckFeatureAccessInput, plansusecases.CheckFeatureAccessOutput]
}

func NewFeatureGateMiddleware(checkAccess usecase.UseCase[plansusecases.CheckFeatureAccessInput, plansusecases.CheckFeatureAccessOutput]) *FeatureGateMiddleware {
	return &FeatureGateMiddleware{checkAccess: checkAccess}
}

// RequireFeature returns a handler that lets through only users whose active
// subscription grants the feature. It must run after Authenticator.Required.
func (m *FeatureGateMiddleware) RequireFeature(feature string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		principal, ok := httpauth.PrincipalFrom(c)
		if !ok {
			return plansdomain.AuthRequired()
		}

		access, err := m.checkAccess.Execute(c.UserContext(), plansusecases.CheckFeatureAccessInput{UserID: principal.UserID, Feature: feature})
		if err != nil {
			return err
		}

		c.Locals("subscriptionID", access.SubscriptionID)
		c.Locals("planSlug", access.PlanSlug)
		return c.Next()
	}
}
