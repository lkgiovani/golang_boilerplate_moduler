package stripe

import (
	"encoding/json"
	"testing"

	"golang_boilerplate_module/internal/modules/plans/plansdomain"
	"golang_boilerplate_module/internal/modules/plans/plansdomain/plansprovider"

	stripelib "github.com/stripe/stripe-go/v82"
)

func TestMapEvent_StripeToCanonical(t *testing.T) {
	cases := []struct {
		stripeType string
		want       plansprovider.PaymentEventType
	}{
		// Without payment_status a checkout is not known to be paid.
		{"checkout.session.completed", plansprovider.PaymentEventCheckoutAwaitingPayment},
		{"invoice.paid", plansprovider.PaymentEventPaymentSucceeded},
		{"invoice.payment_failed", plansprovider.PaymentEventPaymentFailed},
		{"customer.subscription.updated", plansprovider.PaymentEventSubscriptionUpdated},
		{"customer.subscription.deleted", plansprovider.PaymentEventSubscriptionCanceled},
		{"some.unhandled.event", plansprovider.PaymentEventUnknown},
	}

	for _, tc := range cases {
		t.Run(tc.stripeType, func(t *testing.T) {
			raw := []byte(`{"id":"evt_123","type":"` + tc.stripeType + `","data":{"object":{}}}`)
			evt := stripelib.Event{
				ID:   "evt_123",
				Type: stripelib.EventType(tc.stripeType),
				Data: &stripelib.EventData{Raw: json.RawMessage(`{}`)},
			}
			pe, err := mapEvent(raw, evt)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if pe.Type != tc.want {
				t.Errorf("got %q, want %q", pe.Type, tc.want)
			}
			if pe.GatewayEventID != "evt_123" {
				t.Errorf("GatewayEventID mismatch: %q", pe.GatewayEventID)
			}
			if string(pe.RawPayload) == "" {
				t.Error("RawPayload should be populated")
			}
		})
	}
}

func TestMapSubscriptionStatus_TranslatesStripeVocabulary(t *testing.T) {
	cases := map[string]plansdomain.SubscriptionStatus{
		"active":             plansdomain.StatusActive,
		"trialing":           plansdomain.StatusTrialing,
		"past_due":           plansdomain.StatusPastDue,
		"unpaid":             plansdomain.StatusPastDue,
		"paused":             plansdomain.StatusPastDue,
		"canceled":           plansdomain.StatusCanceled,
		"incomplete":         plansdomain.StatusIncomplete,
		"incomplete_expired": plansdomain.StatusExpired,
		"something_new":      "",
	}
	for stripeStatus, want := range cases {
		got := mapSubscriptionStatus(stripeStatus)
		if got != want {
			t.Errorf("%s: got %q, want %q", stripeStatus, got, want)
		}
		if got != "" && !got.Valid() {
			t.Errorf("%s maps to a status the domain does not know: %q", stripeStatus, got)
		}
	}
}

func TestMapEvent_SubscriptionUpdatedCarriesLocalStatus(t *testing.T) {
	evt := stripelib.Event{
		ID:   "evt_1",
		Type: "customer.subscription.updated",
		Data: &stripelib.EventData{Raw: json.RawMessage(`{"id":"sub_1","status":"unpaid","cancel_at_period_end":true}`)},
	}
	pe, err := mapEvent([]byte(`{}`), evt)
	if err != nil {
		t.Fatal(err)
	}
	if pe.Status != plansdomain.StatusPastDue || !pe.CancelAtPeriodEnd || pe.GatewaySubscriptionRef != "sub_1" {
		t.Fatalf("unexpected canonical event: %+v", pe)
	}
}

func TestMapEvent_CheckoutActivatesOnlyWhenPaid(t *testing.T) {
	cases := map[string]plansprovider.PaymentEventType{
		"paid":                plansprovider.PaymentEventCheckoutCompleted,
		"no_payment_required": plansprovider.PaymentEventCheckoutCompleted,
		"unpaid":              plansprovider.PaymentEventCheckoutAwaitingPayment,
	}
	for _, stripeType := range []string{"checkout.session.completed", "checkout.session.async_payment_succeeded"} {
		for status, want := range cases {
			evt := stripelib.Event{
				ID:   "evt_1",
				Type: stripelib.EventType(stripeType),
				Data: &stripelib.EventData{Raw: json.RawMessage(`{"id":"cs_1","customer":"cus_1","subscription":"sub_1","payment_status":"` + status + `"}`)},
			}
			pe, err := mapEvent([]byte(`{}`), evt)
			if err != nil {
				t.Fatal(err)
			}
			if pe.Type != want {
				t.Errorf("%s with payment_status=%s: got %q, want %q", stripeType, status, pe.Type, want)
			}
			if pe.GatewayCheckoutSessionRef != "cs_1" || pe.GatewayCustomerRef != "cus_1" || pe.GatewaySubscriptionRef != "sub_1" {
				t.Errorf("references not mapped: %+v", pe)
			}
		}
	}
}

func TestMapEvent_CarriesEventTime(t *testing.T) {
	evt := stripelib.Event{ID: "evt_1", Type: "customer.subscription.deleted", Created: 1_700_000_000,
		Data: &stripelib.EventData{Raw: json.RawMessage(`{"id":"sub_1"}`)}}
	pe, _ := mapEvent([]byte(`{}`), evt)
	if pe.OccurredAt.Unix() != 1_700_000_000 {
		t.Errorf("OccurredAt = %v, want the event creation time", pe.OccurredAt)
	}
}

// API version 2025-08-27.basil (pinned by stripe-go v82) moved the
// subscription of an invoice to parent.subscription_details.
func TestMapEvent_InvoiceSubscriptionFromParent(t *testing.T) {
	payloads := map[string]string{
		"basil string":   `{"parent":{"type":"subscription_details","subscription_details":{"subscription":"sub_new"}}}`,
		"basil expanded": `{"parent":{"subscription_details":{"subscription":{"id":"sub_new","object":"subscription"}}}}`,
		"legacy":         `{"subscription":"sub_new"}`,
	}
	for name, payload := range payloads {
		for _, stripeType := range []string{"invoice.paid", "invoice.payment_failed"} {
			evt := stripelib.Event{ID: "evt_1", Type: stripelib.EventType(stripeType), Data: &stripelib.EventData{Raw: json.RawMessage(payload)}}
			pe, _ := mapEvent([]byte(`{}`), evt)
			if pe.GatewaySubscriptionRef != "sub_new" {
				t.Errorf("%s / %s: subscription = %q, want sub_new", name, stripeType, pe.GatewaySubscriptionRef)
			}
		}
	}
}
