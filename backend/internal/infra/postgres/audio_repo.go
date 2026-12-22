package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/audio"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AudioRepo implements audioapp.Store over PostgreSQL using pgxpool.
type AudioRepo struct {
	pool *pgxpool.Pool
}

func NewAudioRepo(pool *pgxpool.Pool) *AudioRepo {
	return &AudioRepo{pool: pool}
}

func (r *AudioRepo) ListVoices(ctx context.Context, workspaceID, deptID string) ([]audio.VoiceProfile, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, workspace_id, owner_user_id, dept_id, scope, name, language, engine,
       reference_audio_url, reference_duration_sec, reference_transcript, tags, is_builtin, created_at, updated_at
FROM audio_voices
WHERE scope = 'company'
   OR (scope = 'dept' AND dept_id = $2)
   OR workspace_id = $1
ORDER BY is_builtin DESC, created_at DESC`, workspaceID, deptID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []audio.VoiceProfile
	for rows.Next() {
		v, err := scanVoice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *v)
	}
	return out, rows.Err()
}

func scanVoice(row pgx.Row) (*audio.VoiceProfile, error) {
	var v audio.VoiceProfile
	if err := row.Scan(
		&v.ID, &v.WorkspaceID, &v.OwnerUserID, &v.DeptID, &v.Scope, &v.Name, &v.Language, &v.Engine,
		&v.ReferenceAudioURL, &v.ReferenceDurationSec, &v.ReferenceTranscript, &v.Tags, &v.IsBuiltin, &v.CreatedAt, &v.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if v.Tags == nil {
		v.Tags = []string{}
	}
	return &v, nil
}

func (r *AudioRepo) GetVoice(ctx context.Context, id string) (*audio.VoiceProfile, error) {
	row := r.pool.QueryRow(ctx, `
SELECT id, workspace_id, owner_user_id, dept_id, scope, name, language, engine,
       reference_audio_url, reference_duration_sec, reference_transcript, tags, is_builtin, created_at, updated_at
FROM audio_voices WHERE id = $1`, id)
	v, err := scanVoice(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, audio.ErrNotFound("音色档案不存在")
	}
	return v, err
}

func (r *AudioRepo) CreateVoice(ctx context.Context, v audio.VoiceProfile) (*audio.VoiceProfile, error) {
	_, err := r.pool.Exec(ctx, `
INSERT INTO audio_voices (
    id, workspace_id, owner_user_id, dept_id, scope, name, language, engine,
    reference_audio_url, reference_duration_sec, reference_transcript, tags, is_builtin, created_at, updated_at
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`,
		v.ID, v.WorkspaceID, v.OwnerUserID, v.DeptID, v.Scope, v.Name, v.Language, v.Engine,
		v.ReferenceAudioURL, v.ReferenceDurationSec, v.ReferenceTranscript, v.Tags, v.IsBuiltin, v.CreatedAt, v.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return r.GetVoice(ctx, v.ID)
}

func (r *AudioRepo) DeleteVoice(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM audio_voices WHERE id = $1 AND is_builtin = FALSE`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return audio.ErrNotFound("音色不存在或为系统内置音色")
	}
	return nil
}

