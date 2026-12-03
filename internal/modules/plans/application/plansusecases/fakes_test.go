package plansusecases_test

import (
	"context"
	"time"

	paymentmock "golang_boilerplate_module/internal/modules/payments/infra/mock"
	"golang_boilerplate_module/internal/modules/plans/plansdomain"
	"golang_boilerplate_module/internal/modules/users/userscontract"
)

func newGateway() *paymentmock.Gateway {
	return &paymentmock.Gateway{NameValue: "stripe"}
}

// fakeSubscriptions is an in-memory SubscriptionRepository.
type fakeSubscriptions struct {
	rows    []*plansdomain.Subscription
	nextID  int64
	saveErr error
	// createdAt stamps rows added without one (zero = leave it zero).
	createdAt time.Time
	locks     int
}

func (f *fakeSubscriptions) withID(sub *plansdomain.Subscription) *plansdomain.Subscription {
	s := sub.Snapshot()
	if s.ID == 0 {
		f.nextID++
		s.ID = f.nextID
	}
	if s.CreatedAt.IsZero() {
		s.CreatedAt = f.createdAt
	}
	return plansdomain.RestoreSubscription(s)
}

func (f *fakeSubscriptions) LockByID(ctx context.Context, id int64) (*plansdomain.Subscription, error) {
	f.locks++
	return f.GetByID(ctx, id)
}

func (f *fakeSubscriptions) GetPendingByUserID(_ context.Context, userID int64) (*plansdomain.Subscription, error) {
	return f.find(func(s plansdomain.SubscriptionSnapshot) bool {
		return s.UserID == userID && s.Status == plansdomain.StatusIncomplete
	})
}

func (f *fakeSubscriptions) seed(sub *plansdomain.Subscription) *plansdomain.Subscription {
	stored := f.withID(sub)
	f.rows = append(f.rows, stored)
	return stored
}

func (f *fakeSubscriptions) Add(_ context.Context, sub *plansdomain.Subscription) (*plansdomain.Subscription, error) {
	return f.seed(sub), nil
}

func (f *fakeSubscriptions) Save(_ context.Context, sub *plansdomain.Subscription) (*plansdomain.Subscription, error) {
	if f.saveErr != nil {
		return nil, f.saveErr
	}
	for i, row := range f.rows {
		if row.ID() == sub.ID() {
			f.rows[i] = sub
			return sub, nil
		}
	}
	return nil, plansdomain.SubscriptionNotFound()
}

func (f *fakeSubscriptions) find(match func(plansdomain.SubscriptionSnapshot) bool) (*plansdomain.Subscription, error) {
	for _, row := range f.rows {
		if match(row.Snapshot()) {
			return plansdomain.RestoreSubscription(row.Snapshot()), nil
		}
	}
	return nil, plansdomain.SubscriptionNotFound()
}

func (f *fakeSubscriptions) GetByID(_ context.Context, id int64) (*plansdomain.Subscription, error) {
	return f.find(func(s plansdomain.SubscriptionSnapshot) bool { return s.ID == id })
}

func (f *fakeSubscriptions) GetActiveByUserID(_ context.Context, userID int64) (*plansdomain.Subscription, error) {
	return f.find(func(s plansdomain.SubscriptionSnapshot) bool { return s.UserID == userID && s.Status.GrantsAccess() })
}

func (f *fakeSubscriptions) GetByGatewaySubscriptionID(_ context.Context, gateway, ref string) (*plansdomain.Subscription, error) {
	return f.find(func(s plansdomain.SubscriptionSnapshot) bool {
		return s.GatewayName == gateway && s.GatewaySubscriptionID != nil && *s.GatewaySubscriptionID == ref
	})
}

func (f *fakeSubscriptions) GetByCheckoutSessionID(_ context.Context, gateway, session string) (*plansdomain.Subscription, error) {
	return f.find(func(s plansdomain.SubscriptionSnapshot) bool {
		return s.GatewayName == gateway && s.CheckoutSessionID != nil && *s.CheckoutSessionID == session
	})
}

