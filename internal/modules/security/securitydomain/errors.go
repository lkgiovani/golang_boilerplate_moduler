package securitydomain

import "golang_boilerplate_module/internal/shared/domain/errs"

// NoActiveBlock is returned when a user has no active block.
func NoActiveBlock() *errs.Error {
	return errs.Errorf(errs.ENOTFOUND, "No active block found for user")
}

func InvalidActivityType(value string) *errs.Error {
	return errs.Errorf(errs.EBADREQUEST, "invalid activity type %q", value)
}

func InvalidSeverity(value string) *errs.Error {
	return errs.Errorf(errs.EBADREQUEST, "invalid severity %q", value)
}

func InvalidUserID() *errs.Error {
	return errs.Errorf(errs.EBADREQUEST, "Invalid user ID")
}
