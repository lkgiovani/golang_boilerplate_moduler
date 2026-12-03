package authrepo

import (
	"context"
	"time"

	"golang_boilerplate_module/internal/modules/auth/authdomain"
)

// VerificationTokenRepository stores the single-use email confirmation and
// password reset tokens, by digest (authdomain.HashToken). The Lock* methods
// load a token and lock it until the surrounding transaction ends (call them
// inside TxManager.WithinTx); they return ENOTFOUND when no token has that
// digest.
type VerificationTokenRepository interface {
	AddEmailToken(ctx context.Context, token *authdomain.EmailVerificationToken) error
	LockEmailToken(ctx context.Context, tokenHash string) (*authdomain.EmailVerificationToken, error)
	SaveEmailToken(ctx context.Context, token *authdomain.EmailVerificationToken) error
	// InvalidateEmailTokens spends every pending email token of the user.
	InvalidateEmailTokens(ctx context.Context, userID int64, at time.Time) error

	AddPasswordResetToken(ctx context.Context, token *authdomain.PasswordResetToken) error
	LockPasswordResetToken(ctx context.Context, tokenHash string) (*authdomain.PasswordResetToken, error)
	SavePasswordResetToken(ctx context.Context, token *authdomain.PasswordResetToken) error
	// InvalidatePasswordResetTokens spends every pending reset token of the user.
	InvalidatePasswordResetTokens(ctx context.Context, userID int64, at time.Time) error
}
