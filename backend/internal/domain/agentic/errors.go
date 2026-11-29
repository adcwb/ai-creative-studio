// Package agentic defines pure domain rules for SKILL.md parsing, MCP security policies,
// and human-in-the-loop Interrupt/Resume orchestration using Go stdlib only.
package agentic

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
	return fmt.Sprintf("agentic error: %s", e.Code)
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

func NewFieldError(status int, code, message, field string) *Error {
	return &Error{HTTPStatus: status, Code: code, Message: message, Field: field}
}

func ErrSkillParse(field, msg string) *Error {
	return NewFieldError(400, "skill_parse_error", msg, field)
}

func ErrMCPStdioDisallowed(msg string) *Error {
	return NewFieldError(400, "mcp_stdio_disallowed", msg, "stdio_command")
}

func ErrMCPToolDenied(msg string) *Error {
	return NewError(403, "mcp_tool_denied", msg)
}

func ErrInterruptNotPending(msg string) *Error {
	return NewError(409, "interrupt_not_pending", msg)
}
