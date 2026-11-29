package diagnostics

import "testing"

func TestSafeCodePreservesPhase4AndPhase5Codes(t *testing.T) {
	for _, code := range []string{
		"validation_error",
		"continuity_conflict",
		"invalid_live_transition",
		"avatar_admin_required",
		"permission_denied",
	} {
		if got := SafeCode(code); got != code {
			t.Fatalf("SafeCode(%q) = %q, want %q", code, got, code)
		}
	}
	if got := SafeCode("unregistered_debug_code"); got != "internal_error" {
		t.Fatalf("expected fallback internal_error, got %q", got)
	}
}
