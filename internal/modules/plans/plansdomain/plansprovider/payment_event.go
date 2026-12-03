package plansprovider

import (
	"encoding/json"
	"time"

	"golang_boilerplate_module/internal/modules/plans/plansdomain"
)

// PaymentEventType is the canonical, gateway-agnostic event category.
type PaymentEventType string

const (
	PaymentEventSubscriptionActivated PaymentEventType = "subscription_activated"
	PaymentEventSubscriptionUpdated   PaymentEventType = "subscription_updated"
	PaymentEventSubscriptionCanceled  PaymentEventType = "subscription_canceled"
	PaymentEventPaymentSucceeded      PaymentEventType = "payment_succeeded"
	PaymentEventPaymentFailed         PaymentEventType = "payment_failed"
	// PaymentEventCheckoutCompleted means the checkout was paid (or needs no
	// payment). A checkout that finished with the payment still pending
	// (e.g. a bank slip) is PaymentEventCheckoutAwaitingPayment instead.
	PaymentEventCheckoutCompleted       PaymentEventType = "checkout_completed"
	PaymentEventCheckoutAwaitingPayment PaymentEventType = "checkout_awaiting_payment"
	PaymentEventUnknown                 PaymentEventType = "unknown"
)

// PaymentEvent is a webhook event after the adapter translated it: nothing
// in it uses the gateway's own vocabulary.
type PaymentEvent struct {
	Type           PaymentEventType
	GatewayEventID string
	// OccurredAt is when the gateway created the event; zero when unknown.
	// It orders events that arrive out of order.
	OccurredAt             time.Time
	GatewayCustomerRef     string
	GatewaySubscriptionRef string
	// GatewayCheckoutSessionRef identifies the checkout session an event is about.
	GatewayCheckoutSessionRef string
	// Status is the subscription status in local terms; empty when the
	// gateway reported none or one with no local meaning.
	Status             plansdomain.SubscriptionStatus
	CurrentPeriodStart *time.Time
	CurrentPeriodEnd   *time.Time
	CancelAtPeriodEnd  bool
	AmountCents        *int64
	Currency           string
	FailureReason      string
	RawPayload         json.RawMessage
}
