package securityusecases

import (
	"context"
	"time"

	"golang_boilerplate_module/internal/modules/security/securitydomain/securityrepo"
	"golang_boilerplate_module/internal/shared/application/usecase"
	"golang_boilerplate_module/internal/shared/domain/errs"
	"golang_boilerplate_module/internal/shared/domain/providers"
)

type CheckBlockInput struct {
	UserID int64
}

// CheckBlockOutput reports the current block state of a user.
type CheckBlockOutput struct {
	Blocked      bool
	Reason       string
	BlockedUntil *time.Time
}

// CheckBlockUseCase looks up the active block of a user and lazily lifts it
// once it has expired.
type CheckBlockUseCase struct {
	repo   securityrepo.SecurityRepository
	logger providers.LoggerProvider
}

func NewCheckBlockUseCase(repo securityrepo.SecurityRepository, logger providers.LoggerProvider) usecase.UseCase[CheckBlockInput, CheckBlockOutput] {
	return &CheckBlockUseCase{repo: repo, logger: logger}
}

func (uc *CheckBlockUseCase) Execute(ctx context.Context, input CheckBlockInput) (CheckBlockOutput, error) {
	active, err := uc.repo.GetActiveBlock(ctx, input.UserID)
	if errs.IsNotFound(err) {
		return CheckBlockOutput{}, nil
	}
	if err != nil {
		return CheckBlockOutput{}, err
	}

	if active.Expired(time.Now()) {
		if err := uc.repo.AutoUnblock(ctx, input.UserID); err != nil {
			uc.logger.WithContext(ctx).Warn("failed to lift expired block", "userID", input.UserID, "error", err.Error())
		}
		return CheckBlockOutput{}, nil
	}

	return CheckBlockOutput{Blocked: true, Reason: active.Reason, BlockedUntil: active.BlockedUntil}, nil
}
