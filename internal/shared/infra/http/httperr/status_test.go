package httperr

import (
	"testing"

	"golang_boilerplate_module/internal/shared/domain/errs"
)

func TestStatus_AllCodes(t *testing.T) {
	cases := []struct {
		code errs.Code
		want int
	}{
		{errs.EBADREQUEST, 400},
		{errs.EINVALID, 422},
		{errs.EUNAUTHORIZED, 401},
		{errs.EFORBIDDEN, 403},
		{errs.ENOTFOUND, 404},
		{errs.ECONFLICT, 409},
		{errs.EDUPLICATION, 409},
		{errs.EPRECONDITION, 412},
		{errs.EEXPIRED, 410},
		{errs.ERATELIMIT, 429},
		{errs.ENOTIMPLEMENTED, 501},
		{errs.ETIMEOUT, 504},
		{errs.EUNAVAILABLE, 503},
		{errs.EINTERNAL, 500},
	}

	for _, tc := range cases {
		if got := Status(tc.code); got != tc.want {
			t.Errorf("Status(%q) = %d, want %d", tc.code, got, tc.want)
		}
	}
}

func TestStatus_UnknownCode(t *testing.T) {
	if got := Status(errs.Code("nonexistent")); got != 500 {
		t.Fatalf("Status(unknown) = %d, want 500", got)
	}
}

func TestStatus_EmptyCode(t *testing.T) {
	if got := Status(errs.Code("")); got != 500 {
		t.Fatalf("Status(empty) = %d, want 500", got)
	}
}

func TestStatus_MapHasAllFourteen(t *testing.T) {
	if got := len(codeToHTTP); got != 14 {
		t.Fatalf("codeToHTTP has %d entries, want 14", got)
	}
}
