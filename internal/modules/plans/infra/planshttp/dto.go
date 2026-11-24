package planshttp

import (
	"encoding/json"
	"time"

	"golang_boilerplate_module/internal/modules/plans/application/plansusecases"
	"golang_boilerplate_module/internal/modules/plans/plansdomain"
)

// Request bodies.

type createPlanRequest struct {
	Name            string          `json:"name"`
	Slug            string          `json:"slug"`
	Description     *string         `json:"description,omitempty"`
	PriceCents      int64           `json:"price_cents"`
	Currency        string          `json:"currency"`
	BillingInterval string          `json:"billing_interval"`
	Features        json.RawMessage `json:"features,omitempty"`
	SortOrder       int             `json:"sort_order"`
	GatewayPriceID  *string         `json:"gateway_price_id,omitempty"`
}

type updatePlanRequest struct {
	Name            *string          `json:"name,omitempty"`
	Description     *string          `json:"description,omitempty"`
	PriceCents      *int64           `json:"price_cents,omitempty"`
	Currency        *string          `json:"currency,omitempty"`
	BillingInterval *string          `json:"billing_interval,omitempty"`
	Features        *json.RawMessage `json:"features,omitempty"`
	Active          *bool            `json:"active,omitempty"`
	SortOrder       *int             `json:"sort_order,omitempty"`
	GatewayPriceID  *string          `json:"gateway_price_id,omitempty"`
}

func (r updatePlanRequest) changes() plansdomain.PlanChanges {
	return plansdomain.PlanChanges{
		Name: r.Name, Description: r.Description, PriceCents: r.PriceCents, Currency: r.Currency,
		BillingInterval: r.BillingInterval, Features: r.Features, Active: r.Active, SortOrder: r.SortOrder,
		GatewayPriceID: r.GatewayPriceID,
	}
}

type subscribeRequest struct {
	PlanSlug   string `json:"plan_slug"`
	SuccessURL string `json:"success_url"`
	CancelURL  string `json:"cancel_url"`
}

type updatePaymentMethodRequest struct {
	PaymentMethodID string `json:"payment_method_id"`
}

type refundPaymentRequest struct {
	ChargeID    string `json:"charge_id"`
	AmountCents *int64 `json:"amount_cents,omitempty"`
	Reason      string `json:"reason,omitempty"`
}

type createBillingPortalRequest struct {
	ReturnURL string `json:"return_url"`
}

// Response bodies.

type planResponse struct {
	ID              int64           `json:"id"`
	Name            string          `json:"name"`
	Slug            string          `json:"slug"`
	Description     *string         `json:"description,omitempty"`
	PriceCents      int64           `json:"price_cents"`
	Currency        string          `json:"currency"`
	BillingInterval string          `json:"billing_interval"`
	Features        json.RawMessage `json:"features"`
	Active          bool            `json:"active"`
	SortOrder       int             `json:"sort_order"`
	GatewayPriceID  *string         `json:"gateway_price_id,omitempty"`
	GatewayName     string          `json:"gateway_name"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       *time.Time      `json:"updated_at,omitempty"`
}

func toPlanResponse(p plansusecases.PlanOutput) planResponse {
	return planResponse{
		ID: p.ID, Name: p.Name, Slug: p.Slug, Description: p.Description, PriceCents: p.PriceCents,
		Currency: p.Currency, BillingInterval: p.BillingInterval, Features: p.Features, Active: p.Active,
		SortOrder: p.SortOrder, GatewayPriceID: p.GatewayPriceID, GatewayName: p.GatewayName,
		CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
}

type subscriptionResponse struct {
	ID                    int64         `json:"id"`
	UserID                int64         `json:"user_id"`
	PlanID                int64         `json:"plan_id"`
	Status                string        `json:"status"`
	GatewaySubscriptionID *string       `json:"gateway_subscription_id,omitempty"`
	GatewayCustomerID     *string       `json:"gateway_customer_id,omitempty"`
	GatewayName           string        `json:"gateway_name"`
	CurrentPeriodStart    *time.Time    `json:"current_period_start,omitempty"`
	CurrentPeriodEnd      *time.Time    `json:"current_period_end,omitempty"`
	CancelAtPeriodEnd     bool          `json:"cancel_at_period_end"`
	CanceledAt            *time.Time    `json:"canceled_at,omitempty"`
	TrialEnd              *time.Time    `json:"trial_end,omitempty"`
	CreatedAt             time.Time     `json:"created_at"`
	UpdatedAt             *time.Time    `json:"updated_at,omitempty"`
	Plan                  *planResponse `json:"plan,omitempty"`
}

func toSubscriptionResponse(s plansusecases.SubscriptionOutput) subscriptionResponse {
	out := subscriptionResponse{
		ID: s.ID, UserID: s.UserID, PlanID: s.PlanID, Status: s.Status,
		GatewaySubscriptionID: s.GatewaySubscriptionID, GatewayCustomerID: s.GatewayCustomerID,
		GatewayName: s.GatewayName, CurrentPeriodStart: s.CurrentPeriodStart, CurrentPeriodEnd: s.CurrentPeriodEnd,
		CancelAtPeriodEnd: s.CancelAtPeriodEnd, CanceledAt: s.CanceledAt, TrialEnd: s.TrialEnd,
		CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt,
	}
	if s.Plan != nil {
		plan := toPlanResponse(*s.Plan)
		out.Plan = &plan
	}
	return out
}

type checkoutResponse struct {
	SessionID  string `json:"session_id"`
	SessionURL string `json:"session_url"`
}

type subscriptionStatusResponse struct {
	Status             string     `json:"status"`
	CurrentPeriodStart *time.Time `json:"current_period_start,omitempty"`
	CurrentPeriodEnd   *time.Time `json:"current_period_end,omitempty"`
	CancelAtPeriodEnd  bool       `json:"cancel_at_period_end"`
}

type refundResponse struct {
	RefundID string `json:"refund_id"`
	Status   string `json:"status"`
}

type portalResponse struct {
	URL string `json:"url"`
}
