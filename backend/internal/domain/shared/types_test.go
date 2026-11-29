package shared

import "testing"

func TestDomainErrorContract(t *testing.T) {
	err := &DomainError{
		Code:    "invalid_input",
		Message: "field is required",
		Field:   "name",
	}
	if err.Error() != "field is required" {
		t.Fatalf("unexpected Error(): %q", err.Error())
	}
	if err.DiagnosticCode() != "invalid_input" {
		t.Fatalf("unexpected DiagnosticCode(): %q", err.DiagnosticCode())
	}

	codeOnly := &DomainError{Code: "permission_denied"}
	if codeOnly.Error() != "permission_denied" {
		t.Fatalf("expected fallback to code, got %q", codeOnly.Error())
	}

	var nilErr *DomainError
	if nilErr.Error() != "" || nilErr.DiagnosticCode() != "" {
		t.Fatalf("nil DomainError should return empty strings")
	}
}
