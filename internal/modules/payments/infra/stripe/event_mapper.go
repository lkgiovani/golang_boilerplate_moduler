package stripe

import (
	"encoding/json"
	"time"

	"golang_boilerplate_module/internal/modules/plans/plansdomain"
	"golang_boilerplate_module/internal/modules/plans/plansdomain/plansprovider"

	stripelib "github.com/stripe/stripe-go/v82"
)

// mapEvent translates a Stripe event into the canonical plansprovider.PaymentEvent.
// Fields referenced from evt.Data.Raw are read defensively (map[string]any)
// to avoid tight coupling to stripe-go object types at the adapter boundary.
func mapEvent(raw []byte, evt stripelib.Event) (*plansprovider.PaymentEvent, error) {
	pe := &plansprovider.PaymentEvent{
		GatewayEventID: evt.ID,
		RawPayload:     json.RawMessage(raw),
	}
	if evt.Created > 0 {
		pe.OccurredAt = time.Unix(evt.Created, 0)
	}

	var obj map[string]any
	if evt.Data != nil && len(evt.Data.Raw) > 0 {
		_ = json.Unmarshal(evt.Data.Raw, &obj)
	}

	switch string(evt.Type) {
	case "checkout.session.completed", "checkout.session.async_payment_succeeded":
		// "completed" also fires when the customer chose a delayed method
		// (bank slip, transfer) that is not paid yet: only a settled payment
		// activates. The async success event arrives when it settles.
		pe.Type = plansprovider.PaymentEventCheckoutAwaitingPayment
		if checkoutPaid(obj) {
			pe.Type = plansprovider.PaymentEventCheckoutCompleted
		}
		pe.GatewayCheckoutSessionRef, _ = obj["id"].(string)
		pe.GatewayCustomerRef = objectID(obj["customer"])
		pe.GatewaySubscriptionRef = objectID(obj["subscription"])

	case "invoice.paid":
		pe.Type = plansprovider.PaymentEventPaymentSucceeded
		pe.GatewaySubscriptionRef = invoiceSubscription(obj)
		if periodStart, ok := obj["period_start"].(float64); ok {
			t := time.Unix(int64(periodStart), 0)
			pe.CurrentPeriodStart = &t
		}
		if periodEnd, ok := obj["period_end"].(float64); ok {
			t := time.Unix(int64(periodEnd), 0)
			pe.CurrentPeriodEnd = &t
		}
		if amount, ok := obj["amount_paid"].(float64); ok {
			amt := int64(amount)
			pe.AmountCents = &amt
		}
		if cur, ok := obj["currency"].(string); ok {
			pe.Currency = cur
		}

	case "invoice.payment_failed":
		pe.Type = plansprovider.PaymentEventPaymentFailed
		pe.GatewaySubscriptionRef = invoiceSubscription(obj)
		if reason, ok := obj["last_finalization_error"].(map[string]any); ok {
			if msg, ok := reason["message"].(string); ok {
				pe.FailureReason = msg
			}
		}

	case "customer.subscription.updated":
		pe.Type = plansprovider.PaymentEventSubscriptionUpdated
		pe.GatewaySubscriptionRef, _ = obj["id"].(string)
		if status, ok := obj["status"].(string); ok {
			pe.Status = mapSubscriptionStatus(status)
		}
		if cape, ok := obj["cancel_at_period_end"].(bool); ok {
			pe.CancelAtPeriodEnd = cape
		}

	case "customer.subscription.deleted":
		pe.Type = plansprovider.PaymentEventSubscriptionCanceled
		pe.GatewaySubscriptionRef, _ = obj["id"].(string)

	default:
		pe.Type = plansprovider.PaymentEventUnknown
	}

	return pe, nil
}

// checkoutPaid reports whether a checkout session is settled.
func checkoutPaid(session map[string]any) bool {
	switch session["payment_status"] {
	case "paid", "no_payment_required":
		return true
	}
	return false
}

// invoiceSubscription returns the subscription an invoice bills. From API
// version 2025-03-31.basil (stripe-go v82 pins 2025-08-27.basil) it lives in
// parent.subscription_details.subscription; the top-level "subscription"
// field of older versions is the fallback.
func invoiceSubscription(invoice map[string]any) string {
	if parent, ok := invoice["parent"].(map[string]any); ok {
		if details, ok := parent["subscription_details"].(map[string]any); ok {
			if id := objectID(details["subscription"]); id != "" {
				return id
			}
		}
	}
	return objectID(invoice["subscription"])
}

// objectID reads a Stripe reference, which is either the id string or the
// expanded object.
func objectID(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case map[string]any:
		id, _ := v["id"].(string)
		return id
	}
	return ""
}

// mapSubscriptionStatus translates Stripe's subscription vocabulary into the
// local one, so nothing Stripe-specific crosses the adapter. Statuses with no
// local meaning map to "" (the subscription status is left untouched).
func mapSubscriptionStatus(stripeStatus string) plansdomain.SubscriptionStatus {
	switch stripeStatus {
	case "active":
		return plansdomain.StatusActive
	case "trialing":
		return plansdomain.StatusTrialing
	case "past_due", "unpaid", "paused":
		// Payment is owed or missing: the user is not entitled until it is settled.
		return plansdomain.StatusPastDue
	case "canceled":
		return plansdomain.StatusCanceled
	case "incomplete":
		return plansdomain.StatusIncomplete
	case "incomplete_expired":
		return plansdomain.StatusExpired
	default:
		return ""
	}
}
