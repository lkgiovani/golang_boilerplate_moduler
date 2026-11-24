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
	createdAt             time.Time
	updatedAt             *time.Time
}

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
		createdAt: s.CreatedAt, updatedAt: s.UpdatedAt,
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
		CreatedAt: s.createdAt, UpdatedAt: s.updatedAt,
	}
}

func (s *Subscription) ID() int64                  { return s.id }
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

// Activate records that the checkout completed. The gateway subscription
// reference is attached when the gateway reports one.
func (s *Subscription) Activate(gatewaySubscriptionID string) {
	s.status = StatusActive
	if gatewaySubscriptionID != "" {
		s.gatewaySubscriptionID = &gatewaySubscriptionID
	}
}

// ConfirmPayment records a paid invoice: the subscription is active for the
// reported billing period.
func (s *Subscription) ConfirmPayment(periodStart, periodEnd *time.Time) {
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
	s.status = StatusPastDue
}

// SyncFromGateway mirrors a subscription update reported by the gateway.
// An empty status means the gateway did not report one.
func (s *Subscription) SyncFromGateway(status SubscriptionStatus, cancelAtPeriodEnd bool) error {
	if status != "" {
		if !status.Valid() {
			return InvalidSubscriptionStatus(string(status))
		}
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
