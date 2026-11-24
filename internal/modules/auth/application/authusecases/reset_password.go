package authusecases

import (
	"context"
	"time"

	"golang_boilerplate_module/internal/modules/auth/authdomain"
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
type ResetPasswordUseCase struct {
	verifications authrepo.VerificationTokenRepository
	accounts      userscontract.Accounts
	tx            providers.TxManager
}

func NewResetPasswordUseCase(
	verifications authrepo.VerificationTokenRepository,
	accounts userscontract.Accounts,
	tx providers.TxManager,
) usecase.UseCase[ResetPasswordInput, usecase.None] {
	return &ResetPasswordUseCase{verifications: verifications, accounts: accounts, tx: tx}
}

func (uc *ResetPasswordUseCase) Execute(ctx context.Context, input ResetPasswordInput) (usecase.None, error) {
	if input.Token == "" || input.NewPassword == "" {
		return usecase.None{}, authdomain.MissingResetFields()
	}

	err := uc.tx.WithinTx(ctx, func(ctx context.Context) error {
		token, err := uc.verifications.LockPasswordResetToken(ctx, input.Token)
		if errs.IsNotFound(err) {
			return authdomain.InvalidOrExpiredVerificationToken()
		}
		if err != nil {
			return err
		}
		if err := token.Consume(time.Now()); err != nil {
			return err
		}
		if err := uc.verifications.SavePasswordResetToken(ctx, token); err != nil {
			return err
		}
		return uc.accounts.ResetPassword(ctx, token.UserID(), input.NewPassword)
	})
	return usecase.None{}, err
}
