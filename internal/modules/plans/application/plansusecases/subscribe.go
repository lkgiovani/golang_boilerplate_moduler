package plansusecases

import (
	"context"
	"net/url"
	"strings"
	"time"

	"golang_boilerplate_module/internal/modules/plans/plansdomain"
	"golang_boilerplate_module/internal/modules/plans/plansdomain/plansprovider"
	"golang_boilerplate_module/internal/modules/plans/plansdomain/plansrepo"
	"golang_boilerplate_module/internal/modules/users/userscontract"
	"golang_boilerplate_module/internal/shared/application/usecase"
	"golang_boilerplate_module/internal/shared/domain/errs"
	"golang_boilerplate_module/internal/shared/domain/providers"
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

// ReturnURLPolicy lists the origins (scheme://host[:port]) the gateway may
// send the user back to after a checkout or from the billing portal.
type ReturnURLPolicy struct {
	AllowedOrigins []string
}

// Check accepts an absolute http(s) URL whose origin is allowed. Without
// it, anyone could make the merchant's own checkout page redirect a paying
// customer to a phishing site.
func (p ReturnURLPolicy) Check(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return plansdomain.ReturnURLNotAllowed()
	}
	origin := strings.ToLower(u.Scheme + "://" + u.Host)
	for _, allowed := range p.AllowedOrigins {
		if origin == allowed {
			return nil
		}
	}
	return plansdomain.ReturnURLNotAllowed()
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
	returnURLs    ReturnURLPolicy
	tx            providers.TxManager
}

func NewSubscribeUseCase(
	plans plansrepo.PlanRepository,
	subscriptions plansrepo.SubscriptionRepository,
	customers plansrepo.BillingCustomerRepository,
	accounts userscontract.Accounts,
	gateway plansprovider.PaymentGateway,
	returnURLs ReturnURLPolicy,
	tx providers.TxManager,
) usecase.UseCase[SubscribeInput, SubscribeOutput] {
	return &SubscribeUseCase{plans: plans, subscriptions: subscriptions, customers: customers, accounts: accounts, gateway: gateway, returnURLs: returnURLs, tx: tx}
}

func (uc *SubscribeUseCase) Execute(ctx context.Context, input SubscribeInput) (SubscribeOutput, error) {
	if err := uc.returnURLs.Check(input.SuccessURL); err != nil {
		return SubscribeOutput{}, err
	}
	if err := uc.returnURLs.Check(input.CancelURL); err != nil {
		return SubscribeOutput{}, err
	}

	// A user holds at most one subscription that grants access.
	if _, err := uc.subscriptions.GetActiveByUserID(ctx, input.UserID); err == nil {
		return SubscribeOutput{}, plansdomain.AlreadySubscribed()
	} else if !errs.IsNotFound(err) {
		return SubscribeOutput{}, err
	}

	// One checkout at a time: each one creates a gateway session and a
	// pending row. A checkout older than the session lifetime is abandoned.
	// The database enforces the same rule (one incomplete row per user).
	if pending, err := uc.subscriptions.GetPendingByUserID(ctx, input.UserID); err == nil {
		if pending.CheckoutPending(time.Now()) {
			return SubscribeOutput{}, plansdomain.CheckoutInProgress()
		}
		// Locked: a late payment webhook may be activating this very row.
		// Abandon changes it only while it is still incomplete.
		err := uc.tx.WithinTx(ctx, func(ctx context.Context) error {
			locked, err := uc.subscriptions.LockByID(ctx, pending.ID())
			if err != nil {
				return err
			}
			locked.Abandon()
			_, err = uc.subscriptions.Save(ctx, locked)
			return err
		})
		if err != nil {
			return SubscribeOutput{}, err
		}
	} else if !errs.IsNotFound(err) {
		return SubscribeOutput{}, err
	}

	plan, err := uc.plans.GetBySlug(ctx, input.PlanSlug)
	if err != nil {
		return SubscribeOutput{}, err
	}
	if err := plan.EnsureAvailable(); err != nil {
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
