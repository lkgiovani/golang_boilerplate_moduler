package usersdomain

import "golang_boilerplate_module/internal/shared/domain/errs"

// Validation errors

func MissingNameOrEmail() *errs.Error {
	return errs.Errorf(errs.EBADREQUEST, "Name and email are required")
}

func NameCannotBeEmpty() *errs.Error {
	return errs.Errorf(errs.EBADREQUEST, "Name cannot be empty")
}

func NoFieldsToUpdate() *errs.Error {
	return errs.Errorf(errs.EBADREQUEST, "No fields to update")
}

func InvalidRequestBody() *errs.Error {
	return errs.Errorf(errs.EBADREQUEST, "Invalid request body")
}

func InvalidUserID() *errs.Error {
	return errs.Errorf(errs.EBADREQUEST, "Invalid user ID")
}

// Auth-adjacent errors (used by users controllers)

func MissingUserIdentity() *errs.Error {
	return errs.Errorf(errs.EUNAUTHORIZED, "missing user identity")
}

func InvalidName() *errs.Error {
	return errs.Errorf(errs.EBADREQUEST, "Name must have at most 100 characters and no control characters")
}

func PasswordTooCommon() *errs.Error {
	return errs.Errorf(errs.EBADREQUEST, "Password is too common")
}

func InvalidEmail() *errs.Error {
	return errs.Errorf(errs.EBADREQUEST, "Invalid email address")
}

func InvalidImgURL() *errs.Error {
	return errs.Errorf(errs.EBADREQUEST, "img_url must be an https URL")
}

// Duplication (per RESEARCH F-05 — "email already exists" → EDUPLICATION)

// EmailTaken does not repeat the address: error messages are logged and
// recorded on spans, and an email is personal data.
func EmailTaken() *errs.Error {
	return errs.Errorf(errs.EDUPLICATION, "email already in use")
}

// Not found

func UserNotFound() *errs.Error {
	return errs.Errorf(errs.ENOTFOUND, "User not found")
}

// Credentials

const (
	MinPasswordLength = 8
	// MaxPasswordBytes is the longest password bcrypt hashes in full.
	MaxPasswordBytes = 72
)

func MissingRegistrationFields() *errs.Error {
	return errs.Errorf(errs.EBADREQUEST, "Name, email and password are required")
}

func PasswordTooShort() *errs.Error {
	return errs.Errorf(errs.EBADREQUEST, "Password must be at least 8 characters")
}

func PasswordTooLong() *errs.Error {
	return errs.Errorf(errs.EBADREQUEST, "Password must be at most 72 bytes")
}

func NewPasswordTooShort() *errs.Error {
	return errs.Errorf(errs.EBADREQUEST, "New password must be at least 8 characters")
}

func NewPasswordTooLong() *errs.Error {
	return errs.Errorf(errs.EBADREQUEST, "New password must be at most 72 bytes")
}

func InvalidCredentials() *errs.Error {
	return errs.Errorf(errs.EUNAUTHORIZED, "invalid credentials")
}

func AccountDisabled() *errs.Error {
	return errs.Errorf(errs.EUNAUTHORIZED, "account disabled")
}

func CurrentPasswordIncorrect() *errs.Error {
	return errs.Errorf(errs.EUNAUTHORIZED, "Current password is incorrect")
}

// NoLocalPassword: the account exists but signs in through another source.
func NoLocalPassword() *errs.Error {
	return errs.Errorf(errs.EPRECONDITION, "User has no local password")
}

func FailedToHashPassword(cause error) *errs.Error {
	e := errs.Wrap(errs.EINTERNAL, cause, "failed to hash password")
	e.Reportable = true
	return e
}
