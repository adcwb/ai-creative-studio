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

func TestSafeCodeAndForPreserveDouyinCodes(t *testing.T) {
	for _, code := range []string{
		"douyin_cli_not_installed",
		"douyin_auth_required",
		"douyin_auth_failed",
		"douyin_cli_error",
		"installer_unavailable",
		"unsupported_platform",
	} {
		if got := SafeCode(code); got != code {
			t.Fatalf("SafeCode(%q) = %q, want %q", code, got, code)
		}
	}
	if d := For("douyin_cli_not_installed", 503); d.Category != "configuration" {
		t.Fatalf("expected configuration category for douyin_cli_not_installed, got %q", d.Category)
	}
	if d := For("douyin_auth_required", 401); d.Category != "access" {
		t.Fatalf("expected access category for douyin_auth_required, got %q", d.Category)
	}
	if d := For("douyin_auth_failed", 502); d.Category != "upstream" {
		t.Fatalf("expected upstream category for douyin_auth_failed, got %q", d.Category)
	}
	for _, code := range []string{
		"connector_cli_not_installed",
		"connector_disabled",
		"connector_auth_required",
		"connector_not_found",
		"connector_cli_error",
	} {
		if got := SafeCode(code); got != code {
			t.Fatalf("SafeCode(%q) = %q, want %q", code, got, code)
		}
	}
	if d := For("connector_disabled", 403); d.Category != "configuration" {
		t.Fatalf("expected configuration category for connector_disabled, got %q", d.Category)
	}
	if d := For("connector_auth_required", 401); d.Category != "access" {
		t.Fatalf("expected access category for connector_auth_required, got %q", d.Category)
	}
	if d := For("connector_not_found", 404); d.Category != "input" {
		t.Fatalf("expected input category for connector_not_found, got %q", d.Category)
	}
	if d := For("connector_cli_error", 502); d.Category != "upstream" {
		t.Fatalf("expected upstream category for connector_cli_error, got %q", d.Category)
	}
}
