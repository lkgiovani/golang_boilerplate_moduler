package mock

import (
	"context"
	"fmt"

	"golang_boilerplate_module/internal/modules/plans/plansdomain/plansprovider"
)

// Gateway is a programmable in-memory PaymentGateway for unit and integration tests.
// Tests assert on the Called/LastInput fields and preload the *Return fields when they
// need to script specific gateway responses.
type Gateway struct {
	// Existing methods (ported from internal/test/integration/mock_payment_gateway_test.go)
	CreateCustomerCalled     bool
	CreateCheckoutCalled     bool
	CancelSubscriptionCalled bool
	CancelSubscriptionErr    error
	LastCustomerInput        *plansprovider.CreateCustomerInput
	LastCheckoutInput        *plansprovider.CreateCheckoutInput
	LastCancelSubID          string
	// NextCheckoutSessionID overrides the session id of the next checkout.
	NextCheckoutSessionID string

	// ParseEvent
	ParseEventCalled bool
	ParseEventReturn *plansprovider.PaymentEvent
	ParseEventErr    error

	// GetSubscriptionStatus
	GetSubscriptionStatusCalled bool
	GetSubscriptionStatusReturn *plansprovider.SubscriptionStatusSnapshot
	GetSubscriptionStatusErr    error

	// UpdatePaymentMethod
	UpdatePaymentMethodCalled    bool
	UpdatePaymentMethodLastInput *plansprovider.UpdatePaymentMethodInput
	UpdatePaymentMethodErr       error

	// RefundPayment
	RefundPaymentCalled    bool
	RefundPaymentLastInput *plansprovider.RefundInput
	RefundPaymentReturn    *plansprovider.RefundResult
	RefundPaymentErr       error

	// CreateBillingPortalSession
	CreateBillingPortalCalled    bool
	CreateBillingPortalLastInput *plansprovider.CreatePortalInput
	CreateBillingPortalReturn    *plansprovider.PortalResult
	CreateBillingPortalErr       error

	// Signature header (overridable)
	SignatureHeaderValue string

	// NameValue is what Name() reports; tests set it to the configured gateway.
	NameValue string
}

// DefaultName is reported by Name() unless NameValue is set.
const DefaultName = "mock"

// New returns a Gateway satisfying plansprovider.PaymentGateway and WebhookParser.
func New() *Gateway {
	return &Gateway{SignatureHeaderValue: "Mock-Signature", NameValue: DefaultName}
}

// Name identifies the gateway.
func (m *Gateway) Name() string {
	if m.NameValue == "" {
		return DefaultName
	}
	return m.NameValue
}

func (m *Gateway) CreateCustomer(_ context.Context, input plansprovider.CreateCustomerInput) (string, error) {
	m.CreateCustomerCalled = true
	m.LastCustomerInput = &input
	return "cus_mock_" + input.Email, nil
}

func (m *Gateway) CreateCheckoutSession(_ context.Context, input plansprovider.CreateCheckoutInput) (*plansprovider.CheckoutResult, error) {
	m.CreateCheckoutCalled = true
	m.LastCheckoutInput = &input
	sessionID := "cs_mock_session_123"
	if m.NextCheckoutSessionID != "" {
		sessionID, m.NextCheckoutSessionID = m.NextCheckoutSessionID, ""
	}
	return &plansprovider.CheckoutResult{
		SessionID:  sessionID,
		SessionURL: "https://checkout.stripe.com/mock/session",
	}, nil
}

func (m *Gateway) CancelSubscription(_ context.Context, subscriptionID string) error {
	m.CancelSubscriptionCalled = true
	m.LastCancelSubID = subscriptionID
	return m.CancelSubscriptionErr
}

func (m *Gateway) ParseEvent(payload []byte, signature string) (*plansprovider.PaymentEvent, error) {
	m.ParseEventCalled = true
	if m.ParseEventErr != nil {
		return nil, m.ParseEventErr
	}
	if m.ParseEventReturn != nil {
		return m.ParseEventReturn, nil
	}
	return nil, fmt.Errorf("mock: ParseEvent not stubbed")
}

func (m *Gateway) GetSubscriptionStatus(_ context.Context, _ string) (*plansprovider.SubscriptionStatusSnapshot, error) {
	m.GetSubscriptionStatusCalled = true
	if m.GetSubscriptionStatusErr != nil {
		return nil, m.GetSubscriptionStatusErr
	}
	return m.GetSubscriptionStatusReturn, nil
}

func (m *Gateway) UpdatePaymentMethod(_ context.Context, input plansprovider.UpdatePaymentMethodInput) error {
	m.UpdatePaymentMethodCalled = true
	m.UpdatePaymentMethodLastInput = &input
	return m.UpdatePaymentMethodErr
}

func (m *Gateway) RefundPayment(_ context.Context, input plansprovider.RefundInput) (*plansprovider.RefundResult, error) {
	m.RefundPaymentCalled = true
	m.RefundPaymentLastInput = &input
	if m.RefundPaymentErr != nil {
		return nil, m.RefundPaymentErr
	}
	if m.RefundPaymentReturn != nil {
		return m.RefundPaymentReturn, nil
	}
	return &plansprovider.RefundResult{RefundID: "re_mock_123", Status: "succeeded"}, nil
}

func (m *Gateway) CreateBillingPortalSession(_ context.Context, input plansprovider.CreatePortalInput) (*plansprovider.PortalResult, error) {
	m.CreateBillingPortalCalled = true
	m.CreateBillingPortalLastInput = &input
	if m.CreateBillingPortalErr != nil {
		return nil, m.CreateBillingPortalErr
	}
	if m.CreateBillingPortalReturn != nil {
		return m.CreateBillingPortalReturn, nil
	}
	return &plansprovider.PortalResult{URL: "https://billing.stripe.com/mock/portal"}, nil
}

func (m *Gateway) SignatureHeader() string {
	if m.SignatureHeaderValue == "" {
		return "Mock-Signature"
	}
	return m.SignatureHeaderValue
}

// Compile-time check: Gateway satisfies both ports.
var (
	_ plansprovider.PaymentGateway = (*Gateway)(nil)
	_ plansprovider.WebhookParser  = (*Gateway)(nil)
)
