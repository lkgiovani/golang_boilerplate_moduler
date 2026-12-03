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

// RegisterInput holds the data required to register a new user.
type RegisterInput struct {
	Name     string
	Email    string
	Password string
	Client   ClientInfo
}

// RegisterUseCase creates the account and sends the email confirmation link.
// It opens the first session only when the policy does not require the
// email to be confirmed first: otherwise whoever registers someone else's
// address would hold a session on the account its owner later recovers.
type RegisterUseCase struct {
	accounts      userscontract.Accounts
	sessions      sessionIssuer
	verifications authrepo.VerificationTokenRepository
	mailer        authprovider.VerificationMailer
	tx            providers.TxManager
	tasks         providers.BackgroundRunner
	policy        Policy
}

func NewRegisterUseCase(
	accounts userscontract.Accounts,
	tokens authprovider.TokenProvider,
	refreshTokens authrepo.RefreshTokenRepository,
	verifications authrepo.VerificationTokenRepository,
	mailer authprovider.VerificationMailer,
	tx providers.TxManager,
	tasks providers.BackgroundRunner,
	policy Policy,
) usecase.UseCase[RegisterInput, SessionOutput] {
	return &RegisterUseCase{
		accounts:      accounts,
		sessions:      sessionIssuer{tokens: tokens, refreshTokens: refreshTokens},
		verifications: verifications,
		mailer:        mailer,
		tx:            tx,
		tasks:         tasks,
		policy:        policy,
	}
}

func (uc *RegisterUseCase) Execute(ctx context.Context, input RegisterInput) (SessionOutput, error) {
	if input.Name == "" || input.Email == "" || input.Password == "" {
		return SessionOutput{}, authdomain.MissingRegistrationFields()
	}

	confirmationToken, err := generateSecureToken()
	if err != nil {
		return SessionOutput{}, authdomain.FailedToGenerateVerificationToken()
	}

	var out SessionOutput
	now := time.Now()

	// Account, first session and confirmation token are created together or not at all.
	err = uc.tx.WithinTx(ctx, func(ctx context.Context) error {
		account, err := uc.accounts.Register(ctx, userscontract.RegisterInput{
			Name:     input.Name,
			Email:    input.Email,
			Password: input.Password,
		})
		if err != nil {
			return err
		}
		out = SessionOutput{Account: account, PendingVerification: uc.policy.RequireEmailVerification}

		if !out.PendingVerification {
			tokens, err := uc.sessions.issue(ctx, account, input.Client, nil, now)
			if err != nil {
				return err
			}
			out.Tokens = tokens
		}

		return uc.verifications.AddEmailToken(ctx, authdomain.NewEmailVerificationToken(account.ID, account.Email, confirmationToken, now))
	})
	if err != nil {
		return SessionOutput{}, err
	}

	// The email goes out only after the commit and off the request: a broken
	// or slow SMTP server must neither undo nor delay the registration.
	recipient := authprovider.Recipient{Name: out.Account.Name, Email: out.Account.Email}
	uc.tasks.Go(ctx, "auth.send_email_confirmation", func(ctx context.Context) error {
		return uc.mailer.SendEmailConfirmation(ctx, recipient, confirmationToken)
	})

	return out, nil
}
