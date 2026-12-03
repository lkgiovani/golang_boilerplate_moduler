package authusecases

import (
	"context"
	"time"

	"golang_boilerplate_module/internal/modules/auth/authdomain"
	"golang_boilerplate_module/internal/modules/auth/authdomain/authprovider"
	"golang_boilerplate_module/internal/modules/auth/authdomain/authrepo"
	"golang_boilerplate_module/internal/modules/security/securitycontract"
	"golang_boilerplate_module/internal/modules/users/userscontract"
	"golang_boilerplate_module/internal/shared/application/usecase"
	"golang_boilerplate_module/internal/shared/domain/providers"
)

// LoginInput holds the data required to authenticate a user.
type LoginInput struct {
	Email    string
	Password string
	Client   ClientInfo
}

// LoginUseCase verifies credentials and opens a new session (a new refresh
// token family).
type LoginUseCase struct {
	accounts userscontract.Accounts
	blocks   securitycontract.BlockChecker
	sessions sessionIssuer
	policy   Policy
	logger   providers.LoggerProvider
}

func NewLoginUseCase(
	accounts userscontract.Accounts,
	blocks securitycontract.BlockChecker,
	tokens authprovider.TokenProvider,
	refreshTokens authrepo.RefreshTokenRepository,
	policy Policy,
	logger providers.LoggerProvider,
) usecase.UseCase[LoginInput, SessionOutput] {
	return &LoginUseCase{
		accounts: accounts,
		blocks:   blocks,
		sessions: sessionIssuer{tokens: tokens, refreshTokens: refreshTokens},
		policy:   policy,
		logger:   logger,
	}
}

func (uc *LoginUseCase) Execute(ctx context.Context, input LoginInput) (SessionOutput, error) {
	if input.Email == "" || input.Password == "" {
		return SessionOutput{}, authdomain.MissingCredentials()
	}

	account, err := uc.accounts.Authenticate(ctx, input.Email, input.Password)
	if err != nil {
		return SessionOutput{}, err
	}
	if err := ensureNotBlocked(ctx, uc.blocks, account.ID); err != nil {
		return SessionOutput{}, err
	}
	if uc.policy.RequireEmailVerification && !account.EmailVerified {
		return SessionOutput{}, authdomain.EmailNotVerified()
	}

	now := time.Now()
	tokens, err := uc.sessions.issue(ctx, account, input.Client, nil, now)
	if err != nil {
		return SessionOutput{}, err
	}

	// Last access is informational: failing to store it must not fail the login.
	if err := uc.accounts.RecordAccess(ctx, account.ID, now); err != nil {
		uc.logger.WithContext(ctx).Warn("failed to update last access time", "userId", account.ID, "error", err.Error())
	}

	return SessionOutput{Account: account, Tokens: tokens}, nil
}
