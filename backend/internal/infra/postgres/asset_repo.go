package postgres

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/asset"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AssetRepo implements assetapp.Store and assetapp.UploadStore over PostgreSQL using pgxpool.
type AssetRepo struct {
	pool *pgxpool.Pool
}

func NewAssetRepo(pool *pgxpool.Pool) *AssetRepo {
	return &AssetRepo{pool: pool}
}

const assetSelectCols = `id, workspace_id, owner_user_id, dept_id, dept_ancestors_path, group_id, scope_level, kind, name, media_url, storage_key, sha256, size_bytes, content_type, meta_text, locked_version, created_at, updated_at`

func scanAsset(row pgx.Row) (*asset.Asset, error) {
	var a asset.Asset
	var kind string
	if err := row.Scan(
		&a.ID, &a.WorkspaceID, &a.OwnerUserID, &a.DeptID, &a.DeptAncestorsPath,
		&a.GroupID, &a.ScopeLevel, &kind, &a.Name, &a.MediaURL,
		&a.StorageKey, &a.SHA256, &a.SizeBytes, &a.ContentType,
		&a.Meta, &a.LockedVersion, &a.CreatedAt, &a.UpdatedAt,
	); err != nil {
		return nil, err
	}
	a.Kind = asset.AssetKind(kind)
	a.ScopeCode = asset.ScopeCodeFromLevel(a.ScopeLevel)
	return &a, nil
}

