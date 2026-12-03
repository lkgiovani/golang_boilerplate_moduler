package plansusecases

import (
	"context"
	"errors"
	"fmt"
	"time"

	"golang_boilerplate_module/internal/modules/plans/plansdomain"
	"golang_boilerplate_module/internal/modules/plans/plansdomain/plansprovider"
	"golang_boilerplate_module/internal/modules/plans/plansdomain/plansrepo"
	"golang_boilerplate_module/internal/shared/application/usecase"
	"golang_boilerplate_module/internal/shared/domain/errs"
	"golang_boilerplate_module/internal/shared/domain/providers"
)

// GetSubscriptionInput identifies the user.
type GetSubscriptionInput struct {
	UserID int64
}

// GetSubscriptionUseCase returns the user's active subscription and its plan.
type GetSubscriptionUseCase struct {
	subscriptions plansrepo.SubscriptionRepository
	plans         plansrepo.PlanRepository
}

func NewGetSubscriptionUseCase(subscriptions plansrepo.SubscriptionRepository, plans plansrepo.PlanRepository) usecase.UseCase[GetSubscriptionInput, SubscriptionOutput] {
	return &GetSubscriptionUseCase{subscriptions: subscriptions, plans: plans}
}

func (uc *GetSubscriptionUseCase) Execute(ctx context.Context, input GetSubscriptionInput) (SubscriptionOutput, error) {
	sub, err := uc.subscriptions.GetActiveByUserID(ctx, input.UserID)
	if err != nil {
		return SubscriptionOutput{}, err
	}
	plan, err := uc.plans.GetByID(ctx, sub.PlanID())
	if err != nil {
		return SubscriptionOutput{}, err
	}
	return toSubscriptionOutput(sub, plan), nil
}

// CancelSubscriptionInput identifies the user.
type CancelSubscriptionInput struct {
	UserID int64
}

// CancelSubscriptionUseCase cancels the user's active subscription at the
// gateway and locally.
//
// The gateway is canceled first. If that fails nothing changes locally:
// canceling only here would show the user a canceled subscription while the
// gateway keeps charging the card.
type CancelSubscriptionUseCase struct {
	subscriptions plansrepo.SubscriptionRepository
	gateway       plansprovider.PaymentGateway
	tx            providers.TxManager
}

func NewCancelSubscriptionUseCase(subscriptions plansrepo.SubscriptionRepository, gateway plansprovider.PaymentGateway, tx providers.TxManager) usecase.UseCase[CancelSubscriptionInput, usecase.None] {
	return &CancelSubscriptionUseCase{subscriptions: subscriptions, gateway: gateway, tx: tx}
}

func (uc *CancelSubscriptionUseCase) Execute(ctx context.Context, input CancelSubscriptionInput) (usecase.None, error) {
	sub, err := uc.subscriptions.GetActiveByUserID(ctx, input.UserID)
	if err != nil {
		return usecase.None{}, err
	}

	if gatewaySubID, ok := sub.GatewaySubscriptionID(); ok {
		if err := uc.gateway.CancelSubscription(ctx, gatewaySubID); err != nil {
			return usecase.None{}, failed(plansdomain.FailedToCancelSubscription(), err)
		}
	}

	err = uc.tx.WithinTx(ctx, func(ctx context.Context) error {
		locked, err := uc.subscriptions.LockByID(ctx, sub.ID())
		if err != nil {
			return err
		}
		locked.Cancel(time.Now())
		_, err = uc.subscriptions.Save(ctx, locked)
		return err
	})
	return usecase.None{}, err
}

// GetSubscriptionStatusInput identifies the user.
type GetSubscriptionStatusInput struct {
	UserID int64
}

// GetSubscriptionStatusOutput is the live state of the subscription at the gateway.
type GetSubscriptionStatusOutput struct {
	Status             string
	CurrentPeriodStart *time.Time
	CurrentPeriodEnd   *time.Time
	CancelAtPeriodEnd  bool
}

// GetSubscriptionStatusUseCase asks the gateway for the live subscription state.
type GetSubscriptionStatusUseCase struct {
	subscriptions plansrepo.SubscriptionRepository
	gateway       plansprovider.PaymentGateway
}

func NewGetSubscriptionStatusUseCase(subscriptions plansrepo.SubscriptionRepository, gateway plansprovider.PaymentGateway) usecase.UseCase[GetSubscriptionStatusInput, GetSubscriptionStatusOutput] {
	return &GetSubscriptionStatusUseCase{subscriptions: subscriptions, gateway: gateway}
}

