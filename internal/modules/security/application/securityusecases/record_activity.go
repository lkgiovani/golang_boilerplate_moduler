package securityusecases

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"golang_boilerplate_module/internal/modules/security/securitydomain"
	"golang_boilerplate_module/internal/modules/security/securitydomain/securityrepo"
	"golang_boilerplate_module/internal/shared/application/usecase"
	"golang_boilerplate_module/internal/shared/domain/errs"
	"golang_boilerplate_module/internal/shared/domain/providers"
)

// RecordActivityInput carries the fields needed to record a suspicious activity.
type RecordActivityInput struct {
	UserID       int64
	UserIsAdmin  bool
	ActivityType securitydomain.ActivityType
	Severity     securitydomain.Severity
	Endpoint     string
	IPAddress    *string
	UserAgent    *string
	Details      json.RawMessage
}

// RecordActivityUseCase persists a suspicious activity and blocks the user
// when the security policy says so.
type RecordActivityUseCase struct {
	repo   securityrepo.SecurityRepository
	policy securitydomain.Policy
	logger providers.LoggerProvider
}

func NewRecordActivityUseCase(repo securityrepo.SecurityRepository, policy securitydomain.Policy, logger providers.LoggerProvider) usecase.UseCase[RecordActivityInput, usecase.None] {
	return &RecordActivityUseCase{repo: repo, policy: policy, logger: logger}
}

func (uc *RecordActivityUseCase) Execute(ctx context.Context, input RecordActivityInput) (usecase.None, error) {
	now := time.Now()

	activity, err := securitydomain.NewSuspiciousActivity(securitydomain.ActivityParams{
		UserID:       input.UserID,
		ActivityType: input.ActivityType,
		Severity:     input.Severity,
		Endpoint:     input.Endpoint,
		IPAddress:    input.IPAddress,
		UserAgent:    input.UserAgent,
		Details:      input.Details,
	}, now)
	if err != nil {
		return usecase.None{}, err
	}
	if err := uc.repo.CreateSuspiciousActivity(ctx, activity); err != nil {
		return usecase.None{}, err
	}

	if !activity.CountsTowardsAutoBlock() {
		return usecase.None{}, nil
	}

	count, err := uc.repo.CountByUserAndSeverity(ctx, input.UserID, securitydomain.SeverityCritical, uc.policy.WindowStart(now))
	if err != nil {
		return usecase.None{}, err
	}
	if !uc.policy.ShouldBlock(count, input.UserIsAdmin) {
		return usecase.None{}, nil
	}

	if _, err := uc.repo.GetActiveBlock(ctx, input.UserID); err == nil {
		return usecase.None{}, nil // already blocked
	} else if !errs.IsNotFound(err) {
		return usecase.None{}, err
	}

	block := uc.policy.NewAutoBlock(input.UserID, count, now)
	if err := uc.repo.BlockUser(ctx, block); err != nil {
		if errors.Is(err, securityrepo.ErrAlreadyBlocked) {
			return usecase.None{}, nil // a concurrent request blocked first
		}
		return usecase.None{}, err
	}

	uc.logger.WithContext(ctx).Warn("user auto-blocked", "userID", input.UserID, "count", count, "until", block.BlockedUntil)
	return usecase.None{}, nil
}
