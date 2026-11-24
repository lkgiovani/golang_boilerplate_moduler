package plansusecases

import (
	"encoding/json"
	"time"

	"golang_boilerplate_module/internal/modules/plans/plansdomain"
	"golang_boilerplate_module/internal/shared/domain/errs"
)

// PlanOutput is the response model of a plan.
type PlanOutput struct {
	ID              int64
	Name            string
	Slug            string
	Description     *string
	PriceCents      int64
	Currency        string
	BillingInterval string
	Features        json.RawMessage
	Active          bool
	SortOrder       int
	GatewayPriceID  *string
	GatewayName     string
	CreatedAt       time.Time
	UpdatedAt       *time.Time
}

func toPlanOutput(p *plansdomain.Plan) PlanOutput {
	s := p.Snapshot()
	return PlanOutput{
		ID: s.ID, Name: s.Name, Slug: s.Slug, Description: s.Description, PriceCents: s.PriceCents,
		Currency: s.Currency, BillingInterval: string(s.BillingInterval), Features: s.Features,
		Active: s.Active, SortOrder: s.SortOrder, GatewayPriceID: s.GatewayPriceID, GatewayName: s.GatewayName,
		CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt,
	}
}

// SubscriptionOutput is the response model of a subscription with its plan.
type SubscriptionOutput struct {
	ID                    int64
	UserID                int64
	PlanID                int64
	Status                string
	GatewaySubscriptionID *string
	GatewayCustomerID     *string
	GatewayName           string
	CurrentPeriodStart    *time.Time
	CurrentPeriodEnd      *time.Time
	CancelAtPeriodEnd     bool
	CanceledAt            *time.Time
	TrialEnd              *time.Time
	CreatedAt             time.Time
	UpdatedAt             *time.Time
	Plan                  *PlanOutput
}

func toSubscriptionOutput(sub *plansdomain.Subscription, plan *plansdomain.Plan) SubscriptionOutput {
	s := sub.Snapshot()
	out := SubscriptionOutput{
		ID: s.ID, UserID: s.UserID, PlanID: s.PlanID, Status: string(s.Status),
		GatewaySubscriptionID: s.GatewaySubscriptionID, GatewayCustomerID: s.GatewayCustomerID,
		GatewayName: s.GatewayName, CurrentPeriodStart: s.CurrentPeriodStart, CurrentPeriodEnd: s.CurrentPeriodEnd,
		CancelAtPeriodEnd: s.CancelAtPeriodEnd, CanceledAt: s.CanceledAt, TrialEnd: s.TrialEnd,
		CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt,
	}
	if plan != nil {
		planOut := toPlanOutput(plan)
		out.Plan = &planOut
	}
	return out
}

// failed attaches the underlying cause to a reportable domain error so the
// boundary that logs it can show why it happened.
func failed(domainErr *errs.Error, cause error) *errs.Error {
	domainErr.Cause = cause
	return domainErr
}
