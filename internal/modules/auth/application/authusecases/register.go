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

// RegisterUseCase creates the account, opens its first session and sends the
// email confirmation link.
type RegisterUseCase struct {
	accounts      userscontract.Accounts
	sessions      sessionIssuer
	verifications authrepo.VerificationTokenRepository
	mailer        authprovider.VerificationMailer
	tx            providers.TxManager
	logger        providers.LoggerProvider
}

func NewRegisterUseCase(
	accounts userscontract.Accounts,
	tokens authprovider.TokenProvider,
	refreshTokens authrepo.RefreshTokenRepository,
	verifications authrepo.VerificationTokenRepository,
	mailer authprovider.VerificationMailer,
	tx providers.TxManager,
	logger providers.LoggerProvider,
) usecase.UseCase[RegisterInput, SessionOutput] {
	return &RegisterUseCase{
		accounts:      accounts,
		sessions:      sessionIssuer{tokens: tokens, refreshTokens: refreshTokens},
		verifications: verifications,
		mailer:        mailer,
		tx:            tx,
		logger:        logger,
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

		tokens, err := uc.sessions.issue(ctx, account, input.Client, nil, now)
		if err != nil {
			return err
		}

		if err := uc.verifications.AddEmailToken(ctx, authdomain.NewEmailVerificationToken(account.ID, account.Email, confirmationToken, now)); err != nil {
			return err
		}

		out = SessionOutput{Account: account, Tokens: tokens}
		return nil
	})
	if err != nil {
		return SessionOutput{}, err
	}

	// The email goes out only after the commit; a broken SMTP must not undo
	// the registration, so the failure is logged and swallowed.
	recipient := authprovider.Recipient{Name: out.Account.Name, Email: out.Account.Email}
	if err := uc.mailer.SendEmailConfirmation(ctx, recipient, confirmationToken); err != nil {
		uc.logger.WithContext(ctx).Warn("failed to send verification email", "userId", out.Account.ID, "error", err.Error())
	}

	return out, nil
}
