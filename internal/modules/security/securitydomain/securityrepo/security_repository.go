package securityrepo

import (
	"context"
	"errors"
	"time"

	"golang_boilerplate_module/internal/modules/security/securitydomain"
)

// ErrAlreadyBlocked signals that the user already has an active block
// (a concurrent BlockUser won the race).
var ErrAlreadyBlocked = errors.New("security: user already has active block")

// SecurityRepository stores suspicious activities and account blocks.
type SecurityRepository interface {
	CreateSuspiciousActivity(ctx context.Context, activity *securitydomain.SuspiciousActivity) error
	CountByUserAndSeverity(ctx context.Context, userID int64, severity securitydomain.Severity, since time.Time) (int64, error)
	BlockUser(ctx context.Context, block *securitydomain.UserSecurityBlock) error
	// GetActiveBlock returns securitydomain.NoActiveBlock (ENOTFOUND) when the user is not blocked.
	GetActiveBlock(ctx context.Context, userID int64) (*securitydomain.UserSecurityBlock, error)
	// UnblockUser returns securitydomain.NoActiveBlock when there is nothing to lift.
	UnblockUser(ctx context.Context, userID int64, unblockedBy int64) error
	AutoUnblock(ctx context.Context, userID int64) error
}
