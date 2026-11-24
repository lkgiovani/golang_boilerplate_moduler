package authdomain

import (
	"time"

	"github.com/google/uuid"
)

// UnknownDevice is used when the client does not identify its device.
const UnknownDevice = "unknown"

// RefreshToken is one link in a rotation chain ("family"). Each token can be
// exchanged exactly once; presenting an already used token is treated as
// theft and condemns the whole family.
type RefreshToken struct {
	id          uuid.UUID
	userID      int64
	userEmail   string
	deviceID    string
	jti         string
	familyID    uuid.UUID
	tokenHash   string
	expiresAt   time.Time
	createdAt   time.Time
	used        bool
	usedAt      *time.Time
	rotatedFrom *uuid.UUID
	revokedAt   *time.Time
	userAgent   *string
	ipAddress   *string
}

// RefreshTokenSnapshot is the persisted state of a RefreshToken.
type RefreshTokenSnapshot struct {
	ID          uuid.UUID
	UserID      int64
	UserEmail   string
	DeviceID    string
	JTI         string
	FamilyID    uuid.UUID
	TokenHash   string
	ExpiresAt   time.Time
	CreatedAt   time.Time
	Used        bool
	UsedAt      *time.Time
	RotatedFrom *uuid.UUID
	RevokedAt   *time.Time
	UserAgent   *string
	IPAddress   *string
}

// RefreshTokenParams describes a signed refresh token to be tracked.
type RefreshTokenParams struct {
	UserID    int64
	UserEmail string
	DeviceID  string
	JTI       string
	RawToken  string
	ExpiresAt time.Time
	UserAgent string
	IPAddress string
}

// IssueRefreshToken starts a new family (sign-in or registration).
func IssueRefreshToken(p RefreshTokenParams, now time.Time) *RefreshToken {
	return newRefreshToken(p, uuid.New(), nil, now)
}

func newRefreshToken(p RefreshTokenParams, familyID uuid.UUID, rotatedFrom *uuid.UUID, now time.Time) *RefreshToken {
	deviceID := p.DeviceID
	if deviceID == "" {
		deviceID = UnknownDevice
	}
	return &RefreshToken{
		id:          uuid.New(),
		userID:      p.UserID,
		userEmail:   p.UserEmail,
		deviceID:    deviceID,
		jti:         p.JTI,
		familyID:    familyID,
		tokenHash:   HashToken(p.RawToken),
		expiresAt:   p.ExpiresAt,
		createdAt:   now,
		rotatedFrom: rotatedFrom,
		userAgent:   nilIfEmpty(p.UserAgent),
		ipAddress:   nilIfEmpty(p.IPAddress),
	}
}

// RestoreRefreshToken rebuilds a token from storage. For repositories only.
func RestoreRefreshToken(s RefreshTokenSnapshot) *RefreshToken {
	return &RefreshToken{
		id: s.ID, userID: s.UserID, userEmail: s.UserEmail, deviceID: s.DeviceID, jti: s.JTI,
		familyID: s.FamilyID, tokenHash: s.TokenHash, expiresAt: s.ExpiresAt, createdAt: s.CreatedAt,
		used: s.Used, usedAt: s.UsedAt, rotatedFrom: s.RotatedFrom, revokedAt: s.RevokedAt,
		userAgent: s.UserAgent, ipAddress: s.IPAddress,
	}
}

// Snapshot exposes the state to be persisted.
func (t *RefreshToken) Snapshot() RefreshTokenSnapshot {
	return RefreshTokenSnapshot{
		ID: t.id, UserID: t.userID, UserEmail: t.userEmail, DeviceID: t.deviceID, JTI: t.jti,
		FamilyID: t.familyID, TokenHash: t.tokenHash, ExpiresAt: t.expiresAt, CreatedAt: t.createdAt,
		Used: t.used, UsedAt: t.usedAt, RotatedFrom: t.rotatedFrom, RevokedAt: t.revokedAt,
		UserAgent: t.userAgent, IPAddress: t.ipAddress,
	}
}

func (t *RefreshToken) ID() uuid.UUID       { return t.id }
func (t *RefreshToken) UserID() int64       { return t.userID }
func (t *RefreshToken) FamilyID() uuid.UUID { return t.familyID }
func (t *RefreshToken) DeviceID() string    { return t.deviceID }
func (t *RefreshToken) IsRevoked() bool     { return t.revokedAt != nil }
func (t *RefreshToken) IsUsed() bool        { return t.used }

// ReplayDetected reports whether presenting this token now is a replay of an
// already exchanged token, i.e. the signal that the family was stolen.
func (t *RefreshToken) ReplayDetected() bool {
	return t.used && !t.IsRevoked()
}

// Consume exchanges the token. It fails when the token was revoked or was
// already exchanged; in the latter case the caller must revoke the family
// (see ReplayDetected).
func (t *RefreshToken) Consume(now time.Time) error {
	if t.IsRevoked() {
		return RefreshTokenRevoked()
	}
	if t.used {
		return TokenReuseDetected()
	}
	t.used = true
	t.usedAt = &now
	return nil
}

// Successor creates the token that replaces t: same family, linked to t.
// An empty device keeps the predecessor's device.
func (t *RefreshToken) Successor(p RefreshTokenParams, now time.Time) *RefreshToken {
	if p.DeviceID == "" || p.DeviceID == UnknownDevice {
		p.DeviceID = t.deviceID
	}
	previous := t.id
	return newRefreshToken(p, t.familyID, &previous, now)
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
