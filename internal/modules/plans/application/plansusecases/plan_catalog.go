package plansusecases

import (
	"context"
	"encoding/json"

	"golang_boilerplate_module/internal/modules/plans/plansdomain"
	"golang_boilerplate_module/internal/modules/plans/plansdomain/plansprovider"
	"golang_boilerplate_module/internal/modules/plans/plansdomain/plansrepo"
	"golang_boilerplate_module/internal/shared/application/usecase"
	"golang_boilerplate_module/internal/shared/domain/providers"
)

// CreatePlanInput holds the data required to create a new plan.
type CreatePlanInput struct {
	Name            string
	Slug            string
	Description     *string
	PriceCents      int64
	Currency        string
	BillingInterval string
	Features        json.RawMessage
	SortOrder       int
	GatewayPriceID  *string
}

// CreatePlanUseCase adds a plan to the catalog.
type CreatePlanUseCase struct {
	plans   plansrepo.PlanRepository
	gateway plansprovider.PaymentGateway
}

func NewCreatePlanUseCase(plans plansrepo.PlanRepository, gateway plansprovider.PaymentGateway) usecase.UseCase[CreatePlanInput, PlanOutput] {
	return &CreatePlanUseCase{plans: plans, gateway: gateway}
}

func (uc *CreatePlanUseCase) Execute(ctx context.Context, input CreatePlanInput) (PlanOutput, error) {
	plan, err := plansdomain.NewPlan(plansdomain.NewPlanParams{
		Name:            input.Name,
		Slug:            input.Slug,
		Description:     input.Description,
		PriceCents:      input.PriceCents,
		Currency:        input.Currency,
		BillingInterval: input.BillingInterval,
		Features:        input.Features,
		SortOrder:       input.SortOrder,
		GatewayPriceID:  input.GatewayPriceID,
		GatewayName:     uc.gateway.Name(), // the price id belongs to the active gateway
	})
	if err != nil {
		return PlanOutput{}, err
	}

	created, err := uc.plans.Add(ctx, plan)
	if err != nil {
		return PlanOutput{}, err
	}
	return toPlanOutput(created), nil
}

// UpdatePlanInput identifies a plan and the fields to change (nil = keep).
type UpdatePlanInput struct {
	PlanID  int64
	Changes plansdomain.PlanChanges
}

// UpdatePlanUseCase changes a plan under the same rules as its creation.
// The row is locked while it changes: Save writes every column, so two
// concurrent edits (or an edit and a deletion) would otherwise undo each
// other, e.g. put a deleted plan back on sale.
type UpdatePlanUseCase struct {
	plans plansrepo.PlanRepository
	tx    providers.TxManager
}

func NewUpdatePlanUseCase(plans plansrepo.PlanRepository, tx providers.TxManager) usecase.UseCase[UpdatePlanInput, PlanOutput] {
	return &UpdatePlanUseCase{plans: plans, tx: tx}
}

func (uc *UpdatePlanUseCase) Execute(ctx context.Context, input UpdatePlanInput) (PlanOutput, error) {
	var saved *plansdomain.Plan
	err := uc.tx.WithinTx(ctx, func(ctx context.Context) error {
		plan, err := uc.plans.LockByID(ctx, input.PlanID)
		if err != nil {
			return err
		}
		if err := plan.Apply(input.Changes); err != nil {
			return err
		}
		saved, err = uc.plans.Save(ctx, plan)
		return err
	})
	if err != nil {
		return PlanOutput{}, err
	}
	return toPlanOutput(saved), nil
}

// DeletePlanInput identifies the plan to take off the catalog.
type DeletePlanInput struct {
	PlanID int64
}

// DeletePlanUseCase deactivates a plan (soft delete), under a row lock.
type DeletePlanUseCase struct {
	plans plansrepo.PlanRepository
	tx    providers.TxManager
}

func NewDeletePlanUseCase(plans plansrepo.PlanRepository, tx providers.TxManager) usecase.UseCase[DeletePlanInput, usecase.None] {
	return &DeletePlanUseCase{plans: plans, tx: tx}
}

func (uc *DeletePlanUseCase) Execute(ctx context.Context, input DeletePlanInput) (usecase.None, error) {
	err := uc.tx.WithinTx(ctx, func(ctx context.Context) error {
		plan, err := uc.plans.LockByID(ctx, input.PlanID)
		if err != nil {
			return err
		}
		plan.Deactivate()
		_, err = uc.plans.Save(ctx, plan)
		return err
	})
	return usecase.None{}, err
}

// GetPlanInput identifies a plan by slug.
type GetPlanInput struct {
	Slug string
}

// GetPlanUseCase returns one plan.
type GetPlanUseCase struct {
	plans plansrepo.PlanRepository
}

func NewGetPlanUseCase(plans plansrepo.PlanRepository) usecase.UseCase[GetPlanInput, PlanOutput] {
	return &GetPlanUseCase{plans: plans}
}

func (uc *GetPlanUseCase) Execute(ctx context.Context, input GetPlanInput) (PlanOutput, error) {
	plan, err := uc.plans.GetBySlug(ctx, input.Slug)
	if err != nil {
		return PlanOutput{}, err
	}
	// The public catalog does not show plans taken off it.
	if err := plan.EnsureAvailable(); err != nil {
		return PlanOutput{}, err
	}
	return toPlanOutput(plan), nil
}

// ListPlansInput has no fields: the catalog lists every active plan.
type ListPlansInput struct{}

// ListPlansUseCase returns the active plans in catalog order.
type ListPlansUseCase struct {
	plans plansrepo.PlanRepository
}

func NewListPlansUseCase(plans plansrepo.PlanRepository) usecase.UseCase[ListPlansInput, []PlanOutput] {
	return &ListPlansUseCase{plans: plans}
}

func (uc *ListPlansUseCase) Execute(ctx context.Context, _ ListPlansInput) ([]PlanOutput, error) {
	plans, err := uc.plans.ListActive(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]PlanOutput, 0, len(plans))
	for _, plan := range plans {
		out = append(out, toPlanOutput(plan))
	}
	return out, nil
}
