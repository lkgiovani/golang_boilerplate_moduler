package plansdomain

import "time"

// SubscriptionStatus is the local state of a subscription. Gateway adapters
// translate their own vocabulary into these values.
type SubscriptionStatus string

const (
	StatusActive     SubscriptionStatus = "active"
	StatusTrialing   SubscriptionStatus = "trialing"
	StatusPastDue    SubscriptionStatus = "past_due"
	StatusCanceled   SubscriptionStatus = "canceled"
	StatusIncomplete SubscriptionStatus = "incomplete"
	StatusExpired    SubscriptionStatus = "expired"
)

// Valid reports whether s is one of the known statuses.
func (s SubscriptionStatus) Valid() bool {
	switch s {
	case StatusActive, StatusTrialing, StatusPastDue, StatusCanceled, StatusIncomplete, StatusExpired:
		return true
	}
	return false
}

// GrantsAccess reports whether a subscription in this status entitles the
// user to the plan.
func (s SubscriptionStatus) GrantsAccess() bool {
	return s == StatusActive || s == StatusTrialing
}

// EntitledStatuses are the statuses that grant access to the plan.
func EntitledStatuses() []SubscriptionStatus {
	return []SubscriptionStatus{StatusActive, StatusTrialing}
}

// OpenStatuses are the statuses of a subscription that is still alive at the
// gateway (a checkout in progress or a running subscription).
func OpenStatuses() []SubscriptionStatus {
	return []SubscriptionStatus{StatusActive, StatusTrialing, StatusPastDue, StatusIncomplete}
}

// Subscription is a user's subscription to a plan. The payment gateway is
// the source of truth for billing facts; the methods below record those
// facts and keep the local state consistent.
type Subscription struct {
	id                    int64
	userID                int64
	planID                int64
	status                SubscriptionStatus
	gatewaySubscriptionID *string
	gatewayCustomerID     *string
	checkoutSessionID     *string
	gatewayName           string
	currentPeriodStart    *time.Time
	currentPeriodEnd      *time.Time
	cancelAtPeriodEnd     bool
	canceledAt            *time.Time
	trialEnd              *time.Time
	lastEventAt           *time.Time
	createdAt             time.Time
	updatedAt             *time.Time
}

// CheckoutLifetime is how long a pending checkout blocks a new one. Gateway
// checkout sessions expire within this time.
const CheckoutLifetime = 24 * time.Hour

// SubscriptionSnapshot is the persisted state of a Subscription.
type SubscriptionSnapshot struct {
	ID                    int64
	UserID                int64
	PlanID                int64
	Status                SubscriptionStatus
	GatewaySubscriptionID *string
	GatewayCustomerID     *string
	CheckoutSessionID     *string
	GatewayName           string
	CurrentPeriodStart    *time.Time
	CurrentPeriodEnd      *time.Time
	CancelAtPeriodEnd     bool
	CanceledAt            *time.Time
	TrialEnd              *time.Time
	LastEventAt           *time.Time
	CreatedAt             time.Time
	UpdatedAt             *time.Time
}

// StartCheckout creates the subscription that waits for a gateway checkout
// session to complete. The session id is what later identifies which pending
// subscription was paid.
func StartCheckout(userID, planID int64, gatewayName, gatewayCustomerID, checkoutSessionID string) *Subscription {
	sub := &Subscription{
		userID:            userID,
		planID:            planID,
		status:            StatusIncomplete,
		gatewayCustomerID: &gatewayCustomerID,
		gatewayName:       gatewayName,
	}
	if checkoutSessionID != "" {
		sub.checkoutSessionID = &checkoutSessionID
	}
	return sub
}

// RestoreSubscription rebuilds a subscription from storage. For repositories only.
func RestoreSubscription(s SubscriptionSnapshot) *Subscription {
	return &Subscription{
		id: s.ID, userID: s.UserID, planID: s.PlanID, status: s.Status,
		gatewaySubscriptionID: s.GatewaySubscriptionID, gatewayCustomerID: s.GatewayCustomerID,
		checkoutSessionID: s.CheckoutSessionID,
		gatewayName:       s.GatewayName, currentPeriodStart: s.CurrentPeriodStart, currentPeriodEnd: s.CurrentPeriodEnd,
		cancelAtPeriodEnd: s.CancelAtPeriodEnd, canceledAt: s.CanceledAt, trialEnd: s.TrialEnd,
		lastEventAt: s.LastEventAt, createdAt: s.CreatedAt, updatedAt: s.UpdatedAt,
	}
}

