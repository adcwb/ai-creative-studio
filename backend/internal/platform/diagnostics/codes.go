package diagnostics

import "strings"

// Only application-defined codes enter public diagnostics or console logs.
var knownCodes = func() map[string]bool {
	out := map[string]bool{}
	for _, code := range strings.Fields(`
audit_unavailable auth_rate_limit auth_storage_error authentication_failed authentication_required
avatar_admin_required capability_constraint_violation client_address_invalid compute_node_unavailable config_conflict config_storage_error
conflict continuity_conflict csrf_denied database_unavailable department_cycle_denied department_not_empty
deployment_admin_required disabled email_already_exists envelope_error execution_interrupted
forbidden gateway_catalog_unavailable gateway_model_required gateway_target_denied http_transport_error
idempotency_conflict internal_error internal_panic interrupt_not_pending invalid_config invalid_configuration
invalid_content_type invalid_data_scope invalid_input invalid_json invalid_key invalid_live_transition invalid_media_key
mcp_stdio_disallowed mcp_tool_denied membership_conflict method_not_allowed model_key_unavailable not_found origin_denied
origin_required permission_denied provider_error provider_not_ready provider_rejected
provider_timeout provider_unavailable registration_disabled registration_domain_denied required
role_denied role_in_use skill_parse_error slot_unbound sso_account_denied sso_failed sso_limit
sso_state_denied sso_unavailable startup_failed storage_error storage_unavailable
trusted_origin_unconfigured unsupported_capability upload_conflict upstream_unrecognized user_disabled validation_error version_conflict
worker_failed`) {
		out[code] = true
	}
	return out
}()

func SafeCode(code string) string {
	if knownCodes[code] {
		return code
	}
	return "internal_error"
}
