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
)

// ForgotPasswordInput holds the email requesting a reset.
type ForgotPasswordInput struct {
	Email string
}

// ForgotPasswordUseCase creates a password reset token and emails the link.
// Unknown emails succeed silently so the endpoint cannot be used to find out
// which accounts exist.
type ForgotPasswordUseCase struct {
	accounts      userscontract.Accounts
	verifications authrepo.VerificationTokenRepository
	mailer        authprovider.VerificationMailer
}

func NewForgotPasswordUseCase(
	accounts userscontract.Accounts,
	verifications authrepo.VerificationTokenRepository,
	mailer authprovider.VerificationMailer,
) usecase.UseCase[ForgotPasswordInput, usecase.None] {
	return &ForgotPasswordUseCase{accounts: accounts, verifications: verifications, mailer: mailer}
}

func (uc *ForgotPasswordUseCase) Execute(ctx context.Context, input ForgotPasswordInput) (usecase.None, error) {
	if input.Email == "" {
		return usecase.None{}, authdomain.MissingForgotEmail()
	}

	account, err := uc.accounts.GetByEmail(ctx, input.Email)
	if errs.IsNotFound(err) {
		return usecase.None{}, nil
	}
	if err != nil {
		return usecase.None{}, err
	}

	resetToken, err := generateSecureToken()
	if err != nil {
		return usecase.None{}, authdomain.FailedToGenerateResetToken()
	}
	if err := uc.verifications.AddPasswordResetToken(ctx, authdomain.NewPasswordResetToken(account.ID, account.Email, resetToken, time.Now())); err != nil {
		return usecase.None{}, err
	}

	recipient := authprovider.Recipient{Name: account.Name, Email: account.Email}
	if err := uc.mailer.SendPasswordReset(ctx, recipient, resetToken); err != nil {
		return usecase.None{}, authdomain.FailedToSendResetEmail()
	}
	return usecase.None{}, nil
}
