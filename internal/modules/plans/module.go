package plans

import (
	"golang_boilerplate_module/internal/config"
	"golang_boilerplate_module/internal/modules/plans/application/plansusecases"
	"golang_boilerplate_module/internal/modules/plans/infra/planshttp"
	"golang_boilerplate_module/internal/modules/plans/infra/planspersistence"
	"golang_boilerplate_module/internal/shared/application/usecase"
	"golang_boilerplate_module/internal/shared/infra/wiring"

	"go.uber.org/fx"
)

var Module = fx.Module("plans",
	fx.Provide(
		planspersistence.NewGORMPlanRepository,
		planspersistence.NewGORMSubscriptionRepository,
		planspersistence.NewGORMPaymentEventRepository,
		planspersistence.NewGORMBillingCustomerRepository,
		planshttp.NewPlansController,
		planshttp.NewWebhookController,
		planshttp.NewFeatureGateMiddleware,
		newReturnURLPolicy,
	),
	wiring.UseCase[plansusecases.CreatePlanInput, plansusecases.PlanOutput]("plans.create_plan", plansusecases.NewCreatePlanUseCase),
	wiring.UseCase[plansusecases.UpdatePlanInput, plansusecases.PlanOutput]("plans.update_plan", plansusecases.NewUpdatePlanUseCase),
	wiring.UseCase[plansusecases.ListPlansInput, []plansusecases.PlanOutput]("plans.list_plans", plansusecases.NewListPlansUseCase),
	wiring.UseCase[plansusecases.GetPlanInput, plansusecases.PlanOutput]("plans.get_plan", plansusecases.NewGetPlanUseCase),
	wiring.UseCase[plansusecases.DeletePlanInput, usecase.None]("plans.delete_plan", plansusecases.NewDeletePlanUseCase),
	wiring.UseCase[plansusecases.SubscribeInput, plansusecases.SubscribeOutput]("plans.subscribe", plansusecases.NewSubscribeUseCase),
	wiring.UseCase[plansusecases.GetSubscriptionInput, plansusecases.SubscriptionOutput]("plans.get_subscription", plansusecases.NewGetSubscriptionUseCase),
	wiring.UseCase[plansusecases.CancelSubscriptionInput, usecase.None]("plans.cancel_subscription", plansusecases.NewCancelSubscriptionUseCase),
	wiring.UseCase[plansusecases.GetSubscriptionStatusInput, plansusecases.GetSubscriptionStatusOutput]("plans.get_subscription_status", plansusecases.NewGetSubscriptionStatusUseCase),
	wiring.UseCase[plansusecases.UpdatePaymentMethodInput, usecase.None]("plans.update_payment_method", plansusecases.NewUpdatePaymentMethodUseCase),
	wiring.UseCase[plansusecases.CreateBillingPortalInput, plansusecases.CreateBillingPortalOutput]("plans.create_billing_portal", plansusecases.NewCreateBillingPortalUseCase),
	wiring.UseCase[plansusecases.RefundPaymentInput, plansusecases.RefundPaymentOutput]("plans.refund_payment", plansusecases.NewRefundPaymentUseCase),
	wiring.UseCase[plansusecases.CheckFeatureAccessInput, plansusecases.CheckFeatureAccessOutput]("plans.check_feature_access", plansusecases.NewCheckFeatureAccessUseCase),
	wiring.UseCase[plansusecases.HandleWebhookInput, usecase.None]("plans.handle_webhook", plansusecases.NewHandleWebhookUseCase),
	fx.Invoke(planshttp.RegisterRoutes),
)

// newReturnURLPolicy hands ALLOWED_RETURN_ORIGINS to the use cases, which
// must not read the configuration themselves.
func newReturnURLPolicy(cfg *config.Config) plansusecases.ReturnURLPolicy {
	return plansusecases.ReturnURLPolicy{AllowedOrigins: cfg.PaymentGateway.AllowedReturnOrigins}
}
