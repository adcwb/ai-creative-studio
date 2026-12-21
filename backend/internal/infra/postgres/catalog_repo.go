package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/catalogapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// CatalogRepo implements catalogapp.Store over PostgreSQL using pgxpool.
type CatalogRepo struct {
	pool *pgxpool.Pool
}

func NewCatalogRepo(pool *pgxpool.Pool) *CatalogRepo {
	return &CatalogRepo{pool: pool}
}

func mapCatalogPGError(err error, conflictMsg string) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return catalog.ErrConflict("conflict", conflictMsg)
		case "23503":
			return catalog.ErrConflict("conflict", "目标关联记录仍被引用，无法删除或修改")
		}
	}
	return err
}

func (r *CatalogRepo) ListProviders(ctx context.Context) ([]catalogapp.ProviderRecord, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, provider_code, display_name, protocol, base_url, encrypted_credential,
       max_concurrency, timeout_ms, status, last_probe_at, last_probe_status, created_at, updated_at
FROM ai_providers
ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []catalogapp.ProviderRecord
	for rows.Next() {
		var rec catalogapp.ProviderRecord
		var proto string
		if err := rows.Scan(
			&rec.ID, &rec.ProviderCode, &rec.DisplayName, &proto, &rec.BaseURL, &rec.EncryptedCredential,
			&rec.MaxConcurrency, &rec.TimeoutMS, &rec.Status, &rec.LastProbeAt, &rec.LastProbeState,
			&rec.CreatedAt, &rec.UpdatedAt,
		); err != nil {
			return nil, err
		}
		rec.Protocol = catalog.Protocol(proto)
		rec.HasCredential = rec.EncryptedCredential != ""
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (r *CatalogRepo) GetProvider(ctx context.Context, id string) (*catalogapp.ProviderRecord, error) {
	var rec catalogapp.ProviderRecord
	var proto string
	err := r.pool.QueryRow(ctx, `
SELECT id, provider_code, display_name, protocol, base_url, encrypted_credential,
       max_concurrency, timeout_ms, status, last_probe_at, last_probe_status, created_at, updated_at
FROM ai_providers WHERE id = $1`, id).Scan(
		&rec.ID, &rec.ProviderCode, &rec.DisplayName, &proto, &rec.BaseURL, &rec.EncryptedCredential,
		&rec.MaxConcurrency, &rec.TimeoutMS, &rec.Status, &rec.LastProbeAt, &rec.LastProbeState,
		&rec.CreatedAt, &rec.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, catalog.ErrNotFound("供应商不存在")
	}
	if err != nil {
		return nil, err
	}
	rec.Protocol = catalog.Protocol(proto)
	rec.HasCredential = rec.EncryptedCredential != ""
	return &rec, nil
}

func (r *CatalogRepo) CreateProvider(ctx context.Context, rec catalogapp.ProviderRecord) (*catalogapp.ProviderRecord, error) {
	_, err := r.pool.Exec(ctx, `
INSERT INTO ai_providers (
    id, provider_code, display_name, protocol, base_url, encrypted_credential,
    max_concurrency, timeout_ms, status, last_probe_status, created_at, updated_at
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		rec.ID, rec.ProviderCode, rec.DisplayName, string(rec.Protocol), rec.BaseURL, rec.EncryptedCredential,
		rec.MaxConcurrency, rec.TimeoutMS, rec.Status, rec.LastProbeState, rec.CreatedAt, rec.UpdatedAt,
	)
	if err != nil {
		return nil, mapCatalogPGError(err, "供应商编码已存在")
	}
	return r.GetProvider(ctx, rec.ID)
}

func (r *CatalogRepo) UpdateProvider(ctx context.Context, rec catalogapp.ProviderRecord) (*catalogapp.ProviderRecord, error) {
	tag, err := r.pool.Exec(ctx, `
UPDATE ai_providers
SET display_name=$1, protocol=$2, base_url=$3, encrypted_credential=$4,
    max_concurrency=$5, timeout_ms=$6, status=$7, updated_at=$8
WHERE id=$9`,
		rec.DisplayName, string(rec.Protocol), rec.BaseURL, rec.EncryptedCredential,
		rec.MaxConcurrency, rec.TimeoutMS, rec.Status, rec.UpdatedAt, rec.ID,
	)
	if err != nil {
		return nil, mapCatalogPGError(err, "供应商更新冲突")
	}
	if tag.RowsAffected() == 0 {
		return nil, catalog.ErrNotFound("供应商不存在")
	}
	return r.GetProvider(ctx, rec.ID)
}

func (r *CatalogRepo) DeleteProvider(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM ai_providers WHERE id = $1`, id)
	if err != nil {
		return mapCatalogPGError(err, "仍有模型引用该供应商，无法删除")
	}
	if tag.RowsAffected() == 0 {
		return catalog.ErrNotFound("供应商不存在")
	}
	return nil
}

func (r *CatalogRepo) UpdateProviderProbe(ctx context.Context, id string, probedAt time.Time, status string) error {
	_, err := r.pool.Exec(ctx, `
UPDATE ai_providers SET last_probe_at=$1, last_probe_status=$2, updated_at=$1 WHERE id=$3`,
		probedAt, status, id,
	)
	return err
}

func (r *CatalogRepo) ListComputeNodes(ctx context.Context) ([]catalog.ComputeNode, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, node_code, display_name, node_type, endpoint_url, webrtc_url, gpu_info_json,
       supported_engines, max_slots, active_leases, last_heartbeat_at, status, created_at, updated_at
FROM compute_nodes ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []catalog.ComputeNode
	for rows.Next() {
		n, err := scanComputeNode(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *n)
	}
	return out, rows.Err()
}

func (r *CatalogRepo) GetComputeNode(ctx context.Context, id string) (*catalog.ComputeNode, error) {
	row := r.pool.QueryRow(ctx, `
SELECT id, node_code, display_name, node_type, endpoint_url, webrtc_url, gpu_info_json,
       supported_engines, max_slots, active_leases, last_heartbeat_at, status, created_at, updated_at
FROM compute_nodes WHERE id = $1`, id)
	n, err := scanComputeNode(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, catalog.ErrNotFound("算力节点不存在")
	}
	return n, err
}

func scanComputeNode(row pgx.Row) (*catalog.ComputeNode, error) {
	var n catalog.ComputeNode
	var nt, st string
	var gpuRaw []byte
	if err := row.Scan(
		&n.ID, &n.NodeCode, &n.DisplayName, &nt, &n.EndpointURL, &n.WebRTCURL, &gpuRaw,
		&n.SupportedEngines, &n.MaxSlots, &n.ActiveLeases, &n.LastHeartbeatAt, &st, &n.CreatedAt, &n.UpdatedAt,
	); err != nil {
		return nil, err
	}
	n.NodeType = catalog.NodeType(nt)
	n.Status = catalog.NodeStatus(st)
	n.GPUInfo = map[string]any{}
	if len(gpuRaw) > 0 {
		_ = json.Unmarshal(gpuRaw, &n.GPUInfo)
	}
	if n.SupportedEngines == nil {
		n.SupportedEngines = []string{}
	}
	return &n, nil
}

func (r *CatalogRepo) CreateComputeNode(ctx context.Context, node catalog.ComputeNode) (*catalog.ComputeNode, error) {
	gpuRaw, _ := json.Marshal(node.GPUInfo)
	_, err := r.pool.Exec(ctx, `
INSERT INTO compute_nodes (
    id, node_code, display_name, node_type, endpoint_url, webrtc_url, gpu_info_json,
    supported_engines, max_slots, active_leases, status, created_at, updated_at
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		node.ID, node.NodeCode, node.DisplayName, string(node.NodeType), node.EndpointURL, node.WebRTCURL, gpuRaw,
		node.SupportedEngines, node.MaxSlots, node.ActiveLeases, string(node.Status), node.CreatedAt, node.UpdatedAt,
	)
	if err != nil {
		return nil, mapCatalogPGError(err, "算力节点编码已存在")
	}
	return r.GetComputeNode(ctx, node.ID)
}

func (r *CatalogRepo) UpdateComputeNode(ctx context.Context, node catalog.ComputeNode) (*catalog.ComputeNode, error) {
	tag, err := r.pool.Exec(ctx, `
UPDATE compute_nodes
SET display_name=$1, endpoint_url=$2, webrtc_url=$3, supported_engines=$4,
    max_slots=$5, status=$6, updated_at=$7
WHERE id=$8`,
		node.DisplayName, node.EndpointURL, node.WebRTCURL, node.SupportedEngines,
		node.MaxSlots, string(node.Status), node.UpdatedAt, node.ID,
	)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, catalog.ErrNotFound("算力节点不存在")
	}
	return r.GetComputeNode(ctx, node.ID)
}

func (r *CatalogRepo) RecordNodeHeartbeat(ctx context.Context, id string, gpuInfo map[string]any, activeLeases *int, status catalog.NodeStatus, now time.Time) (*catalog.ComputeNode, error) {
	var gpuRaw []byte
	if gpuInfo != nil {
		gpuRaw, _ = json.Marshal(gpuInfo)
	}
	tag, err := r.pool.Exec(ctx, `
UPDATE compute_nodes
SET gpu_info_json = COALESCE($1::jsonb, gpu_info_json),
    active_leases = COALESCE($2, active_leases),
    status = $3,
    last_heartbeat_at = $4,
    updated_at = $4
WHERE id = $5`,
		nullableBytes(gpuRaw), activeLeases, string(status), now, id,
	)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, catalog.ErrNotFound("算力节点不存在")
	}
	return r.GetComputeNode(ctx, id)
}

func nullableBytes(b []byte) []byte {
	if len(b) == 0 {
		return nil
	}
	return b
}

func (r *CatalogRepo) ListModels(ctx context.Context) ([]catalog.Model, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, provider_id, model_code, display_name, brand_icon, status, created_at, updated_at
FROM ai_models ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var models []catalog.Model
	byID := map[string]int{}
	for rows.Next() {
		var m catalog.Model
		if err := rows.Scan(&m.ID, &m.ProviderID, &m.ModelCode, &m.DisplayName, &m.BrandIcon, &m.Status, &m.CreatedAt, &m.UpdatedAt); err != nil {
			return nil, err
		}
		m.Capabilities = []catalog.ModelCapability{}
		byID[m.ID] = len(models)
		models = append(models, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	cRows, err := r.pool.Query(ctx, `
SELECT id, model_id, modality, capability_spec, enabled, created_at, updated_at
FROM ai_model_capabilities ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer cRows.Close()
	for cRows.Next() {
		c, err := scanCapability(cRows)
		if err != nil {
			return nil, err
		}
		if idx, ok := byID[c.ModelID]; ok {
			models[idx].Capabilities = append(models[idx].Capabilities, *c)
		}
	}
	return models, cRows.Err()
}

func (r *CatalogRepo) GetModel(ctx context.Context, id string) (*catalog.Model, error) {
	var m catalog.Model
	err := r.pool.QueryRow(ctx, `
SELECT id, provider_id, model_code, display_name, brand_icon, status, created_at, updated_at
FROM ai_models WHERE id = $1`, id).Scan(&m.ID, &m.ProviderID, &m.ModelCode, &m.DisplayName, &m.BrandIcon, &m.Status, &m.CreatedAt, &m.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, catalog.ErrNotFound("模型不存在")
	}
	if err != nil {
		return nil, err
	}
	m.Capabilities = []catalog.ModelCapability{}
	rows, err := r.pool.Query(ctx, `
SELECT id, model_id, modality, capability_spec, enabled, created_at, updated_at
FROM ai_model_capabilities WHERE model_id = $1 ORDER BY created_at ASC`, m.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		c, err := scanCapability(rows)
		if err != nil {
			return nil, err
		}
		m.Capabilities = append(m.Capabilities, *c)
	}
	return &m, rows.Err()
}

func scanCapability(row pgx.Row) (*catalog.ModelCapability, error) {
	var c catalog.ModelCapability
	var mod string
	var rawSpec []byte
	if err := row.Scan(&c.ID, &c.ModelID, &mod, &rawSpec, &c.Enabled, &c.CreatedAt, &c.UpdatedAt); err != nil {
		return nil, err
	}
	c.Modality = catalog.Modality(mod)
	if len(rawSpec) > 0 {
		_ = json.Unmarshal(rawSpec, &c.Spec)
	}
	c.Spec.Modality = c.Modality
	return &c, nil
}

func (r *CatalogRepo) CreateModel(ctx context.Context, model catalog.Model) (*catalog.Model, error) {
	_, err := r.pool.Exec(ctx, `
INSERT INTO ai_models (id, provider_id, model_code, display_name, brand_icon, status, created_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		model.ID, model.ProviderID, model.ModelCode, model.DisplayName, model.BrandIcon, model.Status, model.CreatedAt, model.UpdatedAt,
	)
	if err != nil {
		return nil, mapCatalogPGError(err, "同一供应商下模型标识码已存在")
	}
	return r.GetModel(ctx, model.ID)
}

func (r *CatalogRepo) UpdateModel(ctx context.Context, model catalog.Model) (*catalog.Model, error) {
	tag, err := r.pool.Exec(ctx, `
UPDATE ai_models SET display_name=$1, brand_icon=$2, status=$3, updated_at=$4 WHERE id=$5`,
		model.DisplayName, model.BrandIcon, model.Status, model.UpdatedAt, model.ID,
	)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, catalog.ErrNotFound("模型不存在")
	}
	return r.GetModel(ctx, model.ID)
}

func (r *CatalogRepo) UpsertCapability(ctx context.Context, cap catalog.ModelCapability) (*catalog.ModelCapability, error) {
	rawSpec, _ := json.Marshal(cap.Spec)
	var outID string
	err := r.pool.QueryRow(ctx, `
INSERT INTO ai_model_capabilities (id, model_id, modality, capability_spec, enabled, created_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7)
ON CONFLICT (model_id, modality) DO UPDATE SET
    capability_spec = EXCLUDED.capability_spec,
    enabled = EXCLUDED.enabled,
    updated_at = EXCLUDED.updated_at
RETURNING id`,
		cap.ID, cap.ModelID, string(cap.Modality), rawSpec, cap.Enabled, cap.CreatedAt, cap.UpdatedAt,
	).Scan(&outID)
	if err != nil {
		return nil, err
	}
	return r.GetCapability(ctx, outID)
}

func (r *CatalogRepo) GetCapability(ctx context.Context, capabilityID string) (*catalog.ModelCapability, error) {
	row := r.pool.QueryRow(ctx, `
SELECT id, model_id, modality, capability_spec, enabled, created_at, updated_at
FROM ai_model_capabilities WHERE id = $1`, capabilityID)
	c, err := scanCapability(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, catalog.ErrNotFound("模型能力条目不存在")
	}
	return c, err
}

func (r *CatalogRepo) ListSlotBindings(ctx context.Context) ([]catalog.SlotBinding, error) {
	rows, err := r.pool.Query(ctx, `
SELECT slot_code, display_name, modality, primary_capability_id, candidate_capability_ids, fallback_capability_id, updated_by, updated_at
FROM ai_slot_bindings ORDER BY slot_code ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []catalog.SlotBinding
	for rows.Next() {
		var b catalog.SlotBinding
		var mod string
		if err := rows.Scan(&b.SlotCode, &b.DisplayName, &mod, &b.PrimaryCapabilityID, &b.CandidateCapabilityIDs, &b.FallbackCapabilityID, &b.UpdatedBy, &b.UpdatedAt); err != nil {
			return nil, err
		}
		b.Modality = catalog.Modality(mod)
		if b.CandidateCapabilityIDs == nil {
			b.CandidateCapabilityIDs = []string{}
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (r *CatalogRepo) GetSlotBinding(ctx context.Context, slotCode string) (*catalog.SlotBinding, error) {
	var b catalog.SlotBinding
	var mod string
	err := r.pool.QueryRow(ctx, `
SELECT slot_code, display_name, modality, primary_capability_id, candidate_capability_ids, fallback_capability_id, updated_by, updated_at
FROM ai_slot_bindings WHERE slot_code = $1`, slotCode).Scan(
		&b.SlotCode, &b.DisplayName, &mod, &b.PrimaryCapabilityID, &b.CandidateCapabilityIDs, &b.FallbackCapabilityID, &b.UpdatedBy, &b.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, catalog.ErrNotFound("业务槽位不存在")
	}
	if err != nil {
		return nil, err
	}
	b.Modality = catalog.Modality(mod)
	if b.CandidateCapabilityIDs == nil {
		b.CandidateCapabilityIDs = []string{}
	}
	return &b, nil
}

func (r *CatalogRepo) UpdateSlotBinding(ctx context.Context, binding catalog.SlotBinding) (*catalog.SlotBinding, error) {
	tag, err := r.pool.Exec(ctx, `
UPDATE ai_slot_bindings
SET primary_capability_id=$1, candidate_capability_ids=$2, fallback_capability_id=$3, updated_by=$4, updated_at=$5
WHERE slot_code=$6`,
		binding.PrimaryCapabilityID, binding.CandidateCapabilityIDs, binding.FallbackCapabilityID,
		binding.UpdatedBy, binding.UpdatedAt, binding.SlotCode,
	)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, catalog.ErrNotFound("业务槽位不存在")
	}
	return r.GetSlotBinding(ctx, binding.SlotCode)
}

func hashJSONPayload(payload map[string]any) string {
	raw, _ := json.Marshal(payload)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func (r *CatalogRepo) EnqueueTask(ctx context.Context, rec catalogapp.EnqueueTaskRecord) (*catalog.Task, bool, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	row := tx.QueryRow(ctx, `
SELECT id, idempotency_key, user_id, dept_id, group_id, workspace_id, slot_code, capability_id, node_id,
       status, priority, payload_json, result_json, error_code, error_message, lease_token, lease_expires_at,
       attempt, max_attempts, created_at, updated_at, completed_at
FROM ai_tasks
WHERE user_id = $1 AND idempotency_key = $2
FOR UPDATE`, rec.UserID, rec.IdempotencyKey)

	existing, err := scanTask(row)
	if err == nil {
		if existing.SlotCode != rec.SlotCode || hashJSONPayload(existing.Payload) != hashJSONPayload(rec.Payload) {
			return nil, false, catalog.ErrConflict("idempotency_conflict", "相同幂等键提交了不一致的任务参数")
		}
		if err := tx.Commit(ctx); err != nil {
			return nil, false, err
		}
		return existing, false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, false, err
	}

	payloadRaw, _ := json.Marshal(rec.Payload)
	var capID any
	if rec.CapabilityID != "" {
		capID = rec.CapabilityID
	}
	now := time.Now().UTC()
	_, err = tx.Exec(ctx, `
INSERT INTO ai_tasks (
    id, idempotency_key, user_id, dept_id, group_id, workspace_id, slot_code,
    capability_id, node_id, status, priority, payload_json, max_attempts, created_at, updated_at
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,'queued',$10,$11,$12,$13,$13)`,
		rec.ID, rec.IdempotencyKey, rec.UserID, rec.DeptID, rec.GroupID, rec.WorkspaceID, rec.SlotCode,
		capID, rec.NodeID, rec.Priority, payloadRaw, rec.MaxAttempts, now,
	)
	if err != nil {
		return nil, false, mapCatalogPGError(err, "任务幂等键冲突")
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, false, err
	}
	t, err := r.GetTask(ctx, rec.ID)
	return t, true, err
}

func scanTask(row pgx.Row) (*catalog.Task, error) {
	var t catalog.Task
	var st string
	var payloadRaw, resultRaw []byte
	if err := row.Scan(
		&t.ID, &t.IdempotencyKey, &t.UserID, &t.DeptID, &t.GroupID, &t.WorkspaceID, &t.SlotCode, &t.CapabilityID, &t.NodeID,
		&st, &t.Priority, &payloadRaw, &resultRaw, &t.ErrorCode, &t.ErrorMessage, &t.LeaseToken, &t.LeaseExpiresAt,
		&t.Attempt, &t.MaxAttempts, &t.CreatedAt, &t.UpdatedAt, &t.CompletedAt,
	); err != nil {
		return nil, err
	}
	t.Status = catalog.TaskStatus(st)
	t.Payload = map[string]any{}
	if len(payloadRaw) > 0 {
		_ = json.Unmarshal(payloadRaw, &t.Payload)
	}
	if len(resultRaw) > 0 {
		t.Result = map[string]any{}
		_ = json.Unmarshal(resultRaw, &t.Result)
	}
	return &t, nil
}

func (r *CatalogRepo) GetTask(ctx context.Context, taskID string) (*catalog.Task, error) {
	row := r.pool.QueryRow(ctx, `
SELECT id, idempotency_key, user_id, dept_id, group_id, workspace_id, slot_code, capability_id, node_id,
       status, priority, payload_json, result_json, error_code, error_message, lease_token, lease_expires_at,
       attempt, max_attempts, created_at, updated_at, completed_at
FROM ai_tasks WHERE id = $1`, taskID)
	t, err := scanTask(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, catalog.ErrNotFound("任务不存在")
	}
	return t, err
}

func (r *CatalogRepo) ListTasks(ctx context.Context, userIDFilter, workspaceIDFilter, statusFilter string, limit int) ([]catalog.Task, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, idempotency_key, user_id, dept_id, group_id, workspace_id, slot_code, capability_id, node_id,
       status, priority, payload_json, result_json, error_code, error_message, lease_token, lease_expires_at,
       attempt, max_attempts, created_at, updated_at, completed_at
FROM ai_tasks
WHERE ($1 = '' OR user_id = $1)
  AND ($2 = '' OR workspace_id = $2)
  AND ($3 = '' OR status = $3)
ORDER BY created_at DESC
LIMIT $4`, userIDFilter, workspaceIDFilter, statusFilter, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []catalog.Task
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

func (r *CatalogRepo) CancelTask(ctx context.Context, taskID, userID string, isAdmin bool) (*catalog.Task, error) {
	tag, err := r.pool.Exec(ctx, `
UPDATE ai_tasks
SET status='cancelled', lease_token='', lease_expires_at=NULL, completed_at=$1, updated_at=$1
WHERE id=$2 AND ($3 OR user_id=$4) AND status IN ('queued','leased','running')`,
		time.Now().UTC(), taskID, isAdmin, userID,
	)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, catalog.ErrConflict("version_conflict", "任务不存在、无权取消或已进入终态")
	}
	return r.GetTask(ctx, taskID)
}

func (r *CatalogRepo) RetryTask(ctx context.Context, taskID, userID string, isAdmin bool) (*catalog.Task, error) {
	tag, err := r.pool.Exec(ctx, `
UPDATE ai_tasks
SET status='queued', error_code='', error_message='', result_json=NULL,
    completed_at=NULL, updated_at=$1, max_attempts=GREATEST(max_attempts,attempt+1)
WHERE id=$2 AND ($3 OR user_id=$4) AND status IN ('failed','cancelled')`,
		time.Now().UTC(), taskID, isAdmin, userID,
	)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, catalog.ErrConflict("retry_unavailable", "仅失败或已取消的任务可重试")
	}
	return r.GetTask(ctx, taskID)
}

func (r *CatalogRepo) DeleteTask(ctx context.Context, taskID, userID string, isAdmin bool) (*catalog.Task, error) {
	task, err := r.GetTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if !isAdmin && task.UserID != userID {
		return nil, iam.NewError(403, "permission_denied", "无权删除其他成员的异步任务")
	}
	tag, err := r.pool.Exec(ctx, `DELETE FROM ai_tasks WHERE id = $1`, taskID)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, catalog.ErrNotFound("任务不存在")
	}
	return task, nil
}

func (r *CatalogRepo) ClaimNextTask(ctx context.Context, leaseToken string, leaseTTL time.Duration, now time.Time) (*catalog.Task, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var id string
	err = tx.QueryRow(ctx, `
SELECT id
FROM ai_tasks
WHERE (status = 'queued' OR (status IN ('leased', 'running') AND lease_expires_at < $1))
  AND attempt < max_attempts
ORDER BY priority DESC, created_at ASC
FOR UPDATE SKIP LOCKED
LIMIT 1`, now).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	expiresAt := now.Add(leaseTTL)
	row := tx.QueryRow(ctx, `
UPDATE ai_tasks
SET status='leased', lease_token=$1, lease_expires_at=$2, attempt=attempt+1, updated_at=$3
WHERE id=$4
RETURNING id, idempotency_key, user_id, dept_id, group_id, workspace_id, slot_code, capability_id, node_id,
          status, priority, payload_json, result_json, error_code, error_message, lease_token, lease_expires_at,
          attempt, max_attempts, created_at, updated_at, completed_at`,
		leaseToken, expiresAt, now, id,
	)
	claimed, err := scanTask(row)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return claimed, nil
}

func (r *CatalogRepo) RenewTaskLease(ctx context.Context, taskID, leaseToken string, leaseTTL time.Duration, now time.Time) error {
	tag, err := r.pool.Exec(ctx, `
UPDATE ai_tasks
SET status='running', lease_expires_at=$1, updated_at=$2
WHERE id=$3 AND lease_token=$4 AND status IN ('leased','running')`,
		now.Add(leaseTTL), now, taskID, leaseToken,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return catalog.ErrConflict("version_conflict", "任务租约已过期或被抢占")
	}
	return nil
}

func (r *CatalogRepo) CompleteTask(ctx context.Context, input catalogapp.CompleteTaskInput, now time.Time) error {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	nextStatus := string(catalog.TaskFailed)
	if input.Succeeded {
		nextStatus = string(catalog.TaskSucceeded)
	}
	var resultRaw []byte
	if input.Result != nil {
		resultRaw, _ = json.Marshal(input.Result)
	}

	var deptID, userID, slotCode string
	var groupID *string
	err = tx.QueryRow(ctx, `
UPDATE ai_tasks
SET status=$1, result_json=$2, error_code=$3, error_message=$4,
    lease_token='', lease_expires_at=NULL, completed_at=$5, updated_at=$5
WHERE id=$6 AND lease_token=$7 AND status IN ('leased','running')
RETURNING dept_id, group_id, user_id, slot_code`,
		nextStatus, nullableBytes(resultRaw), input.ErrorCode, input.ErrorMessage, now,
		input.TaskID, input.LeaseToken,
	).Scan(&deptID, &groupID, &userID, &slotCode)
	if errors.Is(err, pgx.ErrNoRows) {
		return catalog.ErrConflict("version_conflict", "任务租约已失效，禁止陈旧提交")
	}
	if err != nil {
		return err
	}

	if input.Usage.ModelID != "" {
		_, err = tx.Exec(ctx, `
INSERT INTO ai_usage_ledger (
    id, task_id, dept_id, group_id, user_id, model_id, slot_code,
    latency_ms, input_tokens, output_tokens, media_seconds, created_at
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
			input.Usage.ID, input.TaskID, deptID, groupID, userID, input.Usage.ModelID, slotCode,
			input.Usage.LatencyMS, input.Usage.InputTokens, input.Usage.OutputTokens, input.Usage.MediaSeconds, now,
		)
		if err != nil {
			return fmt.Errorf("insert usage ledger: %w", err)
		}
	}
	return tx.Commit(ctx)
}

func (r *CatalogRepo) ReclaimExpiredLeases(ctx context.Context, now time.Time) (int, error) {
	tagFailed, err := r.pool.Exec(ctx, `
UPDATE ai_tasks
SET status='failed', error_code='worker_failed', error_message='租约超时且已达到最大重试次数',
    lease_token='', lease_expires_at=NULL, completed_at=$1, updated_at=$1
WHERE status IN ('leased','running') AND lease_expires_at < $1 AND attempt >= max_attempts`, now)
	if err != nil {
		return 0, err
	}
	tagRequeued, err := r.pool.Exec(ctx, `
UPDATE ai_tasks
SET status='queued', lease_token='', lease_expires_at=NULL, updated_at=$1
WHERE status IN ('leased','running') AND lease_expires_at < $1 AND attempt < max_attempts`, now)
	if err != nil {
		return 0, err
	}
	return int(tagFailed.RowsAffected() + tagRequeued.RowsAffected()), nil
}

func (r *CatalogRepo) ListUsageSummaries(ctx context.Context, deptIDFilter string) ([]catalog.UsageSummary, error) {
	rows, err := r.pool.Query(ctx, `
SELECT dept_id, slot_code, model_id, COUNT(*), COALESCE(SUM(input_tokens), 0), COALESCE(SUM(output_tokens), 0),
       COALESCE(SUM(media_seconds), 0), COALESCE(AVG(latency_ms)::int, 0)
FROM ai_usage_ledger
WHERE ($1 = '' OR dept_id = $1)
GROUP BY dept_id, slot_code, model_id
ORDER BY COUNT(*) DESC, dept_id ASC`, deptIDFilter)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []catalog.UsageSummary
	for rows.Next() {
		var u catalog.UsageSummary
		if err := rows.Scan(&u.DeptID, &u.SlotCode, &u.ModelID, &u.RequestCount, &u.InputTokens, &u.OutputTokens, &u.MediaSeconds, &u.AvgLatencyMS); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}
