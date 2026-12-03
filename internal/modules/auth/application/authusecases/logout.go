package authusecases

import (
	"context"
	"time"

	"golang_boilerplate_module/internal/modules/auth/authdomain"
	"golang_boilerplate_module/internal/modules/auth/authdomain/authprovider"
	"golang_boilerplate_module/internal/modules/auth/authdomain/authrepo"
	"golang_boilerplate_module/internal/shared/application/usecase"
)

// LogoutInput identifies the session being closed; the values come from the
// authenticated principal.
type LogoutInput struct {
	UserID         int64
	TokenID        string
	TokenExpiresAt time.Time
}

// LogoutUseCase signs the user out everywhere: the current access token,
// every refresh token and every access token issued before now.
type LogoutUseCase struct {
	blacklist authprovider.TokenBlacklist
	revoker   sessionRevoker
}

func NewLogoutUseCase(
	tokens authprovider.TokenProvider,
	blacklist authprovider.TokenBlacklist,
	refreshTokens authrepo.RefreshTokenRepository,
) usecase.UseCase[LogoutInput, usecase.None] {
	return &LogoutUseCase{
		blacklist: blacklist,
		revoker:   sessionRevoker{tokens: tokens, blacklist: blacklist, refreshTokens: refreshTokens},
	}
}

func (uc *LogoutUseCase) Execute(ctx context.Context, input LogoutInput) (usecase.None, error) {
	if input.UserID == 0 || input.TokenID == "" {
		return usecase.None{}, authdomain.MissingLogoutFields()
	}

	now := time.Now()

	// The access token stays blacklisted for as long as it would still be valid.
	if ttl := input.TokenExpiresAt.Sub(now); ttl > 0 {
		if err := uc.blacklist.Revoke(ctx, input.TokenID, ttl); err != nil {
			return usecase.None{}, authdomain.FailedToBlacklistToken()
		}
	}
	if err := uc.revoker.revokeRefreshTokens(ctx, input.UserID, now); err != nil {
		return usecase.None{}, err
	}
	if err := uc.revoker.revokeAccessTokens(ctx, input.UserID, now); err != nil {
		return usecase.None{}, err
	}
	return usecase.None{}, nil
}
