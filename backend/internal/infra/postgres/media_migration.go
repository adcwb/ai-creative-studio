package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// MediaMigrationOptions controls how studio-admin migrates historical s3:// URIs
// and temporary external media URLs into durable workspace-scoped media paths.
type MediaMigrationOptions struct {
	DryRun         bool
	PruneDeadS3    bool
	MirrorExternal bool
}

// MediaTableReport records per-table scan and transformation totals.
type MediaTableReport struct {
	Table            string `json:"table"`
	Scanned          int    `json:"scanned"`
	UpdatedRows      int    `json:"updated_rows"`
	S3Migrated       int    `json:"s3_migrated"`
	S3Pruned         int    `json:"s3_pruned"`
	S3Unresolved     int    `json:"s3_unresolved"`
	ExternalMirrored int    `json:"external_mirrored"`
	ExternalExpired  int    `json:"external_expired"`
}

// MediaMigrationReport summarizes a complete MigrateLegacyMedia pass.
type MediaMigrationReport struct {
	DryRun bool               `json:"dry_run"`
	Tables []MediaTableReport `json:"tables"`
}

// MediaURLRewriter resolves or migrates a single candidate URL.
// Status MUST be one of: "unchanged", "s3_migrated", "s3_pruned",
// "s3_unresolved", "external_mirrored", "external_expired".
type MediaURLRewriter func(ctx context.Context, scopeHint, rawURL string) (nextURL, storageKey, backend, status string)

func applyStatus(rep *MediaTableReport, status string) {
	switch status {
	case "s3_migrated":
		rep.S3Migrated++
	case "s3_pruned":
		rep.S3Pruned++
	case "s3_unresolved":
		rep.S3Unresolved++
	case "external_mirrored":
		rep.ExternalMirrored++
	case "external_expired":
		rep.ExternalExpired++
	}
}

func rewriteURLField(
	ctx context.Context,
	obj map[string]any,
	key, scopeHint string,
	rewrite MediaURLRewriter,
	rep *MediaTableReport,
) (changed bool, migratedKey string, migratedBackend string) {
	raw, _ := obj[key].(string)
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false, "", ""
	}
	nextURL, sKey, backend, status := rewrite(ctx, scopeHint, trimmed)
	applyStatus(rep, status)
	if status != "s3_migrated" && status != "s3_pruned" && status != "external_mirrored" {
		return false, "", ""
	}
	if nextURL == trimmed {
		return false, sKey, backend
	}
	obj[key] = nextURL
	return true, sKey, backend
}

// RewriteTaskResultJSON rewrites media_url and output_url in ai_tasks.result_json.
func RewriteTaskResultJSON(
	ctx context.Context,
	raw []byte,
	workspaceID, taskID string,
	rewrite MediaURLRewriter,
) ([]byte, bool, MediaTableReport, error) {
	var rep MediaTableReport
	if len(raw) == 0 || rewrite == nil {
		return raw, false, rep, nil
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
		return raw, false, rep, err
	}
	scopeHint := workspaceID + "/" + taskID
	changed := false
	var newKey, newBackend string
	for _, field := range []string{"media_url", "output_url"} {
		c, k, b := rewriteURLField(ctx, obj, field, scopeHint, rewrite, &rep)
		if c {
			changed = true
		}
		if k != "" {
			newKey = k
		}
		if b != "" {
			newBackend = b
		}
	}
	if !changed {
		return raw, false, rep, nil
	}
	if newKey != "" {
		obj["storage_key"] = newKey
	}
	if newBackend != "" {
		obj["storage_backend"] = newBackend
	}
	out, err := json.Marshal(obj)
	return out, true, rep, err
}

// RewriteCanvasNodeJSON rewrites artboard and poster URLs in canvas_nodes.data_json.
func RewriteCanvasNodeJSON(
	ctx context.Context,
	raw []byte,
	boardID, nodeID string,
	rewrite MediaURLRewriter,
) ([]byte, bool, MediaTableReport, error) {
	var rep MediaTableReport
	if len(raw) == 0 || rewrite == nil {
		return raw, false, rep, nil
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
		return raw, false, rep, err
	}
	scopeHint := boardID + "/" + nodeID
	changed := false
	for _, field := range []string{"asset_url", "image_url", "original_asset_url"} {
		c, _, _ := rewriteURLField(ctx, obj, field, scopeHint, rewrite, &rep)
		if c {
			changed = true
		}
	}
	if layers, ok := obj["layers"].([]any); ok {
		for _, item := range layers {
			layerMap, ok := item.(map[string]any)
			if !ok {
				continue
			}
			c, _, _ := rewriteURLField(ctx, layerMap, "asset_url", scopeHint, rewrite, &rep)
			if c {
				changed = true
			}
		}
	}
	if !changed {
		return raw, false, rep, nil
	}
	out, err := json.Marshal(obj)
	return out, true, rep, err
}

