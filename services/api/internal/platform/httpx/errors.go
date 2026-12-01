// Package httpx holds the JSON response helpers, the API error type, the request
// decoder and pagination parsing shared by all handlers.
package httpx

import (
	"errors"
	"fmt"
	"net/http"
)

// Error codes (machine readable, stable).
const (
	CodeBadRequest         = "BAD_REQUEST"
	CodeValidationFailed   = "VALIDATION_FAILED"
	CodeUnauthorized       = "UNAUTHORIZED"
	CodeForbidden          = "FORBIDDEN"
	CodeCSRFFailed         = "CSRF_FAILED"
	CodeNotFound           = "NOT_FOUND"
	CodeConflict           = "CONFLICT"
	CodePayloadTooLarge    = "PAYLOAD_TOO_LARGE"
	CodeUnsupportedMedia   = "UNSUPPORTED_MEDIA_TYPE"
	CodeRateLimited        = "RATE_LIMITED"
	CodeInternal           = "INTERNAL_ERROR"
	CodeMethodNotAllowed   = "METHOD_NOT_ALLOWED"
	CodeServiceUnavailable = "SERVICE_UNAVAILABLE"
)

// Error is an API error that maps to the PLAN §7 error JSON shape.
type Error struct {
	Status  int
	Code    string
	Message string
	// Fields maps a JSON field name to a machine error code (for i18n), e.g. "customer_phone": "invalid_bd_phone".
	Fields map[string]string
	// Details carries structured extra data (e.g. stock problems). Must be safe to show publicly.
	Details any
	// Extra adds top-level keys to the error object (e.g. order_number). Must be safe to show publicly.
	Extra map[string]any
	// Err is the internal cause; it is logged, never sent to clients.
	Err error
}

func (e *Error) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s (%d): %s: %v", e.Code, e.Status, e.Message, e.Err)
	}
	return fmt.Sprintf("%s (%d): %s", e.Code, e.Status, e.Message)
}

func (e *Error) Unwrap() error { return e.Err }

// NewError builds an *Error.
func NewError(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

// WithDetails returns a copy of e with Details set.
func (e *Error) WithDetails(d any) *Error {
	c := *e
	c.Details = d
	return &c
}

// WithExtra returns a copy of e with an extra top-level key.
func (e *Error) WithExtra(key string, v any) *Error {
	c := *e
	c.Extra = map[string]any{}
	for k, val := range e.Extra {
		c.Extra[k] = val
	}
	c.Extra[key] = v
	return &c
}

// BadRequest is a 400 for malformed input.
func BadRequest(message string) *Error {
	return NewError(http.StatusBadRequest, CodeBadRequest, message)
}

// Validation is a 422 with per-field machine codes.
func Validation(fields map[string]string) *Error {
	return &Error{Status: http.StatusUnprocessableEntity, Code: CodeValidationFailed, Message: "Some fields are invalid.", Fields: fields}
}

// Unprocessable is a 422 with a specific code.
func Unprocessable(code, message string) *Error {
	return NewError(http.StatusUnprocessableEntity, code, message)
}

// Unauthorized is a 401.
func Unauthorized() *Error {
	return NewError(http.StatusUnauthorized, CodeUnauthorized, "Please log in.")
}

// Forbidden is a 403.
func Forbidden(code, message string) *Error {
	return NewError(http.StatusForbidden, code, message)
}

// NotFound is a 404 with a generic message.
func NotFound() *Error {
	return NewError(http.StatusNotFound, CodeNotFound, "Not found.")
}

// Conflict is a 409.
func Conflict(code, message string) *Error {
	return NewError(http.StatusConflict, code, message)
}

// TooLarge is a 413.
func TooLarge(message string) *Error {
	return NewError(http.StatusRequestEntityTooLarge, CodePayloadTooLarge, message)
}

// UnsupportedMedia is a 415.
func UnsupportedMedia(message string) *Error {
	return NewError(http.StatusUnsupportedMediaType, CodeUnsupportedMedia, message)
}

// Internal wraps an unexpected error as a generic 500.
func Internal(err error) *Error {
	return &Error{Status: http.StatusInternalServerError, Code: CodeInternal, Message: "Something went wrong. Please try again.", Err: err}
}

// AsError converts any error into an *Error (unknown errors become 500).
func AsError(err error) *Error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return Internal(err)
}