// Snapshot exposes the state to be persisted or presented.
func (s *Subscription) Snapshot() SubscriptionSnapshot {
	return SubscriptionSnapshot{
		ID: s.id, UserID: s.userID, PlanID: s.planID, Status: s.status,
		GatewaySubscriptionID: s.gatewaySubscriptionID, GatewayCustomerID: s.gatewayCustomerID,
		CheckoutSessionID: s.checkoutSessionID,
		GatewayName:       s.gatewayName, CurrentPeriodStart: s.currentPeriodStart, CurrentPeriodEnd: s.currentPeriodEnd,
		CancelAtPeriodEnd: s.cancelAtPeriodEnd, CanceledAt: s.canceledAt, TrialEnd: s.trialEnd,
		LastEventAt: s.lastEventAt, CreatedAt: s.createdAt, UpdatedAt: s.updatedAt,
	}
}

func (s *Subscription) ID() int64                  { return s.id }
func (s *Subscription) UserID() int64              { return s.userID }
func (s *Subscription) PlanID() int64              { return s.planID }
func (s *Subscription) Status() SubscriptionStatus { return s.status }

// GatewaySubscriptionID returns the gateway reference once the checkout completed.
func (s *Subscription) GatewaySubscriptionID() (string, bool) {
	if s.gatewaySubscriptionID == nil || *s.gatewaySubscriptionID == "" {
		return "", false
	}
	return *s.gatewaySubscriptionID, true
}

// GatewayCustomerID returns the gateway customer the subscription is billed to.
func (s *Subscription) GatewayCustomerID() (string, bool) {
	if s.gatewayCustomerID == nil || *s.gatewayCustomerID == "" {
		return "", false
	}
	return *s.gatewayCustomerID, true
}

// AcceptEvent decides whether a gateway event that happened at occurredAt
// may still change the subscription, and records it as the latest one.
//
// Gateways deliver events at least once and in no particular order. An
// event older than the last one applied describes a past state: applying
// it would, for example, turn a canceled subscription back to active. A
// zero occurredAt means the gateway did not say; it is accepted.
func (s *Subscription) AcceptEvent(occurredAt time.Time) bool {
	if occurredAt.IsZero() {
		return true
	}
	if s.lastEventAt != nil && occurredAt.Before(*s.lastEventAt) {
		return false
	}
	at := occurredAt
	s.lastEventAt = &at
	return true
}

// IsCanceled reports whether the subscription ended. A canceled
// subscription never comes back: a new checkout creates a new one.
func (s *Subscription) IsCanceled() bool { return s.status == StatusCanceled }

// CheckoutPending reports whether this is a checkout still in progress at now.
func (s *Subscription) CheckoutPending(now time.Time) bool {
	return s.status == StatusIncomplete && now.Sub(s.createdAt) < CheckoutLifetime
}

// Abandon closes a checkout that was never completed.
func (s *Subscription) Abandon() {
	if s.status == StatusIncomplete {
		s.status = StatusExpired
	}
}

// Activate records that the checkout was paid. The gateway subscription
// reference is attached when the gateway reports one. A canceled
// subscription stays canceled.
func (s *Subscription) Activate(gatewaySubscriptionID string) {
	if s.IsCanceled() {
		return
	}
	s.status = StatusActive
	if gatewaySubscriptionID != "" {
		s.gatewaySubscriptionID = &gatewaySubscriptionID
	}
}

// ConfirmPayment records a paid invoice: the subscription is active for the
// reported billing period.
func (s *Subscription) ConfirmPayment(periodStart, periodEnd *time.Time) {
	if s.isClosed() {
		return
	}
	s.status = StatusActive
	if periodStart != nil {
		s.currentPeriodStart = periodStart
	}
	if periodEnd != nil {
		s.currentPeriodEnd = periodEnd
	}
}

// MarkPastDue records a failed payment.
func (s *Subscription) MarkPastDue() {
	if s.isClosed() {
		return
	}
	s.status = StatusPastDue
}

// SyncFromGateway mirrors a subscription update reported by the gateway.
// An empty status means the gateway did not report one. A closed
// subscription only follows the gateway into "canceled".
func (s *Subscription) SyncFromGateway(status SubscriptionStatus, cancelAtPeriodEnd bool) error {
	if status != "" && !status.Valid() {
		return InvalidSubscriptionStatus(string(status))
	}
	if s.isClosed() {
		if status == StatusCanceled {
			s.status = StatusCanceled
		}
		return nil
	}
	if status != "" {
		s.status = status
	}
	s.cancelAtPeriodEnd = cancelAtPeriodEnd
	return nil
}

// Cancel ends the subscription. Canceling twice keeps the first date.
func (s *Subscription) Cancel(now time.Time) {
	s.status = StatusCanceled
	if s.canceledAt == nil {
		s.canceledAt = &now
	}
}

// isClosed: canceled, or a checkout that expired without being paid.
func (s *Subscription) isClosed() bool {
	return s.status == StatusCanceled || s.status == StatusExpired
}
