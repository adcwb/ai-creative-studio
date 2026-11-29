// Package shared defines pure, infrastructure-free domain contracts shared across modules.
package shared

// HealthReport represents the liveness and database readiness state of the API service.
type HealthReport struct {
	Status  string `json:"status"`
	Version string `json:"version"`
	DB      string `json:"db"`
}

// BuildInfo describes the compiled binary revision.
type BuildInfo struct {
	Revision string
}

// DomainError carries a bounded diagnostic error code and optional field name without leaking internals.
type DomainError struct {
	Code    string
	Message string
	Field   string
}

func (e *DomainError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return e.Message
	}
	return e.Code
}

// DiagnosticCode implements the platform diagnostics coded error contract.
func (e *DomainError) DiagnosticCode() string {
	if e == nil {
		return ""
	}
	return e.Code
}
