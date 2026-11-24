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

// LogoutUseCase revokes the current access token and every refresh token of
// the user.
type LogoutUseCase struct {
	blacklist     authprovider.TokenBlacklist
	refreshTokens authrepo.RefreshTokenRepository
}

func NewLogoutUseCase(blacklist authprovider.TokenBlacklist, refreshTokens authrepo.RefreshTokenRepository) usecase.UseCase[LogoutInput, usecase.None] {
	return &LogoutUseCase{blacklist: blacklist, refreshTokens: refreshTokens}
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

	if err := uc.refreshTokens.RevokeAllForUser(ctx, input.UserID, now); err != nil {
		return usecase.None{}, err
	}
	return usecase.None{}, nil
}
