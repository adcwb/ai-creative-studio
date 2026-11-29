package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/avatar"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AvatarRepo implements avatarapp.Store over PostgreSQL using pgxpool.
type AvatarRepo struct {
	pool *pgxpool.Pool
}

func NewAvatarRepo(pool *pgxpool.Pool) *AvatarRepo {
	return &AvatarRepo{pool: pool}
}

func scanAvatarProfile(row pgx.Row) (*avatar.AvatarProfile, error) {
	var p avatar.AvatarProfile
	var engine string
	if err := row.Scan(
		&p.ID, &p.WorkspaceID, &p.OwnerUserID, &p.Name,
		&p.PortraitImageURL, &p.BaseVideoURL, &p.VoiceID, &engine,
		&p.AIWatermarkRequired, &p.Status, &p.CreatedAt, &p.UpdatedAt,
	); err != nil {
		return nil, err
	}
	p.PreferredEngine = avatar.EngineMode(engine)
	return &p, nil
}

func (r *AvatarRepo) ListProfiles(ctx context.Context, workspaceID string) ([]avatar.AvatarProfile, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, workspace_id, owner_user_id, name, portrait_image_url, base_video_url, voice_id, preferred_engine, ai_watermark_required, status, created_at, updated_at
FROM avatar_profiles WHERE workspace_id = $1 ORDER BY updated_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []avatar.AvatarProfile
	for rows.Next() {
		p, err := scanAvatarProfile(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

func (r *AvatarRepo) GetProfile(ctx context.Context, id string) (*avatar.AvatarProfile, error) {
	row := r.pool.QueryRow(ctx, `
SELECT id, workspace_id, owner_user_id, name, portrait_image_url, base_video_url, voice_id, preferred_engine, ai_watermark_required, status, created_at, updated_at
FROM avatar_profiles WHERE id = $1`, id)
	p, err := scanAvatarProfile(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, avatar.ErrNotFound("数字人档案不存在")
	}
	return p, err
}

func (r *AvatarRepo) CreateProfile(ctx context.Context, p avatar.AvatarProfile) (*avatar.AvatarProfile, error) {
	_, err := r.pool.Exec(ctx, `
INSERT INTO avatar_profiles (id, workspace_id, owner_user_id, name, portrait_image_url, base_video_url, voice_id, preferred_engine, ai_watermark_required, status, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		p.ID, p.WorkspaceID, p.OwnerUserID, p.Name, p.PortraitImageURL, p.BaseVideoURL, p.VoiceID, string(p.PreferredEngine), p.AIWatermarkRequired, p.Status, p.CreatedAt, p.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *AvatarRepo) ListJobs(ctx context.Context, workspaceID string) ([]avatar.AvatarJob, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, workspace_id, owner_user_id, avatar_profile_id, engine_mode, script_text, resolution, fps, ai_watermark_applied, task_id, output_url, status, created_at, updated_at
FROM avatar_jobs WHERE workspace_id = $1 ORDER BY updated_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []avatar.AvatarJob
	for rows.Next() {
		var j avatar.AvatarJob
		var mode string
		if err := rows.Scan(
			&j.ID, &j.WorkspaceID, &j.OwnerUserID, &j.AvatarProfileID, &mode,
			&j.ScriptText, &j.Resolution, &j.FPS, &j.AIWatermarkApplied,
			&j.TaskID, &j.OutputURL, &j.Status, &j.CreatedAt, &j.UpdatedAt,
		); err != nil {
			return nil, err
		}
		j.EngineMode = avatar.EngineMode(mode)
		out = append(out, j)
	}
	return out, rows.Err()
}

func (r *AvatarRepo) CreateJob(ctx context.Context, j avatar.AvatarJob) (*avatar.AvatarJob, error) {
	_, err := r.pool.Exec(ctx, `
INSERT INTO avatar_jobs (id, workspace_id, owner_user_id, avatar_profile_id, engine_mode, script_text, resolution, fps, ai_watermark_applied, task_id, output_url, status, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`,
		j.ID, j.WorkspaceID, j.OwnerUserID, j.AvatarProfileID, string(j.EngineMode), j.ScriptText, j.Resolution, j.FPS, j.AIWatermarkApplied, j.TaskID, j.OutputURL, j.Status, j.CreatedAt, j.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &j, nil
}

func scanLiveSession(row pgx.Row) (*avatar.LiveSession, error) {
	var s avatar.LiveSession
	var outMode, state string
	var scriptsRaw, dmRaw []byte
	if err := row.Scan(
		&s.ID, &s.WorkspaceID, &s.OwnerUserID, &s.AvatarProfileID, &s.Title,
		&outMode, &s.RTMPTargetURL, &state, &scriptsRaw, &dmRaw,
		&s.HumanTakeoverActive, &s.AIWatermarkApplied, &s.CreatedAt, &s.UpdatedAt,
	); err != nil {
		return nil, err
	}
	s.OutputMode = avatar.OutputMode(outMode)
	s.State = avatar.LiveState(state)
	if len(scriptsRaw) > 0 {
		_ = json.Unmarshal(scriptsRaw, &s.ScriptQueue)
	}
	if len(dmRaw) > 0 {
		_ = json.Unmarshal(dmRaw, &s.DanmakuQueue)
	}
	if s.ScriptQueue == nil {
		s.ScriptQueue = []string{}
	}
	if s.DanmakuQueue == nil {
		s.DanmakuQueue = []avatar.DanmakuItem{}
	}
	return &s, nil
}

func (r *AvatarRepo) ListLiveSessions(ctx context.Context, workspaceID string) ([]avatar.LiveSession, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, workspace_id, owner_user_id, avatar_profile_id, title, output_mode, rtmp_target_url, state, script_queue, danmaku_queue, human_takeover_active, ai_watermark_applied, created_at, updated_at
FROM avatar_live_sessions WHERE workspace_id = $1 ORDER BY updated_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []avatar.LiveSession
	for rows.Next() {
		s, err := scanLiveSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *s)
	}
	return out, rows.Err()
}

func (r *AvatarRepo) GetLiveSession(ctx context.Context, id string) (*avatar.LiveSession, error) {
	row := r.pool.QueryRow(ctx, `
SELECT id, workspace_id, owner_user_id, avatar_profile_id, title, output_mode, rtmp_target_url, state, script_queue, danmaku_queue, human_takeover_active, ai_watermark_applied, created_at, updated_at
FROM avatar_live_sessions WHERE id = $1`, id)
	s, err := scanLiveSession(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, avatar.ErrNotFound("直播场次不存在")
	}
	return s, err
}

func (r *AvatarRepo) CreateLiveSession(ctx context.Context, s avatar.LiveSession) (*avatar.LiveSession, error) {
	scriptsJSON, _ := json.Marshal(s.ScriptQueue)
	dmJSON, _ := json.Marshal(s.DanmakuQueue)
	_, err := r.pool.Exec(ctx, `
INSERT INTO avatar_live_sessions (id, workspace_id, owner_user_id, avatar_profile_id, title, output_mode, rtmp_target_url, state, script_queue, danmaku_queue, human_takeover_active, ai_watermark_applied, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb, $10::jsonb, $11, $12, $13, $14)`,
		s.ID, s.WorkspaceID, s.OwnerUserID, s.AvatarProfileID, s.Title, string(s.OutputMode), s.RTMPTargetURL, string(s.State), scriptsJSON, dmJSON, s.HumanTakeoverActive, s.AIWatermarkApplied, s.CreatedAt, s.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *AvatarRepo) UpdateLiveSession(ctx context.Context, s avatar.LiveSession) (*avatar.LiveSession, error) {
	scriptsJSON, _ := json.Marshal(s.ScriptQueue)
	dmJSON, _ := json.Marshal(s.DanmakuQueue)
	_, err := r.pool.Exec(ctx, `
UPDATE avatar_live_sessions
SET state = $2, script_queue = $3::jsonb, danmaku_queue = $4::jsonb, human_takeover_active = $5, ai_watermark_applied = $6, updated_at = $7
WHERE id = $1`,
		s.ID, string(s.State), scriptsJSON, dmJSON, s.HumanTakeoverActive, s.AIWatermarkApplied, s.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &s, nil
}
