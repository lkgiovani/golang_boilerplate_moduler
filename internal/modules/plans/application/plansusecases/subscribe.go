package plansusecases

import (
	"context"

	"golang_boilerplate_module/internal/modules/plans/plansdomain"
	"golang_boilerplate_module/internal/modules/plans/plansdomain/plansprovider"
	"golang_boilerplate_module/internal/modules/plans/plansdomain/plansrepo"
	"golang_boilerplate_module/internal/modules/users/userscontract"
	"golang_boilerplate_module/internal/shared/application/usecase"
	"golang_boilerplate_module/internal/shared/domain/errs"
)

// SubscribeInput holds the data required to start a checkout.
type SubscribeInput struct {
	UserID     int64
	PlanSlug   string
	SuccessURL string
	CancelURL  string
}

// SubscribeOutput is the gateway checkout session the client must open.
type SubscribeOutput struct {
	SessionID  string
	SessionURL string
}

// SubscribeUseCase starts a checkout at the payment gateway and records the
// pending subscription. The gateway customer of a user is created once and
// reused afterwards.
type SubscribeUseCase struct {
	plans         plansrepo.PlanRepository
	subscriptions plansrepo.SubscriptionRepository
	customers     plansrepo.BillingCustomerRepository
	accounts      userscontract.Accounts
	gateway       plansprovider.PaymentGateway
}

func NewSubscribeUseCase(
	plans plansrepo.PlanRepository,
	subscriptions plansrepo.SubscriptionRepository,
	customers plansrepo.BillingCustomerRepository,
	accounts userscontract.Accounts,
	gateway plansprovider.PaymentGateway,
) usecase.UseCase[SubscribeInput, SubscribeOutput] {
	return &SubscribeUseCase{plans: plans, subscriptions: subscriptions, customers: customers, accounts: accounts, gateway: gateway}
}

func (uc *SubscribeUseCase) Execute(ctx context.Context, input SubscribeInput) (SubscribeOutput, error) {
	// A user holds at most one subscription that grants access.
	if _, err := uc.subscriptions.GetActiveByUserID(ctx, input.UserID); err == nil {
		return SubscribeOutput{}, plansdomain.AlreadySubscribed()
	} else if !errs.IsNotFound(err) {
		return SubscribeOutput{}, err
	}

	plan, err := uc.plans.GetBySlug(ctx, input.PlanSlug)
	if err != nil {
		return SubscribeOutput{}, err
	}
	priceID, err := plan.CheckoutPriceID()
	if err != nil {
		return SubscribeOutput{}, err
	}

	customerID, err := uc.gatewayCustomer(ctx, input.UserID)
	if err != nil {
		return SubscribeOutput{}, err
	}

	// Gateway calls stay outside any database transaction.
	session, err := uc.gateway.CreateCheckoutSession(ctx, plansprovider.CreateCheckoutInput{
		CustomerID: customerID,
		PriceID:    priceID,
		SuccessURL: input.SuccessURL,
		CancelURL:  input.CancelURL,
	})
	if err != nil {
		return SubscribeOutput{}, failed(plansdomain.FailedToCreateCheckout(), err)
	}

	pending := plansdomain.StartCheckout(input.UserID, plan.ID(), uc.gateway.Name(), customerID, session.SessionID)
	if _, err := uc.subscriptions.Add(ctx, pending); err != nil {
		return SubscribeOutput{}, failed(plansdomain.FailedToCreateSubscription(), err)
	}

	return SubscribeOutput{SessionID: session.SessionID, SessionURL: session.SessionURL}, nil
}

// gatewayCustomer returns the user's customer at the active gateway,
// creating it on the first checkout.
func (uc *SubscribeUseCase) gatewayCustomer(ctx context.Context, userID int64) (string, error) {
	existing, err := uc.customers.Find(ctx, userID, uc.gateway.Name())
	if err == nil {
		return existing.GatewayCustomerID, nil
	}
	if !errs.IsNotFound(err) {
		return "", err
	}

	account, err := uc.accounts.Get(ctx, userID)
	if err != nil {
		return "", err
	}
	customerID, err := uc.gateway.CreateCustomer(ctx, plansprovider.CreateCustomerInput{Email: account.Email, Name: account.Name})
	if err != nil {
		return "", failed(plansdomain.FailedToCreateCustomer(), err)
	}
	if err := uc.customers.Add(ctx, &plansdomain.BillingCustomer{
		UserID:            userID,
		GatewayName:       uc.gateway.Name(),
		GatewayCustomerID: customerID,
	}); err != nil {
		return "", err
	}
	return customerID, nil
}
