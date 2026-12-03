package authproviders

import (
	"fmt"
	"time"

	"golang_boilerplate_module/internal/config"
	"golang_boilerplate_module/internal/modules/auth/authdomain"
	"golang_boilerplate_module/internal/modules/auth/authdomain/authprovider"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// Token dates carry milliseconds (RFC 7519 allows fractional NumericDate).
// Revoking every token of a user compares iat with the revocation time; at
// whole seconds a token issued just before a password change, in the same
// second, would survive it. This is the only JWT user in the process.
func init() { jwt.TimePrecision = time.Millisecond }

// Values of the "typ" claim. Each validator accepts only its own type, so a
// refresh token never passes as an access token (and vice versa) even if
// both were signed with the same key.
const (
	accessTokenType  = "access"
	refreshTokenType = "refresh"
)

// accessClaims represents the JWT claims for an access token.
type accessClaims struct {
	Type          string `json:"typ"`
	UserID        int64  `json:"user_id"`
	Email         string `json:"email"`
	Admin         bool   `json:"admin"`
	EmailVerified bool   `json:"email_verified"`
	jwt.RegisteredClaims
}

// refreshClaims represents the JWT claims for a refresh token.
type refreshClaims struct {
	Type   string `json:"typ"`
	UserID int64  `json:"user_id"`
	jwt.RegisteredClaims
}

// JWTTokenProvider implements authprovider.TokenProvider using golang-jwt/v5.
type JWTTokenProvider struct {
	cfg config.JWTConfig
}

// NewJWTTokenProvider creates a new JWT-based token provider.
func NewJWTTokenProvider(cfg *config.Config) authprovider.TokenProvider {
	return &JWTTokenProvider{cfg: cfg.JWT}
}

// Issue signs an access token (short-lived, full claims) and a refresh token
// (long-lived, only user id and jti) and reports the refresh token metadata.
func (p *JWTTokenProvider) Issue(claims authdomain.TokenClaims) (*authdomain.IssuedTokens, error) {
	now := time.Now()
	accessLifetime := time.Duration(p.cfg.AccessExpiry) * time.Minute
	refreshExpiry := now.Add(time.Duration(p.cfg.RefreshExpiry) * 24 * time.Hour)
	refreshTokenID := uuid.New().String()

	access := jwt.NewWithClaims(jwt.SigningMethodHS256, accessClaims{
		Type:          accessTokenType,
		UserID:        claims.UserID,
		Email:         claims.Email,
		Admin:         claims.Admin,
		EmailVerified: claims.EmailVerified,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(accessLifetime)),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			Issuer:    p.cfg.Issuer,
			ID:        uuid.New().String(),
		},
	})
	accessToken, err := access.SignedString([]byte(p.cfg.AccessSecret))
	if err != nil {
		return nil, fmt.Errorf("failed to sign access token: %w", err)
	}

	refresh := jwt.NewWithClaims(jwt.SigningMethodHS256, refreshClaims{
		Type:   refreshTokenType,
		UserID: claims.UserID,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(refreshExpiry),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			Issuer:    p.cfg.Issuer,
			ID:        refreshTokenID,
		},
	})
	refreshToken, err := refresh.SignedString([]byte(p.cfg.RefreshSecret))
	if err != nil {
		return nil, fmt.Errorf("failed to sign refresh token: %w", err)
	}

	return &authdomain.IssuedTokens{
		AccessToken:      accessToken,
		AccessExpiresIn:  accessLifetime,
		RefreshToken:     refreshToken,
		RefreshTokenID:   refreshTokenID,
		RefreshExpiresAt: refreshExpiry,
	}, nil
}

// AccessTokenLifetime is how long a freshly issued access token is valid.
func (p *JWTTokenProvider) AccessTokenLifetime() time.Duration {
	return time.Duration(p.cfg.AccessExpiry) * time.Minute
}

// ValidateAccessToken parses and validates an access token, returning the
// embedded claims. It enforces HS256 signing method, expiry, and issuer.
func (p *JWTTokenProvider) ValidateAccessToken(tokenString string) (*authdomain.TokenClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &accessClaims{}, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return []byte(p.cfg.AccessSecret), nil
	},
		jwt.WithIssuer(p.cfg.Issuer),
		jwt.WithExpirationRequired(),
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
	)
	if err != nil {
		return nil, fmt.Errorf("invalid access token: %w", err)
	}

	claims, ok := token.Claims.(*accessClaims)
	if !ok || !token.Valid || claims.Type != accessTokenType || claims.ID == "" || claims.IssuedAt == nil {
		return nil, fmt.Errorf("invalid access token claims")
	}

	out := &authdomain.TokenClaims{
		UserID:        claims.UserID,
		Email:         claims.Email,
		Admin:         claims.Admin,
		TokenID:       claims.ID,
		EmailVerified: claims.EmailVerified,
		IssuedAt:      claims.IssuedAt.Time,
	}
	if claims.ExpiresAt != nil {
		out.ExpiresAt = claims.ExpiresAt.Time
	}
	return out, nil
}

// ValidateRefreshToken parses and validates a refresh token, returning the
// user ID and token ID (jti). It enforces HS256 signing, expiry, and issuer.
func (p *JWTTokenProvider) ValidateRefreshToken(tokenString string) (*authdomain.RefreshClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &refreshClaims{}, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return []byte(p.cfg.RefreshSecret), nil
	},
		jwt.WithIssuer(p.cfg.Issuer),
		jwt.WithExpirationRequired(),
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
	)
	if err != nil {
		return nil, fmt.Errorf("invalid refresh token: %w", err)
	}

	claims, ok := token.Claims.(*refreshClaims)
	if !ok || !token.Valid || claims.Type != refreshTokenType {
		return nil, fmt.Errorf("invalid refresh token claims")
	}

	return &authdomain.RefreshClaims{UserID: claims.UserID, TokenID: claims.ID}, nil
}