// RewriteEditorTracksJSON rewrites clip.media_url inside editor_projects.tracks_json.
func RewriteEditorTracksJSON(
	ctx context.Context,
	raw []byte,
	projectID string,
	rewrite MediaURLRewriter,
) ([]byte, bool, MediaTableReport, error) {
	var rep MediaTableReport
	if len(raw) == 0 || rewrite == nil {
		return raw, false, rep, nil
	}
	var tracks []map[string]any
	if err := json.Unmarshal(raw, &tracks); err != nil || tracks == nil {
		return raw, false, rep, err
	}
	changed := false
	for _, tr := range tracks {
		clips, ok := tr["clips"].([]any)
		if !ok {
			continue
		}
		for _, item := range clips {
			clipMap, ok := item.(map[string]any)
			if !ok {
				continue
			}
			c, _, _ := rewriteURLField(ctx, clipMap, "media_url", projectID, rewrite, &rep)
			if c {
				changed = true
			}
		}
	}
	if !changed {
		return raw, false, rep, nil
	}
	out, err := json.Marshal(tracks)
	return out, true, rep, err
}

// RewriteDramaCandidatesJSON rewrites candidate.media_url inside drama_shots.candidates_json.
func RewriteDramaCandidatesJSON(
	ctx context.Context,
	raw []byte,
	shotID string,
	rewrite MediaURLRewriter,
) ([]byte, bool, MediaTableReport, error) {
	var rep MediaTableReport
	if len(raw) == 0 || rewrite == nil {
		return raw, false, rep, nil
	}
	var cands []map[string]any
	if err := json.Unmarshal(raw, &cands); err != nil || cands == nil {
		return raw, false, rep, err
	}
	changed := false
	for _, cand := range cands {
		c, _, _ := rewriteURLField(ctx, cand, "media_url", shotID, rewrite, &rep)
		if c {
			changed = true
		}
	}
	if !changed {
		return raw, false, rep, nil
	}
	out, err := json.Marshal(cands)
	return out, true, rep, err
}

// RewriteStringListJSON rewrites JSON arrays of media URLs (drama_assets.ref_image_urls).
func RewriteStringListJSON(
	ctx context.Context,
	raw []byte,
	scopeHint string,
	rewrite MediaURLRewriter,
) ([]byte, bool, MediaTableReport, error) {
	var rep MediaTableReport
	if len(raw) == 0 || rewrite == nil {
		return raw, false, rep, nil
	}
	var urls []string
	if err := json.Unmarshal(raw, &urls); err != nil || urls == nil {
		return raw, false, rep, err
	}
	changed := false
	next := make([]string, 0, len(urls))
	for _, u := range urls {
		trimmed := strings.TrimSpace(u)
		if trimmed == "" {
			changed = true
			continue
		}
		rewritten, _, _, status := rewrite(ctx, scopeHint, trimmed)
		applyStatus(&rep, status)
		if status == "s3_pruned" {
			changed = true
			continue
		}
		if (status == "s3_migrated" || status == "external_mirrored") && rewritten != trimmed {
			changed = true
			next = append(next, rewritten)
			continue
		}
		next = append(next, trimmed)
	}
	if !changed {
		return raw, false, rep, nil
	}
	out, err := json.Marshal(next)
	return out, true, rep, err
}

func mergeTableReport(dst *MediaTableReport, src MediaTableReport) {
	dst.S3Migrated += src.S3Migrated
	dst.S3Pruned += src.S3Pruned
	dst.S3Unresolved += src.S3Unresolved
	dst.ExternalMirrored += src.ExternalMirrored
	dst.ExternalExpired += src.ExternalExpired
}

