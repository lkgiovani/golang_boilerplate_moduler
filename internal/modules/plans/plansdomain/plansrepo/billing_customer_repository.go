package plansrepo

import (
	"context"

	"golang_boilerplate_module/internal/modules/plans/plansdomain"
)

// BillingCustomerRepository stores the gateway customer of each user.
type BillingCustomerRepository interface {
	// Find returns ENOTFOUND when the user has no customer at that gateway.
	Find(ctx context.Context, userID int64, gatewayName string) (*plansdomain.BillingCustomer, error)
	Add(ctx context.Context, customer *plansdomain.BillingCustomer) error
}
