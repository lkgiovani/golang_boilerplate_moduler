package planshttp

import (
	"strconv"

	"golang_boilerplate_module/internal/modules/plans/application/plansusecases"
	"golang_boilerplate_module/internal/modules/plans/plansdomain"
	"golang_boilerplate_module/internal/shared/application/usecase"
	"golang_boilerplate_module/internal/shared/infra/http/httpauth"

	"github.com/gofiber/fiber/v2"
)

// PlansController translates HTTP requests into plan and subscription use case calls.
type PlansController struct {
	createPlan            usecase.UseCase[plansusecases.CreatePlanInput, plansusecases.PlanOutput]
	updatePlan            usecase.UseCase[plansusecases.UpdatePlanInput, plansusecases.PlanOutput]
	listPlans             usecase.UseCase[plansusecases.ListPlansInput, []plansusecases.PlanOutput]
	getPlan               usecase.UseCase[plansusecases.GetPlanInput, plansusecases.PlanOutput]
	deletePlan            usecase.UseCase[plansusecases.DeletePlanInput, usecase.None]
	subscribe             usecase.UseCase[plansusecases.SubscribeInput, plansusecases.SubscribeOutput]
	getSubscription       usecase.UseCase[plansusecases.GetSubscriptionInput, plansusecases.SubscriptionOutput]
	cancelSubscription    usecase.UseCase[plansusecases.CancelSubscriptionInput, usecase.None]
	updatePaymentMethod   usecase.UseCase[plansusecases.UpdatePaymentMethodInput, usecase.None]
	refundPayment         usecase.UseCase[plansusecases.RefundPaymentInput, plansusecases.RefundPaymentOutput]
	createBillingPortal   usecase.UseCase[plansusecases.CreateBillingPortalInput, plansusecases.CreateBillingPortalOutput]
	getSubscriptionStatus usecase.UseCase[plansusecases.GetSubscriptionStatusInput, plansusecases.GetSubscriptionStatusOutput]
}

func NewPlansController(
	createPlan usecase.UseCase[plansusecases.CreatePlanInput, plansusecases.PlanOutput],
	updatePlan usecase.UseCase[plansusecases.UpdatePlanInput, plansusecases.PlanOutput],
	listPlans usecase.UseCase[plansusecases.ListPlansInput, []plansusecases.PlanOutput],
	getPlan usecase.UseCase[plansusecases.GetPlanInput, plansusecases.PlanOutput],
	deletePlan usecase.UseCase[plansusecases.DeletePlanInput, usecase.None],
	subscribe usecase.UseCase[plansusecases.SubscribeInput, plansusecases.SubscribeOutput],
	getSubscription usecase.UseCase[plansusecases.GetSubscriptionInput, plansusecases.SubscriptionOutput],
	cancelSubscription usecase.UseCase[plansusecases.CancelSubscriptionInput, usecase.None],
	updatePaymentMethod usecase.UseCase[plansusecases.UpdatePaymentMethodInput, usecase.None],
	refundPayment usecase.UseCase[plansusecases.RefundPaymentInput, plansusecases.RefundPaymentOutput],
	createBillingPortal usecase.UseCase[plansusecases.CreateBillingPortalInput, plansusecases.CreateBillingPortalOutput],
	getSubscriptionStatus usecase.UseCase[plansusecases.GetSubscriptionStatusInput, plansusecases.GetSubscriptionStatusOutput],
) *PlansController {
	return &PlansController{
		createPlan:            createPlan,
		updatePlan:            updatePlan,
		listPlans:             listPlans,
		getPlan:               getPlan,
		deletePlan:            deletePlan,
		subscribe:             subscribe,
		getSubscription:       getSubscription,
		cancelSubscription:    cancelSubscription,
		updatePaymentMethod:   updatePaymentMethod,
		refundPayment:         refundPayment,
		createBillingPortal:   createBillingPortal,
		getSubscriptionStatus: getSubscriptionStatus,
	}
}

// CreatePlan handles POST /api/plans.
func (ctrl *PlansController) CreatePlan(c *fiber.Ctx) error {
	var req createPlanRequest
	if err := c.BodyParser(&req); err != nil {
		return plansdomain.InvalidRequestBody()
	}

	plan, err := ctrl.createPlan.Execute(c.UserContext(), plansusecases.CreatePlanInput{
		Name:            req.Name,
		Slug:            req.Slug,
		Description:     req.Description,
		PriceCents:      req.PriceCents,
		Currency:        req.Currency,
		BillingInterval: req.BillingInterval,
		Features:        req.Features,
		SortOrder:       req.SortOrder,
		GatewayPriceID:  req.GatewayPriceID,
	})
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusCreated).JSON(toPlanResponse(plan))
}

// UpdatePlan handles PUT /api/plans/:id.
func (ctrl *PlansController) UpdatePlan(c *fiber.Ctx) error {
	planID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return plansdomain.InvalidPlanID()
	}
	var req updatePlanRequest
	if err := c.BodyParser(&req); err != nil {
		return plansdomain.InvalidRequestBody()
	}

	plan, err := ctrl.updatePlan.Execute(c.UserContext(), plansusecases.UpdatePlanInput{PlanID: planID, Changes: req.changes()})
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusOK).JSON(toPlanResponse(plan))
}

// ListPlans handles GET /api/plans.
func (ctrl *PlansController) ListPlans(c *fiber.Ctx) error {
	plans, err := ctrl.listPlans.Execute(c.UserContext(), plansusecases.ListPlansInput{})
	if err != nil {
		return err
	}
	out := make([]planResponse, 0, len(plans))
	for _, plan := range plans {
		out = append(out, toPlanResponse(plan))
	}
	return c.Status(fiber.StatusOK).JSON(out)
}

