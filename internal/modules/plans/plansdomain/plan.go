package plansdomain

import (
	"encoding/json"
	"time"
)

// BillingInterval is how often a plan is charged.
type BillingInterval string

const (
	IntervalMonthly  BillingInterval = "monthly"
	IntervalYearly   BillingInterval = "yearly"
	IntervalLifetime BillingInterval = "lifetime"
)

// ParseBillingInterval validates a raw interval.
func ParseBillingInterval(raw string) (BillingInterval, error) {
	switch BillingInterval(raw) {
	case IntervalMonthly, IntervalYearly, IntervalLifetime:
		return BillingInterval(raw), nil
	}
	return "", InvalidBillingInterval()
}

// DefaultCurrency is used when a plan is created without one.
const DefaultCurrency = "BRL"

// Plan is a subscription plan offered to users.
type Plan struct {
	id              int64
	name            string
	slug            string
	description     *string
	priceCents      int64
	currency        string
	billingInterval BillingInterval
	features        json.RawMessage
	active          bool
	sortOrder       int
	gatewayPriceID  *string
	gatewayName     string
	createdAt       time.Time
	updatedAt       *time.Time
}

// PlanSnapshot is the persisted state of a Plan.
type PlanSnapshot struct {
	ID              int64
	Name            string
	Slug            string
	Description     *string
	PriceCents      int64
	Currency        string
	BillingInterval BillingInterval
	Features        json.RawMessage
	Active          bool
	SortOrder       int
	GatewayPriceID  *string
	GatewayName     string
	CreatedAt       time.Time
	UpdatedAt       *time.Time
}

// NewPlanParams is the data needed to create a plan.
type NewPlanParams struct {
	Name            string
	Slug            string
	Description     *string
	PriceCents      int64
	Currency        string
	BillingInterval string
	Features        json.RawMessage
	SortOrder       int
	GatewayPriceID  *string
	GatewayName     string
}

// NewPlan validates the data and creates an active plan.
func NewPlan(p NewPlanParams) (*Plan, error) {
	if p.Name == "" {
		return nil, MissingPlanName()
	}
	if p.Slug == "" {
		return nil, MissingPlanSlug()
	}
	interval, err := ParseBillingInterval(p.BillingInterval)
	if err != nil {
		return nil, err
	}
	features, err := normalizeFeatures(p.Features)
	if err != nil {
		return nil, err
	}
	currency := p.Currency
	if currency == "" {
		currency = DefaultCurrency
	}
	return &Plan{
		name:            p.Name,
		slug:            p.Slug,
		description:     p.Description,
		priceCents:      p.PriceCents,
		currency:        currency,
		billingInterval: interval,
		features:        features,
		active:          true,
		sortOrder:       p.SortOrder,
		gatewayPriceID:  p.GatewayPriceID,
		gatewayName:     p.GatewayName,
	}, nil
}

// RestorePlan rebuilds a plan from storage. For repositories only.
func RestorePlan(s PlanSnapshot) *Plan {
	return &Plan{
		id: s.ID, name: s.Name, slug: s.Slug, description: s.Description, priceCents: s.PriceCents,
		currency: s.Currency, billingInterval: s.BillingInterval, features: s.Features, active: s.Active,
		sortOrder: s.SortOrder, gatewayPriceID: s.GatewayPriceID, gatewayName: s.GatewayName,
		createdAt: s.CreatedAt, updatedAt: s.UpdatedAt,
	}
}

// Snapshot exposes the state to be persisted or presented.
func (p *Plan) Snapshot() PlanSnapshot {
	return PlanSnapshot{
		ID: p.id, Name: p.name, Slug: p.slug, Description: p.description, PriceCents: p.priceCents,
		Currency: p.currency, BillingInterval: p.billingInterval, Features: p.features, Active: p.active,
		SortOrder: p.sortOrder, GatewayPriceID: p.gatewayPriceID, GatewayName: p.gatewayName,
		CreatedAt: p.createdAt, UpdatedAt: p.updatedAt,
	}
}

func (p *Plan) ID() int64    { return p.id }
func (p *Plan) Slug() string { return p.slug }

// PlanChanges is a partial update: nil fields are left untouched.
type PlanChanges struct {
	Name            *string
	Description     *string
	PriceCents      *int64
	Currency        *string
	BillingInterval *string
	Features        *json.RawMessage
	Active          *bool
	SortOrder       *int
	GatewayPriceID  *string
}

// Apply changes the plan under the same rules that govern its creation.
// Nothing is modified when any of the changes is invalid.
func (p *Plan) Apply(c PlanChanges) error {
	next := *p

	if c.Name != nil {
		if *c.Name == "" {
			return MissingPlanName()
		}
		next.name = *c.Name
	}
	if c.BillingInterval != nil {
		interval, err := ParseBillingInterval(*c.BillingInterval)
		if err != nil {
			return err
		}
		next.billingInterval = interval
	}
	if c.Features != nil {
		features, err := normalizeFeatures(*c.Features)
		if err != nil {
			return err
		}
		next.features = features
	}
	if c.Currency != nil {
		if *c.Currency == "" {
			return InvalidPlanCurrency()
		}
		next.currency = *c.Currency
	}
	if c.Description != nil {
		next.description = c.Description
	}
	if c.PriceCents != nil {
		next.priceCents = *c.PriceCents
	}
	if c.Active != nil {
		next.active = *c.Active
	}
	if c.SortOrder != nil {
		next.sortOrder = *c.SortOrder
	}
	if c.GatewayPriceID != nil {
		next.gatewayPriceID = c.GatewayPriceID
	}

	*p = next
	return nil
}

// Active reports whether the plan is on the catalog.
func (p *Plan) Active() bool { return p.active }

// EnsureAvailable rejects plans taken off the catalog: they can no longer
// be viewed publicly nor subscribed to.
func (p *Plan) EnsureAvailable() error {
	if !p.active {
		return PlanNotFound()
	}
	return nil
}

// Deactivate takes the plan off the catalog (soft delete).
func (p *Plan) Deactivate() {
	p.active = false
}

// CheckoutPriceID returns the gateway price a checkout must use.
func (p *Plan) CheckoutPriceID() (string, error) {
	if p.gatewayPriceID == nil || *p.gatewayPriceID == "" {
		return "", MissingGatewayPrice()
	}
	return *p.gatewayPriceID, nil
}

// HasFeature reports whether the plan grants the given feature: the key
// must exist in the features object with a truthy value.
func (p *Plan) HasFeature(feature string) bool {
	if len(p.features) == 0 {
		return false
	}
	var features map[string]any
	if err := json.Unmarshal(p.features, &features); err != nil {
		return false
	}
	val, exists := features[feature]
	if !exists {
		return false
	}
	switch v := val.(type) {
	case bool:
		return v
	case float64:
		return v != 0
	case string:
		return v != "" && v != "false"
	default:
		return val != nil
	}
}

// normalizeFeatures ensures features is a JSON object ("{}" when absent).
func normalizeFeatures(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 {
		return json.RawMessage("{}"), nil
	}
	var object map[string]any
	if err := json.Unmarshal(raw, &object); err != nil || object == nil {
		return nil, InvalidPlanFeatures()
	}
	return raw, nil
}
