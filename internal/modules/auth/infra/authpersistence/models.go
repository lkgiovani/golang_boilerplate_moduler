package authpersistence

import (
	"time"

	"golang_boilerplate_module/internal/modules/auth/authdomain"

	"github.com/google/uuid"
)

type refreshTokenModel struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey"`
	UserID      int64
	UserEmail   string
	DeviceID    string
	JTI         string    `gorm:"column:jti"`
	FamilyID    uuid.UUID `gorm:"type:uuid"`
	TokenHash   string
	ExpiresAt   time.Time
	CreatedAt   time.Time
	Used        bool
	UsedAt      *time.Time
	RotatedFrom *uuid.UUID `gorm:"type:uuid"`
	RevokedAt   *time.Time
	UserAgent   *string
	IPAddress   *string `gorm:"column:ip_address"`
}

func (refreshTokenModel) TableName() string { return "refresh_tokens" }

func refreshTokenToModel(t *authdomain.RefreshToken) *refreshTokenModel {
	s := t.Snapshot()
	return &refreshTokenModel{
		ID: s.ID, UserID: s.UserID, UserEmail: s.UserEmail, DeviceID: s.DeviceID, JTI: s.JTI,
		FamilyID: s.FamilyID, TokenHash: s.TokenHash, ExpiresAt: s.ExpiresAt, CreatedAt: s.CreatedAt,
		Used: s.Used, UsedAt: s.UsedAt, RotatedFrom: s.RotatedFrom, RevokedAt: s.RevokedAt,
		UserAgent: s.UserAgent, IPAddress: s.IPAddress,
	}
}

func refreshTokenToDomain(m *refreshTokenModel) *authdomain.RefreshToken {
	return authdomain.RestoreRefreshToken(authdomain.RefreshTokenSnapshot{
		ID: m.ID, UserID: m.UserID, UserEmail: m.UserEmail, DeviceID: m.DeviceID, JTI: m.JTI,
		FamilyID: m.FamilyID, TokenHash: m.TokenHash, ExpiresAt: m.ExpiresAt, CreatedAt: m.CreatedAt,
		Used: m.Used, UsedAt: m.UsedAt, RotatedFrom: m.RotatedFrom, RevokedAt: m.RevokedAt,
		UserAgent: m.UserAgent, IPAddress: m.IPAddress,
	})
}

type emailVerificationTokenModel struct {
	ID         int64 `gorm:"primaryKey;autoIncrement"`
	UserID     int64
	Email      string
	TokenHash  string
	ExpiresAt  time.Time
	VerifiedAt *time.Time
	Used       bool
	CreatedAt  time.Time
}

func (emailVerificationTokenModel) TableName() string { return "email_verification_tokens" }

func emailTokenToModel(t *authdomain.EmailVerificationToken) *emailVerificationTokenModel {
	s := t.Snapshot()
	return &emailVerificationTokenModel{ID: s.ID, UserID: s.UserID, Email: s.Email, TokenHash: s.TokenHash, ExpiresAt: s.ExpiresAt, VerifiedAt: s.VerifiedAt, Used: s.Used, CreatedAt: s.CreatedAt}
}

func emailTokenToDomain(m *emailVerificationTokenModel) *authdomain.EmailVerificationToken {
	return authdomain.RestoreEmailVerificationToken(authdomain.EmailVerificationTokenSnapshot{ID: m.ID, UserID: m.UserID, Email: m.Email, TokenHash: m.TokenHash, ExpiresAt: m.ExpiresAt, VerifiedAt: m.VerifiedAt, Used: m.Used, CreatedAt: m.CreatedAt})
}

type passwordResetTokenModel struct {
	ID        int64 `gorm:"primaryKey;autoIncrement"`
	UserID    int64
	Email     string
	TokenHash string
	ExpiresAt time.Time
	Used      bool
	UsedAt    *time.Time
	CreatedAt time.Time
}

func (passwordResetTokenModel) TableName() string { return "password_reset_tokens" }

func resetTokenToModel(t *authdomain.PasswordResetToken) *passwordResetTokenModel {
	s := t.Snapshot()
	return &passwordResetTokenModel{ID: s.ID, UserID: s.UserID, Email: s.Email, TokenHash: s.TokenHash, ExpiresAt: s.ExpiresAt, Used: s.Used, UsedAt: s.UsedAt, CreatedAt: s.CreatedAt}
}

func resetTokenToDomain(m *passwordResetTokenModel) *authdomain.PasswordResetToken {
	return authdomain.RestorePasswordResetToken(authdomain.PasswordResetTokenSnapshot{ID: m.ID, UserID: m.UserID, Email: m.Email, TokenHash: m.TokenHash, ExpiresAt: m.ExpiresAt, Used: m.Used, UsedAt: m.UsedAt, CreatedAt: m.CreatedAt})
}
