package authprovider

import (
	"context"
	"time"

	"golang_boilerplate_module/internal/modules/auth/authdomain"
)

// TokenProvider signs and verifies the tokens of a session.
type TokenProvider interface {
	// Issue signs a new access + refresh pair for the given identity.
	Issue(claims authdomain.TokenClaims) (*authdomain.IssuedTokens, error)
	// ValidateAccessToken accepts access tokens only; a refresh token is
	// rejected even if it carries a valid signature.
	ValidateAccessToken(token string) (*authdomain.TokenClaims, error)
	// ValidateRefreshToken accepts refresh tokens only.
	ValidateRefreshToken(token string) (*authdomain.RefreshClaims, error)
	// AccessTokenLifetime is how long a freshly issued access token is valid.
	AccessTokenLifetime() time.Duration
}

// TokenBlacklist remembers access tokens revoked before their expiry.
type TokenBlacklist interface {
	// Revoke rejects tokenID for ttl (the remaining lifetime of the token).
	Revoke(ctx context.Context, tokenID string, ttl time.Duration) error
	IsRevoked(ctx context.Context, tokenID string) (bool, error)
	// RevokeUser rejects every access token of userID issued before at. ttl
	// must cover the lifetime of an access token.
	RevokeUser(ctx context.Context, userID int64, at time.Time, ttl time.Duration) error
	// UserRevokedBefore returns the instant set by the latest RevokeUser,
	// false when there is none in force.
	UserRevokedBefore(ctx context.Context, userID int64) (time.Time, bool, error)
}

// Recipient is who receives an account email.
type Recipient struct {
	Name  string
	Email string
}

// VerificationMailer delivers the links that carry single-use tokens.
type VerificationMailer interface {
	SendEmailConfirmation(ctx context.Context, to Recipient, token string) error
	SendPasswordReset(ctx context.Context, to Recipient, token string) error
}
