package usersdomain

import (
	"encoding/json"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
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

	// changed records what was modified since the user was loaded, so the
	// repository writes those fields and nothing else.
	changed map[UserField]bool
}

// UserField names a piece of state that can change after the account exists.
type UserField string

const (
	FieldName          UserField = "name"
	FieldImgURL        UserField = "img_url"
	FieldPasswordHash  UserField = "password_hash"
	FieldEmailVerified UserField = "email_verified"
	FieldLastAccess    UserField = "last_access"
)

// maxImgURLLength bounds the profile picture URL.
const maxImgURLLength = 2048

// MaxNameLength bounds the display name, in characters. The name is
// rendered in the emails the service sends, so it must not carry a message.
const MaxNameLength = 100

// validateName rejects blank, overlong and control-character names.
func validateName(name string) error {
	if strings.TrimSpace(name) == "" {
		return NameCannotBeEmpty()
	}
	if utf8.RuneCountInString(name) > MaxNameLength || !utf8.ValidString(name) {
		return InvalidName()
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return InvalidName()
		}
	}
	return nil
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

// NewUser creates an active, unverified account without credentials. The
// email is stored in its canonical form (see NormalizeEmail).
func NewUser(name, email string) (*User, error) {
	if name == "" || email == "" {
		return nil, MissingNameOrEmail()
	}
	if err := validateName(name); err != nil {
		return nil, err
	}
	normalized, err := NormalizeEmail(email)
	if err != nil {
		return nil, err
	}
	return &User{name: name, email: normalized, active: true, source: SourceLocal}, nil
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

// Changed lists the fields modified since the user was created or restored.
//
// Saving only these fields is what keeps two concurrent changes from undoing
// each other: a sign-in that records the access time must not write back the
// password hash it read before a password reset.
func (u *User) Changed() []UserField {
	fields := make([]UserField, 0, len(u.changed))
	for _, field := range []UserField{FieldName, FieldImgURL, FieldPasswordHash, FieldEmailVerified, FieldLastAccess} {
		if u.changed[field] {
			fields = append(fields, field)
		}
	}
	return fields
}

func (u *User) markChanged(field UserField) {
	if u.changed == nil {
		u.changed = make(map[UserField]bool)
	}
	u.changed[field] = true
}

// UpdateProfile changes the fields the user owns. Nil means "keep"; an
// empty picture URL removes the picture.
func (u *User) UpdateProfile(name, imgURL *string) error {
	if name == nil && imgURL == nil {
		return NoFieldsToUpdate()
	}
	if name != nil {
		if err := validateName(*name); err != nil {
			return err
		}
	}
	if imgURL != nil && *imgURL != "" {
		if err := validateImgURL(*imgURL); err != nil {
			return err
		}
	}

	if name != nil {
		u.name = *name
		u.markChanged(FieldName)
	}
	if imgURL != nil {
		if *imgURL == "" {
			u.imgURL = nil
		} else {
			u.imgURL = imgURL
		}
		u.markChanged(FieldImgURL)
	}
	return nil
}

// validateImgURL accepts absolute https URLs only. The URL is rendered by
// other clients, so javascript:, data: and plaintext http: are refused.
func validateImgURL(raw string) error {
	if len(raw) > maxImgURLLength {
		return InvalidImgURL()
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return InvalidImgURL()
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
	u.markChanged(FieldPasswordHash)
}

// VerifyEmail records that the user proved ownership of the email.
func (u *User) VerifyEmail() {
	u.emailVerified = true
	u.markChanged(FieldEmailVerified)
}

// RecordAccess stores the instant of the latest successful sign-in.
func (u *User) RecordAccess(at time.Time) {
	u.lastAccess = &at
	u.markChanged(FieldLastAccess)
}

// ValidatePassword enforces the password policy on a plain password.
//
// The upper bound is the limit of bcrypt: it only reads the first 72 bytes,
// so a longer password would be accepted with its tail ignored.
func ValidatePassword(plain string) error {
	if len(plain) < MinPasswordLength {
		return PasswordTooShort()
	}
	if len(plain) > MaxPasswordBytes {
		return PasswordTooLong()
	}
	if isCommonPassword(plain) {
		return PasswordTooCommon()
	}
	return nil
}
