package assetapp

import (
	"context"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/asset"
)

type CreateAssetInput struct {
	WorkspaceID string          `json:"workspace_id,omitempty"`
	GroupID     *string         `json:"group_id,omitempty"`
	ScopeCode   string          `json:"scope,omitempty"`
	ScopeLevel  int             `json:"scope_level,omitempty"`
	Kind        asset.AssetKind `json:"kind"`
	Name        string          `json:"name"`
	MediaURL    string          `json:"media_url"`
	Meta        string          `json:"meta,omitempty"`
}

type IDGenerator interface {
	NewToken() (string, error)
}

type Store interface {
	ListAssets(ctx context.Context, workspaceID string) ([]asset.Asset, error)
	CreateAsset(ctx context.Context, a asset.Asset) (*asset.Asset, error)
}
