package securityusecases

import (
	"context"

	"golang_boilerplate_module/internal/modules/security/securitydomain/securityrepo"
	"golang_boilerplate_module/internal/shared/application/usecase"
	"golang_boilerplate_module/internal/shared/domain/providers"
)

type UnblockUserInput struct {
	UserID      int64
	UnblockedBy int64
}

// UnblockUserUseCase lifts a block on behalf of an administrator.
type UnblockUserUseCase struct {
	repo   securityrepo.SecurityRepository
	logger providers.LoggerProvider
}

func NewUnblockUserUseCase(repo securityrepo.SecurityRepository, logger providers.LoggerProvider) usecase.UseCase[UnblockUserInput, usecase.None] {
	return &UnblockUserUseCase{repo: repo, logger: logger}
}

func (uc *UnblockUserUseCase) Execute(ctx context.Context, input UnblockUserInput) (usecase.None, error) {
	if err := uc.repo.UnblockUser(ctx, input.UserID, input.UnblockedBy); err != nil {
		return usecase.None{}, err
	}
	uc.logger.WithContext(ctx).Warn("user unblocked", "userID", input.UserID, "unblockedBy", input.UnblockedBy)
	return usecase.None{}, nil
}
