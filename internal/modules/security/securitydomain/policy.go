package securitydomain

import (
	"fmt"
	"time"
)

// Policy is the rule that turns repeated critical activities into a block.
type Policy struct {
	Window            time.Duration
	CriticalThreshold int64
	HighThreshold     int64
	BlockDuration     time.Duration
}

// DefaultPolicy: 3 CRITICAL activities within 1h block the account for 24h.
func DefaultPolicy() Policy {
	return Policy{
		Window:            time.Hour,
		CriticalThreshold: 3,
		HighThreshold:     10,
		BlockDuration:     24 * time.Hour,
	}
}

// WindowStart is the instant from which activities count.
func (p Policy) WindowStart(now time.Time) time.Time {
	return now.Add(-p.Window)
}

// ShouldBlock decides whether criticalCount activities inside the window
// warrant an automatic block. Administrators are never auto-blocked.
func (p Policy) ShouldBlock(criticalCount int64, userIsAdmin bool) bool {
	return !userIsAdmin && criticalCount >= p.CriticalThreshold
}

// NewAutoBlock builds the block the policy prescribes.
func (p Policy) NewAutoBlock(userID int64, criticalCount int64, now time.Time) *UserSecurityBlock {
	until := now.Add(p.BlockDuration)
	return &UserSecurityBlock{
		UserID:                  userID,
		Reason:                  fmt.Sprintf("Auto-block: %d CRITICAL activities in %s", criticalCount, p.Window),
		SuspiciousActivityCount: int(criticalCount),
		BlockedAt:               now,
		BlockedUntil:            &until,
	}
}