// MigrateLegacyMedia scans all persisted media URL columns and JSONB blobs, rewriting
// live s3:// or temporary HTTP(S) URLs via rewrite and updating rows unless opts.DryRun is set.
func MigrateLegacyMedia(
	ctx context.Context,
	pool *pgxpool.Pool,
	opts MediaMigrationOptions,
	rewrite MediaURLRewriter,
) (*MediaMigrationReport, error) {
	if pool == nil {
		return nil, ErrPoolUnavailable
	}
	if rewrite == nil {
		return nil, fmt.Errorf("media URL rewriter is required")
	}
	report := &MediaMigrationReport{DryRun: opts.DryRun}

	// 1. ai_tasks.result_json
	if rep, err := migrateJSONColumn(ctx, pool, opts.DryRun, "ai_tasks",
		`SELECT id, workspace_id, result_json FROM ai_tasks WHERE result_json IS NOT NULL`,
		`UPDATE ai_tasks SET result_json = $2::jsonb, updated_at = now() WHERE id = $1`,
		func(ctx context.Context, id, extra string, raw []byte) ([]byte, bool, MediaTableReport, error) {
			return RewriteTaskResultJSON(ctx, raw, extra, id, rewrite)
		},
	); err != nil {
		return nil, err
	} else {
		report.Tables = append(report.Tables, rep)
	}

	// 2. canvas_nodes.data_json
	if rep, err := migrateJSONColumn(ctx, pool, opts.DryRun, "canvas_nodes",
		`SELECT id, board_id, data_json FROM canvas_nodes`,
		`UPDATE canvas_nodes SET data_json = $2::jsonb, updated_at = now() WHERE id = $1`,
		func(ctx context.Context, id, extra string, raw []byte) ([]byte, bool, MediaTableReport, error) {
			return RewriteCanvasNodeJSON(ctx, raw, extra, id, rewrite)
		},
	); err != nil {
		return nil, err
	} else {
		report.Tables = append(report.Tables, rep)
	}

	// 3. editor_projects (tracks_json + last_render_url)
	if rep, err := migrateEditorProjects(ctx, pool, opts.DryRun, rewrite); err != nil {
		return nil, err
	} else {
		report.Tables = append(report.Tables, rep)
	}

	// 4. enterprise_assets (media_url, storage_key)
	if rep, err := migrateAssets(ctx, pool, opts.DryRun, rewrite); err != nil {
		return nil, err
	} else {
		report.Tables = append(report.Tables, rep)
	}

	// 5. enterprise_asset_versions (media_url, storage_key)
	if rep, err := migrateAssetVersions(ctx, pool, opts.DryRun, rewrite); err != nil {
		return nil, err
	} else {
		report.Tables = append(report.Tables, rep)
	}

	// 6. drama_assets.ref_image_urls
	if rep, err := migrateJSONColumn(ctx, pool, opts.DryRun, "drama_assets",
		`SELECT id, series_id, ref_image_urls FROM drama_assets`,
		`UPDATE drama_assets SET ref_image_urls = $2::jsonb, updated_at = now() WHERE id = $1`,
		func(ctx context.Context, id, extra string, raw []byte) ([]byte, bool, MediaTableReport, error) {
			return RewriteStringListJSON(ctx, raw, extra+"/"+id, rewrite)
		},
	); err != nil {
		return nil, err
	} else {
		report.Tables = append(report.Tables, rep)
	}

	// 7. drama_shots.candidates_json
	if rep, err := migrateJSONColumn(ctx, pool, opts.DryRun, "drama_shots",
		`SELECT id, episode_id, candidates_json FROM drama_shots`,
		`UPDATE drama_shots SET candidates_json = $2::jsonb, updated_at = now() WHERE id = $1`,
		func(ctx context.Context, id, _ string, raw []byte) ([]byte, bool, MediaTableReport, error) {
			return RewriteDramaCandidatesJSON(ctx, raw, id, rewrite)
		},
	); err != nil {
		return nil, err
	} else {
		report.Tables = append(report.Tables, rep)
	}

	// 8. avatar_profiles (portrait_image_url, base_video_url)
	if rep, err := migrateTwoTextURLs(ctx, pool, opts.DryRun, "avatar_profiles",
		`SELECT id, workspace_id, portrait_image_url, base_video_url FROM avatar_profiles`,
		`UPDATE avatar_profiles SET portrait_image_url = $2, base_video_url = $3, updated_at = now() WHERE id = $1`,
		rewrite,
	); err != nil {
		return nil, err
	} else {
		report.Tables = append(report.Tables, rep)
	}

	// 9. avatar_jobs.output_url
	if rep, err := migrateSingleTextURL(ctx, pool, opts.DryRun, "avatar_jobs",
		`SELECT id, workspace_id, output_url FROM avatar_jobs`,
		`UPDATE avatar_jobs SET output_url = $2, updated_at = now() WHERE id = $1`,
		rewrite,
	); err != nil {
		return nil, err
	} else {
		report.Tables = append(report.Tables, rep)
	}

	// 10. audio_voices.reference_audio_url & audio_transcripts.source_media_url
	if rep, err := migrateSingleTextURL(ctx, pool, opts.DryRun, "audio_voices",
		`SELECT id, workspace_id, reference_audio_url FROM audio_voices`,
		`UPDATE audio_voices SET reference_audio_url = $2, updated_at = now() WHERE id = $1`,
		rewrite,
	); err != nil {
		return nil, err
	} else {
		report.Tables = append(report.Tables, rep)
	}
	if rep, err := migrateSingleTextURL(ctx, pool, opts.DryRun, "audio_transcripts",
		`SELECT id, workspace_id, source_media_url FROM audio_transcripts`,
		`UPDATE audio_transcripts SET source_media_url = $2, updated_at = now() WHERE id = $1`,
		rewrite,
	); err != nil {
		return nil, err
	} else {
		report.Tables = append(report.Tables, rep)
	}

	return report, nil
}

