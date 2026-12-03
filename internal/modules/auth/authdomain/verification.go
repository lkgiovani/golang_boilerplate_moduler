package authdomain

import "time"

const (
	// EmailVerificationTTL is how long an email confirmation link is valid.
	EmailVerificationTTL = 24 * time.Hour
	// PasswordResetTTL is how long a password reset link is valid.
	PasswordResetTTL = time.Hour
)

// EmailVerificationToken is a single-use token that proves ownership of an
// email. Only the digest of the token is kept (see HashToken); the raw value
// exists in the email sent to the user.
type EmailVerificationToken struct {
	id         int64
	userID     int64
	email      string
	tokenHash  string
	expiresAt  time.Time
	verifiedAt *time.Time
	used       bool
	createdAt  time.Time
}

type EmailVerificationTokenSnapshot struct {
	ID         int64
	UserID     int64
	Email      string
	TokenHash  string
	ExpiresAt  time.Time
	VerifiedAt *time.Time
	Used       bool
	CreatedAt  time.Time
}

// NewEmailVerificationToken records rawToken by its digest.
func NewEmailVerificationToken(userID int64, email, rawToken string, now time.Time) *EmailVerificationToken {
	return &EmailVerificationToken{userID: userID, email: email, tokenHash: HashToken(rawToken), expiresAt: now.Add(EmailVerificationTTL), createdAt: now}
}

func RestoreEmailVerificationToken(s EmailVerificationTokenSnapshot) *EmailVerificationToken {
	return &EmailVerificationToken{id: s.ID, userID: s.UserID, email: s.Email, tokenHash: s.TokenHash, expiresAt: s.ExpiresAt, verifiedAt: s.VerifiedAt, used: s.Used, createdAt: s.CreatedAt}
}

func (t *EmailVerificationToken) Snapshot() EmailVerificationTokenSnapshot {
	return EmailVerificationTokenSnapshot{ID: t.id, UserID: t.userID, Email: t.email, TokenHash: t.tokenHash, ExpiresAt: t.expiresAt, VerifiedAt: t.verifiedAt, Used: t.used, CreatedAt: t.createdAt}
}

func (t *EmailVerificationToken) UserID() int64 { return t.userID }

// Consume spends the token: it must be unused and not expired.
func (t *EmailVerificationToken) Consume(now time.Time) error {
	if err := ensureUsable(t.used, t.expiresAt, now); err != nil {
		return err
	}
	t.used = true
	t.verifiedAt = &now
	return nil
}

// PasswordResetToken is a single-use token that authorizes a password
// reset. Only the digest of the token is kept (see HashToken).
type PasswordResetToken struct {
	id        int64
	userID    int64
	email     string
	tokenHash string
	expiresAt time.Time
	used      bool
	usedAt    *time.Time
	createdAt time.Time
}

type PasswordResetTokenSnapshot struct {
	ID        int64
	UserID    int64
	Email     string
	TokenHash string
	ExpiresAt time.Time
	Used      bool
	UsedAt    *time.Time
	CreatedAt time.Time
}

// NewPasswordResetToken records rawToken by its digest.
func NewPasswordResetToken(userID int64, email, rawToken string, now time.Time) *PasswordResetToken {
	return &PasswordResetToken{userID: userID, email: email, tokenHash: HashToken(rawToken), expiresAt: now.Add(PasswordResetTTL), createdAt: now}
}

func RestorePasswordResetToken(s PasswordResetTokenSnapshot) *PasswordResetToken {
	return &PasswordResetToken{id: s.ID, userID: s.UserID, email: s.Email, tokenHash: s.TokenHash, expiresAt: s.ExpiresAt, used: s.Used, usedAt: s.UsedAt, createdAt: s.CreatedAt}
}

func (t *PasswordResetToken) Snapshot() PasswordResetTokenSnapshot {
	return PasswordResetTokenSnapshot{ID: t.id, UserID: t.userID, Email: t.email, TokenHash: t.tokenHash, ExpiresAt: t.expiresAt, Used: t.used, UsedAt: t.usedAt, CreatedAt: t.createdAt}
}

func (t *PasswordResetToken) UserID() int64 { return t.userID }

// Consume spends the token: it must be unused and not expired.
func (t *PasswordResetToken) Consume(now time.Time) error {
	if err := ensureUsable(t.used, t.expiresAt, now); err != nil {
		return err
	}
	t.used = true
	t.usedAt = &now
	return nil
}

func ensureUsable(used bool, expiresAt, now time.Time) error {
	if used {
		return TokenAlreadyUsed()
	}
	if now.After(expiresAt) {
		return TokenExpired()
	}
	return nil
}