func (uc *GetSubscriptionStatusUseCase) Execute(ctx context.Context, input GetSubscriptionStatusInput) (GetSubscriptionStatusOutput, error) {
	sub, err := uc.subscriptions.GetActiveByUserID(ctx, input.UserID)
	if err != nil {
		return GetSubscriptionStatusOutput{}, err
	}
	gatewaySubID, ok := sub.GatewaySubscriptionID()
	if !ok {
		return GetSubscriptionStatusOutput{}, plansdomain.SubscriptionNotFound()
	}

	snapshot, err := uc.gateway.GetSubscriptionStatus(ctx, gatewaySubID)
	if err != nil {
		return GetSubscriptionStatusOutput{}, failed(plansdomain.FailedToFetchSubscriptionStatus(), err)
	}
	return GetSubscriptionStatusOutput{
		Status:             string(snapshot.Status),
		CurrentPeriodStart: snapshot.CurrentPeriodStart,
		CurrentPeriodEnd:   snapshot.CurrentPeriodEnd,
		CancelAtPeriodEnd:  snapshot.CancelAtPeriodEnd,
	}, nil
}

// UpdatePaymentMethodInput holds the user and the new payment method token.
type UpdatePaymentMethodInput struct {
	UserID          int64
	PaymentMethodID string
}

// UpdatePaymentMethodUseCase replaces the default payment method of the
// customer behind the user's active subscription.
type UpdatePaymentMethodUseCase struct {
	subscriptions plansrepo.SubscriptionRepository
	gateway       plansprovider.PaymentGateway
}

func NewUpdatePaymentMethodUseCase(subscriptions plansrepo.SubscriptionRepository, gateway plansprovider.PaymentGateway) usecase.UseCase[UpdatePaymentMethodInput, usecase.None] {
	return &UpdatePaymentMethodUseCase{subscriptions: subscriptions, gateway: gateway}
}

func (uc *UpdatePaymentMethodUseCase) Execute(ctx context.Context, input UpdatePaymentMethodInput) (usecase.None, error) {
	sub, err := uc.subscriptions.GetActiveByUserID(ctx, input.UserID)
	if err != nil {
		return usecase.None{}, err
	}
	customerID, ok := sub.GatewayCustomerID()
	if !ok {
		return usecase.None{}, plansdomain.CustomerNotFoundInGateway()
	}

	if err := uc.gateway.UpdatePaymentMethod(ctx, plansprovider.UpdatePaymentMethodInput{
		CustomerID:      customerID,
		PaymentMethodID: input.PaymentMethodID,
	}); err != nil {
		return usecase.None{}, failed(plansdomain.FailedToUpdatePaymentMethod(), err)
	}
	return usecase.None{}, nil
}

// CreateBillingPortalInput holds the user and where the portal returns to.
type CreateBillingPortalInput struct {
	UserID    int64
	ReturnURL string
}

// CreateBillingPortalOutput is the URL the client must open.
type CreateBillingPortalOutput struct {
	URL string
}

// CreateBillingPortalUseCase opens a gateway-hosted billing portal session.
type CreateBillingPortalUseCase struct {
	subscriptions plansrepo.SubscriptionRepository
	gateway       plansprovider.PaymentGateway
	returnURLs    ReturnURLPolicy
}

func NewCreateBillingPortalUseCase(subscriptions plansrepo.SubscriptionRepository, gateway plansprovider.PaymentGateway, returnURLs ReturnURLPolicy) usecase.UseCase[CreateBillingPortalInput, CreateBillingPortalOutput] {
	return &CreateBillingPortalUseCase{subscriptions: subscriptions, gateway: gateway, returnURLs: returnURLs}
}

func (uc *CreateBillingPortalUseCase) Execute(ctx context.Context, input CreateBillingPortalInput) (CreateBillingPortalOutput, error) {
	if err := uc.returnURLs.Check(input.ReturnURL); err != nil {
		return CreateBillingPortalOutput{}, err
	}
	sub, err := uc.subscriptions.GetActiveByUserID(ctx, input.UserID)
	if err != nil {
		return CreateBillingPortalOutput{}, err
	}
	customerID, ok := sub.GatewayCustomerID()
	if !ok {
		return CreateBillingPortalOutput{}, plansdomain.CustomerNotFoundInGateway()
	}

	session, err := uc.gateway.CreateBillingPortalSession(ctx, plansprovider.CreatePortalInput{
		CustomerID: customerID,
		ReturnURL:  input.ReturnURL,
	})
	if err != nil {
		return CreateBillingPortalOutput{}, failed(plansdomain.FailedToCreatePortalSession(), err)
	}
	return CreateBillingPortalOutput{URL: session.URL}, nil
}

