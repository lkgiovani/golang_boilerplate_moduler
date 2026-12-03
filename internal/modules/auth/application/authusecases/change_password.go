package authusecases

import (
	"context"
	"time"

	"golang_boilerplate_module/internal/modules/auth/authdomain"
	"golang_boilerplate_module/internal/modules/auth/authdomain/authprovider"
	"golang_boilerplate_module/internal/modules/auth/authdomain/authrepo"
	"golang_boilerplate_module/internal/modules/users/userscontract"
	"golang_boilerplate_module/internal/shared/application/usecase"
	"golang_boilerplate_module/internal/shared/domain/providers"
)

// ChangePasswordInput holds the current and new passwords of an
// authenticated user.
type ChangePasswordInput struct {
	UserID          int64
	CurrentPassword string
	NewPassword     string
}

// ChangePasswordUseCase replaces the password of the authenticated user and
// ends every session, the current one included: a password change is how a
// user evicts whoever else holds a session.
type ChangePasswordUseCase struct {
	accounts      userscontract.Accounts
	verifications authrepo.VerificationTokenRepository
	revoker       sessionRevoker
	tx            providers.TxManager
	logger        providers.LoggerProvider
}

func NewChangePasswordUseCase(
	accounts userscontract.Accounts,
	verifications authrepo.VerificationTokenRepository,
	tokens authprovider.TokenProvider,
	blacklist authprovider.TokenBlacklist,
	refreshTokens authrepo.RefreshTokenRepository,
	tx providers.TxManager,
	logger providers.LoggerProvider,
) usecase.UseCase[ChangePasswordInput, usecase.None] {
	return &ChangePasswordUseCase{
		accounts:      accounts,
		verifications: verifications,
		revoker:       sessionRevoker{tokens: tokens, blacklist: blacklist, refreshTokens: refreshTokens},
		tx:            tx,
		logger:        logger,
	}
}

func (uc *ChangePasswordUseCase) Execute(ctx context.Context, input ChangePasswordInput) (usecase.None, error) {
	if input.CurrentPassword == "" || input.NewPassword == "" {
		return usecase.None{}, authdomain.MissingPasswordFields()
	}

	now := time.Now()
	err := uc.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := uc.accounts.ChangePassword(ctx, input.UserID, input.CurrentPassword, input.NewPassword); err != nil {
			return err
		}
		if err := uc.verifications.InvalidatePasswordResetTokens(ctx, input.UserID, now); err != nil {
			return err
		}
		return uc.revoker.revokeRefreshTokens(ctx, input.UserID, now)
	})
	if err != nil {
		return usecase.None{}, err
	}

	// The password is already changed and the refresh tokens are gone. If
	// the blacklist is unreachable the remaining access tokens still expire
	// on their own, so the failure is logged, not returned.
	if err := uc.revoker.revokeAccessTokens(ctx, input.UserID, now); err != nil {
		uc.logger.WithContext(ctx).Error("failed to revoke access tokens after a password change", "userId", input.UserID)
	}
	return usecase.None{}, nil
}
