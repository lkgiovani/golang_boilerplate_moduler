package authdomain

import (
	"crypto/sha256"
	"encoding/hex"
	"time"
)

// TokenClaims are the claims carried by an access token.
type TokenClaims struct {
	UserID        int64
	Email         string
	Admin         bool
	EmailVerified bool
	TokenID       string
	ExpiresAt     time.Time
}

// RefreshClaims are the claims carried by a refresh token.
type RefreshClaims struct {
	UserID  int64
	TokenID string
}

// IssuedTokens is a freshly signed access + refresh pair with the metadata
// the application needs to track the refresh token.
type IssuedTokens struct {
	AccessToken      string
	AccessExpiresIn  time.Duration
	RefreshToken     string
	RefreshTokenID   string
	RefreshExpiresAt time.Time
}

// HashToken returns the digest under which a raw token is stored. Raw
// refresh tokens are never persisted.
func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