// RefundPaymentInput holds the refund request parameters.
type RefundPaymentInput struct {
	SubscriptionID int64
	ChargeID       string
	AmountCents    *int64
	Reason         string
}

// RefundPaymentOutput holds the gateway refund result.
type RefundPaymentOutput struct {
	RefundID string
	Status   string
}

// RefundPaymentUseCase refunds a prior charge of a subscription.
type RefundPaymentUseCase struct {
	subscriptions plansrepo.SubscriptionRepository
	gateway       plansprovider.PaymentGateway
}

func NewRefundPaymentUseCase(subscriptions plansrepo.SubscriptionRepository, gateway plansprovider.PaymentGateway) usecase.UseCase[RefundPaymentInput, RefundPaymentOutput] {
	return &RefundPaymentUseCase{subscriptions: subscriptions, gateway: gateway}
}

// The charge must belong to the customer billed by the subscription: the
// subscription id in the route is not just a label, it bounds what can be
// refunded.
func (uc *RefundPaymentUseCase) Execute(ctx context.Context, input RefundPaymentInput) (RefundPaymentOutput, error) {
	if input.ChargeID == "" {
		return RefundPaymentOutput{}, plansdomain.MissingChargeID()
	}
	sub, err := uc.subscriptions.GetByID(ctx, input.SubscriptionID)
	if err != nil {
		return RefundPaymentOutput{}, err
	}
	customerID, ok := sub.GatewayCustomerID()
	if !ok {
		return RefundPaymentOutput{}, plansdomain.CustomerNotFoundInGateway()
	}

	amount := "full"
	if input.AmountCents != nil {
		amount = fmt.Sprint(*input.AmountCents)
	}
	result, err := uc.gateway.RefundPayment(ctx, plansprovider.RefundInput{
		ChargeID:       input.ChargeID,
		CustomerID:     customerID,
		AmountCents:    input.AmountCents,
		Reason:         input.Reason,
		IdempotencyKey: fmt.Sprintf("refund:%d:%s:%s", sub.ID(), input.ChargeID, amount),
	})
	if errors.Is(err, plansprovider.ErrChargeNotOwned) {
		return RefundPaymentOutput{}, plansdomain.ChargeNotInSubscription()
	}
	if err != nil {
		return RefundPaymentOutput{}, failed(plansdomain.FailedToRefundPayment(), err)
	}
	return RefundPaymentOutput{RefundID: result.RefundID, Status: result.Status}, nil
}

// CheckFeatureAccessInput asks whether a user may use a feature.
type CheckFeatureAccessInput struct {
	UserID  int64
	Feature string
}

// CheckFeatureAccessOutput identifies the subscription that grants the feature.
type CheckFeatureAccessOutput struct {
	SubscriptionID int64
	PlanSlug       string
}

// CheckFeatureAccessUseCase enforces plan-based feature gating: the user
// needs an active subscription whose plan includes the feature.
type CheckFeatureAccessUseCase struct {
	subscriptions plansrepo.SubscriptionRepository
	plans         plansrepo.PlanRepository
}

func NewCheckFeatureAccessUseCase(subscriptions plansrepo.SubscriptionRepository, plans plansrepo.PlanRepository) usecase.UseCase[CheckFeatureAccessInput, CheckFeatureAccessOutput] {
	return &CheckFeatureAccessUseCase{subscriptions: subscriptions, plans: plans}
}

func (uc *CheckFeatureAccessUseCase) Execute(ctx context.Context, input CheckFeatureAccessInput) (CheckFeatureAccessOutput, error) {
	sub, err := uc.subscriptions.GetActiveByUserID(ctx, input.UserID)
	if errs.IsNotFound(err) {
		return CheckFeatureAccessOutput{}, plansdomain.ActiveSubscriptionRequired()
	}
	if err != nil {
		return CheckFeatureAccessOutput{}, err
	}

	plan, err := uc.plans.GetByID(ctx, sub.PlanID())
	if err != nil {
		return CheckFeatureAccessOutput{}, failed(plansdomain.FailedToLoadPlan(), err)
	}
	if !plan.HasFeature(input.Feature) {
		return CheckFeatureAccessOutput{}, plansdomain.FeatureNotInPlan(input.Feature)
	}
	return CheckFeatureAccessOutput{SubscriptionID: sub.ID(), PlanSlug: plan.Slug()}, nil
}
