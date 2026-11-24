// Package httperr translates domain error codes into HTTP semantics.
// It lives in the HTTP infrastructure so the domain stays unaware of transport.
package httperr

import "golang_boilerplate_module/internal/shared/domain/errs"

// codeToHTTP is the single source of truth for Code → HTTP status mapping.
var codeToHTTP = map[errs.Code]int{
	errs.EBADREQUEST:     400,
	errs.EINVALID:        422,
	errs.EUNAUTHORIZED:   401,
	errs.EFORBIDDEN:      403,
	errs.ENOTFOUND:       404,
	errs.ECONFLICT:       409,
	errs.EDUPLICATION:    409,
	errs.EPRECONDITION:   412,
	errs.EEXPIRED:        410,
	errs.ERATELIMIT:      429,
	errs.ENOTIMPLEMENTED: 501,
	errs.ETIMEOUT:        504,
	errs.EUNAVAILABLE:    503,
	errs.EINTERNAL:       500,
}

// Status returns the HTTP status code for a given domain Code.
// Unknown codes fall back to 500 (Internal Server Error).
func Status(code errs.Code) int {
	if status, ok := codeToHTTP[code]; ok {
		return status
	}
	return 500
}
