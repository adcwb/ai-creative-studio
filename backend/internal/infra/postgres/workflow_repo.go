package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/agentic"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// WorkflowRepo implements agentapp.StudioOpsStore over PostgreSQL tables from migration 0017.
type WorkflowRepo struct {
	pool *pgxpool.Pool
}

func NewWorkflowRepo(pool *pgxpool.Pool) *WorkflowRepo {
	return &WorkflowRepo{pool: pool}
}

// --- Copywriting Drafts ---

func (r *WorkflowRepo) ListCopywritingDrafts(ctx context.Context, workspaceID string) ([]agentic.CopywritingDraft, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, workspace_id, owner_user_id, template, topic, audience, target_length, reference_text, output_text, created_at, updated_at
FROM copywriting_drafts
WHERE workspace_id = $1
ORDER BY updated_at DESC
LIMIT 100`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []agentic.CopywritingDraft
	for rows.Next() {
		var d agentic.CopywritingDraft
		if err := rows.Scan(&d.ID, &d.WorkspaceID, &d.OwnerUserID, &d.Template, &d.Topic, &d.Audience, &d.TargetLength, &d.ReferenceText, &d.OutputText, &d.CreatedAt, &d.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (r *WorkflowRepo) GetCopywritingDraft(ctx context.Context, id string) (*agentic.CopywritingDraft, error) {
	var d agentic.CopywritingDraft
	err := r.pool.QueryRow(ctx, `
SELECT id, workspace_id, owner_user_id, template, topic, audience, target_length, reference_text, output_text, created_at, updated_at
FROM copywriting_drafts WHERE id = $1`, id).Scan(
		&d.ID, &d.WorkspaceID, &d.OwnerUserID, &d.Template, &d.Topic, &d.Audience, &d.TargetLength, &d.ReferenceText, &d.OutputText, &d.CreatedAt, &d.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, agentic.NewError(404, "not_found", "文案草稿不存在")
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (r *WorkflowRepo) CreateCopywritingDraft(ctx context.Context, d agentic.CopywritingDraft) (*agentic.CopywritingDraft, error) {
	_, err := r.pool.Exec(ctx, `
INSERT INTO copywriting_drafts (id, workspace_id, owner_user_id, template, topic, audience, target_length, reference_text, output_text, created_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		d.ID, d.WorkspaceID, d.OwnerUserID, d.Template, d.Topic, d.Audience, d.TargetLength, d.ReferenceText, d.OutputText, d.CreatedAt, d.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (r *WorkflowRepo) UpdateCopywritingDraft(ctx context.Context, d agentic.CopywritingDraft) (*agentic.CopywritingDraft, error) {
	tag, err := r.pool.Exec(ctx, `
UPDATE copywriting_drafts
SET template=$2, topic=$3, audience=$4, target_length=$5, reference_text=$6, output_text=$7, updated_at=$8
WHERE id=$1`,
		d.ID, d.Template, d.Topic, d.Audience, d.TargetLength, d.ReferenceText, d.OutputText, d.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, agentic.NewError(404, "not_found", "文案草稿不存在")
	}
	return &d, nil
}

func (r *WorkflowRepo) DeleteCopywritingDraft(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM copywriting_drafts WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return agentic.NewError(404, "not_found", "文案草稿不存在")
	}
	return nil
}

// --- Creative Templates ---

func (r *WorkflowRepo) ListCreativeTemplates(ctx context.Context, workspaceID string) ([]agentic.CreativeTemplate, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, workspace_id, owner_user_id, category, title, prompt, aspect_ratio, negative_prompt, created_at, updated_at
FROM creative_templates
WHERE workspace_id = $1
ORDER BY created_at DESC
LIMIT 200`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []agentic.CreativeTemplate
	for rows.Next() {
		var t agentic.CreativeTemplate
		if err := rows.Scan(&t.ID, &t.WorkspaceID, &t.OwnerUserID, &t.Category, &t.Title, &t.Prompt, &t.AspectRatio, &t.NegativePrompt, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *WorkflowRepo) CreateCreativeTemplate(ctx context.Context, tpl agentic.CreativeTemplate) (*agentic.CreativeTemplate, error) {
	_, err := r.pool.Exec(ctx, `
INSERT INTO creative_templates (id, workspace_id, owner_user_id, category, title, prompt, aspect_ratio, negative_prompt, created_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		tpl.ID, tpl.WorkspaceID, tpl.OwnerUserID, tpl.Category, tpl.Title, tpl.Prompt, tpl.AspectRatio, tpl.NegativePrompt, tpl.CreatedAt, tpl.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &tpl, nil
}

func (r *WorkflowRepo) DeleteCreativeTemplate(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM creative_templates WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return agentic.NewError(404, "not_found", "创意模板不存在")
	}
	return nil
}

// --- Workflow Runs ---

func scanWorkflowRun(row pgx.Row) (*agentic.WorkflowRun, error) {
	var run agentic.WorkflowRun
	var stepsRaw, resRaw []byte
	var completedAt *time.Time
	if err := row.Scan(
		&run.ID, &run.WorkspaceID, &run.OwnerUserID, &run.Title, &run.Brief, &run.AspectRatio,
		&stepsRaw, &run.Status, &run.ErrorMessage, &resRaw, &run.CreatedAt, &run.UpdatedAt, &completedAt,
	); err != nil {
		return nil, err
	}
	if len(stepsRaw) > 0 {
		_ = json.Unmarshal(stepsRaw, &run.Steps)
	}
	if run.Steps == nil {
		run.Steps = []agentic.WorkflowStepState{}
	}
	if len(resRaw) > 0 {
		_ = json.Unmarshal(resRaw, &run.Result)
	}
	if run.Result == nil {
		run.Result = map[string]any{}
	}
	run.CompletedAt = completedAt
	return &run, nil
}

func (r *WorkflowRepo) ListWorkflowRuns(ctx context.Context, workspaceID string, limit int) ([]agentic.WorkflowRun, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	rows, err := r.pool.Query(ctx, `
SELECT id, workspace_id, owner_user_id, title, brief, aspect_ratio, steps_json, status, error_message, result_json, created_at, updated_at, completed_at
FROM workflow_runs
WHERE workspace_id = $1
ORDER BY created_at DESC
LIMIT $2`, workspaceID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []agentic.WorkflowRun
	for rows.Next() {
		item, err := scanWorkflowRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *item)
	}
	return out, rows.Err()
}

func (r *WorkflowRepo) GetWorkflowRun(ctx context.Context, id string) (*agentic.WorkflowRun, error) {
	row := r.pool.QueryRow(ctx, `
SELECT id, workspace_id, owner_user_id, title, brief, aspect_ratio, steps_json, status, error_message, result_json, created_at, updated_at, completed_at
FROM workflow_runs WHERE id = $1`, id)
	run, err := scanWorkflowRun(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, agentic.NewError(404, "not_found", "工作流记录不存在")
	}
	return run, err
}

func (r *WorkflowRepo) CreateWorkflowRun(ctx context.Context, run agentic.WorkflowRun) (*agentic.WorkflowRun, error) {
	stepsJSON, _ := json.Marshal(run.Steps)
	resJSON, _ := json.Marshal(run.Result)
	_, err := r.pool.Exec(ctx, `
INSERT INTO workflow_runs (id, workspace_id, owner_user_id, title, brief, aspect_ratio, steps_json, status, error_message, result_json, created_at, updated_at, completed_at)
VALUES ($1,$2,$3,$4,$5,$6,$7::jsonb,$8,$9,$10::jsonb,$11,$12,$13)`,
		run.ID, run.WorkspaceID, run.OwnerUserID, run.Title, run.Brief, run.AspectRatio, stepsJSON, run.Status, run.ErrorMessage, resJSON, run.CreatedAt, run.UpdatedAt, run.CompletedAt)
	if err != nil {
		return nil, err
	}
	return &run, nil
}

func (r *WorkflowRepo) UpdateWorkflowRun(ctx context.Context, run agentic.WorkflowRun) error {
	stepsJSON, _ := json.Marshal(run.Steps)
	resJSON, _ := json.Marshal(run.Result)
	_, err := r.pool.Exec(ctx, `
UPDATE workflow_runs
SET steps_json=$2::jsonb, status=$3, error_message=$4, result_json=$5::jsonb, updated_at=$6, completed_at=$7
WHERE id=$1`,
		run.ID, stepsJSON, run.Status, run.ErrorMessage, resJSON, run.UpdatedAt, run.CompletedAt)
	return err
}

// --- Agent Profiles ---

func scanAgentProfile(row pgx.Row) (*agentic.AgentProfile, error) {
	var p agentic.AgentProfile
	if err := row.Scan(
		&p.ID, &p.Slug, &p.Name, &p.Description, &p.StudioDomain, &p.SlotCode,
		&p.SystemPrompt, &p.Temperature, &p.MaxIterations, &p.BoundSkillSlugs, &p.BoundMCPCodes,
		&p.Status, &p.CreatedBy, &p.CreatedAt, &p.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if p.BoundSkillSlugs == nil {
		p.BoundSkillSlugs = []string{}
	}
	if p.BoundMCPCodes == nil {
		p.BoundMCPCodes = []string{}
	}
	return &p, nil
}

func (r *WorkflowRepo) ListAgentProfiles(ctx context.Context) ([]agentic.AgentProfile, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, slug, name, description, studio_domain, slot_code, system_prompt, temperature, max_iterations, bound_skill_slugs, bound_mcp_codes, status, created_by, created_at, updated_at
FROM agent_profiles
ORDER BY updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []agentic.AgentProfile
	for rows.Next() {
		p, err := scanAgentProfile(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

func (r *WorkflowRepo) GetAgentProfile(ctx context.Context, id string) (*agentic.AgentProfile, error) {
	row := r.pool.QueryRow(ctx, `
SELECT id, slug, name, description, studio_domain, slot_code, system_prompt, temperature, max_iterations, bound_skill_slugs, bound_mcp_codes, status, created_by, created_at, updated_at
FROM agent_profiles WHERE id = $1`, id)
	p, err := scanAgentProfile(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, agentic.NewError(404, "not_found", "Agent 配置不存在")
	}
	return p, err
}

func (r *WorkflowRepo) CreateAgentProfile(ctx context.Context, p agentic.AgentProfile) (*agentic.AgentProfile, error) {
	_, err := r.pool.Exec(ctx, `
INSERT INTO agent_profiles (id, slug, name, description, studio_domain, slot_code, system_prompt, temperature, max_iterations, bound_skill_slugs, bound_mcp_codes, status, created_by, created_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`,
		p.ID, p.Slug, p.Name, p.Description, p.StudioDomain, p.SlotCode, p.SystemPrompt, p.Temperature, p.MaxIterations, p.BoundSkillSlugs, p.BoundMCPCodes, p.Status, p.CreatedBy, p.CreatedAt, p.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *WorkflowRepo) UpdateAgentProfile(ctx context.Context, p agentic.AgentProfile) (*agentic.AgentProfile, error) {
	tag, err := r.pool.Exec(ctx, `
UPDATE agent_profiles
SET slug=$2, name=$3, description=$4, studio_domain=$5, slot_code=$6, system_prompt=$7, temperature=$8, max_iterations=$9, bound_skill_slugs=$10, bound_mcp_codes=$11, status=$12, updated_at=$13
WHERE id=$1`,
		p.ID, p.Slug, p.Name, p.Description, p.StudioDomain, p.SlotCode, p.SystemPrompt, p.Temperature, p.MaxIterations, p.BoundSkillSlugs, p.BoundMCPCodes, p.Status, p.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, agentic.NewError(404, "not_found", "Agent 配置不存在")
	}
	return &p, nil
}

func (r *WorkflowRepo) DeleteAgentProfile(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM agent_profiles WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return agentic.NewError(404, "not_found", "Agent 配置不存在")
	}
	return nil
}
