package planshttp

import (
	"golang_boilerplate_module/internal/modules/plans/application/plansusecases"
	"golang_boilerplate_module/internal/modules/plans/plansdomain"
	"golang_boilerplate_module/internal/modules/plans/plansdomain/plansprovider"
	"golang_boilerplate_module/internal/shared/application/usecase"

	"github.com/gofiber/fiber/v2"
)

// WebhookController receives POST /api/webhooks/:gateway. Only the active
// gateway is served; any other name is not registered (404).
type WebhookController struct {
	handleWebhook usecase.UseCase[plansusecases.HandleWebhookInput, usecase.None]
	parser        plansprovider.WebhookParser
}

func NewWebhookController(
	handleWebhook usecase.UseCase[plansusecases.HandleWebhookInput, usecase.None],
	parser plansprovider.WebhookParser,
) *WebhookController {
	return &WebhookController{handleWebhook: handleWebhook, parser: parser}
}

// HandleWebhook authenticates the request with the gateway signature and
// hands the canonical event to the use case.
func (ctrl *WebhookController) HandleWebhook(c *fiber.Ctx) error {
	if requested := c.Params("gateway"); requested != ctrl.parser.Name() {
		return plansdomain.GatewayNotRegistered(requested)
	}

	payload := c.Body()
	if len(payload) == 0 {
		return plansdomain.EmptyWebhookPayload()
	}
	signature := c.Get(ctrl.parser.SignatureHeader())
	if signature == "" {
		return plansdomain.MissingWebhookSignature()
	}

	event, err := ctrl.parser.ParseEvent(payload, signature)
	if err != nil {
		return plansdomain.InvalidWebhookSignature()
	}
	if event == nil {
		return plansdomain.InvalidGatewayEvent()
	}

	if _, err := ctrl.handleWebhook.Execute(c.UserContext(), plansusecases.HandleWebhookInput{
		GatewayName: ctrl.parser.Name(),
		Event:       event,
	}); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusOK)
}
