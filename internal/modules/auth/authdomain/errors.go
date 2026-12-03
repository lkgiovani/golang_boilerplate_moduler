package authdomain

import "golang_boilerplate_module/internal/shared/domain/errs"

// Validation / input errors (EBADREQUEST = 400)

func MissingCredentials() *errs.Error {
	return errs.Errorf(errs.EBADREQUEST, "Email and password are required")
}

func MissingRegistrationFields() *errs.Error {
	return errs.Errorf(errs.EBADREQUEST, "Name, email and password are required")
}

func MissingRefreshToken() *errs.Error {
	return errs.Errorf(errs.EBADREQUEST, "Refresh token is required")
}

func MissingLogoutFields() *errs.Error {
	return errs.Errorf(errs.EBADREQUEST, "User ID and token ID are required")
}

func MissingPasswordFields() *errs.Error {
	return errs.Errorf(errs.EBADREQUEST, "Current and new password are required")
}

func MissingResetFields() *errs.Error {
	return errs.Errorf(errs.EBADREQUEST, "Token and new password are required")
}

func MissingToken() *errs.Error {
	return errs.Errorf(errs.EBADREQUEST, "Token is required")
}

func MissingForgotEmail() *errs.Error {
	return errs.Errorf(errs.EBADREQUEST, "Email is required")
}

func InvalidRequestBody() *errs.Error {
	return errs.Errorf(errs.EBADREQUEST, "Invalid request body")
}

// Authentication errors (EUNAUTHORIZED = 401)

func InvalidRefreshToken() *errs.Error {
	return errs.Errorf(errs.EUNAUTHORIZED, "invalid refresh token")
}

func RefreshTokenNotFound() *errs.Error {
	return errs.Errorf(errs.EUNAUTHORIZED, "refresh token not found")
}

func RefreshTokenRevoked() *errs.Error {
	return errs.Errorf(errs.EUNAUTHORIZED, "refresh token has been revoked")
}

func TokenReuseDetected() *errs.Error {
	return errs.Errorf(errs.EUNAUTHORIZED, "token reuse detected")
}

func UserNotFoundForAuth() *errs.Error {
	return errs.Errorf(errs.EUNAUTHORIZED, "user not found")
}

func MissingAuthToken() *errs.Error {
	return errs.Errorf(errs.EUNAUTHORIZED, "missing authentication token")
}

func InvalidOrExpiredAuthToken() *errs.Error {
	return errs.Errorf(errs.EUNAUTHORIZED, "invalid or expired token")
}

func TokenRevoked() *errs.Error {
	return errs.Errorf(errs.EUNAUTHORIZED, "token has been revoked")
}

func MissingUserIdentity() *errs.Error {
	return errs.Errorf(errs.EUNAUTHORIZED, "missing user identity")
}

func MissingTokenIdentity() *errs.Error {
	return errs.Errorf(errs.EUNAUTHORIZED, "missing token identity")
}

func AccountDisabled() *errs.Error {
	return errs.Errorf(errs.EUNAUTHORIZED, "account disabled")
}

// Forbidden (EFORBIDDEN = 403)

// EmailNotVerified is returned at sign-in while REQUIRE_EMAIL_VERIFICATION
// is on and the account has not confirmed its email. It is only returned
// after the password was verified, so it does not reveal accounts.
func EmailNotVerified() *errs.Error {
	return errs.Errorf(errs.EFORBIDDEN, "email not verified")
}

// AccountBlocked is returned while the account is under a security block.
func AccountBlocked(reason string) *errs.Error {
	if reason == "" {
		return errs.Errorf(errs.EFORBIDDEN, "account blocked")
	}
	return errs.Errorf(errs.EFORBIDDEN, "account blocked: %s", reason)
}

// Not-found (ENOTFOUND = 404)

func InvalidOrExpiredVerificationToken() *errs.Error {
	return errs.Errorf(errs.ENOTFOUND, "Invalid or expired token")
}

// Token lifecycle conflicts (per RESEARCH F-05 semantic mapping)

// TokenAlreadyUsed maps to ECONFLICT (409).
func TokenAlreadyUsed() *errs.Error {
	return errs.Errorf(errs.ECONFLICT, "Token already used")
}

// TokenExpired maps to EEXPIRED (410).
func TokenExpired() *errs.Error {
	return errs.Errorf(errs.EEXPIRED, "Token has expired")
}

// Internal errors (EINTERNAL = 500) — all Reportable=true per
// RESEARCH Open Question 3.

func reportable(e *errs.Error) *errs.Error {
	e.Reportable = true
	return e
}

func FailedToGenerateTokens() *errs.Error {
	return reportable(errs.Errorf(errs.EINTERNAL, "failed to generate tokens"))
}

func FailedToRotateToken() *errs.Error {
	return reportable(errs.Errorf(errs.EINTERNAL, "failed to rotate token"))
}

func FailedToBlacklistToken() *errs.Error {
	return reportable(errs.Errorf(errs.EINTERNAL, "failed to blacklist access token"))
}

func FailedToCheckBlacklist() *errs.Error {
	return reportable(errs.Errorf(errs.EINTERNAL, "failed to check token blacklist"))
}

func FailedToGenerateVerificationToken() *errs.Error {
	return reportable(errs.Errorf(errs.EINTERNAL, "failed to generate token"))
}

func FailedToSendVerificationEmail() *errs.Error {
	return reportable(errs.Errorf(errs.EINTERNAL, "failed to send confirmation email"))
}

func FailedToGenerateResetToken() *errs.Error {
	return reportable(errs.Errorf(errs.EINTERNAL, "failed to generate token"))
}

func FailedToSendResetEmail() *errs.Error {
	return reportable(errs.Errorf(errs.EINTERNAL, "failed to send reset email"))
}

// Storage lookups (used by repositories)

func RefreshTokenStorageNotFound() *errs.Error {
	return errs.Errorf(errs.ENOTFOUND, "Refresh token not found")
}

func EmailVerificationTokenNotFound() *errs.Error {
	return errs.Errorf(errs.ENOTFOUND, "Email verification token not found")
}

func PasswordResetTokenNotFound() *errs.Error {
	return errs.Errorf(errs.ENOTFOUND, "Password reset token not found")
}
