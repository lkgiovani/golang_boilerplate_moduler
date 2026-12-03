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

// ResendVerificationInput holds the email whose confirmation link is resent.
type ResendVerificationInput struct {
	Email string
}

// ResendVerificationUseCase emails a new confirmation link and spends the
// previous ones. Like ForgotPassword, the answer is the same whatever the
// email: the work happens in the background.
type ResendVerificationUseCase struct {
	accounts      userscontract.Accounts
	verifications authrepo.VerificationTokenRepository
	mailer        authprovider.VerificationMailer
	tx            providers.TxManager
	tasks         providers.BackgroundRunner
}

func NewResendVerificationUseCase(
	accounts userscontract.Accounts,
	verifications authrepo.VerificationTokenRepository,
	mailer authprovider.VerificationMailer,
	tx providers.TxManager,
	tasks providers.BackgroundRunner,
) usecase.UseCase[ResendVerificationInput, usecase.None] {
	return &ResendVerificationUseCase{accounts: accounts, verifications: verifications, mailer: mailer, tx: tx, tasks: tasks}
}

func (uc *ResendVerificationUseCase) Execute(ctx context.Context, input ResendVerificationInput) (usecase.None, error) {
	if input.Email == "" {
		return usecase.None{}, authdomain.MissingForgotEmail()
	}
	email := input.Email
	uc.tasks.Go(ctx, "auth.resend_email_confirmation", func(ctx context.Context) error {
		return uc.resend(ctx, email)
	})
	return usecase.None{}, nil
}

func (uc *ResendVerificationUseCase) resend(ctx context.Context, email string) error {
	account, err := uc.accounts.GetByEmail(ctx, email)
	if errs.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if account.EmailVerified || !account.Active {
		return nil
	}

	token, err := generateSecureToken()
	if err != nil {
		return authdomain.FailedToGenerateVerificationToken()
	}
	now := time.Now()
	err = uc.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := uc.verifications.InvalidateEmailTokens(ctx, account.ID, now); err != nil {
			return err
		}
		return uc.verifications.AddEmailToken(ctx, authdomain.NewEmailVerificationToken(account.ID, account.Email, token, now))
	})
	if err != nil {
		return err
	}
	recipient := authprovider.Recipient{Name: account.Name, Email: account.Email}
	if err := uc.mailer.SendEmailConfirmation(ctx, recipient, token); err != nil {
		return authdomain.FailedToSendVerificationEmail()
	}
	return nil
}
