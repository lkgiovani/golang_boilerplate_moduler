package plansusecases_test

import (
	"context"
	"testing"
	"time"

	"golang_boilerplate_module/internal/modules/plans/application/plansusecases"
	"golang_boilerplate_module/internal/modules/plans/plansdomain"
	"golang_boilerplate_module/internal/modules/users/userscontract"
	"golang_boilerplate_module/internal/shared/domain/errs"
	"golang_boilerplate_module/internal/shared/domain/providers/providerstest"
)

var allowReturns = plansusecases.ReturnURLPolicy{AllowedOrigins: []string{"https://app.example.com"}}

const okURL = "https://app.example.com/back"

func sellablePlan(t *testing.T) *plansdomain.Plan {
	t.Helper()
	price := "price_1"
	plan, err := plansdomain.NewPlan(plansdomain.NewPlanParams{Name: "Pro", Slug: "pro", BillingInterval: "monthly", GatewayPriceID: &price, GatewayName: "stripe"})
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func TestSubscribe_CreatesCustomerOnceAndReusesIt(t *testing.T) {
	subs, customers, gateway := &fakeSubscriptions{}, &fakeCustomers{}, newGateway()
	accounts := fakeAccounts{account: userscontract.Account{ID: 7, Name: "Ana", Email: "ana@example.com"}}
	uc := plansusecases.NewSubscribeUseCase(&fakePlans{plan: sellablePlan(t)}, subs, customers, accounts, gateway, allowReturns, providerstest.InlineTx{})
	input := plansusecases.SubscribeInput{UserID: 7, PlanSlug: "pro", SuccessURL: "https://app.example.com/ok", CancelURL: "https://app.example.com/cancel"}

	out, err := uc.Execute(context.Background(), input)
	if err != nil {
		t.Fatalf("first checkout: %v", err)
	}
	if out.SessionID == "" || !gateway.CreateCustomerCalled {
		t.Fatal("first checkout must create the gateway customer and a session")
	}
	if gateway.LastCustomerInput.Email != "ana@example.com" || gateway.LastCustomerInput.Name != "Ana" {
		t.Fatalf("customer must be created from the account: %+v", gateway.LastCustomerInput)
	}
	if len(customers.rows) != 1 || customers.rows[0].GatewayName != "stripe" {
		t.Fatalf("customer must be stored per gateway: %+v", customers.rows)
	}
	if len(subs.rows) != 1 || subs.rows[0].Status() != plansdomain.StatusIncomplete {
		t.Fatal("a pending subscription must be recorded")
	}

	gateway.CreateCustomerCalled = false
	if _, err := uc.Execute(context.Background(), input); err != nil {
		t.Fatalf("second checkout: %v", err)
	}
	if gateway.CreateCustomerCalled {
		t.Fatal("second checkout must reuse the stored customer")
	}
	if gateway.LastCheckoutInput.CustomerID != customers.rows[0].GatewayCustomerID {
		t.Fatal("checkout must use the stored customer")
	}
}

func TestSubscribe_RejectsUserAlreadyEntitled(t *testing.T) {
	subs := &fakeSubscriptions{}
	active := plansdomain.StartCheckout(7, 1, "stripe", "cus_1", "")
	active.Activate("sub_1")
	subs.seed(active)

	gateway := newGateway()
	uc := plansusecases.NewSubscribeUseCase(&fakePlans{plan: sellablePlan(t)}, subs, &fakeCustomers{}, fakeAccounts{}, gateway, allowReturns, providerstest.InlineTx{})
	_, err := uc.Execute(context.Background(), plansusecases.SubscribeInput{UserID: 7, PlanSlug: "pro", SuccessURL: okURL, CancelURL: okURL})

	if errs.ErrorCode(err) != errs.EBADREQUEST || gateway.CreateCheckoutCalled {
		t.Fatalf("an entitled user must not start another checkout, got %v", err)
	}
}

func TestSubscribe_PlanWithoutGatewayPrice(t *testing.T) {
	plan, _ := plansdomain.NewPlan(plansdomain.NewPlanParams{Name: "Free", Slug: "free", BillingInterval: "monthly"})
	gateway := newGateway()
	uc := plansusecases.NewSubscribeUseCase(&fakePlans{plan: plan}, &fakeSubscriptions{}, &fakeCustomers{}, fakeAccounts{}, gateway, allowReturns, providerstest.InlineTx{})

	_, err := uc.Execute(context.Background(), plansusecases.SubscribeInput{UserID: 7, PlanSlug: "free", SuccessURL: okURL, CancelURL: okURL})
	if errs.ErrorCode(err) != errs.EBADREQUEST || gateway.CreateCustomerCalled {
		t.Fatalf("a plan without price cannot be sold, got %v", err)
	}
}

func TestSubscribe_RejectsReturnURLOutsideAllowlist(t *testing.T) {
	gateway := newGateway()
	uc := plansusecases.NewSubscribeUseCase(&fakePlans{plan: sellablePlan(t)}, &fakeSubscriptions{}, &fakeCustomers{}, fakeAccounts{}, gateway, allowReturns, providerstest.InlineTx{})

	for _, bad := range []string{"https://evil.example.com/phish", "javascript:alert(1)", "/relative", "https://app.example.com.evil.io/x", "https://user@app.example.com/x"} {
		_, err := uc.Execute(context.Background(), plansusecases.SubscribeInput{UserID: 7, PlanSlug: "pro", SuccessURL: bad, CancelURL: okURL})
		if errs.ErrorCode(err) != errs.EBADREQUEST {
			t.Errorf("success_url %q must be rejected, got %v", bad, err)
		}
		_, err = uc.Execute(context.Background(), plansusecases.SubscribeInput{UserID: 7, PlanSlug: "pro", SuccessURL: okURL, CancelURL: bad})
		if errs.ErrorCode(err) != errs.EBADREQUEST {
			t.Errorf("cancel_url %q must be rejected, got %v", bad, err)
		}
	}
	if gateway.CreateCheckoutCalled {
		t.Fatal("no checkout may be created with a foreign return URL")
	}
}

func TestSubscribe_RejectsInactivePlan(t *testing.T) {
	plan := sellablePlan(t)
	plan.Deactivate()
	gateway := newGateway()
	uc := plansusecases.NewSubscribeUseCase(&fakePlans{plan: plan}, &fakeSubscriptions{}, &fakeCustomers{}, fakeAccounts{}, gateway, allowReturns, providerstest.InlineTx{})

	_, err := uc.Execute(context.Background(), plansusecases.SubscribeInput{UserID: 7, PlanSlug: "pro", SuccessURL: okURL, CancelURL: okURL})
	if !errs.IsNotFound(err) || gateway.CreateCheckoutCalled {
		t.Fatalf("a plan off the catalog cannot be sold, got %v", err)
	}
}

func TestSubscribe_OneCheckoutAtATime(t *testing.T) {
	subs := &fakeSubscriptions{createdAt: time.Now()}
	accounts := fakeAccounts{account: userscontract.Account{ID: 7, Name: "Ana", Email: "ana@example.com"}}
	uc := plansusecases.NewSubscribeUseCase(&fakePlans{plan: sellablePlan(t)}, subs, &fakeCustomers{}, accounts, newGateway(), allowReturns, providerstest.InlineTx{})
	input := plansusecases.SubscribeInput{UserID: 7, PlanSlug: "pro", SuccessURL: okURL, CancelURL: okURL}

	if _, err := uc.Execute(context.Background(), input); err != nil {
		t.Fatal(err)
	}
	if _, err := uc.Execute(context.Background(), input); errs.ErrorCode(err) != errs.ECONFLICT {
		t.Fatalf("a second checkout while one is pending must be refused, got %v", err)
	}

	// Past the session lifetime the pending checkout is abandoned.
	stale := subs.rows[0].Snapshot()
	stale.CreatedAt = time.Now().Add(-plansdomain.CheckoutLifetime - time.Minute)
	subs.rows[0] = plansdomain.RestoreSubscription(stale)
	if _, err := uc.Execute(context.Background(), input); err != nil {
		t.Fatalf("a stale checkout must not block a new one: %v", err)
	}
	if subs.rows[0].Status() != plansdomain.StatusExpired {
		t.Fatalf("the stale checkout must be expired, got %q", subs.rows[0].Status())
	}
}

func TestGetPlan_HidesInactivePlan(t *testing.T) {
	plan := sellablePlan(t)
	plan.Deactivate()
	uc := plansusecases.NewGetPlanUseCase(&fakePlans{plan: plan})
	if _, err := uc.Execute(context.Background(), plansusecases.GetPlanInput{Slug: "pro"}); !errs.IsNotFound(err) {
		t.Fatalf("an inactive plan must not be served publicly, got %v", err)
	}
}
