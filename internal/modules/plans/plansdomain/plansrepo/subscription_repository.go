package plansrepo

import (
	"context"

	"golang_boilerplate_module/internal/modules/plans/plansdomain"
)

// SubscriptionRepository stores subscriptions. Lookups return ENOTFOUND
// when nothing matches.
type SubscriptionRepository interface {
	Add(ctx context.Context, sub *plansdomain.Subscription) (*plansdomain.Subscription, error)
	Save(ctx context.Context, sub *plansdomain.Subscription) (*plansdomain.Subscription, error)
	GetByID(ctx context.Context, id int64) (*plansdomain.Subscription, error)
	// LockByID loads the subscription and locks it until the surrounding
	// transaction ends, so concurrent changes are applied one after the
	// other. Must be called inside TxManager.WithinTx.
	LockByID(ctx context.Context, id int64) (*plansdomain.Subscription, error)
	// GetPendingByUserID returns the user's checkout in progress (status
	// incomplete), the most recent one.
	GetPendingByUserID(ctx context.Context, userID int64) (*plansdomain.Subscription, error)
	// GetActiveByUserID returns the subscription that currently grants the user access.
	GetActiveByUserID(ctx context.Context, userID int64) (*plansdomain.Subscription, error)
	GetByGatewaySubscriptionID(ctx context.Context, gatewayName, gatewaySubscriptionID string) (*plansdomain.Subscription, error)
	// GetByCheckoutSessionID returns the subscription a checkout session created.
	GetByCheckoutSessionID(ctx context.Context, gatewayName, checkoutSessionID string) (*plansdomain.Subscription, error)
	// GetOpenByGatewayCustomerID returns the customer's subscription that is
	// still alive at the gateway (including a checkout in progress).
	GetOpenByGatewayCustomerID(ctx context.Context, gatewayName, gatewayCustomerID string) (*plansdomain.Subscription, error)
}
