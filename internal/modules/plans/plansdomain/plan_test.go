package plansdomain_test

import (
	"encoding/json"
	"testing"
	"time"

	"golang_boilerplate_module/internal/modules/plans/plansdomain"
	"golang_boilerplate_module/internal/shared/domain/errs"
)

func validPlan(t *testing.T) *plansdomain.Plan {
	t.Helper()
	plan, err := plansdomain.NewPlan(plansdomain.NewPlanParams{Name: "Pro", Slug: "pro", BillingInterval: "monthly", GatewayName: "stripe"})
	if err != nil {
		t.Fatalf("valid plan rejected: %v", err)
	}
	return plan
}

func str(s string) *string { return &s }

func TestNewPlan_Defaults(t *testing.T) {
	s := validPlan(t).Snapshot()
	if s.Currency != plansdomain.DefaultCurrency || string(s.Features) != "{}" || !s.Active {
		t.Fatalf("unexpected defaults: %+v", s)
	}
}

func TestNewPlan_Invariants(t *testing.T) {
	cases := map[string]plansdomain.NewPlanParams{
		"missing name":     {Slug: "pro", BillingInterval: "monthly"},
		"missing slug":     {Name: "Pro", BillingInterval: "monthly"},
		"invalid interval": {Name: "Pro", Slug: "pro", BillingInterval: "weekly"},
		"features not obj": {Name: "Pro", Slug: "pro", BillingInterval: "monthly", Features: json.RawMessage(`[1]`)},
	}
	for name, params := range cases {
		if _, err := plansdomain.NewPlan(params); errs.ErrorCode(err) != errs.EBADREQUEST {
			t.Errorf("%s: expected EBADREQUEST, got %v", name, err)
		}
	}
}

// The update path is held to the same rules as creation.
func TestPlan_ApplyEnforcesCreationRules(t *testing.T) {
	invalid := map[string]plansdomain.PlanChanges{
		"empty name":       {Name: str("")},
		"invalid interval": {BillingInterval: str("weekly")},
		"empty currency":   {Currency: str("")},
	}
	for name, changes := range invalid {
		plan := validPlan(t)
		before := plan.Snapshot()
		if err := plan.Apply(changes); errs.ErrorCode(err) != errs.EBADREQUEST {
			t.Errorf("%s: expected EBADREQUEST, got %v", name, err)
		}
		if after := plan.Snapshot(); after.Name != before.Name || after.BillingInterval != before.BillingInterval || after.Currency != before.Currency {
			t.Errorf("%s: a rejected change must not modify the plan", name)
		}
	}
}

func TestPlan_ApplyIsAllOrNothing(t *testing.T) {
	plan := validPlan(t)
	err := plan.Apply(plansdomain.PlanChanges{Name: str("Enterprise"), BillingInterval: str("weekly")})
	if err == nil {
		t.Fatal("expected rejection")
	}
	if plan.Snapshot().Name != "Pro" {
		t.Fatal("valid fields must not be applied when another one is invalid")
	}
}

func TestPlan_ApplyAndDeactivate(t *testing.T) {
	plan := validPlan(t)
	price := int64(4990)
	if err := plan.Apply(plansdomain.PlanChanges{Name: str("Enterprise"), PriceCents: &price, BillingInterval: str("yearly")}); err != nil {
		t.Fatal(err)
	}
	s := plan.Snapshot()
	if s.Name != "Enterprise" || s.PriceCents != 4990 || s.BillingInterval != plansdomain.IntervalYearly || s.Slug != "pro" {
		t.Fatalf("unexpected state: %+v", s)
	}
	plan.Deactivate()
	if plan.Snapshot().Active {
		t.Fatal("plan must be inactive")
	}
}

func TestPlan_CheckoutPriceID(t *testing.T) {
	plan := validPlan(t)
	if _, err := plan.CheckoutPriceID(); errs.ErrorCode(err) != errs.EBADREQUEST {
		t.Fatalf("plan without gateway price must not be sold, got %v", err)
	}
	if err := plan.Apply(plansdomain.PlanChanges{GatewayPriceID: str("price_1")}); err != nil {
		t.Fatal(err)
	}
	if id, err := plan.CheckoutPriceID(); err != nil || id != "price_1" {
		t.Fatalf("got %q, %v", id, err)
	}
}

