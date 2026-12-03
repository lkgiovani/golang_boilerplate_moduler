package authusecases

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"time"

	"golang_boilerplate_module/internal/modules/auth/authdomain"
	"golang_boilerplate_module/internal/modules/auth/authdomain/authprovider"
	"golang_boilerplate_module/internal/modules/auth/authdomain/authrepo"
	"golang_boilerplate_module/internal/modules/security/securitycontract"
	"golang_boilerplate_module/internal/modules/users/userscontract"
)

// ClientInfo identifies the device a session is created from.
type ClientInfo struct {
	DeviceID  string
	UserAgent string
	IPAddress string
}

// TokensOutput is the token pair handed to the client.
type TokensOutput struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    int64 // seconds
}

// SessionOutput is the result of a successful sign-in or registration.
type SessionOutput struct {
	Account userscontract.Account
	Tokens  TokensOutput
	// PendingVerification is true when no session was opened because the
	// email must be confirmed first; Tokens is then empty.
	PendingVerification bool
}

// Policy is the sign-in policy of the deployment.
type Policy struct {
	// RequireEmailVerification withholds sessions from accounts that have
	// not confirmed their email.
	RequireEmailVerification bool
}

// sessionRevoker ends every session of a user: refresh tokens in the
// database and access tokens through the blacklist.
type sessionRevoker struct {
	tokens        authprovider.TokenProvider
	blacklist     authprovider.TokenBlacklist
	refreshTokens authrepo.RefreshTokenRepository
}

// revokeRefreshTokens is the database part; run it in the transaction that
// changes the credentials.
func (r sessionRevoker) revokeRefreshTokens(ctx context.Context, userID int64, now time.Time) error {
	return r.refreshTokens.RevokeAllForUser(ctx, userID, now)
}

// revokeAccessTokens rejects every access token of the user issued before now.
func (r sessionRevoker) revokeAccessTokens(ctx context.Context, userID int64, now time.Time) error {
	if err := r.blacklist.RevokeUser(ctx, userID, now, r.tokens.AccessTokenLifetime()); err != nil {
		return authdomain.FailedToBlacklistToken()
	}
	return nil
}

// sessionIssuer signs a token pair for an account and tracks its refresh
// token. It is shared by registration, login and refresh.
type sessionIssuer struct {
	tokens        authprovider.TokenProvider
	refreshTokens authrepo.RefreshTokenRepository
}

// issue signs the tokens and stores the refresh token. When previous is not
// nil the new refresh token continues its family; otherwise a new one starts.
func (s sessionIssuer) issue(ctx context.Context, account userscontract.Account, client ClientInfo, previous *authdomain.RefreshToken, now time.Time) (TokensOutput, error) {
	issued, err := s.tokens.Issue(authdomain.TokenClaims{
		UserID:        account.ID,
		Email:         account.Email,
		Admin:         account.Admin,
		EmailVerified: account.EmailVerified,
	})
	if err != nil {
		return TokensOutput{}, authdomain.FailedToGenerateTokens()
	}

	params := authdomain.RefreshTokenParams{
		UserID:    account.ID,
		UserEmail: account.Email,
		DeviceID:  client.DeviceID,
		JTI:       issued.RefreshTokenID,
		RawToken:  issued.RefreshToken,
		ExpiresAt: issued.RefreshExpiresAt,
		UserAgent: client.UserAgent,
		IPAddress: client.IPAddress,
	}
	var refreshToken *authdomain.RefreshToken
	if previous != nil {
		refreshToken = previous.Successor(params, now)
	} else {
		refreshToken = authdomain.IssueRefreshToken(params, now)
	}
	if err := s.refreshTokens.Add(ctx, refreshToken); err != nil {
		return TokensOutput{}, err
	}

	return TokensOutput{
		AccessToken:  issued.AccessToken,
		RefreshToken: issued.RefreshToken,
		ExpiresIn:    int64(issued.AccessExpiresIn.Seconds()),
	}, nil
}

// ensureNotBlocked rejects accounts under a security block.
func ensureNotBlocked(ctx context.Context, blocks securitycontract.BlockChecker, userID int64) error {
	status, err := blocks.IsBlocked(ctx, userID)
	if err != nil {
		return err
	}
	if status.Blocked {
		return authdomain.AccountBlocked(status.Reason)
	}
	return nil
}

const secureTokenBytes = 32

// generateSecureToken returns a 64-char hex string backed by crypto/rand.
func generateSecureToken() (string, error) {
	b := make([]byte, secureTokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