func migrateJSONColumn(
	ctx context.Context,
	pool *pgxpool.Pool,
	dryRun bool,
	table string,
	selectSQL string,
	updateSQL string,
	transform func(ctx context.Context, id, extra string, raw []byte) ([]byte, bool, MediaTableReport, error),
) (MediaTableReport, error) {
	rep := MediaTableReport{Table: table}
	rows, err := pool.Query(ctx, selectSQL)
	if err != nil {
		return rep, fmt.Errorf("query %s: %w", table, err)
	}
	defer rows.Close()

	type pending struct {
		id  string
		raw []byte
	}
	var updates []pending
	for rows.Next() {
		var id, extra string
		var raw []byte
		if err := rows.Scan(&id, &extra, &raw); err != nil {
			return rep, fmt.Errorf("scan %s: %w", table, err)
		}
		rep.Scanned++
		nextRaw, changed, itemRep, trErr := transform(ctx, id, extra, raw)
		if trErr != nil {
			return rep, fmt.Errorf("rewrite %s row %s: %w", table, id, trErr)
		}
		mergeTableReport(&rep, itemRep)
		if changed {
			rep.UpdatedRows++
			if !dryRun {
				updates = append(updates, pending{id: id, raw: nextRaw})
			}
		}
	}
	if err := rows.Err(); err != nil {
		return rep, fmt.Errorf("iterate %s: %w", table, err)
	}
	for _, up := range updates {
		if _, err := pool.Exec(ctx, updateSQL, up.id, string(up.raw)); err != nil {
			return rep, fmt.Errorf("update %s row %s: %w", table, up.id, err)
		}
	}
	return rep, nil
}

func migrateEditorProjects(ctx context.Context, pool *pgxpool.Pool, dryRun bool, rewrite MediaURLRewriter) (MediaTableReport, error) {
	rep := MediaTableReport{Table: "editor_projects"}
	rows, err := pool.Query(ctx, `SELECT id, tracks_json, last_render_url FROM editor_projects`)
	if err != nil {
		return rep, fmt.Errorf("query editor_projects: %w", err)
	}
	defer rows.Close()

	type pending struct {
		id     string
		tracks []byte
		render string
	}
	var updates []pending
	for rows.Next() {
		var id, renderURL string
		var tracksRaw []byte
		if err := rows.Scan(&id, &tracksRaw, &renderURL); err != nil {
			return rep, fmt.Errorf("scan editor_projects: %w", err)
		}
		rep.Scanned++
		nextTracks, tracksChanged, trRep, trErr := RewriteEditorTracksJSON(ctx, tracksRaw, id, rewrite)
		if trErr != nil {
			return rep, fmt.Errorf("rewrite editor_projects %s tracks: %w", id, trErr)
		}
		mergeTableReport(&rep, trRep)

		nextRender := renderURL
		renderChanged := false
		if trimmed := strings.TrimSpace(renderURL); trimmed != "" {
			rewritten, _, _, status := rewrite(ctx, id, trimmed)
			applyStatus(&rep, status)
			if (status == "s3_migrated" || status == "s3_pruned" || status == "external_mirrored") && rewritten != trimmed {
				nextRender = rewritten
				renderChanged = true
			}
		}
		if tracksChanged || renderChanged {
			rep.UpdatedRows++
			if !dryRun {
				updates = append(updates, pending{id: id, tracks: nextTracks, render: nextRender})
			}
		}
	}
	if err := rows.Err(); err != nil {
		return rep, fmt.Errorf("iterate editor_projects: %w", err)
	}
	for _, up := range updates {
		if _, err := pool.Exec(ctx,
			`UPDATE editor_projects SET tracks_json = $2::jsonb, last_render_url = $3, updated_at = now() WHERE id = $1`,
			up.id, string(up.tracks), up.render,
		); err != nil {
			return rep, fmt.Errorf("update editor_projects %s: %w", up.id, err)
		}
	}
	return rep, nil
}

