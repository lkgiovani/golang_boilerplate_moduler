package securitydomain

import (
	"encoding/json"
	"time"
)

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

// Valid reports whether t is a known activity type.
func (t ActivityType) Valid() bool {
	switch t {
	case ActivityRateLimitExceeded, ActivityMassCreation, ActivityPatternAbuse, ActivityInvalidData,
		ActivityUnauthorizedAccess, ActivitySuspiciousPattern, ActivityAutomatedBehavior:
		return true
	}
	return false
}

type Severity string

const (
	SeverityLow      Severity = "LOW"
	SeverityMedium   Severity = "MEDIUM"
	SeverityHigh     Severity = "HIGH"
	SeverityCritical Severity = "CRITICAL"
)

// Valid reports whether s is a known severity.
func (s Severity) Valid() bool {
	switch s {
	case SeverityLow, SeverityMedium, SeverityHigh, SeverityCritical:
		return true
	}
	return false
}

// SuspiciousActivity is an immutable record of suspicious user behavior.
type SuspiciousActivity struct {
	ID           int64
	UserID       int64
	ActivityType ActivityType
	Endpoint     string
	IPAddress    *string
	UserAgent    *string
	RequestCount int
	Details      json.RawMessage
	Severity     Severity
	CreatedAt    time.Time
}

// ActivityParams carries what is needed to record an activity.
type ActivityParams struct {
	UserID       int64
	ActivityType ActivityType
	Severity     Severity
	Endpoint     string
	IPAddress    *string
	UserAgent    *string
	Details      json.RawMessage
}

// NewSuspiciousActivity validates and builds an activity record.
func NewSuspiciousActivity(p ActivityParams, now time.Time) (*SuspiciousActivity, error) {
	if !p.ActivityType.Valid() {
		return nil, InvalidActivityType(string(p.ActivityType))
	}
	if !p.Severity.Valid() {
		return nil, InvalidSeverity(string(p.Severity))
	}
	return &SuspiciousActivity{
		UserID:       p.UserID,
		ActivityType: p.ActivityType,
		Endpoint:     p.Endpoint,
		IPAddress:    p.IPAddress,
		UserAgent:    p.UserAgent,
		RequestCount: 1,
		Details:      p.Details,
		Severity:     p.Severity,
		CreatedAt:    now,
	}, nil
}

// CountsTowardsAutoBlock reports whether this activity can trigger an automatic block.
func (a *SuspiciousActivity) CountsTowardsAutoBlock() bool {
	return a.Severity == SeverityCritical
}
