package planspersistence

import (
	"context"
	"errors"

	"golang_boilerplate_module/internal/modules/plans/plansdomain"
	"golang_boilerplate_module/internal/modules/plans/plansdomain/plansrepo"
	"golang_boilerplate_module/internal/shared/domain/errs"
	"golang_boilerplate_module/internal/shared/infra/persistence"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// GORMSubscriptionRepository implements plansrepo.SubscriptionRepository using GORM.
type GORMSubscriptionRepository struct {
	db *gorm.DB
}

func NewGORMSubscriptionRepository(db *gorm.DB) plansrepo.SubscriptionRepository {
	return &GORMSubscriptionRepository{db: db}
}

func (r *GORMSubscriptionRepository) Add(ctx context.Context, sub *plansdomain.Subscription) (created *plansdomain.Subscription, err error) {
	ctx, end := persistence.Trace(ctx, "plans.SubscriptionRepository.Add")
	defer end(&err)

	model := subscriptionToModel(sub)
	if dbErr := persistence.Conn(ctx, r.db).Create(model).Error; dbErr != nil {
		return nil, persistence.FromGORM(dbErr, "Subscription")
	}
	return subscriptionToDomain(model), nil
}

func (r *GORMSubscriptionRepository) Save(ctx context.Context, sub *plansdomain.Subscription) (saved *plansdomain.Subscription, err error) {
	ctx, end := persistence.Trace(ctx, "plans.SubscriptionRepository.Save")
	defer end(&err)

	model := subscriptionToModel(sub)
	result := persistence.Conn(ctx, r.db).Model(model).Select("*").Omit("created_at").Where("id = ?", model.ID).Updates(model)
	if result.Error != nil {
		return nil, persistence.FromGORM(result.Error, "Subscription")
	}
	if result.RowsAffected == 0 {
		return nil, plansdomain.SubscriptionNotFound()
	}
	return subscriptionToDomain(model), nil
}

func (r *GORMSubscriptionRepository) GetByID(ctx context.Context, id int64) (*plansdomain.Subscription, error) {
	return r.first(ctx, "plans.SubscriptionRepository.GetByID", plansdomain.SubscriptionNotFound(), "id = ?", id)
}

func (r *GORMSubscriptionRepository) LockByID(ctx context.Context, id int64) (sub *plansdomain.Subscription, err error) {
	ctx, end := persistence.Trace(ctx, "plans.SubscriptionRepository.LockByID")
	defer end(&err)

	var model subscriptionModel
	dbErr := persistence.Conn(ctx, r.db).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&model).Error
	if errors.Is(dbErr, gorm.ErrRecordNotFound) {
		return nil, plansdomain.SubscriptionNotFound()
	}
	if dbErr != nil {
		return nil, persistence.FromGORM(dbErr, "Subscription")
	}
	return subscriptionToDomain(&model), nil
}

func (r *GORMSubscriptionRepository) GetPendingByUserID(ctx context.Context, userID int64) (sub *plansdomain.Subscription, err error) {
	ctx, end := persistence.Trace(ctx, "plans.SubscriptionRepository.GetPendingByUserID")
	defer end(&err)

	var model subscriptionModel
	dbErr := persistence.Conn(ctx, r.db).
		Where("user_id = ? AND status = ?", userID, string(plansdomain.StatusIncomplete)).
		Order("created_at DESC").
		First(&model).Error
	if errors.Is(dbErr, gorm.ErrRecordNotFound) {
		return nil, plansdomain.SubscriptionNotFound()
	}
	if dbErr != nil {
		return nil, persistence.FromGORM(dbErr, "Subscription")
	}
	return subscriptionToDomain(&model), nil
}

func (r *GORMSubscriptionRepository) GetActiveByUserID(ctx context.Context, userID int64) (*plansdomain.Subscription, error) {
	return r.first(ctx, "plans.SubscriptionRepository.GetActiveByUserID", plansdomain.ActiveSubscriptionNotFound(),
		"user_id = ? AND status IN ?", userID, statusStrings(plansdomain.EntitledStatuses()))
}

func (r *GORMSubscriptionRepository) GetByGatewaySubscriptionID(ctx context.Context, gatewayName, gatewaySubscriptionID string) (*plansdomain.Subscription, error) {
	return r.first(ctx, "plans.SubscriptionRepository.GetByGatewaySubscriptionID", plansdomain.SubscriptionNotFound(),
		"gateway_name = ? AND gateway_subscription_id = ?", gatewayName, gatewaySubscriptionID)
}

func (r *GORMSubscriptionRepository) GetByCheckoutSessionID(ctx context.Context, gatewayName, checkoutSessionID string) (*plansdomain.Subscription, error) {
	return r.first(ctx, "plans.SubscriptionRepository.GetByCheckoutSessionID", plansdomain.SubscriptionNotFound(),
		"gateway_name = ? AND gateway_checkout_session_id = ?", gatewayName, checkoutSessionID)
}

func (r *GORMSubscriptionRepository) GetOpenByGatewayCustomerID(ctx context.Context, gatewayName, gatewayCustomerID string) (*plansdomain.Subscription, error) {
	return r.first(ctx, "plans.SubscriptionRepository.GetOpenByGatewayCustomerID", plansdomain.SubscriptionNotFound(),
		"gateway_name = ? AND gateway_customer_id = ? AND status IN ?", gatewayName, gatewayCustomerID, statusStrings(plansdomain.OpenStatuses()))
}

func (r *GORMSubscriptionRepository) first(ctx context.Context, op string, notFound *errs.Error, query string, args ...any) (sub *plansdomain.Subscription, err error) {
	ctx, end := persistence.Trace(ctx, op)
	defer end(&err)

	var model subscriptionModel
	dbErr := persistence.Conn(ctx, r.db).Where(query, args...).First(&model).Error
	if errors.Is(dbErr, gorm.ErrRecordNotFound) {
		return nil, notFound
	}
	if dbErr != nil {
		return nil, persistence.FromGORM(dbErr, "Subscription")
	}
	return subscriptionToDomain(&model), nil
}