func (r *AudioRepo) ListDubbingProjects(ctx context.Context, workspaceID string) ([]audio.DubbingProject, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, workspace_id, owner_user_id, title, lines_json, created_at, updated_at
FROM audio_dubbing_projects WHERE workspace_id = $1 ORDER BY updated_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []audio.DubbingProject
	for rows.Next() {
		p, err := scanDubbingProject(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

func scanDubbingProject(row pgx.Row) (*audio.DubbingProject, error) {
	var p audio.DubbingProject
	var linesRaw []byte
	if err := row.Scan(&p.ID, &p.WorkspaceID, &p.OwnerUserID, &p.Title, &linesRaw, &p.CreatedAt, &p.UpdatedAt); err != nil {
		return nil, err
	}
	p.Lines = []audio.DubbingLine{}
	if len(linesRaw) > 0 {
		_ = json.Unmarshal(linesRaw, &p.Lines)
	}
	return &p, nil
}

func (r *AudioRepo) GetDubbingProject(ctx context.Context, id string) (*audio.DubbingProject, error) {
	row := r.pool.QueryRow(ctx, `
SELECT id, workspace_id, owner_user_id, title, lines_json, created_at, updated_at
FROM audio_dubbing_projects WHERE id = $1`, id)
	p, err := scanDubbingProject(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, audio.ErrNotFound("配音工程不存在")
	}
	return p, err
}

func (r *AudioRepo) CreateDubbingProject(ctx context.Context, p audio.DubbingProject) (*audio.DubbingProject, error) {
	linesRaw, _ := json.Marshal(p.Lines)
	_, err := r.pool.Exec(ctx, `
INSERT INTO audio_dubbing_projects (id, workspace_id, owner_user_id, title, lines_json, created_at, updated_at)
VALUES ($1,$2,$3,$4,$5::jsonb,$6,$7)`,
		p.ID, p.WorkspaceID, p.OwnerUserID, p.Title, string(linesRaw), p.CreatedAt, p.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return r.GetDubbingProject(ctx, p.ID)
}

func (r *AudioRepo) UpdateDubbingProject(ctx context.Context, p audio.DubbingProject) (*audio.DubbingProject, error) {
	linesRaw, _ := json.Marshal(p.Lines)
	tag, err := r.pool.Exec(ctx, `
UPDATE audio_dubbing_projects SET title=$1, lines_json=$2::jsonb, updated_at=$3 WHERE id=$4`,
		p.Title, string(linesRaw), p.UpdatedAt, p.ID,
	)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, audio.ErrNotFound("配音工程不存在")
	}
	return r.GetDubbingProject(ctx, p.ID)
}

func (r *AudioRepo) DeleteDubbingProject(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM audio_dubbing_projects WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return audio.ErrNotFound("配音工程不存在")
	}
	return nil
}

func (r *AudioRepo) ListTranscripts(ctx context.Context, workspaceID string) ([]audio.Transcript, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, workspace_id, owner_user_id, title, source_media_url, language, hotwords, diarization_enabled,
       segments_json, status, task_id, error_message, created_at, updated_at
FROM audio_transcripts WHERE workspace_id = $1 ORDER BY updated_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []audio.Transcript
	for rows.Next() {
		tr, err := scanTranscript(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *tr)
	}
	return out, rows.Err()
}

func scanTranscript(row pgx.Row) (*audio.Transcript, error) {
	var tr audio.Transcript
	var segsRaw []byte
	if err := row.Scan(
		&tr.ID, &tr.WorkspaceID, &tr.OwnerUserID, &tr.Title, &tr.SourceMediaURL, &tr.Language,
		&tr.Hotwords, &tr.DiarizationEnabled, &segsRaw, &tr.Status, &tr.TaskID, &tr.ErrorMessage, &tr.CreatedAt, &tr.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if tr.Hotwords == nil {
		tr.Hotwords = []string{}
	}
	tr.Segments = []audio.TranscriptSegment{}
	if len(segsRaw) > 0 {
		_ = json.Unmarshal(segsRaw, &tr.Segments)
	}
	return &tr, nil
}

func (r *AudioRepo) GetTranscript(ctx context.Context, id string) (*audio.Transcript, error) {
	row := r.pool.QueryRow(ctx, `
SELECT id, workspace_id, owner_user_id, title, source_media_url, language, hotwords, diarization_enabled,
       segments_json, status, task_id, error_message, created_at, updated_at
FROM audio_transcripts WHERE id = $1`, id)
	tr, err := scanTranscript(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, audio.ErrNotFound("转录记录不存在")
	}
	return tr, err
}

func (r *AudioRepo) CreateTranscript(ctx context.Context, tr audio.Transcript) (*audio.Transcript, error) {
	// Lock the task through insertion so even a fast completion cannot miss its transcript.
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `INSERT INTO audio_transcripts
(id,workspace_id,owner_user_id,title,source_media_url,language,hotwords,diarization_enabled,
segments_json,status,task_id,error_message,created_at,updated_at)
SELECT $1,$2,$3,$4,$5,$6,$7,$8,
 COALESCE(result_json->'segments','[]'::jsonb),
 CASE WHEN status='succeeded' THEN 'ready' WHEN status IN ('cancelled','failed') THEN 'failed'
      WHEN status='queued' THEN 'queued' ELSE 'processing' END,
 id,error_message,$10,$11 FROM ai_tasks WHERE id=$9 AND workspace_id=$2 FOR UPDATE`, tr.ID, tr.WorkspaceID, tr.OwnerUserID, tr.Title, tr.SourceMediaURL, tr.Language, tr.Hotwords, tr.DiarizationEnabled, tr.TaskID, tr.CreatedAt, tr.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.GetTranscript(ctx, tr.ID)
}

func (r *AudioRepo) UpdateTranscriptSegments(ctx context.Context, id string, segs []audio.TranscriptSegment) (*audio.Transcript, error) {
	segsRaw, _ := json.Marshal(segs)
	tag, err := r.pool.Exec(ctx, `
UPDATE audio_transcripts SET segments_json=$1::jsonb, updated_at=$2 WHERE id=$3 AND status='ready'`,
		string(segsRaw), time.Now().UTC(), id,
	)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, audio.ErrNotFound("转录记录不存在")
	}
	return r.GetTranscript(ctx, id)
}
