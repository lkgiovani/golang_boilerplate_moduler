// Package userscontract is the public API of the users module.
// Other modules import only this package, never the users domain or repository.
package userscontract

import (
	"context"
	"encoding/json"
	"time"
)

// Account is the view of a user that other modules are allowed to see.
// It never carries credentials.
type Account struct {
	ID            int64
	Name          string
	Email         string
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

// RegisterInput is the data needed to create a local (password) account.
type RegisterInput struct {
	Name     string
	Email    string
	Password string
}

// Accounts is what the users module offers to the rest of the application.
// Errors are *errs.Error; the codes below are part of the contract.
type Accounts interface {
	// Register creates a local account. EBADREQUEST when the data or the
	// password policy is violated, EDUPLICATION when the email is taken.
	Register(ctx context.Context, in RegisterInput) (Account, error)
	// Authenticate verifies credentials. EUNAUTHORIZED when they are wrong or
	// the account is disabled.
	Authenticate(ctx context.Context, email, password string) (Account, error)
	// Get and GetByEmail return ENOTFOUND when the account does not exist.
	Get(ctx context.Context, id int64) (Account, error)
	GetByEmail(ctx context.Context, email string) (Account, error)
	// ConfirmEmail marks the account email as verified.
	ConfirmEmail(ctx context.Context, id int64) error
	// ChangePassword replaces the password after checking the current one.
	ChangePassword(ctx context.Context, id int64, current, next string) error
	// ResetPassword replaces the password without the current one (the caller
	// has already proven ownership, e.g. with a reset token).
	ResetPassword(ctx context.Context, id int64, next string) error
	// RecordAccess stores the instant of the latest successful sign-in.
	RecordAccess(ctx context.Context, id int64, at time.Time) error
}
