package authrepo

import (
	"context"
	"time"

	"golang_boilerplate_module/internal/modules/auth/authdomain"

	"github.com/google/uuid"
)

// RefreshTokenRepository stores the refresh token rotation chains.
type RefreshTokenRepository interface {
	Add(ctx context.Context, token *authdomain.RefreshToken) error
	Save(ctx context.Context, token *authdomain.RefreshToken) error
	// LockByTokenHash loads a token and locks it until the surrounding
	// transaction ends, so concurrent exchanges of the same token are
	// serialized. Must be called inside TxManager.WithinTx.
	// Returns ENOTFOUND when no token has that hash.
	LockByTokenHash(ctx context.Context, tokenHash string) (*authdomain.RefreshToken, error)
	RevokeFamily(ctx context.Context, familyID uuid.UUID, at time.Time) error
	RevokeAllForUser(ctx context.Context, userID int64, at time.Time) error
}