func migrateAssets(ctx context.Context, pool *pgxpool.Pool, dryRun bool, rewrite MediaURLRewriter) (MediaTableReport, error) {
	rep := MediaTableReport{Table: "enterprise_assets"}
	rows, err := pool.Query(ctx, `SELECT id, workspace_id, media_url, storage_key FROM enterprise_assets`)
	if err != nil {
		return rep, fmt.Errorf("query enterprise_assets: %w", err)
	}
	defer rows.Close()

	type pending struct {
		id, url, key string
	}
	var updates []pending
	for rows.Next() {
		var id, ws, rawURL, storageKey string
		if err := rows.Scan(&id, &ws, &rawURL, &storageKey); err != nil {
			return rep, fmt.Errorf("scan enterprise_assets: %w", err)
		}
		rep.Scanned++
		trimmed := strings.TrimSpace(rawURL)
		if trimmed == "" {
			continue
		}
		nextURL, nextKey, _, status := rewrite(ctx, ws+"/"+id, trimmed)
		applyStatus(&rep, status)
		if (status == "s3_migrated" || status == "s3_pruned" || status == "external_mirrored") && nextURL != trimmed {
			rep.UpdatedRows++
			if status == "s3_pruned" {
				nextKey = ""
			} else if nextKey == "" {
				nextKey = storageKey
			}
			if !dryRun {
				updates = append(updates, pending{id: id, url: nextURL, key: nextKey})
			}
		}
	}
	if err := rows.Err(); err != nil {
		return rep, fmt.Errorf("iterate enterprise_assets: %w", err)
	}
	for _, up := range updates {
		if _, err := pool.Exec(ctx,
			`UPDATE enterprise_assets SET media_url = $2, storage_key = $3, updated_at = now() WHERE id = $1`,
			up.id, up.url, up.key,
		); err != nil {
			return rep, fmt.Errorf("update enterprise_assets %s: %w", up.id, err)
		}
	}
	return rep, nil
}

func migrateAssetVersions(ctx context.Context, pool *pgxpool.Pool, dryRun bool, rewrite MediaURLRewriter) (MediaTableReport, error) {
	rep := MediaTableReport{Table: "enterprise_asset_versions"}
	rows, err := pool.Query(ctx, `SELECT asset_id, version, media_url, storage_key FROM enterprise_asset_versions`)
	if err != nil {
		return rep, fmt.Errorf("query enterprise_asset_versions: %w", err)
	}
	defer rows.Close()

	type pending struct {
		assetID string
		version int
		url     string
		key     string
	}
	var updates []pending
	for rows.Next() {
		var assetID, rawURL, storageKey string
		var version int
		if err := rows.Scan(&assetID, &version, &rawURL, &storageKey); err != nil {
			return rep, fmt.Errorf("scan enterprise_asset_versions: %w", err)
		}
		rep.Scanned++
		trimmed := strings.TrimSpace(rawURL)
		if trimmed == "" {
			continue
		}
		nextURL, nextKey, _, status := rewrite(ctx, assetID, trimmed)
		applyStatus(&rep, status)
		if (status == "s3_migrated" || status == "s3_pruned" || status == "external_mirrored") && nextURL != trimmed {
			rep.UpdatedRows++
			if status == "s3_pruned" {
				nextKey = ""
			} else if nextKey == "" {
				nextKey = storageKey
			}
			if !dryRun {
				updates = append(updates, pending{assetID: assetID, version: version, url: nextURL, key: nextKey})
			}
		}
	}
	if err := rows.Err(); err != nil {
		return rep, fmt.Errorf("iterate enterprise_asset_versions: %w", err)
	}
	for _, up := range updates {
		if _, err := pool.Exec(ctx,
			`UPDATE enterprise_asset_versions SET media_url = $3, storage_key = $4 WHERE asset_id = $1 AND version = $2`,
			up.assetID, up.version, up.url, up.key,
		); err != nil {
			return rep, fmt.Errorf("update enterprise_asset_versions %s v%d: %w", up.assetID, up.version, err)
		}
	}
	return rep, nil
}

