package planspersistence

import (
	"context"
	"errors"

	"golang_boilerplate_module/internal/modules/plans/plansdomain"
	"golang_boilerplate_module/internal/modules/plans/plansdomain/plansrepo"
	"golang_boilerplate_module/internal/shared/infra/persistence"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// GORMPaymentEventRepository implements plansrepo.PaymentEventRepository using GORM.
type GORMPaymentEventRepository struct {
	db *gorm.DB
}

func NewGORMPaymentEventRepository(db *gorm.DB) plansrepo.PaymentEventRepository {
	return &GORMPaymentEventRepository{db: db}
}

func (r *GORMPaymentEventRepository) AddIfAbsent(ctx context.Context, event *plansdomain.PaymentEvent) (err error) {
	ctx, end := persistence.Trace(ctx, "plans.PaymentEventRepository.AddIfAbsent")
	defer end(&err)

	// The unique index on (gateway_name, gateway_event_id) makes a second
	// delivery of the same event a no-op.
	dbErr := persistence.Conn(ctx, r.db).
		Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "gateway_name"}, {Name: "gateway_event_id"}},
			DoNothing: true,
		}).
		Create(paymentEventToModel(event)).Error
	if dbErr != nil {
		return persistence.FromGORM(dbErr, "PaymentEvent")
	}
	return nil
}

func (r *GORMPaymentEventRepository) LockByGatewayEventID(ctx context.Context, gatewayName, gatewayEventID string) (*plansdomain.PaymentEvent, error) {
	return r.get(ctx, "plans.PaymentEventRepository.LockByGatewayEventID", true, gatewayName, gatewayEventID)
}

func (r *GORMPaymentEventRepository) GetByGatewayEventID(ctx context.Context, gatewayName, gatewayEventID string) (*plansdomain.PaymentEvent, error) {
	return r.get(ctx, "plans.PaymentEventRepository.GetByGatewayEventID", false, gatewayName, gatewayEventID)
}

func (r *GORMPaymentEventRepository) get(ctx context.Context, op string, lock bool, gatewayName, gatewayEventID string) (event *plansdomain.PaymentEvent, err error) {
	ctx, end := persistence.Trace(ctx, op)
	defer end(&err)

	query := persistence.Conn(ctx, r.db)
	if lock {
		query = query.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var model paymentEventModel
	dbErr := query.Where("gateway_name = ? AND gateway_event_id = ?", gatewayName, gatewayEventID).First(&model).Error
	if errors.Is(dbErr, gorm.ErrRecordNotFound) {
		return nil, plansdomain.PaymentEventNotFound()
	}
	if dbErr != nil {
		return nil, persistence.FromGORM(dbErr, "PaymentEvent")
	}
	return paymentEventToDomain(&model), nil
}

func (r *GORMPaymentEventRepository) Save(ctx context.Context, event *plansdomain.PaymentEvent) (err error) {
	ctx, end := persistence.Trace(ctx, "plans.PaymentEventRepository.Save")
	defer end(&err)

	model := paymentEventToModel(event)
	result := persistence.Conn(ctx, r.db).Model(model).Select("*").Omit("created_at").Where("id = ?", model.ID).Updates(model)
	if result.Error != nil {
		return persistence.FromGORM(result.Error, "PaymentEvent")
	}
	if result.RowsAffected == 0 {
		return plansdomain.PaymentEventNotFound()
	}
	return nil
}