func (f *fakeSubscriptions) GetOpenByGatewayCustomerID(_ context.Context, gateway, ref string) (*plansdomain.Subscription, error) {
	return f.find(func(s plansdomain.SubscriptionSnapshot) bool {
		return s.GatewayName == gateway && s.GatewayCustomerID != nil && *s.GatewayCustomerID == ref && s.Status != plansdomain.StatusCanceled && s.Status != plansdomain.StatusExpired
	})
}

// fakePlans is an in-memory PlanRepository holding one plan.
type fakePlans struct {
	plan *plansdomain.Plan
}

func (f *fakePlans) Add(_ context.Context, p *plansdomain.Plan) (*plansdomain.Plan, error) {
	f.plan = p
	return p, nil
}
func (f *fakePlans) Save(_ context.Context, p *plansdomain.Plan) (*plansdomain.Plan, error) {
	f.plan = p
	return p, nil
}
func (f *fakePlans) GetByID(context.Context, int64) (*plansdomain.Plan, error)  { return f.get() }
func (f *fakePlans) LockByID(context.Context, int64) (*plansdomain.Plan, error) { return f.get() }
func (f *fakePlans) GetBySlug(context.Context, string) (*plansdomain.Plan, error) {
	return f.get()
}
func (f *fakePlans) ListActive(context.Context) ([]*plansdomain.Plan, error) {
	return []*plansdomain.Plan{f.plan}, nil
}
func (f *fakePlans) get() (*plansdomain.Plan, error) {
	if f.plan == nil {
		return nil, plansdomain.PlanNotFound()
	}
	return f.plan, nil
}

// fakeCustomers is an in-memory BillingCustomerRepository.
type fakeCustomers struct {
	rows []plansdomain.BillingCustomer
}

func (f *fakeCustomers) Find(_ context.Context, userID int64, gateway string) (*plansdomain.BillingCustomer, error) {
	for _, row := range f.rows {
		if row.UserID == userID && row.GatewayName == gateway {
			found := row
			return &found, nil
		}
	}
	return nil, plansdomain.BillingCustomerNotFound()
}

func (f *fakeCustomers) Add(_ context.Context, c *plansdomain.BillingCustomer) error {
	f.rows = append(f.rows, *c)
	return nil
}

// fakeEvents is an in-memory PaymentEventRepository.
type fakeEvents struct {
	rows  map[string]*plansdomain.PaymentEvent
	saves int
}

func (f *fakeEvents) key(gateway, id string) string { return gateway + "|" + id }

func (f *fakeEvents) AddIfAbsent(_ context.Context, e *plansdomain.PaymentEvent) error {
	if f.rows == nil {
		f.rows = map[string]*plansdomain.PaymentEvent{}
	}
	if _, exists := f.rows[f.key(e.GatewayName, e.GatewayEventID)]; !exists {
		stored := *e
		stored.ID = int64(len(f.rows) + 1)
		f.rows[f.key(e.GatewayName, e.GatewayEventID)] = &stored
	}
	return nil
}

func (f *fakeEvents) GetByGatewayEventID(_ context.Context, gateway, id string) (*plansdomain.PaymentEvent, error) {
	row, ok := f.rows[f.key(gateway, id)]
	if !ok {
		return nil, plansdomain.PaymentEventNotFound()
	}
	clone := *row
	return &clone, nil
}

func (f *fakeEvents) LockByGatewayEventID(ctx context.Context, gateway, id string) (*plansdomain.PaymentEvent, error) {
	return f.GetByGatewayEventID(ctx, gateway, id)
}

func (f *fakeEvents) Save(_ context.Context, e *plansdomain.PaymentEvent) error {
	f.saves++
	stored := *e
	f.rows[f.key(e.GatewayName, e.GatewayEventID)] = &stored
	return nil
}

// fakeAccounts answers Get for one account.
type fakeAccounts struct {
	userscontract.Accounts
	account userscontract.Account
}

func (f fakeAccounts) Get(context.Context, int64) (userscontract.Account, error) {
	return f.account, nil
}