func migrateSingleTextURL(
	ctx context.Context,
	pool *pgxpool.Pool,
	dryRun bool,
	table, selectSQL, updateSQL string,
	rewrite MediaURLRewriter,
) (MediaTableReport, error) {
	rep := MediaTableReport{Table: table}
	rows, err := pool.Query(ctx, selectSQL)
	if err != nil {
		return rep, fmt.Errorf("query %s: %w", table, err)
	}
	defer rows.Close()

	type pending struct{ id, url string }
	var updates []pending
	for rows.Next() {
		var id, ws, rawURL string
		if err := rows.Scan(&id, &ws, &rawURL); err != nil {
			return rep, fmt.Errorf("scan %s: %w", table, err)
		}
		rep.Scanned++
		trimmed := strings.TrimSpace(rawURL)
		if trimmed == "" {
			continue
		}
		nextURL, _, _, status := rewrite(ctx, ws+"/"+id, trimmed)
		applyStatus(&rep, status)
		if (status == "s3_migrated" || status == "s3_pruned" || status == "external_mirrored") && nextURL != trimmed {
			rep.UpdatedRows++
			if !dryRun {
				updates = append(updates, pending{id: id, url: nextURL})
			}
		}
	}
	if err := rows.Err(); err != nil {
		return rep, fmt.Errorf("iterate %s: %w", table, err)
	}
	for _, up := range updates {
		if _, err := pool.Exec(ctx, updateSQL, up.id, up.url); err != nil {
			return rep, fmt.Errorf("update %s %s: %w", table, up.id, err)
		}
	}
	return rep, nil
}

func migrateTwoTextURLs(
	ctx context.Context,
	pool *pgxpool.Pool,
	dryRun bool,
	table, selectSQL, updateSQL string,
	rewrite MediaURLRewriter,
) (MediaTableReport, error) {
	rep := MediaTableReport{Table: table}
	rows, err := pool.Query(ctx, selectSQL)
	if err != nil {
		return rep, fmt.Errorf("query %s: %w", table, err)
	}
	defer rows.Close()

	type pending struct{ id, first, second string }
	var updates []pending
	for rows.Next() {
		var id, ws, u1, u2 string
		if err := rows.Scan(&id, &ws, &u1, &u2); err != nil {
			return rep, fmt.Errorf("scan %s: %w", table, err)
		}
		rep.Scanned++
		changed := false
		if t1 := strings.TrimSpace(u1); t1 != "" {
			next1, _, _, st1 := rewrite(ctx, ws+"/"+id, t1)
			applyStatus(&rep, st1)
			if (st1 == "s3_migrated" || st1 == "s3_pruned" || st1 == "external_mirrored") && next1 != t1 {
				u1 = next1
				changed = true
			}
		}
		if t2 := strings.TrimSpace(u2); t2 != "" {
			next2, _, _, st2 := rewrite(ctx, ws+"/"+id, t2)
			applyStatus(&rep, st2)
			if (st2 == "s3_migrated" || st2 == "s3_pruned" || st2 == "external_mirrored") && next2 != t2 {
				u2 = next2
				changed = true
			}
		}
		if changed {
			rep.UpdatedRows++
			if !dryRun {
				updates = append(updates, pending{id: id, first: u1, second: u2})
			}
		}
	}
	if err := rows.Err(); err != nil {
		return rep, fmt.Errorf("iterate %s: %w", table, err)
	}
	for _, up := range updates {
		if _, err := pool.Exec(ctx, updateSQL, up.id, up.first, up.second); err != nil {
			return rep, fmt.Errorf("update %s %s: %w", table, up.id, err)
		}
	}
	return rep, nil
}
