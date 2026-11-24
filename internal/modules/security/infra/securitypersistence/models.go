package securitypersistence

import (
	"encoding/json"
	"time"

	"golang_boilerplate_module/internal/modules/security/securitydomain"
)

type suspiciousActivityModel struct {
	ID           int64 `gorm:"primaryKey;autoIncrement"`
	UserID       int64
	ActivityType string
	Endpoint     string
	IPAddress    *string
	UserAgent    *string
	RequestCount int
	Details      json.RawMessage `gorm:"type:jsonb"`
	Severity     string
	CreatedAt    time.Time
}

func (suspiciousActivityModel) TableName() string { return "suspicious_activities" }

func activityToModel(a *securitydomain.SuspiciousActivity) *suspiciousActivityModel {
	return &suspiciousActivityModel{
		ID:           a.ID,
		UserID:       a.UserID,
		ActivityType: string(a.ActivityType),
		Endpoint:     a.Endpoint,
		IPAddress:    a.IPAddress,
		UserAgent:    a.UserAgent,
		RequestCount: a.RequestCount,
		Details:      a.Details,
		Severity:     string(a.Severity),
		CreatedAt:    a.CreatedAt,
	}
}

type userSecurityBlockModel struct {
	ID                      int64 `gorm:"primaryKey;autoIncrement"`
	UserID                  int64
	Reason                  string
	SuspiciousActivityCount int
	BlockedAt               time.Time
	BlockedUntil            *time.Time
	UnblockedAt             *time.Time
	UnblockedBy             *int64
	Notes                   *string
}

func (userSecurityBlockModel) TableName() string { return "user_security_blocks" }

func blockToModel(b *securitydomain.UserSecurityBlock) *userSecurityBlockModel {
	return &userSecurityBlockModel{
		ID:                      b.ID,
		UserID:                  b.UserID,
		Reason:                  b.Reason,
		SuspiciousActivityCount: b.SuspiciousActivityCount,
		BlockedAt:               b.BlockedAt,
		BlockedUntil:            b.BlockedUntil,
		UnblockedAt:             b.UnblockedAt,
		UnblockedBy:             b.UnblockedBy,
		Notes:                   b.Notes,
	}
}

func blockToDomain(m *userSecurityBlockModel) *securitydomain.UserSecurityBlock {
	return &securitydomain.UserSecurityBlock{
		ID:                      m.ID,
		UserID:                  m.UserID,
		Reason:                  m.Reason,
		SuspiciousActivityCount: m.SuspiciousActivityCount,
		BlockedAt:               m.BlockedAt,
		BlockedUntil:            m.BlockedUntil,
		UnblockedAt:             m.UnblockedAt,
		UnblockedBy:             m.UnblockedBy,
		Notes:                   m.Notes,
	}
}
