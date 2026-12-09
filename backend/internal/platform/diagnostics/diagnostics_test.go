package diagnostics

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

func TestDiagnosticMetadataNeverEchoesUnrecognizedValues(t *testing.T) {
	secret := "Bearer sk-sp-private-token user@example.invalid private prompt"
	if SafeID(secret) == secret || !strings.HasPrefix(SafeID(secret), "sha256:") || SafeID(SafeID(secret)) != SafeID(secret) {
		t.Fatal("unsafe or unstable identifier")
	}
	if SafeUpstreamCode(secret) == secret || SafeCode(secret) != "internal_error" {
		t.Fatal("unsafe code")
	}
	id := "f63f4568-9026-4b82-b076-05f92f92f711"
	if SafeID(id) != id || SafeUpstreamCode("InvalidParameter") != "InvalidParameter" {
		t.Fatal("documented metadata lost")
	}
	var out bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&out, nil)))
	defer slog.SetDefault(old)
	Event(context.Background(), secret, secret, secret, &Upstream{HTTPStatus: 99999, Code: secret, RequestID: secret})
	if strings.Contains(out.String(), secret) || strings.Contains(out.String(), "user@example.invalid") {
		t.Fatal("raw metadata leaked")
	}
	var row map[string]any
	if json.Unmarshal(out.Bytes(), &row) != nil || row["upstream_http_status"] != float64(0) {
		t.Fatal("invalid structured log")
	}
}

func TestDiagnosticPanicDropsValuesAndRetainsInterruption(t *testing.T) {
	var out bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&out, nil)))
	defer slog.SetDefault(old)
	err := Invoke(context.Background(), "worker_panic", func() error { panic("sk-secret private-prompt user@example.invalid") })
	if !errors.Is(err, ErrPanic) || ErrorCode(err) != "execution_interrupted" || strings.Contains(out.String(), "sk-secret") || strings.Contains(out.String(), "private-prompt") || strings.Contains(out.String(), "goroutine") {
		t.Fatal("unsafe panic result/log")
	}
	if For("provider_rejected", 502).CauseKnown {
		t.Fatal("claimed an unknown supplier root cause")
	}
}

func TestDiagnosticHintsDistinguishLocalConfigurationFromSupplierRejection(t *testing.T) {
	for _, code := range []string{"provider_not_ready", "provider_unavailable", "gateway_target_denied", "unsupported_capability"} {
		if d := For(code, 0); d.Category != "configuration" || d.CauseKnown {
			t.Fatal("local readiness was misreported as supplier rejection", code, d)
		}
	}
	if d := For("provider_rejected", 502); d.Category != "upstream" || d.CauseKnown {
		t.Fatal("supplier rejection claimed a specific root cause", d)
	}
}

func TestV2CodesAndPrunedLegacyCodes(t *testing.T) {
	v2Cases := []struct {
		code     string
		status   int
		category string
	}{
		{"registration_domain_denied", 403, "access"},
		{"registration_disabled", 403, "access"},
		{"permission_denied", 403, "access"},
		{"avatar_admin_required", 403, "access"},
		{"deployment_admin_required", 403, "access"},
		{"user_disabled", 403, "access"},
		{"authentication_failed", 401, "authentication"},
		{"authentication_required", 401, "session_expired"},
		{"csrf_denied", 403, "session_expired"},
		{"auth_rate_limit", 429, "rate_limit"},
		{"department_cycle_denied", 400, "input"},
		{"department_cycle_denied", 409, "conflict"},
		{"department_not_empty", 409, "conflict"},
		{"email_already_exists", 409, "conflict"},
		{"role_in_use", 409, "conflict"},
		{"invalid_data_scope", 400, "input"},
		{"capability_constraint_violation", 400, "input"},
		{"envelope_error", 500, "configuration"},
		{"database_unavailable", 503, "storage"},
		{"connector_install_failed", 503, "configuration"},
		{"douyin_install_failed", 502, "configuration"},
	}
	for _, tc := range v2Cases {
		if got := SafeCode(tc.code); got != tc.code {
			t.Fatalf("SafeCode(%q) = %q, want %q", tc.code, got, tc.code)
		}
		if d := For(tc.code, tc.status); d.Category != tc.category {
			t.Fatalf("For(%q, %d).Category = %q, want %q", tc.code, tc.status, d.Category, tc.category)
		}
	}

	legacyPruned := []string{
		"social_not_configured",
		"social_oauth_failed",
		"avatar_cloud_task_failed",
		"unsupported_music_model",
		"story_storage_error",
		"series_storage_error",
		"library_storage_error",
		"prompt_archived",
		"revision_storage_error",
		"upload_closed",
		"workflow_unknown",
		"mock_failed",
		"alignment_source_changed",
		"budget_conflict",
		"copy_changed",
		"tenant_denied",
		"invalid_space",
		"reference_bridge_failed",
	}
	for _, code := range legacyPruned {
		if got := SafeCode(code); got != "internal_error" {
			t.Fatalf("pruned legacy code %q was not rejected (got %q)", code, got)
		}
	}
}
