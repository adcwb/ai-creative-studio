// Package catalog defines pure domain models, strict capability_spec validation,
// GPU compute node health/selection rules, and slot routing using Go stdlib only.
package catalog

import "fmt"

// Error represents a bounded domain error with HTTP status mapping.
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
	return fmt.Sprintf("catalog error: %s", e.Code)
}

// DiagnosticCode implements the platform diagnostics coded error contract.
func (e *Error) DiagnosticCode() string {
	if e == nil {
		return ""
	}
	return e.Code
}

func NewError(status int, code, message string) *Error {
	return &Error{HTTPStatus: status, Code: code, Message: message}
}

func NewFieldError(status int, code, message, field string) *Error {
	return &Error{HTTPStatus: status, Code: code, Message: message, Field: field}
}

func ErrInvalidInput(field, message string) *Error {
	return NewFieldError(400, "invalid_input", message, field)
}

func ErrCapabilityViolation(field, message string) *Error {
	return NewFieldError(400, "capability_constraint_violation", message, field)
}

func ErrNotFound(message string) *Error {
	return NewError(404, "not_found", message)
}

func ErrConflict(code, message string) *Error {
	return NewError(409, code, message)
}

func ErrForbidden(code, message string) *Error {
	return NewError(403, code, message)
}

func ErrSlotUnbound(slotCode string) *Error {
	return NewFieldError(422, "slot_unbound", fmt.Sprintf("业务槽位 %s 尚未绑定主模型能力", slotCode), "slot_code")
}

func ErrComputeNodeUnavailable(message string) *Error {
	return NewError(503, "compute_node_unavailable", message)
}
