// Package audio defines pure Voice Lab domain rules: 5-15s zero-shot voice cloning bounds,
// multi-character dubbing, monotonic word-level ASR timestamps, and SRT/VTT formatters using stdlib only.
package audio

import "fmt"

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
	return fmt.Sprintf("audio error: %s", e.Code)
}

func (e *Error) DiagnosticCode() string {
	if e == nil {
		return ""
	}
	return e.Code
}

func NewError(status int, code, message string) *Error {
	return &Error{HTTPStatus: status, Code: code, Message: message}
}

func ErrInvalidInput(field, message string) *Error {
	return &Error{HTTPStatus: 400, Code: "invalid_input", Message: message, Field: field}
}

func ErrNotFound(message string) *Error {
	return NewError(404, "not_found", message)
}
