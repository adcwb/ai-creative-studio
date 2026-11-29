package avatar

import "fmt"

type Error struct {
	Code       string
	Message    string
	Field      string
	HTTPStatus int
}

func (e *Error) Error() string {
	if e.Field != "" {
		return fmt.Sprintf("%s (%s): %s", e.Code, e.Field, e.Message)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func ErrValidation(field, message string) *Error {
	return &Error{Code: "validation_error", Field: field, Message: message, HTTPStatus: 400}
}

func ErrNotFound(message string) *Error {
	return &Error{Code: "not_found", Message: message, HTTPStatus: 404}
}

func ErrConflict(message string) *Error {
	return &Error{Code: "invalid_live_transition", Message: message, HTTPStatus: 409}
}
