// Package securitycontract is the public API of the security module.
// Other modules import only this package.
package securitycontract

import (
	"context"
	"encoding/json"
	"time"
)

// BlockStatus tells whether a user is currently under a security block.
type BlockStatus struct {
	Blocked      bool
	Reason       string
	BlockedUntil *time.Time // nil = permanent or not blocked
}

// BlockChecker answers whether a user is blocked.
type BlockChecker interface {
	IsBlocked(ctx context.Context, userID int64) (BlockStatus, error)
}

type ActivityType string

const (
	ActivityRateLimitExceeded  ActivityType = "RATE_LIMIT_EXCEEDED"
	ActivityMassCreation       ActivityType = "MASS_CREATION"
	ActivityPatternAbuse       ActivityType = "PATTERN_ABUSE"
	ActivityInvalidData        ActivityType = "INVALID_DATA_ATTEMPTS"
	ActivityUnauthorizedAccess ActivityType = "UNAUTHORIZED_ACCESS"
	ActivitySuspiciousPattern  ActivityType = "SUSPICIOUS_PATTERN"
	ActivityAutomatedBehavior  ActivityType = "AUTOMATED_BEHAVIOR"
)

type Severity string

const (
	SeverityLow      Severity = "LOW"
	SeverityMedium   Severity = "MEDIUM"
	SeverityHigh     Severity = "HIGH"
	SeverityCritical Severity = "CRITICAL"
)

// Activity describes a suspicious event observed by another module.
type Activity struct {
	UserID      int64
	UserIsAdmin bool
	Type        ActivityType
	Severity    Severity
	Endpoint    string
	IPAddress   *string
	UserAgent   *string
	Details     json.RawMessage
}

// ActivityReporter records suspicious activity; repeated critical activity
// blocks the account according to the security policy.
type ActivityReporter interface {
	Report(ctx context.Context, activity Activity) error
}
