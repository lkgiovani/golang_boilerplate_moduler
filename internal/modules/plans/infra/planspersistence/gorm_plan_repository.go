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

// GORMPlanRepository implements plansrepo.PlanRepository using GORM.
type GORMPlanRepository struct {
	db *gorm.DB
}

func NewGORMPlanRepository(db *gorm.DB) plansrepo.PlanRepository {
	return &GORMPlanRepository{db: db}
}

func (r *GORMPlanRepository) Add(ctx context.Context, plan *plansdomain.Plan) (created *plansdomain.Plan, err error) {
	ctx, end := persistence.Trace(ctx, "plans.PlanRepository.Add")
	defer end(&err)

	model := planToModel(plan)
	if dbErr := persistence.Conn(ctx, r.db).Create(model).Error; dbErr != nil {
		return nil, persistence.FromGORM(dbErr, "Plan")
	}
	return planToDomain(model), nil
}

func (r *GORMPlanRepository) Save(ctx context.Context, plan *plansdomain.Plan) (saved *plansdomain.Plan, err error) {
	ctx, end := persistence.Trace(ctx, "plans.PlanRepository.Save")
	defer end(&err)

	model := planToModel(plan)
	result := persistence.Conn(ctx, r.db).Model(model).Select("*").Omit("created_at").Where("id = ?", model.ID).Updates(model)
	if result.Error != nil {
		return nil, persistence.FromGORM(result.Error, "Plan")
	}
	if result.RowsAffected == 0 {
		return nil, plansdomain.PlanNotFound()
	}
	return planToDomain(model), nil
}

func (r *GORMPlanRepository) GetByID(ctx context.Context, id int64) (*plansdomain.Plan, error) {
	return r.first(ctx, "plans.PlanRepository.GetByID", "id = ?", id)
}

func (r *GORMPlanRepository) GetBySlug(ctx context.Context, slug string) (*plansdomain.Plan, error) {
	return r.first(ctx, "plans.PlanRepository.GetBySlug", "slug = ?", slug)
}

func (r *GORMPlanRepository) LockByID(ctx context.Context, id int64) (*plansdomain.Plan, error) {
	return r.find(ctx, "plans.PlanRepository.LockByID", true, "id = ?", id)
}

func (r *GORMPlanRepository) first(ctx context.Context, op, query string, args ...any) (*plansdomain.Plan, error) {
	return r.find(ctx, op, false, query, args...)
}

func (r *GORMPlanRepository) find(ctx context.Context, op string, lock bool, query string, args ...any) (plan *plansdomain.Plan, err error) {
	ctx, end := persistence.Trace(ctx, op)
	defer end(&err)

	var model planModel
	db := persistence.Conn(ctx, r.db)
	if lock {
		db = db.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	dbErr := db.Where(query, args...).First(&model).Error
	if errors.Is(dbErr, gorm.ErrRecordNotFound) {
		return nil, plansdomain.PlanNotFound()
	}
	if dbErr != nil {
		return nil, persistence.FromGORM(dbErr, "Plan")
	}
	return planToDomain(&model), nil
}

func (r *GORMPlanRepository) ListActive(ctx context.Context) (plans []*plansdomain.Plan, err error) {
	ctx, end := persistence.Trace(ctx, "plans.PlanRepository.ListActive")
	defer end(&err)

	var models []planModel
	if dbErr := persistence.Conn(ctx, r.db).Where("active = true").Order("sort_order ASC").Find(&models).Error; dbErr != nil {
		return nil, persistence.FromGORM(dbErr, "Plan")
	}
	plans = make([]*plansdomain.Plan, 0, len(models))
	for i := range models {
		plans = append(plans, planToDomain(&models[i]))
	}
	return plans, nil
}
