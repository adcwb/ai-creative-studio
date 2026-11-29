// Package iam defines pure business entities, validation rules, materialized-path
// department tree operations, and 5-level RBAC + DataScope evaluation using Go stdlib only.
package iam

import "fmt"

// Error represents a domain-level error with a bounded diagnostic code and HTTP status.
type Error struct {
	HTTPStatus int
	Code       string
	Message    string
	Field      string
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("iam error: %s", e.Code)
}

// DiagnosticCode implements the platform diagnostics coded error contract.
func (e *Error) DiagnosticCode() string {
	if e == nil {
		return ""
	}
	return e.Code
}

// NewError creates a domain Error without an offending field name.
func NewError(status int, code, message string) *Error {
	return &Error{
		HTTPStatus: status,
		Code:       code,
		Message:    message,
	}
}

// NewFieldError creates a domain Error tied to a specific input field.
func NewFieldError(status int, code, message, field string) *Error {
	return &Error{
		HTTPStatus: status,
		Code:       code,
		Message:    message,
		Field:      field,
	}
}
