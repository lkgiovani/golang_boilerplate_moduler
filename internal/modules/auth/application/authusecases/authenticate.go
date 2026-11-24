package authusecases

import (
	"context"

	"golang_boilerplate_module/internal/modules/auth/authdomain"
	"golang_boilerplate_module/internal/modules/auth/authdomain/authprovider"
	"golang_boilerplate_module/internal/modules/security/securitycontract"
	"golang_boilerplate_module/internal/shared/application/usecase"
)

// AuthenticateInput carries the raw access token of a request.
type AuthenticateInput struct {
	AccessToken string
}

// AuthenticateUseCase turns an access token into the identity of the caller.
// It is what the HTTP middleware runs on every protected request.
type AuthenticateUseCase struct {
	tokens    authprovider.TokenProvider
	blacklist authprovider.TokenBlacklist
	blocks    securitycontract.BlockChecker
}

func NewAuthenticateUseCase(
	tokens authprovider.TokenProvider,
	blacklist authprovider.TokenBlacklist,
	blocks securitycontract.BlockChecker,
) usecase.UseCase[AuthenticateInput, authdomain.TokenClaims] {
	return &AuthenticateUseCase{tokens: tokens, blacklist: blacklist, blocks: blocks}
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

	if err := ensureNotBlocked(ctx, uc.blocks, claims.UserID); err != nil {
		return authdomain.TokenClaims{}, err
	}
	return *claims, nil
}