func (r *AssetRepo) ListAssets(ctx context.Context, workspaceID string) ([]asset.Asset, error) {
	rows, err := r.pool.Query(ctx, `
SELECT `+assetSelectCols+`
FROM enterprise_assets
WHERE ($1 = '' OR workspace_id = $1 OR scope_level >= 2)
ORDER BY updated_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []asset.Asset
	for rows.Next() {
		a, err := scanAsset(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}

func (r *AssetRepo) GetAssetByID(ctx context.Context, id string) (*asset.Asset, error) {
	row := r.pool.QueryRow(ctx, `
SELECT `+assetSelectCols+`
FROM enterprise_assets
WHERE id = $1`, id)
	a, err := scanAsset(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return a, err
}

func (r *AssetRepo) GetAssetByMediaKey(ctx context.Context, key string) (*asset.Asset, error) {
	clean := strings.TrimPrefix(strings.TrimSpace(key), "/")
	mediaURL := "/api/v1/media/" + clean
	row := r.pool.QueryRow(ctx, `
SELECT ea.id, ea.workspace_id, ea.owner_user_id, ea.dept_id, ea.dept_ancestors_path, ea.group_id, ea.scope_level, ea.kind, ea.name, ea.media_url, ea.storage_key, ea.sha256, ea.size_bytes, ea.content_type, ea.meta_text, ea.locked_version, ea.created_at, ea.updated_at
FROM enterprise_assets ea
WHERE ea.storage_key = $1 OR ea.media_url = $2
   OR EXISTS (
       SELECT 1 FROM enterprise_asset_versions v
       WHERE v.asset_id = ea.id AND (v.storage_key = $1 OR v.media_url = $2)
   )
ORDER BY ea.updated_at DESC
LIMIT 1`, clean, mediaURL)
	a, err := scanAsset(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return a, err
}

func (r *AssetRepo) CreateAsset(ctx context.Context, a asset.Asset) (*asset.Asset, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
INSERT INTO enterprise_assets (id, workspace_id, owner_user_id, dept_id, dept_ancestors_path, group_id, scope_level, kind, name, media_url, storage_key, sha256, size_bytes, content_type, meta_text, locked_version, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)`,
		a.ID, a.WorkspaceID, a.OwnerUserID, a.DeptID, a.DeptAncestorsPath,
		a.GroupID, a.ScopeLevel, string(a.Kind), a.Name, a.MediaURL,
		a.StorageKey, a.SHA256, a.SizeBytes, a.ContentType,
		a.Meta, a.LockedVersion, a.CreatedAt, a.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO enterprise_asset_versions (asset_id, version, media_url, storage_key, sha256, size_bytes, content_type, created_by, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (asset_id, version) DO NOTHING`,
		a.ID, a.LockedVersion, a.MediaURL, a.StorageKey, a.SHA256, a.SizeBytes, a.ContentType, a.OwnerUserID, a.CreatedAt,
	); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &a, nil
}

func (r *AssetRepo) DeleteAsset(ctx context.Context, id string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM enterprise_assets WHERE id = $1`, id)
	return err
}

func (r *AssetRepo) CreateUploadSession(ctx context.Context, s asset.UploadSession) (*asset.UploadSession, error) {
	_, err := r.pool.Exec(ctx, `
INSERT INTO studio_upload_sessions (
    id, workspace_id, owner_user_id, dept_id, dept_ancestors_path, group_id,
    scope_level, asset_kind, asset_name, filename, content_type, total_size,
    chunk_size, total_parts, expected_sha256, storage_key, status, asset_id,
    asset_version, created_at, updated_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21)`,
		s.ID, s.WorkspaceID, s.OwnerUserID, s.DeptID, s.DeptAncestorsPath, s.GroupID,
		s.ScopeLevel, string(s.AssetKind), s.AssetName, s.Filename, s.ContentType, s.TotalSize,
		s.ChunkSize, s.TotalParts, s.ExpectedSHA256, s.StorageKey, string(s.Status), s.AssetID,
		s.AssetVersion, s.CreatedAt, s.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *AssetRepo) GetUploadSession(ctx context.Context, uploadID string) (*asset.UploadSession, error) {
	var s asset.UploadSession
	var kind, status string
	err := r.pool.QueryRow(ctx, `
SELECT id, workspace_id, owner_user_id, dept_id, dept_ancestors_path, group_id,
       scope_level, asset_kind, asset_name, filename, content_type, total_size,
       chunk_size, total_parts, expected_sha256, storage_key, status, asset_id,
       asset_version, created_at, updated_at
FROM studio_upload_sessions
WHERE id = $1`, uploadID).Scan(
		&s.ID, &s.WorkspaceID, &s.OwnerUserID, &s.DeptID, &s.DeptAncestorsPath, &s.GroupID,
		&s.ScopeLevel, &kind, &s.AssetName, &s.Filename, &s.ContentType, &s.TotalSize,
		&s.ChunkSize, &s.TotalParts, &s.ExpectedSHA256, &s.StorageKey, &status, &s.AssetID,
		&s.AssetVersion, &s.CreatedAt, &s.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s.AssetKind = asset.AssetKind(kind)
	s.Status = asset.UploadStatus(status)
	s.ScopeCode = asset.ScopeCodeFromLevel(s.ScopeLevel)
	return &s, nil
}

func (r *AssetRepo) ListUploadParts(ctx context.Context, uploadID string) ([]asset.UploadPart, error) {
	rows, err := r.pool.Query(ctx, `
SELECT upload_id, part_number, byte_offset, size_bytes, sha256, storage_key, created_at
FROM studio_upload_parts
WHERE upload_id = $1
ORDER BY part_number ASC`, uploadID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []asset.UploadPart
	for rows.Next() {
		var p asset.UploadPart
		if err := rows.Scan(&p.UploadID, &p.PartNumber, &p.ByteOffset, &p.SizeBytes, &p.SHA256, &p.StorageKey, &p.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *AssetRepo) UpsertUploadPart(ctx context.Context, part asset.UploadPart) (*asset.UploadPart, error) {
	_, err := r.pool.Exec(ctx, `
INSERT INTO studio_upload_parts (upload_id, part_number, byte_offset, size_bytes, sha256, storage_key, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (upload_id, part_number) DO UPDATE
SET byte_offset = EXCLUDED.byte_offset,
    size_bytes = EXCLUDED.size_bytes,
    sha256 = EXCLUDED.sha256,
    storage_key = EXCLUDED.storage_key,
    created_at = EXCLUDED.created_at`,
		part.UploadID, part.PartNumber, part.ByteOffset, part.SizeBytes, part.SHA256, part.StorageKey, part.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &part, nil
}

func (r *AssetRepo) UpdateUploadSessionStatus(ctx context.Context, uploadID string, status asset.UploadStatus, updatedAt time.Time) error {
	_, err := r.pool.Exec(ctx, `
UPDATE studio_upload_sessions
SET status = $2, updated_at = $3
WHERE id = $1`, uploadID, string(status), updatedAt)
	return err
}

func (r *AssetRepo) CompleteUploadSession(ctx context.Context, uploadID string, finalAsset asset.Asset, version asset.AssetVersion) (*asset.Asset, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
INSERT INTO enterprise_assets (id, workspace_id, owner_user_id, dept_id, dept_ancestors_path, group_id, scope_level, kind, name, media_url, storage_key, sha256, size_bytes, content_type, meta_text, locked_version, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)`,
		finalAsset.ID, finalAsset.WorkspaceID, finalAsset.OwnerUserID, finalAsset.DeptID, finalAsset.DeptAncestorsPath,
		finalAsset.GroupID, finalAsset.ScopeLevel, string(finalAsset.Kind), finalAsset.Name, finalAsset.MediaURL,
		finalAsset.StorageKey, finalAsset.SHA256, finalAsset.SizeBytes, finalAsset.ContentType,
		finalAsset.Meta, finalAsset.LockedVersion, finalAsset.CreatedAt, finalAsset.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO enterprise_asset_versions (asset_id, version, media_url, storage_key, sha256, size_bytes, content_type, created_by, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		version.AssetID, version.Version, version.MediaURL, version.StorageKey, version.SHA256,
		version.SizeBytes, version.ContentType, version.CreatedBy, version.CreatedAt,
	); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `
UPDATE studio_upload_sessions
SET status = $2, asset_id = $3, asset_version = $4, content_type = $5, updated_at = $6
WHERE id = $1`,
		uploadID, string(asset.UploadStatusCompleted), finalAsset.ID, version.Version, finalAsset.ContentType, finalAsset.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &finalAsset, nil
}

func (r *AssetRepo) FindAssetReferences(ctx context.Context, workspaceID, mediaURL string) ([]asset.AssetReference, error) {
	refs := make([]asset.AssetReference, 0)
	query := `
SELECT 'canvas' AS module, b.id AS target_id, b.title AS target_title, n.title AS detail
FROM canvas_nodes n
JOIN canvas_boards b ON b.id = n.board_id
WHERE b.workspace_id = $1 AND position($2 in n.data_json::text) > 0
UNION ALL
SELECT 'drama_asset' AS module, s.id AS target_id, s.title AS target_title, a.name AS detail
FROM drama_assets a
JOIN drama_series s ON s.id = a.series_id
WHERE s.workspace_id = $1 AND position($2 in a.ref_image_urls::text) > 0
UNION ALL
SELECT 'drama_shot' AS module, ep.series_id AS target_id, s.title AS target_title, sh.title AS detail
FROM drama_shots sh
JOIN drama_episodes ep ON ep.id = sh.episode_id
JOIN drama_series s ON s.id = ep.series_id
WHERE s.workspace_id = $1 AND (position($2 in sh.candidates_json::text) > 0 OR position($2 in sh.pinned_assets_json::text) > 0)
UNION ALL
SELECT 'editor' AS module, id AS target_id, title AS target_title, '' AS detail
FROM editor_projects
WHERE workspace_id = $1 AND position($2 in tracks_json::text) > 0
LIMIT 50`
	rows, err := r.pool.Query(ctx, query, workspaceID, mediaURL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var ref asset.AssetReference
		if err := rows.Scan(&ref.Module, &ref.TargetID, &ref.TargetTitle, &ref.Detail); err != nil {
			return nil, err
		}
		refs = append(refs, ref)
	}
	return refs, rows.Err()
}
