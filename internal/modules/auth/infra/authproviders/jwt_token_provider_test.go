package authproviders

import (
	"testing"
	"time"

	"golang_boilerplate_module/internal/config"
	"golang_boilerplate_module/internal/modules/auth/authdomain"

	"github.com/golang-jwt/jwt/v5"
)

func testProvider() *JWTTokenProvider {
	return &JWTTokenProvider{cfg: config.JWTConfig{
		AccessSecret:  "Xq7vN2mK9pL4rT8wZ1cB6hJ3yF5dG0sA-access",
		RefreshSecret: "Rf3kW8nQ1zM6tY9uE2vC5xP7bH0jL4gS-refresh",
		AccessExpiry:  15,
		RefreshExpiry: 7,
		Issuer:        "test",
	}}
}

func TestJWT_IssuedAtCarriesMilliseconds(t *testing.T) {
	p := testProvider()
	before := time.Now()
	issued, err := p.Issue(authdomain.TokenClaims{UserID: 1})
	if err != nil {
		t.Fatal(err)
	}
	claims, err := p.ValidateAccessToken(issued.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	// The float round trip of a fractional NumericDate may drop up to 1 ms,
	// which only makes a revocation stricter. Whole seconds would be ~500 ms off.
	if claims.IssuedAt.Before(before.Add(-time.Millisecond)) || claims.IssuedAt.After(time.Now()) {
		t.Fatalf("iat %v lost precision (issued at %v)", claims.IssuedAt, before)
	}
}

// A refresh token is signed with another key and typed "refresh": it must
// never be accepted where an access token is expected, and vice versa.
func TestJWT_TokenTypesDoNotMix(t *testing.T) {
	p := testProvider()
	issued, _ := p.Issue(authdomain.TokenClaims{UserID: 1})
	if _, err := p.ValidateAccessToken(issued.RefreshToken); err == nil {
		t.Error("refresh token accepted as access token")
	}
	if _, err := p.ValidateRefreshToken(issued.AccessToken); err == nil {
		t.Error("access token accepted as refresh token")
	}

	// Same key, wrong type claim.
	forged := jwt.NewWithClaims(jwt.SigningMethodHS256, refreshClaims{Type: refreshTokenType, UserID: 1,
		RegisteredClaims: jwt.RegisteredClaims{ID: "x", IssuedAt: jwt.NewNumericDate(time.Now()), ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))}})
	raw, _ := forged.SignedString([]byte(p.cfg.AccessSecret))
	if _, err := p.ValidateAccessToken(raw); err == nil {
		t.Error("a token typed refresh passed as access token")
	}
}

func TestJWT_RejectsOtherAlgorithms(t *testing.T) {
	p := testProvider()
	claims := accessClaims{Type: accessTokenType, UserID: 1, Admin: true,
		RegisteredClaims: jwt.RegisteredClaims{ID: "x", IssuedAt: jwt.NewNumericDate(time.Now()), ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))}}

	none, _ := jwt.NewWithClaims(jwt.SigningMethodNone, claims).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if _, err := p.ValidateAccessToken(none); err == nil {
		t.Error("alg=none accepted")
	}
	hs512, _ := jwt.NewWithClaims(jwt.SigningMethodHS512, claims).SignedString([]byte(p.cfg.AccessSecret))
	if _, err := p.ValidateAccessToken(hs512); err == nil {
		t.Error("HS512 accepted; only HS256 is issued")
	}
}

func TestJWT_AccessTokenNeedsIDAndIssuedAt(t *testing.T) {
	p := testProvider()
	claims := accessClaims{Type: accessTokenType, UserID: 1,
		RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))}}
	raw, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(p.cfg.AccessSecret))
	if _, err := p.ValidateAccessToken(raw); err == nil {
		t.Error("a token without jti/iat cannot be revoked and must be refused")
	}
}
