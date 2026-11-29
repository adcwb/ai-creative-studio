package postgres

import (
	"context"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/asset"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AssetRepo implements assetapp.Store over PostgreSQL using pgxpool.
type AssetRepo struct {
	pool *pgxpool.Pool
}

func NewAssetRepo(pool *pgxpool.Pool) *AssetRepo {
	return &AssetRepo{pool: pool}
}

func (r *AssetRepo) ListAssets(ctx context.Context, workspaceID string) ([]asset.Asset, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, workspace_id, owner_user_id, dept_id, dept_ancestors_path, group_id, scope_level, kind, name, media_url, meta_text, locked_version, created_at, updated_at
FROM enterprise_assets
WHERE ($1 = '' OR workspace_id = $1 OR scope_level >= 3)
ORDER BY updated_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []asset.Asset
	for rows.Next() {
		var a asset.Asset
		var kind string
		if err := rows.Scan(
			&a.ID, &a.WorkspaceID, &a.OwnerUserID, &a.DeptID, &a.DeptAncestorsPath,
			&a.GroupID, &a.ScopeLevel, &kind, &a.Name, &a.MediaURL, &a.Meta,
			&a.LockedVersion, &a.CreatedAt, &a.UpdatedAt,
		); err != nil {
			return nil, err
		}
		a.Kind = asset.AssetKind(kind)
		a.ScopeCode = asset.ScopeCodeFromLevel(a.ScopeLevel)
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *AssetRepo) CreateAsset(ctx context.Context, a asset.Asset) (*asset.Asset, error) {
	_, err := r.pool.Exec(ctx, `
INSERT INTO enterprise_assets (id, workspace_id, owner_user_id, dept_id, dept_ancestors_path, group_id, scope_level, kind, name, media_url, meta_text, locked_version, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`,
		a.ID, a.WorkspaceID, a.OwnerUserID, a.DeptID, a.DeptAncestorsPath,
		a.GroupID, a.ScopeLevel, string(a.Kind), a.Name, a.MediaURL, a.Meta,
		a.LockedVersion, a.CreatedAt, a.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &a, nil
}
