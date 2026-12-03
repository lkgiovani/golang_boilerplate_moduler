package planspersistence

import (
	"database/sql"
	"encoding/json"
	"time"

	"golang_boilerplate_module/internal/modules/plans/plansdomain"
)

func nullTimeToPtr(t sql.NullTime) *time.Time {
	if !t.Valid {
		return nil
	}
	value := t.Time
	return &value
}

func ptrToNullTime(t *time.Time) sql.NullTime {
	if t == nil {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: *t, Valid: true}
}

type planModel struct {
	ID              int64 `gorm:"primaryKey;autoIncrement"`
	Name            string
	Slug            string
	Description     *string
	PriceCents      int64
	Currency        string
	BillingInterval string
	Features        json.RawMessage `gorm:"type:jsonb"`
	Active          bool
	SortOrder       int
	GatewayPriceID  *string
	GatewayName     string
	CreatedAt       time.Time
	UpdatedAt       sql.NullTime
}

func (planModel) TableName() string { return "plans" }

func planToModel(p *plansdomain.Plan) *planModel {
	s := p.Snapshot()
	return &planModel{
		ID: s.ID, Name: s.Name, Slug: s.Slug, Description: s.Description, PriceCents: s.PriceCents,
		Currency: s.Currency, BillingInterval: string(s.BillingInterval), Features: s.Features, Active: s.Active,
		SortOrder: s.SortOrder, GatewayPriceID: s.GatewayPriceID, GatewayName: s.GatewayName,
		CreatedAt: s.CreatedAt, UpdatedAt: ptrToNullTime(s.UpdatedAt),
	}
}

func planToDomain(m *planModel) *plansdomain.Plan {
	return plansdomain.RestorePlan(plansdomain.PlanSnapshot{
		ID: m.ID, Name: m.Name, Slug: m.Slug, Description: m.Description, PriceCents: m.PriceCents,
		Currency: m.Currency, BillingInterval: plansdomain.BillingInterval(m.BillingInterval), Features: m.Features,
		Active: m.Active, SortOrder: m.SortOrder, GatewayPriceID: m.GatewayPriceID, GatewayName: m.GatewayName,
		CreatedAt: m.CreatedAt, UpdatedAt: nullTimeToPtr(m.UpdatedAt),
	})
}

type subscriptionModel struct {
	ID                       int64 `gorm:"primaryKey;autoIncrement"`
	UserID                   int64
	PlanID                   int64
	Status                   string
	GatewaySubscriptionID    *string
	GatewayCustomerID        *string
	GatewayCheckoutSessionID *string
	GatewayName              string
	CurrentPeriodStart       *time.Time
	CurrentPeriodEnd         *time.Time
	CancelAtPeriodEnd        bool
	CanceledAt               *time.Time
	TrialEnd                 *time.Time
	LastEventAt              *time.Time
	CreatedAt                time.Time
	UpdatedAt                sql.NullTime
}

func (subscriptionModel) TableName() string { return "subscriptions" }

func subscriptionToModel(sub *plansdomain.Subscription) *subscriptionModel {
	s := sub.Snapshot()
	return &subscriptionModel{
		ID: s.ID, UserID: s.UserID, PlanID: s.PlanID, Status: string(s.Status),
		GatewaySubscriptionID: s.GatewaySubscriptionID, GatewayCustomerID: s.GatewayCustomerID,
		GatewayCheckoutSessionID: s.CheckoutSessionID,
		GatewayName:              s.GatewayName, CurrentPeriodStart: s.CurrentPeriodStart, CurrentPeriodEnd: s.CurrentPeriodEnd,
		CancelAtPeriodEnd: s.CancelAtPeriodEnd, CanceledAt: s.CanceledAt, TrialEnd: s.TrialEnd,
		LastEventAt: s.LastEventAt, CreatedAt: s.CreatedAt, UpdatedAt: ptrToNullTime(s.UpdatedAt),
	}
}

func subscriptionToDomain(m *subscriptionModel) *plansdomain.Subscription {
	return plansdomain.RestoreSubscription(plansdomain.SubscriptionSnapshot{
		ID: m.ID, UserID: m.UserID, PlanID: m.PlanID, Status: plansdomain.SubscriptionStatus(m.Status),
		GatewaySubscriptionID: m.GatewaySubscriptionID, GatewayCustomerID: m.GatewayCustomerID,
		CheckoutSessionID: m.GatewayCheckoutSessionID,
		GatewayName:       m.GatewayName, CurrentPeriodStart: m.CurrentPeriodStart, CurrentPeriodEnd: m.CurrentPeriodEnd,
		CancelAtPeriodEnd: m.CancelAtPeriodEnd, CanceledAt: m.CanceledAt, TrialEnd: m.TrialEnd,
		LastEventAt: m.LastEventAt, CreatedAt: m.CreatedAt, UpdatedAt: nullTimeToPtr(m.UpdatedAt),
	})
}

type paymentEventModel struct {
	ID             int64 `gorm:"primaryKey;autoIncrement"`
	GatewayEventID string
	GatewayName    string
	EventType      string
	SubscriptionID *int64
	UserID         *int64
	Payload        json.RawMessage `gorm:"type:jsonb"`
	Processed      bool
	ProcessedAt    *time.Time
	Error          *string
	CreatedAt      time.Time
}

func (paymentEventModel) TableName() string { return "payment_events" }

func paymentEventToModel(e *plansdomain.PaymentEvent) *paymentEventModel {
	return &paymentEventModel{
		ID: e.ID, GatewayEventID: e.GatewayEventID, GatewayName: e.GatewayName, EventType: e.EventType,
		SubscriptionID: e.SubscriptionID, UserID: e.UserID, Payload: e.Payload, Processed: e.Processed,
		ProcessedAt: e.ProcessedAt, Error: e.Error, CreatedAt: e.CreatedAt,
	}
}

func paymentEventToDomain(m *paymentEventModel) *plansdomain.PaymentEvent {
	return &plansdomain.PaymentEvent{
		ID: m.ID, GatewayEventID: m.GatewayEventID, GatewayName: m.GatewayName, EventType: m.EventType,
		SubscriptionID: m.SubscriptionID, UserID: m.UserID, Payload: m.Payload, Processed: m.Processed,
		ProcessedAt: m.ProcessedAt, Error: m.Error, CreatedAt: m.CreatedAt,
	}
}

type billingCustomerModel struct {
	ID                int64 `gorm:"primaryKey;autoIncrement"`
	UserID            int64
	GatewayName       string
	GatewayCustomerID string
	CreatedAt         time.Time
}

func (billingCustomerModel) TableName() string { return "billing_customers" }

func statusStrings(statuses []plansdomain.SubscriptionStatus) []string {
	out := make([]string, len(statuses))
	for i, s := range statuses {
		out[i] = string(s)
	}
	return out
}
