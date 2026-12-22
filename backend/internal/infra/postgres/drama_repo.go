package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/dramaapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/drama"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DramaRepo implements dramaapp.Store over PostgreSQL using pgxpool.
type DramaRepo struct {
	pool *pgxpool.Pool
}

func NewDramaRepo(pool *pgxpool.Pool) *DramaRepo {
	return &DramaRepo{pool: pool}
}

func (r *DramaRepo) ListSeries(ctx context.Context, workspaceID string) ([]drama.Series, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, workspace_id, owner_user_id, dept_id, title, world_setting, style_guide, created_at, updated_at
FROM drama_series WHERE workspace_id = $1 ORDER BY updated_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []drama.Series
	for rows.Next() {
		var s drama.Series
		if err := rows.Scan(&s.ID, &s.WorkspaceID, &s.OwnerUserID, &s.DeptID, &s.Title, &s.WorldSetting, &s.StyleGuide, &s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *DramaRepo) GetSeries(ctx context.Context, seriesID string) (*drama.Series, error) {
	var s drama.Series
	err := r.pool.QueryRow(ctx, `
SELECT id, workspace_id, owner_user_id, dept_id, title, world_setting, style_guide, created_at, updated_at
FROM drama_series WHERE id = $1`, seriesID).Scan(
		&s.ID, &s.WorkspaceID, &s.OwnerUserID, &s.DeptID, &s.Title, &s.WorldSetting, &s.StyleGuide, &s.CreatedAt, &s.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, drama.ErrNotFound("漫剧系列不存在")
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *DramaRepo) CreateSeries(ctx context.Context, s drama.Series) (*drama.Series, error) {
	_, err := r.pool.Exec(ctx, `
INSERT INTO drama_series (id, workspace_id, owner_user_id, dept_id, title, world_setting, style_guide, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		s.ID, s.WorkspaceID, s.OwnerUserID, s.DeptID, s.Title, s.WorldSetting, s.StyleGuide, s.CreatedAt, s.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *DramaRepo) UpdateSeries(ctx context.Context, s drama.Series) (*drama.Series, error) {
	tag, err := r.pool.Exec(ctx, `
UPDATE drama_series
SET title = $1, world_setting = $2, style_guide = $3, updated_at = $4
WHERE id = $5`,
		s.Title, s.WorldSetting, s.StyleGuide, s.UpdatedAt, s.ID)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, drama.ErrNotFound("漫剧系列不存在")
	}
	return &s, nil
}

func scanDramaAsset(row pgx.Row) (*drama.BibleAsset, error) {
	var a drama.BibleAsset
	var kind string
	var refsRaw, tokensRaw []byte
	if err := row.Scan(&a.ID, &a.SeriesID, &kind, &a.Name, &a.Description, &a.LockedVer, &refsRaw, &a.VoiceID, &tokensRaw, &a.CreatedAt, &a.UpdatedAt); err != nil {
		return nil, err
	}
	a.Kind = drama.AssetKind(kind)
	if len(refsRaw) > 0 {
		_ = json.Unmarshal(refsRaw, &a.RefImageURLs)
	}
	if len(tokensRaw) > 0 {
		_ = json.Unmarshal(tokensRaw, &a.StyleTokens)
	}
	if a.RefImageURLs == nil {
		a.RefImageURLs = []string{}
	}
	if a.StyleTokens == nil {
		a.StyleTokens = []string{}
	}
	return &a, nil
}

func (r *DramaRepo) ListAssets(ctx context.Context, seriesID string) ([]drama.BibleAsset, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, series_id, kind, name, description, locked_version, ref_image_urls, voice_id, style_tokens, created_at, updated_at
FROM drama_assets WHERE series_id = $1 ORDER BY created_at ASC`, seriesID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []drama.BibleAsset
	for rows.Next() {
		a, err := scanDramaAsset(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}

func (r *DramaRepo) GetAsset(ctx context.Context, seriesID, assetID string) (*drama.BibleAsset, error) {
	row := r.pool.QueryRow(ctx, `
SELECT id, series_id, kind, name, description, locked_version, ref_image_urls, voice_id, style_tokens, created_at, updated_at
FROM drama_assets WHERE series_id = $1 AND id = $2`, seriesID, assetID)
	a, err := scanDramaAsset(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, drama.ErrNotFound("设定资产不存在")
	}
	return a, err
}

func (r *DramaRepo) UpsertAsset(ctx context.Context, a drama.BibleAsset) (*drama.BibleAsset, error) {
	refsJSON, _ := json.Marshal(a.RefImageURLs)
	tokensJSON, _ := json.Marshal(a.StyleTokens)
	_, err := r.pool.Exec(ctx, `
INSERT INTO drama_assets (id, series_id, kind, name, description, locked_version, ref_image_urls, voice_id, style_tokens, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb, $8, $9::jsonb, $10, $11)
ON CONFLICT (id) DO UPDATE SET
  kind = EXCLUDED.kind,
  name = EXCLUDED.name,
  description = EXCLUDED.description,
  locked_version = EXCLUDED.locked_version,
  ref_image_urls = EXCLUDED.ref_image_urls,
  voice_id = EXCLUDED.voice_id,
  style_tokens = EXCLUDED.style_tokens,
  updated_at = EXCLUDED.updated_at`,
		a.ID, a.SeriesID, string(a.Kind), a.Name, a.Description, a.LockedVer, refsJSON, a.VoiceID, tokensJSON, a.CreatedAt, a.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func scanDramaEpisode(row pgx.Row) (*drama.Episode, error) {
	var ep drama.Episode
	var parasRaw []byte
	if err := row.Scan(&ep.ID, &ep.SeriesID, &ep.EpisodeNumber, &ep.Title, &ep.ScriptText, &parasRaw, &ep.CreatedAt, &ep.UpdatedAt); err != nil {
		return nil, err
	}
	if len(parasRaw) > 0 {
		_ = json.Unmarshal(parasRaw, &ep.Paragraphs)
	}
	if ep.Paragraphs == nil {
		ep.Paragraphs = []drama.ScriptParagraph{}
	}
	return &ep, nil
}

func (r *DramaRepo) ListEpisodes(ctx context.Context, seriesID string) ([]drama.Episode, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, series_id, episode_number, title, script_text, paragraphs_json, created_at, updated_at
FROM drama_episodes WHERE series_id = $1 ORDER BY episode_number ASC`, seriesID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []drama.Episode
	for rows.Next() {
		ep, err := scanDramaEpisode(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *ep)
	}
	return out, rows.Err()
}

func (r *DramaRepo) GetEpisode(ctx context.Context, episodeID string) (*drama.Episode, error) {
	row := r.pool.QueryRow(ctx, `
SELECT id, series_id, episode_number, title, script_text, paragraphs_json, created_at, updated_at
FROM drama_episodes WHERE id = $1`, episodeID)
	ep, err := scanDramaEpisode(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, drama.ErrNotFound("漫剧分集不存在")
	}
	return ep, err
}

func (r *DramaRepo) CreateEpisode(ctx context.Context, ep drama.Episode) (*drama.Episode, error) {
	parasJSON, _ := json.Marshal(ep.Paragraphs)
	_, err := r.pool.Exec(ctx, `
INSERT INTO drama_episodes (id, series_id, episode_number, title, script_text, paragraphs_json, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7, $8)`,
		ep.ID, ep.SeriesID, ep.EpisodeNumber, ep.Title, ep.ScriptText, parasJSON, ep.CreatedAt, ep.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &ep, nil
}

func (r *DramaRepo) UpdateEpisode(ctx context.Context, ep drama.Episode) (*drama.Episode, error) {
	parasJSON, _ := json.Marshal(ep.Paragraphs)
	tag, err := r.pool.Exec(ctx, `
UPDATE drama_episodes
SET episode_number = $2, title = $3, script_text = $4, paragraphs_json = $5::jsonb, updated_at = $6
WHERE id = $1`,
		ep.ID, ep.EpisodeNumber, ep.Title, ep.ScriptText, parasJSON, ep.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, drama.ErrNotFound("漫剧分集不存在")
	}
	return &ep, nil
}

func scanDramaShot(row pgx.Row) (*drama.Shot, error) {
	var sh drama.Shot
	var tenRaw, pinsRaw, candsRaw []byte
	if err := row.Scan(&sh.ID, &sh.EpisodeID, &sh.SequenceNo, &sh.SourceParagraphID, &sh.Title, &tenRaw, &pinsRaw, &candsRaw, &sh.SelectedCandidateID, &sh.Status, &sh.CreatedAt, &sh.UpdatedAt); err != nil {
		return nil, err
	}
	if len(tenRaw) > 0 {
		_ = json.Unmarshal(tenRaw, &sh.TenElements)
	}
	if len(pinsRaw) > 0 {
		_ = json.Unmarshal(pinsRaw, &sh.PinnedAssets)
	}
	if len(candsRaw) > 0 {
		_ = json.Unmarshal(candsRaw, &sh.Candidates)
	}
	if sh.PinnedAssets == nil {
		sh.PinnedAssets = []drama.AssetPinRef{}
	}
	if sh.Candidates == nil {
		sh.Candidates = []drama.ShotCandidate{}
	}
	return &sh, nil
}

func (r *DramaRepo) ListShots(ctx context.Context, episodeID string) ([]drama.Shot, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, episode_id, sequence_no, source_paragraph_id, title, ten_elements_json, pinned_assets_json, candidates_json, selected_candidate_id, status, created_at, updated_at
FROM drama_shots WHERE episode_id = $1 ORDER BY sequence_no ASC`, episodeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []drama.Shot
	for rows.Next() {
		sh, err := scanDramaShot(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *sh)
	}
	return out, rows.Err()
}

func (r *DramaRepo) FindEditorSource(ctx context.Context, workspaceID string, shotIDs []string) (*dramaapp.EditorSource, error) {
	rows, err := r.pool.Query(ctx, `
SELECT DISTINCT episode.series_id, episode.id
FROM drama_shots AS shot
JOIN drama_episodes AS episode ON episode.id = shot.episode_id
JOIN drama_series AS series ON series.id = episode.series_id
WHERE series.workspace_id = $1 AND shot.id = ANY($2::text[])
LIMIT 2`, workspaceID, shotIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var source *dramaapp.EditorSource
	for rows.Next() {
		var row dramaapp.EditorSource
		if err := rows.Scan(&row.SeriesID, &row.EpisodeID); err != nil {
			return nil, err
		}
		if source != nil {
			return nil, nil
		}
		source = &row
	}
	return source, rows.Err()
}

func (r *DramaRepo) GetShot(ctx context.Context, episodeID, shotID string) (*drama.Shot, error) {
	row := r.pool.QueryRow(ctx, `
SELECT id, episode_id, sequence_no, source_paragraph_id, title, ten_elements_json, pinned_assets_json, candidates_json, selected_candidate_id, status, created_at, updated_at
FROM drama_shots WHERE episode_id = $1 AND id = $2`, episodeID, shotID)
	sh, err := scanDramaShot(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, drama.ErrNotFound("分镜镜头不存在")
	}
	return sh, err
}

func (r *DramaRepo) UpsertShot(ctx context.Context, sh drama.Shot) (*drama.Shot, error) {
	tenJSON, _ := json.Marshal(sh.TenElements)
	pinsJSON, _ := json.Marshal(sh.PinnedAssets)
	candsJSON, _ := json.Marshal(sh.Candidates)
	_, err := r.pool.Exec(ctx, `
INSERT INTO drama_shots (id, episode_id, sequence_no, source_paragraph_id, title, ten_elements_json, pinned_assets_json, candidates_json, selected_candidate_id, status, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7::jsonb, $8::jsonb, $9, $10, $11, $12)
ON CONFLICT (id) DO UPDATE SET
  sequence_no = EXCLUDED.sequence_no,
  source_paragraph_id = EXCLUDED.source_paragraph_id,
  title = EXCLUDED.title,
  ten_elements_json = EXCLUDED.ten_elements_json,
  pinned_assets_json = EXCLUDED.pinned_assets_json,
  candidates_json = EXCLUDED.candidates_json,
  selected_candidate_id = EXCLUDED.selected_candidate_id,
  status = EXCLUDED.status,
  updated_at = EXCLUDED.updated_at`,
		sh.ID, sh.EpisodeID, sh.SequenceNo, sh.SourceParagraphID, sh.Title, tenJSON, pinsJSON, candsJSON, sh.SelectedCandidateID, sh.Status, sh.CreatedAt, sh.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &sh, nil
}

func (r *DramaRepo) DeleteSeries(ctx context.Context, seriesID string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM drama_series WHERE id = $1`, seriesID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return drama.ErrNotFound("漫剧系列不存在")
	}
	return nil
}

func (r *DramaRepo) DeleteAsset(ctx context.Context, seriesID, assetID string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM drama_assets WHERE series_id = $1 AND id = $2`, seriesID, assetID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return drama.ErrNotFound("设定资产不存在")
	}
	return nil
}

func (r *DramaRepo) DeleteEpisode(ctx context.Context, episodeID string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM drama_episodes WHERE id = $1`, episodeID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return drama.ErrNotFound("漫剧分集不存在")
	}
	return nil
}

func (r *DramaRepo) DeleteShot(ctx context.Context, episodeID, shotID string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM drama_shots WHERE episode_id = $1 AND id = $2`, episodeID, shotID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return drama.ErrNotFound("分镜镜头不存在")
	}
	return nil
}

func (r *DramaRepo) CreateGenerationRun(ctx context.Context, run drama.GenerationRun) (*drama.GenerationRun, error) {
	_, err := r.pool.Exec(ctx, `
INSERT INTO drama_generation_runs (
    id, workspace_id, series_id, episode_id, kind, status, prompt_summary,
    model_code, result_episode_id, shot_count, error_message, created_by,
    created_at, updated_at, completed_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)`,
		run.ID, run.WorkspaceID, run.SeriesID, run.EpisodeID, run.Kind, run.Status, run.PromptSummary,
		run.ModelCode, run.ResultEpisodeID, run.ShotCount, run.ErrorMessage, run.CreatedBy,
		run.CreatedAt, run.UpdatedAt, run.CompletedAt,
	)
	if err != nil {
		return nil, err
	}
	return &run, nil
}

func (r *DramaRepo) UpdateGenerationRun(ctx context.Context, run drama.GenerationRun) error {
	_, err := r.pool.Exec(ctx, `
UPDATE drama_generation_runs
SET status = $2,
    model_code = $3,
    result_episode_id = $4,
    shot_count = $5,
    error_message = $6,
    updated_at = $7,
    completed_at = $8
WHERE id = $1`,
		run.ID, run.Status, run.ModelCode, run.ResultEpisodeID, run.ShotCount, run.ErrorMessage, run.UpdatedAt, run.CompletedAt,
	)
	return err
}

func (r *DramaRepo) ListGenerationRuns(ctx context.Context, seriesID string, limit int) ([]drama.GenerationRun, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := r.pool.Query(ctx, `
SELECT id, workspace_id, series_id, episode_id, kind, status, prompt_summary,
       model_code, result_episode_id, shot_count, error_message, created_by,
       created_at, updated_at, completed_at
FROM drama_generation_runs
WHERE series_id = $1
ORDER BY created_at DESC
LIMIT $2`, seriesID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []drama.GenerationRun
	for rows.Next() {
		var item drama.GenerationRun
		var completedAt *time.Time
		if err := rows.Scan(
			&item.ID, &item.WorkspaceID, &item.SeriesID, &item.EpisodeID, &item.Kind, &item.Status,
			&item.PromptSummary, &item.ModelCode, &item.ResultEpisodeID, &item.ShotCount,
			&item.ErrorMessage, &item.CreatedBy, &item.CreatedAt, &item.UpdatedAt, &completedAt,
		); err != nil {
			return nil, err
		}
		item.CompletedAt = completedAt
		out = append(out, item)
	}
	return out, rows.Err()
}

func (r *DramaRepo) AppendShotCandidate(ctx context.Context, episodeID, shotID string, candidate drama.ShotCandidate) (*drama.Shot, error) {
	raw, err := json.Marshal([]drama.ShotCandidate{candidate})
	if err != nil {
		return nil, err
	}
	row := r.pool.QueryRow(ctx, `
UPDATE drama_shots
SET candidates_json = (CASE WHEN jsonb_typeof(candidates_json) = 'array' THEN candidates_json ELSE '[]'::jsonb END) || $3::jsonb,
    status = CASE WHEN status = 'ready' THEN status ELSE 'queued' END,
    updated_at = clock_timestamp()
WHERE episode_id = $1 AND id = $2
RETURNING id, episode_id, sequence_no, source_paragraph_id, title, ten_elements_json, pinned_assets_json, candidates_json, selected_candidate_id, status, created_at, updated_at`, episodeID, shotID, raw)
	shot, err := scanDramaShot(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, drama.ErrNotFound("分镜镜头不存在")
	}
	return shot, err
}

func (r *DramaRepo) UpdateShotCandidates(ctx context.Context, shot drama.Shot, expected time.Time) (*drama.Shot, error) {
	raw, err := json.Marshal(shot.Candidates)
	if err != nil {
		return nil, err
	}
	row := r.pool.QueryRow(ctx, `
UPDATE drama_shots
SET candidates_json=$3::jsonb, selected_candidate_id=$4, status=$5, updated_at=clock_timestamp()
WHERE episode_id=$1 AND id=$2 AND updated_at=$6
RETURNING id, episode_id, sequence_no, source_paragraph_id, title, ten_elements_json, pinned_assets_json, candidates_json, selected_candidate_id, status, created_at, updated_at`,
		shot.EpisodeID, shot.ID, raw, shot.SelectedCandidateID, shot.Status, expected)
	result, err := scanDramaShot(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, drama.ErrConflict("conflict", "镜头候选已更新，请刷新后重试")
	}
	return result, err
}
