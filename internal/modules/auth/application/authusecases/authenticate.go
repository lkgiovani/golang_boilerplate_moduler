package authusecases

import (
	"context"

	"golang_boilerplate_module/internal/modules/auth/authdomain"
	"golang_boilerplate_module/internal/modules/auth/authdomain/authprovider"
	"golang_boilerplate_module/internal/modules/security/securitycontract"
	"golang_boilerplate_module/internal/modules/users/userscontract"
	"golang_boilerplate_module/internal/shared/application/usecase"
	"golang_boilerplate_module/internal/shared/domain/errs"
)

// AuthenticateInput carries the raw access token of a request.
type AuthenticateInput struct {
	AccessToken string
}

// AuthenticateUseCase turns an access token into the identity of the caller.
// It is what the HTTP middleware runs on every protected request.
//
// The token only proves who the caller is. What the caller may do (admin,
// active) is read from the account as it is now: a token signed before a
// demotion or a deactivation must not keep those rights.
type AuthenticateUseCase struct {
	tokens    authprovider.TokenProvider
	blacklist authprovider.TokenBlacklist
	blocks    securitycontract.BlockChecker
	accounts  userscontract.Accounts
}

func NewAuthenticateUseCase(
	tokens authprovider.TokenProvider,
	blacklist authprovider.TokenBlacklist,
	blocks securitycontract.BlockChecker,
	accounts userscontract.Accounts,
) usecase.UseCase[AuthenticateInput, authdomain.TokenClaims] {
	return &AuthenticateUseCase{tokens: tokens, blacklist: blacklist, blocks: blocks, accounts: accounts}
}

func (uc *AuthenticateUseCase) Execute(ctx context.Context, input AuthenticateInput) (authdomain.TokenClaims, error) {
	if input.AccessToken == "" {
		return authdomain.TokenClaims{}, authdomain.MissingAuthToken()
	}

	claims, err := uc.tokens.ValidateAccessToken(input.AccessToken)
	if err != nil {
		return authdomain.TokenClaims{}, authdomain.InvalidOrExpiredAuthToken()
	}

	revoked, err := uc.blacklist.IsRevoked(ctx, claims.TokenID)
	if err != nil {
		return authdomain.TokenClaims{}, authdomain.FailedToCheckBlacklist()
	}
	if revoked {
		return authdomain.TokenClaims{}, authdomain.TokenRevoked()
	}

	revokedBefore, found, err := uc.blacklist.UserRevokedBefore(ctx, claims.UserID)
	if err != nil {
		return authdomain.TokenClaims{}, authdomain.FailedToCheckBlacklist()
	}
	if found && claims.IssuedAt.UnixMilli() < revokedBefore.UnixMilli() {
		return authdomain.TokenClaims{}, authdomain.TokenRevoked()
	}

	account, err := uc.accounts.Get(ctx, claims.UserID)
	if errs.IsNotFound(err) {
		return authdomain.TokenClaims{}, authdomain.InvalidOrExpiredAuthToken()
	}
	if err != nil {
		return authdomain.TokenClaims{}, err
	}
	if !account.Active {
		return authdomain.TokenClaims{}, authdomain.AccountDisabled()
	}

	if err := ensureNotBlocked(ctx, uc.blocks, claims.UserID); err != nil {
		return authdomain.TokenClaims{}, err
	}

	claims.Admin = account.Admin
	claims.Email = account.Email
	claims.EmailVerified = account.EmailVerified
	return *claims, nil
}
