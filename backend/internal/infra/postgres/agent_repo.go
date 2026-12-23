package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/agentapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/agentic"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AgentRepo implements agentapp.Store over PostgreSQL using pgxpool.
type AgentRepo struct {
	pool *pgxpool.Pool
}

func NewAgentRepo(pool *pgxpool.Pool) *AgentRepo {
	return &AgentRepo{pool: pool}
}

func mapAgentPGError(err error, conflictMsg string) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return agentic.NewError(409, "conflict", conflictMsg)
	}
	return err
}

func (r *AgentRepo) ListSkills(ctx context.Context) ([]agentic.Skill, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, slug, name, category, studio_domain, description, visibility_scope,
       allowed_dept_ids, allowed_group_ids, active_version_id, status, created_by, created_at, updated_at
FROM agent_skills ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var skills []agentic.Skill
	verIDs := map[string]int{}
	for rows.Next() {
		sk, err := scanSkill(rows)
		if err != nil {
			return nil, err
		}
		if sk.ActiveVersionID != nil && *sk.ActiveVersionID != "" {
			verIDs[*sk.ActiveVersionID] = len(skills)
		}
		skills = append(skills, *sk)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	vRows, err := r.pool.Query(ctx, `
SELECT id, skill_id, semver, skill_markdown, input_schema_json, bound_tool_names, example_io_json, published_by, created_at
FROM agent_skill_versions`)
	if err != nil {
		return nil, err
	}
	defer vRows.Close()
	for vRows.Next() {
		v, err := scanSkillVersion(vRows)
		if err != nil {
			return nil, err
		}
		if idx, ok := verIDs[v.ID]; ok {
			cp := *v
			skills[idx].ActiveVersion = &cp
		}
	}
	return skills, vRows.Err()
}

func scanSkill(row pgx.Row) (*agentic.Skill, error) {
	var sk agentic.Skill
	var vis string
	if err := row.Scan(
		&sk.ID, &sk.Slug, &sk.Name, &sk.Category, &sk.StudioDomain, &sk.Description, &vis,
		&sk.AllowedDeptIDs, &sk.AllowedGroupIDs, &sk.ActiveVersionID, &sk.Status, &sk.CreatedBy, &sk.CreatedAt, &sk.UpdatedAt,
	); err != nil {
		return nil, err
	}
	sk.VisibilityScope = agentic.VisibilityScope(vis)
	if sk.AllowedDeptIDs == nil {
		sk.AllowedDeptIDs = []string{}
	}
	if sk.AllowedGroupIDs == nil {
		sk.AllowedGroupIDs = []string{}
	}
	return &sk, nil
}

func scanSkillVersion(row pgx.Row) (*agentic.SkillVersion, error) {
	var v agentic.SkillVersion
	var schemaRaw, exRaw []byte
	if err := row.Scan(
		&v.ID, &v.SkillID, &v.Semver, &v.SkillMarkdown, &schemaRaw, &v.BoundToolNames, &exRaw, &v.PublishedBy, &v.CreatedAt,
	); err != nil {
		return nil, err
	}
	v.InputSchema = map[string]any{}
	if len(schemaRaw) > 0 {
		_ = json.Unmarshal(schemaRaw, &v.InputSchema)
	}
	if len(exRaw) > 0 {
		v.ExampleIO = map[string]any{}
		_ = json.Unmarshal(exRaw, &v.ExampleIO)
	}
	if v.BoundToolNames == nil {
		v.BoundToolNames = []string{}
	}
	return &v, nil
}

func (r *AgentRepo) GetSkill(ctx context.Context, id string) (*agentic.Skill, error) {
	row := r.pool.QueryRow(ctx, `
SELECT id, slug, name, category, studio_domain, description, visibility_scope,
       allowed_dept_ids, allowed_group_ids, active_version_id, status, created_by, created_at, updated_at
FROM agent_skills WHERE id = $1`, id)
	sk, err := scanSkill(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, agentic.NewError(404, "not_found", "Skill 不存在")
	}
	if err != nil {
		return nil, err
	}
	if sk.ActiveVersionID != nil && *sk.ActiveVersionID != "" {
		vRow := r.pool.QueryRow(ctx, `
SELECT id, skill_id, semver, skill_markdown, input_schema_json, bound_tool_names, example_io_json, published_by, created_at
FROM agent_skill_versions WHERE id = $1`, *sk.ActiveVersionID)
		if v, err := scanSkillVersion(vRow); err == nil {
			sk.ActiveVersion = v
		}
	}
	return sk, nil
}

func (r *AgentRepo) GetSkillBySlug(ctx context.Context, slug string) (*agentic.Skill, error) {
	row := r.pool.QueryRow(ctx, `
SELECT id, slug, name, category, studio_domain, description, visibility_scope,
       allowed_dept_ids, allowed_group_ids, active_version_id, status, created_by, created_at, updated_at
FROM agent_skills WHERE slug = $1`, slug)
	sk, err := scanSkill(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, agentic.NewError(404, "not_found", "Skill 不存在")
	}
	if err != nil {
		return nil, err
	}
	if sk.ActiveVersionID != nil && *sk.ActiveVersionID != "" {
		vRow := r.pool.QueryRow(ctx, `
SELECT id, skill_id, semver, skill_markdown, input_schema_json, bound_tool_names, example_io_json, published_by, created_at
FROM agent_skill_versions WHERE id = $1`, *sk.ActiveVersionID)
		if v, err := scanSkillVersion(vRow); err == nil {
			sk.ActiveVersion = v
		}
	}
	return sk, nil
}

func (r *AgentRepo) CreateSkillWithVersion(ctx context.Context, skill agentic.Skill, version agentic.SkillVersion) (*agentic.Skill, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	_, err = tx.Exec(ctx, `
INSERT INTO agent_skills (
    id, slug, name, category, studio_domain, description, visibility_scope,
    allowed_dept_ids, allowed_group_ids, active_version_id, status, created_by, created_at, updated_at
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`,
		skill.ID, skill.Slug, skill.Name, skill.Category, skill.StudioDomain, skill.Description, string(skill.VisibilityScope),
		skill.AllowedDeptIDs, skill.AllowedGroupIDs, skill.ActiveVersionID, skill.Status, skill.CreatedBy, skill.CreatedAt, skill.UpdatedAt,
	)
	if err != nil {
		return nil, mapAgentPGError(err, "Skill slug 已存在")
	}

	schemaRaw, _ := json.Marshal(version.InputSchema)
	exRaw, _ := json.Marshal(version.ExampleIO)
	_, err = tx.Exec(ctx, `
INSERT INTO agent_skill_versions (
    id, skill_id, semver, skill_markdown, input_schema_json, bound_tool_names, example_io_json, published_by, created_at
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		version.ID, version.SkillID, version.Semver, version.SkillMarkdown, schemaRaw, version.BoundToolNames, nullableBytes(exRaw), version.PublishedBy, version.CreatedAt,
	)
	if err != nil {
		return nil, mapAgentPGError(err, "Skill 版本冲突")
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.GetSkill(ctx, skill.ID)
}

func (r *AgentRepo) PublishSkillVersion(ctx context.Context, version agentic.SkillVersion) (*agentic.Skill, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	schemaRaw, _ := json.Marshal(version.InputSchema)
	exRaw, _ := json.Marshal(version.ExampleIO)
	_, err = tx.Exec(ctx, `
INSERT INTO agent_skill_versions (
    id, skill_id, semver, skill_markdown, input_schema_json, bound_tool_names, example_io_json, published_by, created_at
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		version.ID, version.SkillID, version.Semver, version.SkillMarkdown, schemaRaw, version.BoundToolNames, nullableBytes(exRaw), version.PublishedBy, version.CreatedAt,
	)
	if err != nil {
		return nil, mapAgentPGError(err, "该 Skill 版本号已发布")
	}
	_, err = tx.Exec(ctx, `UPDATE agent_skills SET active_version_id=$1, updated_at=$2 WHERE id=$3`, version.ID, version.CreatedAt, version.SkillID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.GetSkill(ctx, version.SkillID)
}

func (r *AgentRepo) ListSkillVersions(ctx context.Context, skillID string) ([]agentic.SkillVersion, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, skill_id, semver, skill_markdown, input_schema_json, bound_tool_names, example_io_json, published_by, created_at
FROM agent_skill_versions WHERE skill_id=$1 ORDER BY created_at DESC`, skillID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []agentic.SkillVersion
	for rows.Next() {
		v, err := scanSkillVersion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *v)
	}
	return out, rows.Err()
}

func (r *AgentRepo) ListMCPServers(ctx context.Context) ([]agentapp.MCPServerRecord, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, server_code, display_name, transport, endpoint_url, stdio_command, stdio_args,
       encrypted_auth_headers, timeout_ms, tool_allowlist, allowed_role_codes, discovered_tools_json,
       status, last_probe_at, last_probe_status, created_at, updated_at
FROM agent_mcp_servers ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []agentapp.MCPServerRecord
	for rows.Next() {
		rec, err := scanMCPServer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *rec)
	}
	return out, rows.Err()
}

func scanMCPServer(row pgx.Row) (*agentapp.MCPServerRecord, error) {
	var rec agentapp.MCPServerRecord
	var tr string
	var toolsRaw []byte
	if err := row.Scan(
		&rec.ID, &rec.ServerCode, &rec.DisplayName, &tr, &rec.EndpointURL, &rec.StdioCommand, &rec.StdioArgs,
		&rec.EncryptedAuthHeaders, &rec.TimeoutMS, &rec.ToolAllowlist, &rec.AllowedRoles, &toolsRaw,
		&rec.Status, &rec.LastProbeAt, &rec.LastProbeState, &rec.CreatedAt, &rec.UpdatedAt,
	); err != nil {
		return nil, err
	}
	rec.Transport = agentic.MCPTransport(tr)
	rec.HasAuthHeaders = rec.EncryptedAuthHeaders != ""
	if rec.StdioArgs == nil {
		rec.StdioArgs = []string{}
	}
	if rec.ToolAllowlist == nil {
		rec.ToolAllowlist = []string{}
	}
	if rec.AllowedRoles == nil {
		rec.AllowedRoles = []string{}
	}
	rec.DiscoveredTools = []agentic.MCPToolDescriptor{}
	if len(toolsRaw) > 0 {
		_ = json.Unmarshal(toolsRaw, &rec.DiscoveredTools)
	}
	return &rec, nil
}

func (r *AgentRepo) GetMCPServer(ctx context.Context, id string) (*agentapp.MCPServerRecord, error) {
	row := r.pool.QueryRow(ctx, `
SELECT id, server_code, display_name, transport, endpoint_url, stdio_command, stdio_args,
       encrypted_auth_headers, timeout_ms, tool_allowlist, allowed_role_codes, discovered_tools_json,
       status, last_probe_at, last_probe_status, created_at, updated_at
FROM agent_mcp_servers WHERE id=$1`, id)
	rec, err := scanMCPServer(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, agentic.NewError(404, "not_found", "MCP 服务不存在")
	}
	return rec, err
}

func (r *AgentRepo) CreateMCPServer(ctx context.Context, rec agentapp.MCPServerRecord) (*agentapp.MCPServerRecord, error) {
	toolsRaw, _ := json.Marshal(rec.DiscoveredTools)
	_, err := r.pool.Exec(ctx, `
INSERT INTO agent_mcp_servers (
    id, server_code, display_name, transport, endpoint_url, stdio_command, stdio_args,
    encrypted_auth_headers, timeout_ms, tool_allowlist, allowed_role_codes, discovered_tools_json,
    status, last_probe_status, created_at, updated_at
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`,
		rec.ID, rec.ServerCode, rec.DisplayName, string(rec.Transport), rec.EndpointURL, rec.StdioCommand, rec.StdioArgs,
		rec.EncryptedAuthHeaders, rec.TimeoutMS, rec.ToolAllowlist, rec.AllowedRoles, toolsRaw,
		rec.Status, rec.LastProbeState, rec.CreatedAt, rec.UpdatedAt,
	)
	if err != nil {
		return nil, mapAgentPGError(err, "MCP 服务编码已存在")
	}
	return r.GetMCPServer(ctx, rec.ID)
}

func (r *AgentRepo) UpdateMCPServer(ctx context.Context, rec agentapp.MCPServerRecord) (*agentapp.MCPServerRecord, error) {
	tag, err := r.pool.Exec(ctx, `
UPDATE agent_mcp_servers
SET display_name=$1, transport=$2, endpoint_url=$3, stdio_command=$4, stdio_args=$5,
    encrypted_auth_headers=$6, timeout_ms=$7, tool_allowlist=$8, allowed_role_codes=$9,
    status=$10, updated_at=$11
WHERE id=$12`,
		rec.DisplayName, string(rec.Transport), rec.EndpointURL, rec.StdioCommand, rec.StdioArgs,
		rec.EncryptedAuthHeaders, rec.TimeoutMS, rec.ToolAllowlist, rec.AllowedRoles,
		rec.Status, rec.UpdatedAt, rec.ID,
	)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, agentic.NewError(404, "not_found", "MCP 服务不存在")
	}
	return r.GetMCPServer(ctx, rec.ID)
}

func (r *AgentRepo) DeleteMCPServer(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM agent_mcp_servers WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return agentic.NewError(404, "not_found", "MCP 服务不存在")
	}
	return nil
}

func (r *AgentRepo) UpdateMCPProbe(ctx context.Context, id string, probedAt time.Time, status string, tools []agentic.MCPToolDescriptor) error {
	toolsRaw, _ := json.Marshal(tools)
	_, err := r.pool.Exec(ctx, `
UPDATE agent_mcp_servers
SET last_probe_at=$1, last_probe_status=$2, discovered_tools_json=COALESCE($3::jsonb, discovered_tools_json), updated_at=$1
WHERE id=$4`,
		probedAt, status, nullableBytes(toolsRaw), id,
	)
	return err
}

func (r *AgentRepo) CreateCopilotRun(ctx context.Context, run agentic.CopilotRun) (*agentic.CopilotRun, error) {
	inputsRaw, _ := json.Marshal(run.Inputs)
	eventsRaw, _ := json.Marshal(run.Events)
	_, err := r.pool.Exec(ctx, `
INSERT INTO agent_copilot_runs (
    id, thread_id, user_id, dept_id, workspace_id, studio_domain, skill_slug, prompt, inputs_json,
    status, events_json, output_text, error_code, created_at, updated_at
) VALUES ($1,NULLIF($2,''),$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`,
		run.ID, run.ThreadID, run.UserID, run.DeptID, run.WorkspaceID, run.StudioDomain, run.SkillSlug, run.Prompt, inputsRaw,
		string(run.Status), eventsRaw, run.OutputText, run.ErrorCode, run.CreatedAt, run.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return r.GetCopilotRun(ctx, run.ID)
}

func scanCopilotRun(row pgx.Row) (*agentic.CopilotRun, error) {
	var run agentic.CopilotRun
	var st string
	var inputsRaw, eventsRaw []byte
	if err := row.Scan(
		&run.ID, &run.ThreadID, &run.UserID, &run.DeptID, &run.WorkspaceID, &run.StudioDomain, &run.SkillSlug, &run.Prompt, &inputsRaw,
		&st, &eventsRaw, &run.OutputText, &run.ErrorCode, &run.CreatedAt, &run.UpdatedAt,
	); err != nil {
		return nil, err
	}
	run.Status = agentic.RunStatus(st)
	run.Inputs = map[string]any{}
	if len(inputsRaw) > 0 {
		_ = json.Unmarshal(inputsRaw, &run.Inputs)
	}
	run.Events = []agentic.CopilotEvent{}
	if len(eventsRaw) > 0 {
		_ = json.Unmarshal(eventsRaw, &run.Events)
	}
	return &run, nil
}

func (r *AgentRepo) GetCopilotRun(ctx context.Context, id string) (*agentic.CopilotRun, error) {
	row := r.pool.QueryRow(ctx, `
SELECT id, COALESCE(thread_id,''), user_id, dept_id, workspace_id, studio_domain, skill_slug, prompt, inputs_json,
       status, events_json, output_text, error_code, created_at, updated_at
FROM agent_copilot_runs WHERE id=$1`, id)
	run, err := scanCopilotRun(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, agentic.NewError(404, "not_found", "AI 导演会话记录不存在")
	}
	if err != nil {
		return nil, err
	}
	pRow := r.pool.QueryRow(ctx, `
SELECT id, run_id, checkpoint_id, tool_name, title, summary, proposal_json, status, decided_by, decision_note, created_at, decided_at
FROM agent_interrupts WHERE run_id=$1 AND status='pending' ORDER BY created_at DESC LIMIT 1`, run.ID)
	if prop, err := scanInterrupt(pRow); err == nil {
		run.PendingInterrupt = prop
	}
	return run, nil
}

func (r *AgentRepo) ListCopilotRuns(ctx context.Context, userID string, limit int) ([]agentic.CopilotRun, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, COALESCE(thread_id,''), user_id, dept_id, workspace_id, studio_domain, skill_slug, prompt, inputs_json,
       status, events_json, output_text, error_code, created_at, updated_at
FROM agent_copilot_runs WHERE user_id=$1 ORDER BY created_at DESC LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []agentic.CopilotRun
	for rows.Next() {
		run, err := scanCopilotRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *run)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	for i := range out {
		if out[i].Status != agentic.RunInterrupted {
			continue
		}
		run, err := r.GetCopilotRun(ctx, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].PendingInterrupt = run.PendingInterrupt
	}
	return out, nil
}

func (r *AgentRepo) CreateCopilotThread(ctx context.Context, thread agentic.CopilotThread) (*agentic.CopilotThread, error) {
	_, err := r.pool.Exec(ctx, `
INSERT INTO agent_copilot_threads (id, user_id, dept_id, workspace_id, title, skill_slug, created_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		thread.ID, thread.UserID, thread.DeptID, thread.WorkspaceID, thread.Title, thread.SkillSlug, thread.CreatedAt, thread.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return r.GetCopilotThread(ctx, thread.ID)
}

func (r *AgentRepo) GetCopilotThread(ctx context.Context, id string) (*agentic.CopilotThread, error) {
	var th agentic.CopilotThread
	err := r.pool.QueryRow(ctx, `
SELECT t.id, t.user_id, t.dept_id, t.workspace_id, t.title, t.skill_slug,
       (SELECT COUNT(*)::int FROM agent_copilot_runs r WHERE r.thread_id = t.id),
       COALESCE((SELECT r.prompt FROM agent_copilot_runs r WHERE r.thread_id = t.id ORDER BY r.created_at DESC LIMIT 1), ''),
       t.created_at, t.updated_at
FROM agent_copilot_threads t
WHERE t.id = $1`, id).Scan(
		&th.ID, &th.UserID, &th.DeptID, &th.WorkspaceID, &th.Title, &th.SkillSlug,
		&th.RunCount, &th.LastPrompt, &th.CreatedAt, &th.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, agentic.NewError(404, "not_found", "AI 导演对话不存在")
	}
	if err != nil {
		return nil, err
	}
	return &th, nil
}

func (r *AgentRepo) ListCopilotThreads(ctx context.Context, userID, workspaceID string, limit int) ([]agentic.CopilotThread, error) {
	rows, err := r.pool.Query(ctx, `
SELECT t.id, t.user_id, t.dept_id, t.workspace_id, t.title, t.skill_slug,
       (SELECT COUNT(*)::int FROM agent_copilot_runs r WHERE r.thread_id = t.id),
       COALESCE((SELECT r.prompt FROM agent_copilot_runs r WHERE r.thread_id = t.id ORDER BY r.created_at DESC LIMIT 1), ''),
       t.created_at, t.updated_at
FROM agent_copilot_threads t
WHERE t.user_id = $1 AND ($2 = '' OR t.workspace_id = $2)
ORDER BY t.updated_at DESC
LIMIT $3`, userID, workspaceID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]agentic.CopilotThread, 0)
	for rows.Next() {
		var th agentic.CopilotThread
		if err := rows.Scan(
			&th.ID, &th.UserID, &th.DeptID, &th.WorkspaceID, &th.Title, &th.SkillSlug,
			&th.RunCount, &th.LastPrompt, &th.CreatedAt, &th.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, th)
	}
	return out, rows.Err()
}

func (r *AgentRepo) UpdateCopilotThread(ctx context.Context, id, title, skillSlug string, updatedAt time.Time) (*agentic.CopilotThread, error) {
	tag, err := r.pool.Exec(ctx, `
UPDATE agent_copilot_threads SET title=$1, skill_slug=$2, updated_at=$3 WHERE id=$4`,
		title, skillSlug, updatedAt, id,
	)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, agentic.NewError(404, "not_found", "AI 导演对话不存在")
	}
	return r.GetCopilotThread(ctx, id)
}

func (r *AgentRepo) DeleteCopilotThread(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM agent_copilot_threads WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return agentic.NewError(404, "not_found", "AI 导演对话不存在")
	}
	return nil
}

func (r *AgentRepo) ListCopilotRunsByThread(ctx context.Context, threadID string, limit int) ([]agentic.CopilotRun, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, COALESCE(thread_id,''), user_id, dept_id, workspace_id, studio_domain, skill_slug, prompt, inputs_json,
       status, events_json, output_text, error_code, created_at, updated_at
FROM agent_copilot_runs
WHERE thread_id = $1
ORDER BY created_at ASC
LIMIT $2`, threadID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]agentic.CopilotRun, 0)
	for rows.Next() {
		run, err := scanCopilotRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *run)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	for i := range out {
		if out[i].Status != agentic.RunInterrupted {
			continue
		}
		run, err := r.GetCopilotRun(ctx, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].PendingInterrupt = run.PendingInterrupt
	}
	return out, nil
}

func (r *AgentRepo) UpdateCopilotRunState(ctx context.Context, runID string, status agentic.RunStatus, events []agentic.CopilotEvent, outputText, errCode string, updatedAt time.Time) error {
	eventsRaw, _ := json.Marshal(events)
	_, err := r.pool.Exec(ctx, `
UPDATE agent_copilot_runs SET status=$1, events_json=$2, output_text=$3, error_code=$4, updated_at=$5 WHERE id=$6`,
		string(status), eventsRaw, outputText, errCode, updatedAt, runID,
	)
	return err
}

func (r *AgentRepo) CreateInterrupt(ctx context.Context, prop agentic.InterruptProposal) error {
	propRaw, _ := json.Marshal(prop.Proposal)
	_, err := r.pool.Exec(ctx, `
INSERT INTO agent_interrupts (
    id, run_id, checkpoint_id, tool_name, title, summary, proposal_json, status, created_at
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		prop.ID, prop.RunID, prop.CheckpointID, prop.ToolName, prop.Title, prop.Summary, propRaw, string(prop.Status), prop.CreatedAt,
	)
	return err
}

func scanInterrupt(row pgx.Row) (*agentic.InterruptProposal, error) {
	var p agentic.InterruptProposal
	var st string
	var propRaw []byte
	if err := row.Scan(
		&p.ID, &p.RunID, &p.CheckpointID, &p.ToolName, &p.Title, &p.Summary, &propRaw,
		&st, &p.DecidedBy, &p.DecisionNote, &p.CreatedAt, &p.DecidedAt,
	); err != nil {
		return nil, err
	}
	p.Status = agentic.InterruptStatus(st)
	p.Proposal = map[string]any{}
	if len(propRaw) > 0 {
		_ = json.Unmarshal(propRaw, &p.Proposal)
	}
	return &p, nil
}

func (r *AgentRepo) GetInterruptByCheckpoint(ctx context.Context, runID, checkpointID string) (*agentic.InterruptProposal, error) {
	row := r.pool.QueryRow(ctx, `
SELECT id, run_id, checkpoint_id, tool_name, title, summary, proposal_json, status, decided_by, decision_note, created_at, decided_at
FROM agent_interrupts WHERE run_id=$1 AND checkpoint_id=$2`, runID, checkpointID)
	p, err := scanInterrupt(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, agentic.NewError(404, "not_found", "确认检查点不存在")
	}
	return p, err
}

func (r *AgentRepo) DecideInterrupt(ctx context.Context, interruptID string, nextStatus agentic.InterruptStatus, actorUserID, note string, decidedAt time.Time) error {
	tag, err := r.pool.Exec(ctx, `
UPDATE agent_interrupts SET status=$1, decided_by=$2, decision_note=$3, decided_at=$4 WHERE id=$5 AND status='pending'`,
		string(nextStatus), actorUserID, note, decidedAt, interruptID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return agentic.ErrInterruptNotPending("该确认检查点已处理，无法重复提交")
	}
	return nil
}

// PGCheckPointStore persists Eino ADK serialized Interrupt/Resume checkpoints in PostgreSQL.
type PGCheckPointStore struct {
	pool *pgxpool.Pool
}

func NewAgentCheckPointStore(pool *pgxpool.Pool) *PGCheckPointStore {
	return &PGCheckPointStore{pool: pool}
}

func (s *PGCheckPointStore) Get(ctx context.Context, checkPointID string) ([]byte, bool, error) {
	if s.pool == nil {
		return nil, false, ErrPoolUnavailable
	}
	var payload []byte
	err := s.pool.QueryRow(ctx, `SELECT payload FROM agent_checkpoints WHERE checkpoint_id = $1`, checkPointID).Scan(&payload)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return payload, true, nil
}

func (s *PGCheckPointStore) Set(ctx context.Context, checkPointID string, checkPoint []byte) error {
	if s.pool == nil {
		return ErrPoolUnavailable
	}
	_, err := s.pool.Exec(ctx, `
INSERT INTO agent_checkpoints (checkpoint_id, payload, updated_at)
VALUES ($1, $2, $3)
ON CONFLICT (checkpoint_id) DO UPDATE SET
    payload = EXCLUDED.payload,
    updated_at = EXCLUDED.updated_at`,
		checkPointID, checkPoint, time.Now().UTC(),
	)
	return err
}
