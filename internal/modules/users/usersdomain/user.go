package usersdomain

import (
	"encoding/json"
	"time"
)

// SourceLocal marks accounts that sign in with a password kept by this system.
const SourceLocal = "LOCAL"

// User is an account of the application: its profile and its credentials.
type User struct {
	id            int64
	name          string
	email         string
	passwordHash  *string
	imgURL        *string
	admin         bool
	active        bool
	emailVerified bool
	source        string
	metadata      json.RawMessage
	lastAccess    *time.Time
	createdAt     time.Time
	updatedAt     *time.Time
}

// UserSnapshot is the persisted state of a User.
type UserSnapshot struct {
	ID            int64
	Name          string
	Email         string
	PasswordHash  *string
	ImgURL        *string
	Admin         bool
	Active        bool
	EmailVerified bool
	Source        string
	Metadata      json.RawMessage
	LastAccess    *time.Time
	CreatedAt     time.Time
	UpdatedAt     *time.Time
}

// NewUser creates an active, unverified account without credentials.
func NewUser(name, email string) (*User, error) {
	if name == "" || email == "" {
		return nil, MissingNameOrEmail()
	}
	return &User{name: name, email: email, active: true, source: SourceLocal}, nil
}

// NewLocalUser creates an account that signs in with a password.
func NewLocalUser(name, email, passwordHash string) (*User, error) {
	user, err := NewUser(name, email)
	if err != nil {
		return nil, err
	}
	user.passwordHash = &passwordHash
	return user, nil
}

// RestoreUser rebuilds a user from storage. For repositories only.
func RestoreUser(s UserSnapshot) *User {
	return &User{
		id: s.ID, name: s.Name, email: s.Email, passwordHash: s.PasswordHash, imgURL: s.ImgURL,
		admin: s.Admin, active: s.Active, emailVerified: s.EmailVerified, source: s.Source,
		metadata: s.Metadata, lastAccess: s.LastAccess, createdAt: s.CreatedAt, updatedAt: s.UpdatedAt,
	}
}

// Snapshot exposes the state to be persisted or presented.
func (u *User) Snapshot() UserSnapshot {
	return UserSnapshot{
		ID: u.id, Name: u.name, Email: u.email, PasswordHash: u.passwordHash, ImgURL: u.imgURL,
		Admin: u.admin, Active: u.active, EmailVerified: u.emailVerified, Source: u.source,
		Metadata: u.metadata, LastAccess: u.lastAccess, CreatedAt: u.createdAt, UpdatedAt: u.updatedAt,
	}
}

func (u *User) ID() int64     { return u.id }
func (u *User) Name() string  { return u.name }
func (u *User) Email() string { return u.email }

// UpdateProfile changes the fields the user owns. Nil means "keep".
func (u *User) UpdateProfile(name, imgURL *string) error {
	if name == nil && imgURL == nil {
		return NoFieldsToUpdate()
	}
	if name != nil {
		if *name == "" {
			return NameCannotBeEmpty()
		}
		u.name = *name
	}
	if imgURL != nil {
		u.imgURL = imgURL
	}
	return nil
}

// EnsureCanSignIn rejects accounts that were disabled.
func (u *User) EnsureCanSignIn() error {
	if !u.active {
		return AccountDisabled()
	}
	return nil
}

// PasswordHash returns the stored hash; false for accounts with no local
// password (e.g. created through an external identity provider).
func (u *User) PasswordHash() (string, bool) {
	if u.passwordHash == nil {
		return "", false
	}
	return *u.passwordHash, true
}

// SetPasswordHash replaces the credentials. The plain password must have
// passed ValidatePassword before being hashed.
func (u *User) SetPasswordHash(hash string) {
	u.passwordHash = &hash
}

// VerifyEmail records that the user proved ownership of the email.
func (u *User) VerifyEmail() {
	u.emailVerified = true
}

// RecordAccess stores the instant of the latest successful sign-in.
func (u *User) RecordAccess(at time.Time) {
	u.lastAccess = &at
}

// ValidatePassword enforces the password policy on a plain password.
func ValidatePassword(plain string) error {
	if len(plain) < MinPasswordLength {
		return PasswordTooShort()
	}
	return nil
}
