package plansrepo

import (
	"context"

	"golang_boilerplate_module/internal/modules/plans/plansdomain"
)

// PlanRepository stores the plan catalog. Lookups return ENOTFOUND
// (plansdomain.PlanNotFound) when the plan does not exist.
type PlanRepository interface {
	// Add and Save return the plan as persisted (id and timestamps filled).
	Add(ctx context.Context, plan *plansdomain.Plan) (*plansdomain.Plan, error)
	Save(ctx context.Context, plan *plansdomain.Plan) (*plansdomain.Plan, error)
	GetByID(ctx context.Context, id int64) (*plansdomain.Plan, error)
	// LockByID loads the plan and locks it until the surrounding transaction
	// ends. Must be called inside TxManager.WithinTx.
	LockByID(ctx context.Context, id int64) (*plansdomain.Plan, error)
	GetBySlug(ctx context.Context, slug string) (*plansdomain.Plan, error)
	ListActive(ctx context.Context) ([]*plansdomain.Plan, error)
}
