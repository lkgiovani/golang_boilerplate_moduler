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
	ValidateAccessToken(token string) (*authdomain.TokenClaims, error)
	ValidateRefreshToken(token string) (*authdomain.RefreshClaims, error)
}

// TokenBlacklist remembers access tokens revoked before their expiry.
type TokenBlacklist interface {
	// Revoke rejects tokenID for ttl (the remaining lifetime of the token).
	Revoke(ctx context.Context, tokenID string, ttl time.Duration) error
	IsRevoked(ctx context.Context, tokenID string) (bool, error)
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