func TestPlan_HasFeature(t *testing.T) {
	plan, err := plansdomain.NewPlan(plansdomain.NewPlanParams{
		Name: "Pro", Slug: "pro", BillingInterval: "monthly",
		Features: json.RawMessage(`{"export":true,"api":false,"seats":5,"none":0,"tier":"gold","off":"false"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"export": true, "api": false, "seats": true, "none": false, "tier": true, "off": false, "missing": false}
	for feature, expected := range want {
		if got := plan.HasFeature(feature); got != expected {
			t.Errorf("HasFeature(%q) = %v, want %v", feature, got, expected)
		}
	}
}

func TestSubscription_Lifecycle(t *testing.T) {
	sub := plansdomain.StartCheckout(1, 2, "stripe", "cus_1", "")
	if sub.Status() != plansdomain.StatusIncomplete || sub.Status().GrantsAccess() {
		t.Fatalf("a checkout in progress grants nothing: %s", sub.Status())
	}
	if _, ok := sub.GatewaySubscriptionID(); ok {
		t.Fatal("no gateway subscription before the checkout completes")
	}

	sub.Activate("sub_1")
	if id, ok := sub.GatewaySubscriptionID(); !ok || id != "sub_1" || !sub.Status().GrantsAccess() {
		t.Fatalf("activation must attach the gateway reference and grant access")
	}

	start, end := time.Now(), time.Now().Add(30*24*time.Hour)
	sub.MarkPastDue()
	if sub.Status().GrantsAccess() {
		t.Fatal("past due must not grant access")
	}
	sub.ConfirmPayment(&start, &end)
	if s := sub.Snapshot(); s.Status != plansdomain.StatusActive || s.CurrentPeriodEnd == nil || !s.CurrentPeriodEnd.Equal(end) {
		t.Fatalf("a paid invoice reactivates and sets the period: %+v", s)
	}

	first := time.Now()
	sub.Cancel(first)
	sub.Cancel(first.Add(time.Hour))
	if s := sub.Snapshot(); s.Status != plansdomain.StatusCanceled || !s.CanceledAt.Equal(first) {
		t.Fatalf("cancel keeps the first cancellation date: %+v", s)
	}
}

func TestSubscription_SyncFromGateway(t *testing.T) {
	sub := plansdomain.StartCheckout(1, 2, "stripe", "cus_1", "")
	sub.Activate("sub_1")

	if err := sub.SyncFromGateway("", true); err != nil {
		t.Fatal(err)
	}
	if s := sub.Snapshot(); s.Status != plansdomain.StatusActive || !s.CancelAtPeriodEnd {
		t.Fatalf("empty status keeps the current one: %+v", s)
	}

	if err := sub.SyncFromGateway(plansdomain.StatusPastDue, false); err != nil || sub.Status() != plansdomain.StatusPastDue {
		t.Fatalf("known status must be applied: %v", err)
	}

	// A gateway word that leaked past the adapter is rejected, never stored.
	if err := sub.SyncFromGateway("unpaid", false); errs.ErrorCode(err) != errs.EINVALID {
		t.Fatalf("unknown status must be rejected, got %v", err)
	}
	if sub.Status() != plansdomain.StatusPastDue {
		t.Fatal("a rejected status must not change the subscription")
	}
}

func TestPaymentEvent_PayloadAndOutcome(t *testing.T) {
	event := plansdomain.NewPaymentEvent("stripe", "evt_1", "checkout_completed", nil)
	if string(event.Payload) != "{}" {
		t.Fatalf("a missing payload is stored as an empty object, got %q", event.Payload)
	}

	event.MarkFailed("boom")
	if event.Processed || event.Error == nil {
		t.Fatal("a failed event stays unprocessed so the retry applies it")
	}
	event.MarkProcessed(time.Now())
	if !event.Processed || event.ProcessedAt == nil || event.Error != nil {
		t.Fatal("a processed event clears the previous failure")
	}
}