// GetPlan handles GET /api/plans/:slug.
func (ctrl *PlansController) GetPlan(c *fiber.Ctx) error {
	plan, err := ctrl.getPlan.Execute(c.UserContext(), plansusecases.GetPlanInput{Slug: c.Params("slug")})
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusOK).JSON(toPlanResponse(plan))
}

// DeletePlan handles DELETE /api/plans/:id.
func (ctrl *PlansController) DeletePlan(c *fiber.Ctx) error {
	planID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return plansdomain.InvalidPlanID()
	}
	if _, err := ctrl.deletePlan.Execute(c.UserContext(), plansusecases.DeletePlanInput{PlanID: planID}); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// Subscribe handles POST /api/subscriptions/checkout.
func (ctrl *PlansController) Subscribe(c *fiber.Ctx) error {
	principal, ok := httpauth.PrincipalFrom(c)
	if !ok {
		return plansdomain.AuthRequired()
	}
	var req subscribeRequest
	if err := c.BodyParser(&req); err != nil {
		return plansdomain.InvalidRequestBody()
	}

	session, err := ctrl.subscribe.Execute(c.UserContext(), plansusecases.SubscribeInput{
		UserID:     principal.UserID,
		PlanSlug:   req.PlanSlug,
		SuccessURL: req.SuccessURL,
		CancelURL:  req.CancelURL,
	})
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusOK).JSON(checkoutResponse{SessionID: session.SessionID, SessionURL: session.SessionURL})
}

// GetSubscription handles GET /api/subscriptions/me.
func (ctrl *PlansController) GetSubscription(c *fiber.Ctx) error {
	principal, ok := httpauth.PrincipalFrom(c)
	if !ok {
		return plansdomain.AuthRequired()
	}
	sub, err := ctrl.getSubscription.Execute(c.UserContext(), plansusecases.GetSubscriptionInput{UserID: principal.UserID})
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusOK).JSON(toSubscriptionResponse(sub))
}

// CancelSubscription handles POST /api/subscriptions/cancel.
func (ctrl *PlansController) CancelSubscription(c *fiber.Ctx) error {
	principal, ok := httpauth.PrincipalFrom(c)
	if !ok {
		return plansdomain.AuthRequired()
	}
	if _, err := ctrl.cancelSubscription.Execute(c.UserContext(), plansusecases.CancelSubscriptionInput{UserID: principal.UserID}); err != nil {
		return err
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"message": "subscription canceled"})
}

// UpdatePaymentMethod handles POST /api/subscriptions/me/payment-method.
func (ctrl *PlansController) UpdatePaymentMethod(c *fiber.Ctx) error {
	principal, ok := httpauth.PrincipalFrom(c)
	if !ok {
		return plansdomain.AuthRequired()
	}
	var req updatePaymentMethodRequest
	if err := c.BodyParser(&req); err != nil || req.PaymentMethodID == "" {
		return plansdomain.InvalidRequestBody()
	}

	if _, err := ctrl.updatePaymentMethod.Execute(c.UserContext(), plansusecases.UpdatePaymentMethodInput{
		UserID:          principal.UserID,
		PaymentMethodID: req.PaymentMethodID,
	}); err != nil {
		return err
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"message": "payment method updated"})
}

// RefundPayment handles POST /api/subscriptions/:id/refund (admin only).
func (ctrl *PlansController) RefundPayment(c *fiber.Ctx) error {
	subscriptionID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return plansdomain.InvalidRequestBody()
	}
	var req refundPaymentRequest
	if err := c.BodyParser(&req); err != nil || req.ChargeID == "" {
		return plansdomain.InvalidRequestBody()
	}

	result, err := ctrl.refundPayment.Execute(c.UserContext(), plansusecases.RefundPaymentInput{
		SubscriptionID: subscriptionID,
		ChargeID:       req.ChargeID,
		AmountCents:    req.AmountCents,
		Reason:         req.Reason,
	})
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusOK).JSON(refundResponse{RefundID: result.RefundID, Status: result.Status})
}

// CreateBillingPortal handles POST /api/subscriptions/me/portal.
func (ctrl *PlansController) CreateBillingPortal(c *fiber.Ctx) error {
	principal, ok := httpauth.PrincipalFrom(c)
	if !ok {
		return plansdomain.AuthRequired()
	}
	var req createBillingPortalRequest
	if err := c.BodyParser(&req); err != nil || req.ReturnURL == "" {
		return plansdomain.InvalidRequestBody()
	}

	result, err := ctrl.createBillingPortal.Execute(c.UserContext(), plansusecases.CreateBillingPortalInput{
		UserID:    principal.UserID,
		ReturnURL: req.ReturnURL,
	})
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusOK).JSON(portalResponse{URL: result.URL})
}

// GetSubscriptionStatus handles GET /api/subscriptions/me/status.
func (ctrl *PlansController) GetSubscriptionStatus(c *fiber.Ctx) error {
	principal, ok := httpauth.PrincipalFrom(c)
	if !ok {
		return plansdomain.AuthRequired()
	}
	status, err := ctrl.getSubscriptionStatus.Execute(c.UserContext(), plansusecases.GetSubscriptionStatusInput{UserID: principal.UserID})
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusOK).JSON(subscriptionStatusResponse{
		Status:             status.Status,
		CurrentPeriodStart: status.CurrentPeriodStart,
		CurrentPeriodEnd:   status.CurrentPeriodEnd,
		CancelAtPeriodEnd:  status.CancelAtPeriodEnd,
	})
}
