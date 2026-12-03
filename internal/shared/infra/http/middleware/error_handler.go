package middleware

import (
	"errors"
	"net/http"

	"golang_boilerplate_module/internal/shared/domain/errs"
	"golang_boilerplate_module/internal/shared/domain/providers"
	"golang_boilerplate_module/internal/shared/infra/http/httperr"

	"github.com/gofiber/fiber/v2"
)

// httpErrorLabel maps an errs.Code to the standard HTTP error label
// returned in the "error" field of the response body. Kept private to
// this file since labels are HTTP-specific and not part of the domain.
var httpErrorLabel = map[errs.Code]string{
	errs.EBADREQUEST:     "Bad Request",
	errs.EINVALID:        "Unprocessable Entity",
	errs.EUNAUTHORIZED:   "Unauthorized",
	errs.EFORBIDDEN:      "Forbidden",
	errs.ENOTFOUND:       "Not Found",
	errs.ECONFLICT:       "Conflict",
	errs.EDUPLICATION:    "Conflict",
	errs.EPRECONDITION:   "Precondition Failed",
	errs.EEXPIRED:        "Gone",
	errs.ERATELIMIT:      "Too Many Requests",
	errs.ENOTIMPLEMENTED: "Not Implemented",
	errs.ETIMEOUT:        "Gateway Timeout",
	errs.EUNAVAILABLE:    "Service Unavailable",
	errs.EINTERNAL:       "Internal Server Error",
}

// internalErrorMessage is the message a client gets for an unexpected
// failure of the server itself.
const internalErrorMessage = "Internal server error"

type errorResponse struct {
	Status  int    `json:"status"`
	Error   string `json:"error"`
	Message string `json:"message"`
}

// NewErrorHandler returns the Fiber error handler used by the API.
// It converts any error into an *errs.Error (wrapping unknown errors into
// EINTERNAL), logs Reportable errors at error level, and writes a JSON
// response with {status, error, message}. The Cause chain, the Metadata and
// the message of internal errors are NEVER exposed in the HTTP response
// body (T-8-01, T-8-02).
func NewErrorHandler(rootLogger providers.LoggerProvider) fiber.ErrorHandler {
	return func(c *fiber.Ctx, err error) error {
		if status, ok := transportStatus(err); ok {
			label := http.StatusText(status)
			return c.Status(status).JSON(errorResponse{Status: status, Error: label, Message: label})
		}

		domainErr := toDomainError(err)

		if domainErr.Reportable {
			logger := LoggerFromLocals(c, rootLogger)
			logger.Error(domainErr.Message,
				"code", string(domainErr.Code),
				"metadata", domainErr.Metadata,
				"cause", causeOf(domainErr),
			)
		}

		status := httperr.Status(domainErr.Code)
		label, ok := httpErrorLabel[domainErr.Code]
		if !ok {
			label = httpErrorLabel[errs.EINTERNAL]
		}

		return c.Status(status).JSON(errorResponse{
			Status:  status,
			Error:   label,
			Message: publicMessage(domainErr, status),
		})
	}
}

// serverErrorMessage holds the fixed message of each server-side failure.
// The real message names internal components (repository, table, dependency)
// and is only logged.
var serverErrorMessage = map[errs.Code]string{
	errs.EUNAVAILABLE:    "Service temporarily unavailable",
	errs.ETIMEOUT:        "Request timed out",
	errs.ENOTIMPLEMENTED: "Not implemented",
}

// publicMessage is what the client is told. Server-side failures get a
// fixed message so they cannot describe the internals.
func publicMessage(e *errs.Error, status int) string {
	if status < http.StatusInternalServerError {
		return e.Message
	}
	if message, ok := serverErrorMessage[e.Code]; ok {
		return message
	}
	return internalErrorMessage
}

// transportStatus recognizes the client errors raised by the framework
// itself (unknown route, wrong method, body too large, ...). They carry no
// domain meaning, so they keep their own status and a fixed message.
func transportStatus(err error) (int, bool) {
	var domainErr *errs.Error
	if errors.As(err, &domainErr) {
		return 0, false
	}
	var fiberErr *fiber.Error
	if errors.As(err, &fiberErr) && fiberErr.Code >= 400 && fiberErr.Code < 500 && fiberErr.Code != fiber.StatusNotFound {
		return fiberErr.Code, true
	}
	return 0, false
}

// statusOf returns the HTTP status the error handler will answer with.
func statusOf(err error) int {
	if status, ok := transportStatus(err); ok {
		return status
	}
	return httperr.Status(toDomainError(err).Code)
}

// toDomainError normalizes any error into an *errs.Error.
// Nil-cause fiber errors map to ENOTFOUND (404) or EINTERNAL otherwise.
// Unknown errors are wrapped in EINTERNAL with Reportable=true so they
// log and record at error level.
func toDomainError(err error) *errs.Error {
	var e *errs.Error
	if errors.As(err, &e) {
		return e
	}

	var fiberErr *fiber.Error
	if errors.As(err, &fiberErr) {
		if fiberErr.Code == fiber.StatusNotFound {
			return errs.Errorf(errs.ENOTFOUND, "Not found")
		}
		wrapped := errs.Wrap(errs.EINTERNAL, fiberErr, internalErrorMessage)
		wrapped.Reportable = true
		wrapped.Metadata = map[string]any{
			"fiberCode": fiberErr.Code,
		}
		return wrapped
	}

	wrapped := errs.Wrap(errs.EINTERNAL, err, internalErrorMessage)
	wrapped.Reportable = true
	return wrapped
}

// causeOf renders the wrapped error chain for the log line. It is never
// written to the response body.
func causeOf(e *errs.Error) string {
	if e.Cause == nil {
		return ""
	}
	return e.Cause.Error()
}
