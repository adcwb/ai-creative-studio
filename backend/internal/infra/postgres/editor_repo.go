package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/editor"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// EditorRepo implements editorapp.Store over PostgreSQL using pgxpool.
type EditorRepo struct {
	pool *pgxpool.Pool
}

func NewEditorRepo(pool *pgxpool.Pool) *EditorRepo {
	return &EditorRepo{pool: pool}
}

func scanEditorProject(row pgx.Row) (*editor.Project, error) {
	var p editor.Project
	var tracksRaw, duckingRaw []byte
	if err := row.Scan(
		&p.ID, &p.WorkspaceID, &p.OwnerUserID, &p.DeptID, &p.Title,
		&p.FPS, &p.Width, &p.Height, &tracksRaw, &duckingRaw,
		&p.LastRenderTaskID, &p.LastRenderURL, &p.CreatedAt, &p.UpdatedAt,
	); err != nil {
		return nil, err
	}
	p.Ducking = editor.DefaultDucking()
	if len(tracksRaw) > 0 {
		_ = json.Unmarshal(tracksRaw, &p.Tracks)
	}
	if p.Tracks == nil {
		p.Tracks = []editor.TimelineTrack{}
	}
	if len(duckingRaw) > 0 {
		_ = json.Unmarshal(duckingRaw, &p.Ducking)
	}
	return &p, nil
}

func (r *EditorRepo) ListProjects(ctx context.Context, workspaceID string) ([]editor.Project, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, workspace_id, owner_user_id, dept_id, title, fps, width, height, tracks_json, ducking_json, last_render_task_id, last_render_url, created_at, updated_at
FROM editor_projects WHERE workspace_id = $1 ORDER BY updated_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []editor.Project
	for rows.Next() {
		p, err := scanEditorProject(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

func (r *EditorRepo) GetProject(ctx context.Context, projectID string) (*editor.Project, error) {
	row := r.pool.QueryRow(ctx, `
SELECT id, workspace_id, owner_user_id, dept_id, title, fps, width, height, tracks_json, ducking_json, last_render_task_id, last_render_url, created_at, updated_at
FROM editor_projects WHERE id = $1`, projectID)
	p, err := scanEditorProject(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, editor.ErrNotFound("剪辑项目不存在")
	}
	return p, err
}

func (r *EditorRepo) CreateProject(ctx context.Context, p editor.Project) (*editor.Project, error) {
	tracksJSON, _ := json.Marshal(p.Tracks)
	duckingJSON, _ := json.Marshal(p.Ducking)
	_, err := r.pool.Exec(ctx, `
INSERT INTO editor_projects (id, workspace_id, owner_user_id, dept_id, title, fps, width, height, tracks_json, ducking_json, last_render_task_id, last_render_url, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb, $10::jsonb, $11, $12, $13, $14)`,
		p.ID, p.WorkspaceID, p.OwnerUserID, p.DeptID, p.Title, p.FPS, p.Width, p.Height, tracksJSON, duckingJSON, p.LastRenderTaskID, p.LastRenderURL, p.CreatedAt, p.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *EditorRepo) UpdateProject(ctx context.Context, p editor.Project) (*editor.Project, error) {
	tracksJSON, _ := json.Marshal(p.Tracks)
	duckingJSON, _ := json.Marshal(p.Ducking)
	err := r.pool.QueryRow(ctx, `
UPDATE editor_projects
SET title = $2, fps = $3, width = $4, height = $5, tracks_json = $6::jsonb, ducking_json = $7::jsonb, updated_at = $8
WHERE id = $1 RETURNING last_render_task_id,last_render_url`,
		p.ID, p.Title, p.FPS, p.Width, p.Height, tracksJSON, duckingJSON, p.UpdatedAt).Scan(&p.LastRenderTaskID, &p.LastRenderURL)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *EditorRepo) DeleteProject(ctx context.Context, projectID string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM editor_projects WHERE id = $1`, projectID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return editor.ErrNotFound("剪辑项目不存在")
	}
	return nil
}

func (r *EditorRepo) UpdateImportedTracks(ctx context.Context, p editor.Project) error {
	tracksJSON, err := json.Marshal(p.Tracks)
	if err != nil {
		return err
	}
	tag, err := r.pool.Exec(ctx, `
UPDATE editor_projects SET tracks_json = $2::jsonb, updated_at = clock_timestamp()
WHERE id = $1 AND updated_at = $3`, p.ID, tracksJSON, p.UpdatedAt)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return &editor.Error{Code: "version_conflict", Message: "剪辑工程已更新，请重新加载后再补入视频", HTTPStatus: 409}
	}
	return nil
}
