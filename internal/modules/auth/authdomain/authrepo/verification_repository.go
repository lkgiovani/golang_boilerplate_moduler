package authrepo

import (
	"context"

	"golang_boilerplate_module/internal/modules/auth/authdomain"
)

// VerificationTokenRepository stores the single-use email confirmation and
// password reset tokens. The Lock* methods load a token and lock it until
// the surrounding transaction ends (call them inside TxManager.WithinTx);
// they return ENOTFOUND when the token does not exist.
type VerificationTokenRepository interface {
	AddEmailToken(ctx context.Context, token *authdomain.EmailVerificationToken) error
	LockEmailToken(ctx context.Context, token string) (*authdomain.EmailVerificationToken, error)
	SaveEmailToken(ctx context.Context, token *authdomain.EmailVerificationToken) error

	AddPasswordResetToken(ctx context.Context, token *authdomain.PasswordResetToken) error
	LockPasswordResetToken(ctx context.Context, token string) (*authdomain.PasswordResetToken, error)
	SavePasswordResetToken(ctx context.Context, token *authdomain.PasswordResetToken) error
}
