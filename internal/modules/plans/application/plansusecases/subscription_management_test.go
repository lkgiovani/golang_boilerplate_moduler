package plansusecases_test

import (
	"context"
	"errors"
	"testing"

	"golang_boilerplate_module/internal/modules/plans/application/plansusecases"
	"golang_boilerplate_module/internal/modules/plans/plansdomain"
	"golang_boilerplate_module/internal/modules/plans/plansdomain/plansprovider"
	"golang_boilerplate_module/internal/shared/domain/errs"
	"golang_boilerplate_module/internal/shared/domain/providers/providerstest"
)

// If the gateway refuses the cancellation, the card keeps being charged: the
// subscription must not look canceled locally.
func TestCancelSubscription_GatewayFailureChangesNothing(t *testing.T) {
	subs := &fakeSubscriptions{}
	activeSubscription(subs)
	gateway := newGateway()
	gateway.CancelSubscriptionErr = errors.New("gateway down")

	uc := plansusecases.NewCancelSubscriptionUseCase(subs, gateway, providerstest.InlineTx{})
	_, err := uc.Execute(context.Background(), plansusecases.CancelSubscriptionInput{UserID: 7})
	if errs.ErrorCode(err) != errs.EUNAVAILABLE {
		t.Fatalf("expected EUNAVAILABLE, got %v", err)
	}
	if subs.rows[0].Status() != plansdomain.StatusActive {
		t.Fatalf("subscription changed locally despite the gateway failure: %q", subs.rows[0].Status())
	}

	gateway.CancelSubscriptionErr = nil
	if _, err := uc.Execute(context.Background(), plansusecases.CancelSubscriptionInput{UserID: 7}); err != nil {
		t.Fatal(err)
	}
	if subs.rows[0].Status() != plansdomain.StatusCanceled || subs.locks == 0 {
		t.Fatal("a successful cancellation must be saved under a row lock")
	}
}

func TestRefundPayment_BindsChargeToSubscriptionCustomer(t *testing.T) {
	subs := &fakeSubscriptions{}
	activeSubscription(subs)
	gateway := newGateway()
	uc := plansusecases.NewRefundPaymentUseCase(subs, gateway)

	if _, err := uc.Execute(context.Background(), plansusecases.RefundPaymentInput{SubscriptionID: 1}); errs.ErrorCode(err) != errs.EBADREQUEST {
		t.Fatalf("missing charge id, got %v", err)
	}

	if _, err := uc.Execute(context.Background(), plansusecases.RefundPaymentInput{SubscriptionID: 1, ChargeID: "ch_1"}); err != nil {
		t.Fatal(err)
	}
	in := gateway.RefundPaymentLastInput
	if in.CustomerID != "cus_1" {
		t.Errorf("refund must be bound to the subscription customer, got %q", in.CustomerID)
	}
	if in.IdempotencyKey == "" {
		t.Error("refund must carry an idempotency key")
	}

	gateway.RefundPaymentErr = plansprovider.ErrChargeNotOwned
	if _, err := uc.Execute(context.Background(), plansusecases.RefundPaymentInput{SubscriptionID: 1, ChargeID: "ch_other"}); errs.ErrorCode(err) != errs.EFORBIDDEN {
		t.Fatalf("a charge of another customer must be refused with 403, got %v", err)
	}
}

func TestBillingPortal_RejectsForeignReturnURL(t *testing.T) {
	subs := &fakeSubscriptions{}
	activeSubscription(subs)
	gateway := newGateway()
	uc := plansusecases.NewCreateBillingPortalUseCase(subs, gateway, allowReturns)

	if _, err := uc.Execute(context.Background(), plansusecases.CreateBillingPortalInput{UserID: 7, ReturnURL: "https://evil.example.com"}); errs.ErrorCode(err) != errs.EBADREQUEST {
		t.Fatalf("foreign return URL, got %v", err)
	}
	if _, err := uc.Execute(context.Background(), plansusecases.CreateBillingPortalInput{UserID: 7, ReturnURL: okURL}); err != nil {
		t.Fatal(err)
	}
}
