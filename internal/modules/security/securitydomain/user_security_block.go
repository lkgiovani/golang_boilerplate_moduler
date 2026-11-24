package securitydomain

import "time"

// UserSecurityBlock is a temporary or permanent security block on an account.
type UserSecurityBlock struct {
	ID                      int64
	UserID                  int64
	Reason                  string
	SuspiciousActivityCount int
	BlockedAt               time.Time
	BlockedUntil            *time.Time // nil = permanent
	UnblockedAt             *time.Time
	UnblockedBy             *int64
	Notes                   *string
}

// Expired reports whether a temporary block has run its course.
func (b *UserSecurityBlock) Expired(now time.Time) bool {
	return b.BlockedUntil != nil && b.BlockedUntil.Before(now)
}
