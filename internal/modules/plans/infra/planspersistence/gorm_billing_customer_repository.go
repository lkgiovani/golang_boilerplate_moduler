package planspersistence

import (
	"context"
	"errors"

	"golang_boilerplate_module/internal/modules/plans/plansdomain"
	"golang_boilerplate_module/internal/modules/plans/plansdomain/plansrepo"
	"golang_boilerplate_module/internal/shared/infra/persistence"

	"gorm.io/gorm"
)

// GORMBillingCustomerRepository implements plansrepo.BillingCustomerRepository using GORM.
type GORMBillingCustomerRepository struct {
	db *gorm.DB
}

func NewGORMBillingCustomerRepository(db *gorm.DB) plansrepo.BillingCustomerRepository {
	return &GORMBillingCustomerRepository{db: db}
}

func (r *GORMBillingCustomerRepository) Find(ctx context.Context, userID int64, gatewayName string) (customer *plansdomain.BillingCustomer, err error) {
	ctx, end := persistence.Trace(ctx, "plans.BillingCustomerRepository.Find")
	defer func() {
		if errors.Is(err, errNoCustomer) {
			err = plansdomain.BillingCustomerNotFound()
			end(nil) // a user without a customer yet is an expected outcome
			return
		}
		end(&err)
	}()

	var model billingCustomerModel
	dbErr := persistence.Conn(ctx, r.db).Where("user_id = ? AND gateway_name = ?", userID, gatewayName).First(&model).Error
	if errors.Is(dbErr, gorm.ErrRecordNotFound) {
		return nil, errNoCustomer
	}
	if dbErr != nil {
		return nil, persistence.FromGORM(dbErr, "BillingCustomer")
	}
	return &plansdomain.BillingCustomer{UserID: model.UserID, GatewayName: model.GatewayName, GatewayCustomerID: model.GatewayCustomerID}, nil
}

var errNoCustomer = errors.New("no billing customer")

func (r *GORMBillingCustomerRepository) Add(ctx context.Context, customer *plansdomain.BillingCustomer) (err error) {
	ctx, end := persistence.Trace(ctx, "plans.BillingCustomerRepository.Add")
	defer end(&err)

	model := &billingCustomerModel{UserID: customer.UserID, GatewayName: customer.GatewayName, GatewayCustomerID: customer.GatewayCustomerID}
	if dbErr := persistence.Conn(ctx, r.db).Create(model).Error; dbErr != nil {
		return persistence.FromGORM(dbErr, "BillingCustomer")
	}
	return nil
}
