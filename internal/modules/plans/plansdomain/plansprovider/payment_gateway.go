// Package plansprovider holds the ports through which the plans module
// talks to a payment gateway. Adapters (see modules/payments) implement them.
package plansprovider

import (
	"context"
	"errors"
	"time"

	"golang_boilerplate_module/internal/modules/plans/plansdomain"
)

// CreateCustomerInput holds data needed to create a customer in the payment gateway.
type CreateCustomerInput struct {
	Email string
	Name  string
}

// CreateCheckoutInput holds data needed to create a checkout session.
type CreateCheckoutInput struct {
	CustomerID string
	PriceID    string
	SuccessURL string
	CancelURL  string
}

// CheckoutResult holds the result of creating a checkout session.
type CheckoutResult struct {
	SessionID  string
	SessionURL string
}

// UpdatePaymentMethodInput replaces the default payment method of a customer.
type UpdatePaymentMethodInput struct {
	CustomerID      string
	PaymentMethodID string
}

// RefundInput requests a refund on a prior charge.
type RefundInput struct {
	ChargeID string
	// CustomerID is the customer the charge must belong to. The gateway
	// refuses (ErrChargeNotOwned) a charge of any other customer.
	CustomerID  string
	AmountCents *int64
	Reason      string
	// IdempotencyKey makes a retried request refund once.
	IdempotencyKey string
}

// ErrChargeNotOwned is returned by RefundPayment when the charge does not
// belong to RefundInput.CustomerID.
var ErrChargeNotOwned = errors.New("charge does not belong to the customer")

// RefundResult holds the outcome of a refund request.
type RefundResult struct {
	RefundID string
	Status   string
}

// CreatePortalInput requests a session URL for the gateway-hosted billing portal.
type CreatePortalInput struct {
	CustomerID string
	ReturnURL  string
}

// PortalResult holds the portal session URL.
type PortalResult struct {
	URL string
}

// SubscriptionStatusSnapshot is the state of a subscription as the gateway
// sees it right now, already translated to the local status vocabulary.
type SubscriptionStatusSnapshot struct {
	Status             plansdomain.SubscriptionStatus
	CurrentPeriodStart *time.Time
	CurrentPeriodEnd   *time.Time
	CancelAtPeriodEnd  bool
}

// PaymentGateway is the set of billing operations the use cases need.
type PaymentGateway interface {
	// Name identifies the gateway (e.g. "stripe"); it scopes every reference
	// stored locally.
	Name() string
	CreateCustomer(ctx context.Context, input CreateCustomerInput) (string, error)
	CreateCheckoutSession(ctx context.Context, input CreateCheckoutInput) (*CheckoutResult, error)
	CancelSubscription(ctx context.Context, subscriptionID string) error
	GetSubscriptionStatus(ctx context.Context, subscriptionID string) (*SubscriptionStatusSnapshot, error)
	UpdatePaymentMethod(ctx context.Context, input UpdatePaymentMethodInput) error
	RefundPayment(ctx context.Context, input RefundInput) (*RefundResult, error)
	CreateBillingPortalSession(ctx context.Context, input CreatePortalInput) (*PortalResult, error)
}

// WebhookParser authenticates and translates an incoming gateway webhook.
// It is consumed by the webhook HTTP adapter.
type WebhookParser interface {
	Name() string
	// SignatureHeader is the request header that carries the signature.
	SignatureHeader() string
	// ParseEvent verifies the signature and returns the canonical event.
	ParseEvent(payload []byte, signature string) (*PaymentEvent, error)
}
