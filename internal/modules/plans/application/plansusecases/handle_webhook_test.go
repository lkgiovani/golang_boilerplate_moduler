package plansusecases_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"golang_boilerplate_module/internal/modules/plans/application/plansusecases"
	"golang_boilerplate_module/internal/modules/plans/plansdomain"
	"golang_boilerplate_module/internal/modules/plans/plansdomain/plansprovider"
	"golang_boilerplate_module/internal/shared/domain/providers/providerstest"
)

func webhook(subs *fakeSubscriptions, events *fakeEvents, evt *plansprovider.PaymentEvent) error {
	uc := plansusecases.NewHandleWebhookUseCase(subs, events, providerstest.InlineTx{}, providerstest.NopLogger{})
	_, err := uc.Execute(context.Background(), plansusecases.HandleWebhookInput{GatewayName: "stripe", Event: evt})
	return err
}

func pendingSubscription(subs *fakeSubscriptions) {
	subs.seed(plansdomain.StartCheckout(7, 1, "stripe", "cus_1", ""))
}

func TestHandleWebhook_CheckoutCompletedActivates(t *testing.T) {
	subs, events := &fakeSubscriptions{}, &fakeEvents{}
	pendingSubscription(subs)

	err := webhook(subs, events, &plansprovider.PaymentEvent{
		Type: plansprovider.PaymentEventCheckoutCompleted, GatewayEventID: "evt_1",
		GatewayCustomerRef: "cus_1", GatewaySubscriptionRef: "sub_1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if id, ok := subs.rows[0].GatewaySubscriptionID(); subs.rows[0].Status() != plansdomain.StatusActive || !ok || id != "sub_1" {
		t.Fatal("checkout completion must activate the pending subscription")
	}
	if !events.rows["stripe|evt_1"].Processed {
		t.Fatal("event must be marked processed")
	}
}

func TestHandleWebhook_DuplicateDeliveryIsAppliedOnce(t *testing.T) {
	subs, events := &fakeSubscriptions{}, &fakeEvents{}
	active := plansdomain.StartCheckout(7, 1, "stripe", "cus_1", "")
	active.Activate("sub_1")
	subs.seed(active)

	canceled := &plansprovider.PaymentEvent{Type: plansprovider.PaymentEventSubscriptionCanceled, GatewayEventID: "evt_2", GatewaySubscriptionRef: "sub_1"}
	if err := webhook(subs, events, canceled); err != nil {
		t.Fatal(err)
	}
	saves := events.saves

	// Same event id again, now describing something else: it must be ignored.
	replay := &plansprovider.PaymentEvent{Type: plansprovider.PaymentEventPaymentSucceeded, GatewayEventID: "evt_2", GatewaySubscriptionRef: "sub_1"}
	if err := webhook(subs, events, replay); err != nil {
		t.Fatal(err)
	}
	if subs.rows[0].Status() != plansdomain.StatusCanceled || events.saves != saves {
		t.Fatal("a processed event must not be applied again")
	}
}

// A failed event must stay unprocessed so the gateway retry applies it.
func TestHandleWebhook_FailureIsRetried(t *testing.T) {
	subs, events := &fakeSubscriptions{saveErr: errors.New("db down")}, &fakeEvents{}
	pendingSubscription(subs)
	evt := &plansprovider.PaymentEvent{
		Type: plansprovider.PaymentEventCheckoutCompleted, GatewayEventID: "evt_3",
		GatewayCustomerRef: "cus_1", GatewaySubscriptionRef: "sub_1",
	}

	if err := webhook(subs, events, evt); err == nil {
		t.Fatal("the failure must reach the gateway so it retries")
	}
	logged := events.rows["stripe|evt_3"]
	if logged.Processed || logged.Error == nil {
		t.Fatalf("failed event must be logged as unprocessed with its reason: %+v", logged)
	}

	subs.saveErr = nil
	if err := webhook(subs, events, evt); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if subs.rows[0].Status() != plansdomain.StatusActive || !events.rows["stripe|evt_3"].Processed {
		t.Fatal("the retry must apply the event")
	}
}

func TestHandleWebhook_SubscriptionUpdatedSyncsStatus(t *testing.T) {
	subs, events := &fakeSubscriptions{}, &fakeEvents{}
	active := plansdomain.StartCheckout(7, 1, "stripe", "cus_1", "")
	active.Activate("sub_1")
	subs.seed(active)

	err := webhook(subs, events, &plansprovider.PaymentEvent{
		Type: plansprovider.PaymentEventSubscriptionUpdated, GatewayEventID: "evt_4",
		GatewaySubscriptionRef: "sub_1", Status: plansdomain.StatusPastDue, CancelAtPeriodEnd: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if s := subs.rows[0].Snapshot(); s.Status != plansdomain.StatusPastDue || !s.CancelAtPeriodEnd {
		t.Fatalf("unexpected state: %+v", s)
	}
}

func TestHandleWebhook_UnknownEventAndUnknownSubscriptionAreAcknowledged(t *testing.T) {
	subs, events := &fakeSubscriptions{}, &fakeEvents{}

	if err := webhook(subs, events, &plansprovider.PaymentEvent{Type: plansprovider.PaymentEventUnknown, GatewayEventID: "evt_5"}); err != nil {
		t.Fatal(err)
	}
	if err := webhook(subs, events, &plansprovider.PaymentEvent{Type: plansprovider.PaymentEventPaymentFailed, GatewayEventID: "evt_6", GatewaySubscriptionRef: "sub_unknown"}); err != nil {
		t.Fatal(err)
	}
	if !events.rows["stripe|evt_5"].Processed || !events.rows["stripe|evt_6"].Processed {
		t.Fatal("events with no local effect are acknowledged")
	}
}

func activeSubscription(subs *fakeSubscriptions) {
	sub := plansdomain.StartCheckout(7, 1, "stripe", "cus_1", "")
	sub.Activate("sub_1")
	subs.seed(sub)
}

// A redelivered "updated: active" that the gateway created before the
// cancellation must not bring the subscription back.
func TestHandleWebhook_OlderEventIsIgnored(t *testing.T) {
	subs, events := &fakeSubscriptions{}, &fakeEvents{}
	activeSubscription(subs)
	t0 := time.Unix(1_700_000_000, 0)

	if err := webhook(subs, events, &plansprovider.PaymentEvent{
		Type: plansprovider.PaymentEventSubscriptionCanceled, GatewayEventID: "evt_cancel",
		GatewaySubscriptionRef: "sub_1", OccurredAt: t0.Add(time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	if err := webhook(subs, events, &plansprovider.PaymentEvent{
		Type: plansprovider.PaymentEventSubscriptionUpdated, GatewayEventID: "evt_old_update",
		GatewaySubscriptionRef: "sub_1", Status: plansdomain.StatusActive, OccurredAt: t0,
	}); err != nil {
		t.Fatal(err)
	}
	if subs.rows[0].Status() != plansdomain.StatusCanceled {
		t.Fatalf("an older event reactivated the subscription: %q", subs.rows[0].Status())
	}
	if subs.locks == 0 {
		t.Fatal("the subscription must be locked while an event changes it")
	}
}

// Even a newer event cannot reopen a canceled subscription.
func TestHandleWebhook_CanceledIsTerminal(t *testing.T) {
	subs, events := &fakeSubscriptions{}, &fakeEvents{}
	activeSubscription(subs)
	_ = webhook(subs, events, &plansprovider.PaymentEvent{Type: plansprovider.PaymentEventSubscriptionCanceled, GatewayEventID: "e1", GatewaySubscriptionRef: "sub_1"})

	for i, evt := range []*plansprovider.PaymentEvent{
		{Type: plansprovider.PaymentEventPaymentSucceeded, GatewayEventID: "e2", GatewaySubscriptionRef: "sub_1"},
		{Type: plansprovider.PaymentEventSubscriptionUpdated, GatewayEventID: "e3", GatewaySubscriptionRef: "sub_1", Status: plansdomain.StatusActive},
		{Type: plansprovider.PaymentEventPaymentFailed, GatewayEventID: "e4", GatewaySubscriptionRef: "sub_1"},
	} {
		if err := webhook(subs, events, evt); err != nil {
			t.Fatal(err)
		}
		if subs.rows[0].Status() != plansdomain.StatusCanceled {
			t.Fatalf("event %d reopened a canceled subscription: %q", i, subs.rows[0].Status())
		}
	}
}

// A checkout finished with the payment still pending does not activate.
func TestHandleWebhook_CheckoutAwaitingPaymentDoesNotActivate(t *testing.T) {
	subs, events := &fakeSubscriptions{}, &fakeEvents{}
	pendingSubscription(subs)

	if err := webhook(subs, events, &plansprovider.PaymentEvent{
		Type: plansprovider.PaymentEventCheckoutAwaitingPayment, GatewayEventID: "evt_1",
		GatewayCustomerRef: "cus_1", GatewaySubscriptionRef: "sub_1",
	}); err != nil {
		t.Fatal(err)
	}
	if subs.rows[0].Status() != plansdomain.StatusIncomplete {
		t.Fatalf("an unpaid checkout must not grant access, got %q", subs.rows[0].Status())
	}
}
