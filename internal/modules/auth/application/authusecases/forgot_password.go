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

// ForgotPasswordInput holds the email requesting a reset.
type ForgotPasswordInput struct {
	Email string
}

// ForgotPasswordUseCase creates a password reset token and emails the link.
//
// The answer must not tell whether the email has an account: not by its
// content, its status nor its timing. So the request only validates its
// input; the lookup, the token and the email happen in the background.
type ForgotPasswordUseCase struct {
	accounts      userscontract.Accounts
	verifications authrepo.VerificationTokenRepository
	mailer        authprovider.VerificationMailer
	tasks         providers.BackgroundRunner
}

func NewForgotPasswordUseCase(
	accounts userscontract.Accounts,
	verifications authrepo.VerificationTokenRepository,
	mailer authprovider.VerificationMailer,
	tasks providers.BackgroundRunner,
) usecase.UseCase[ForgotPasswordInput, usecase.None] {
	return &ForgotPasswordUseCase{accounts: accounts, verifications: verifications, mailer: mailer, tasks: tasks}
}

func (uc *ForgotPasswordUseCase) Execute(ctx context.Context, input ForgotPasswordInput) (usecase.None, error) {
	if input.Email == "" {
		return usecase.None{}, authdomain.MissingForgotEmail()
	}
	email := input.Email
	uc.tasks.Go(ctx, "auth.send_password_reset", func(ctx context.Context) error {
		return uc.sendReset(ctx, email)
	})
	return usecase.None{}, nil
}

func (uc *ForgotPasswordUseCase) sendReset(ctx context.Context, email string) error {
	account, err := uc.accounts.GetByEmail(ctx, email)
	if errs.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !account.Active {
		return nil
	}

	resetToken, err := generateSecureToken()
	if err != nil {
		return authdomain.FailedToGenerateResetToken()
	}
	if err := uc.verifications.AddPasswordResetToken(ctx, authdomain.NewPasswordResetToken(account.ID, account.Email, resetToken, time.Now())); err != nil {
		return err
	}
	recipient := authprovider.Recipient{Name: account.Name, Email: account.Email}
	if err := uc.mailer.SendPasswordReset(ctx, recipient, resetToken); err != nil {
		return authdomain.FailedToSendResetEmail()
	}
	return nil
}
