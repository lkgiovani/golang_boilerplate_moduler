package plansusecases_test

import (
	"context"
	"testing"

	"golang_boilerplate_module/internal/modules/plans/application/plansusecases"
	"golang_boilerplate_module/internal/modules/plans/plansdomain"
	"golang_boilerplate_module/internal/modules/users/userscontract"
	"golang_boilerplate_module/internal/shared/domain/errs"
)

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
	uc := plansusecases.NewSubscribeUseCase(&fakePlans{plan: sellablePlan(t)}, subs, customers, accounts, gateway)
	input := plansusecases.SubscribeInput{UserID: 7, PlanSlug: "pro", SuccessURL: "s", CancelURL: "c"}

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
	uc := plansusecases.NewSubscribeUseCase(&fakePlans{plan: sellablePlan(t)}, subs, &fakeCustomers{}, fakeAccounts{}, gateway)
	_, err := uc.Execute(context.Background(), plansusecases.SubscribeInput{UserID: 7, PlanSlug: "pro"})

	if errs.ErrorCode(err) != errs.EBADREQUEST || gateway.CreateCheckoutCalled {
		t.Fatalf("an entitled user must not start another checkout, got %v", err)
	}
}

func TestSubscribe_PlanWithoutGatewayPrice(t *testing.T) {
	plan, _ := plansdomain.NewPlan(plansdomain.NewPlanParams{Name: "Free", Slug: "free", BillingInterval: "monthly"})
	gateway := newGateway()
	uc := plansusecases.NewSubscribeUseCase(&fakePlans{plan: plan}, &fakeSubscriptions{}, &fakeCustomers{}, fakeAccounts{}, gateway)

	_, err := uc.Execute(context.Background(), plansusecases.SubscribeInput{UserID: 7, PlanSlug: "free"})
	if errs.ErrorCode(err) != errs.EBADREQUEST || gateway.CreateCustomerCalled {
		t.Fatalf("a plan without price cannot be sold, got %v", err)
	}
}
