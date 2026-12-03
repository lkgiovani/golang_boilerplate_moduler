package authusecases

import (
	"context"
	"time"

	"golang_boilerplate_module/internal/modules/auth/authdomain"
	"golang_boilerplate_module/internal/modules/auth/authdomain/authprovider"
	"golang_boilerplate_module/internal/modules/auth/authdomain/authrepo"
	"golang_boilerplate_module/internal/modules/users/userscontract"
	"golang_boilerplate_module/internal/shared/application/usecase"
	"golang_boilerplate_module/internal/shared/domain/errs"
	"golang_boilerplate_module/internal/shared/domain/providers"
)

// ResetPasswordInput holds the reset token and the new password.
type ResetPasswordInput struct {
	Token       string
	NewPassword string
}

// ResetPasswordUseCase spends a password reset token and sets the new
// password, atomically: if the password is rejected the token stays usable.
// It also spends the other pending reset tokens and ends every session: the
// owner recovering the account must evict whoever took it.
type ResetPasswordUseCase struct {
	verifications authrepo.VerificationTokenRepository
	accounts      userscontract.Accounts
	revoker       sessionRevoker
	tx            providers.TxManager
	logger        providers.LoggerProvider
}

func NewResetPasswordUseCase(
	verifications authrepo.VerificationTokenRepository,
	accounts userscontract.Accounts,
	tokens authprovider.TokenProvider,
	blacklist authprovider.TokenBlacklist,
	refreshTokens authrepo.RefreshTokenRepository,
	tx providers.TxManager,
	logger providers.LoggerProvider,
) usecase.UseCase[ResetPasswordInput, usecase.None] {
	return &ResetPasswordUseCase{
		verifications: verifications,
		accounts:      accounts,
		revoker:       sessionRevoker{tokens: tokens, blacklist: blacklist, refreshTokens: refreshTokens},
		tx:            tx,
		logger:        logger,
	}
}

func (uc *ResetPasswordUseCase) Execute(ctx context.Context, input ResetPasswordInput) (usecase.None, error) {
	if input.Token == "" || input.NewPassword == "" {
		return usecase.None{}, authdomain.MissingResetFields()
	}

	now := time.Now()
	var userID int64
	err := uc.tx.WithinTx(ctx, func(ctx context.Context) error {
		token, err := uc.verifications.LockPasswordResetToken(ctx, authdomain.HashToken(input.Token))
		if errs.IsNotFound(err) {
			return authdomain.InvalidOrExpiredVerificationToken()
		}
		if err != nil {
			return err
		}
		if err := token.Consume(now); err != nil {
			return err
		}
		if err := uc.verifications.SavePasswordResetToken(ctx, token); err != nil {
			return err
		}
		userID = token.UserID()
		if err := uc.accounts.ResetPassword(ctx, userID, input.NewPassword); err != nil {
			return err
		}
		if err := uc.verifications.InvalidatePasswordResetTokens(ctx, userID, now); err != nil {
			return err
		}
		return uc.revoker.revokeRefreshTokens(ctx, userID, now)
	})
	if err != nil {
		return usecase.None{}, err
	}

	if err := uc.revoker.revokeAccessTokens(ctx, userID, now); err != nil {
		uc.logger.WithContext(ctx).Error("failed to revoke access tokens after a password reset", "userId", userID)
	}
	return usecase.None{}, nil
}
