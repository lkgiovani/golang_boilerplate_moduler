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

// ConfirmEmailInput holds the token submitted by the user.
type ConfirmEmailInput struct {
	Token string
}

// ConfirmEmailUseCase spends an email verification token and marks the
// account email as verified, atomically.
type ConfirmEmailUseCase struct {
	verifications authrepo.VerificationTokenRepository
	accounts      userscontract.Accounts
	tx            providers.TxManager
}

func NewConfirmEmailUseCase(
	verifications authrepo.VerificationTokenRepository,
	accounts userscontract.Accounts,
	tx providers.TxManager,
) usecase.UseCase[ConfirmEmailInput, usecase.None] {
	return &ConfirmEmailUseCase{verifications: verifications, accounts: accounts, tx: tx}
}

func (uc *ConfirmEmailUseCase) Execute(ctx context.Context, input ConfirmEmailInput) (usecase.None, error) {
	if input.Token == "" {
		return usecase.None{}, authdomain.MissingToken()
	}

	err := uc.tx.WithinTx(ctx, func(ctx context.Context) error {
		token, err := uc.verifications.LockEmailToken(ctx, authdomain.HashToken(input.Token))
		if errs.IsNotFound(err) {
			return authdomain.InvalidOrExpiredVerificationToken()
		}
		if err != nil {
			return err
		}
		if err := token.Consume(time.Now()); err != nil {
			return err
		}
		if err := uc.verifications.SaveEmailToken(ctx, token); err != nil {
			return err
		}
		return uc.accounts.ConfirmEmail(ctx, token.UserID())
	})
	return usecase.None{}, err
}
