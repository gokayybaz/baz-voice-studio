// Package apierror defines the standard API error type and error codes.
//
// Every error returned to clients carries a stable machine-readable Code,
// an HTTP status, and a user-facing Turkish message. Technical details of the
// underlying cause are kept in Err for logging and are never serialized.
package apierror

import (
	"errors"
	"net/http"
)

// Code is a stable, machine-readable error identifier.
type Code string

// General error codes. Domain-specific codes are added by their modules.
const (
	CodeValidationFailed   Code = "VALIDATION_FAILED"
	CodeBadRequest         Code = "BAD_REQUEST"
	CodeUnauthorized       Code = "UNAUTHORIZED"
	CodeForbidden          Code = "FORBIDDEN"
	CodeNotFound           Code = "NOT_FOUND"
	CodeMethodNotAllowed   Code = "METHOD_NOT_ALLOWED"
	CodeConflict           Code = "CONFLICT"
	CodeServiceUnavailable Code = "SERVICE_UNAVAILABLE"
	CodeInternal           Code = "INTERNAL"
)

// Error is an API error.
type Error struct {
	Code    Code
	Status  int
	Message string
	Details map[string]any
	// Err is the underlying cause. It is logged, never sent to clients.
	Err error
}

// New creates an API error.
func New(status int, code Code, message string) *Error {
	return &Error{Code: code, Status: status, Message: message}
}

func (e *Error) Error() string {
	if e.Err != nil {
		return string(e.Code) + ": " + e.Message + ": " + e.Err.Error()
	}
	return string(e.Code) + ": " + e.Message
}

func (e *Error) Unwrap() error { return e.Err }

// WithDetails returns a copy of the error with the given details attached.
func (e *Error) WithDetails(details map[string]any) *Error {
	cp := *e
	cp.Details = details
	return &cp
}

// Wrap returns a copy of the error with the underlying cause attached.
func (e *Error) Wrap(err error) *Error {
	cp := *e
	cp.Err = err
	return &cp
}

// NotFound returns a 404 error.
func NotFound(message string) *Error {
	return New(http.StatusNotFound, CodeNotFound, message)
}

// Validation returns a 422 error with per-field problems.
func Validation(fields map[string]string) *Error {
	details := make(map[string]any, len(fields))
	for k, v := range fields {
		details[k] = v
	}
	return New(http.StatusUnprocessableEntity, CodeValidationFailed, "Gönderilen veriler geçersiz.").
		WithDetails(map[string]any{"fields": details})
}

// Internal returns a 500 error that hides the cause from the client.
func Internal(err error) *Error {
	return New(http.StatusInternalServerError, CodeInternal,
		"Beklenmeyen bir hata oluştu. Ayrıntılar sunucu loglarına kaydedildi.").Wrap(err)
}

// From converts any error into an *Error. Unknown errors become Internal.
func From(err error) *Error {
	var apiErr *Error
	if errors.As(err, &apiErr) {
		return apiErr
	}
	return Internal(err)
}
