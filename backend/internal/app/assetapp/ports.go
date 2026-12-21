package assetapp

import (
	"context"
	"io"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/asset"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

type CreateAssetInput struct {
	WorkspaceID string          `json:"workspace_id,omitempty"`
	GroupID     *string         `json:"group_id,omitempty"`
	ScopeCode   string          `json:"scope,omitempty"`
	ScopeLevel  int             `json:"scope_level,omitempty"`
	Kind        asset.AssetKind `json:"kind"`
	Name        string          `json:"name"`
	MediaURL    string          `json:"media_url"`
	StorageKey  string          `json:"storage_key,omitempty"`
	SHA256      string          `json:"sha256,omitempty"`
	SizeBytes   int64           `json:"size_bytes,omitempty"`
	ContentType string          `json:"content_type,omitempty"`
	Meta        string          `json:"meta,omitempty"`
}

type InitUploadInput struct {
	WorkspaceID    string          `json:"workspace_id,omitempty"`
	GroupID        *string         `json:"group_id,omitempty"`
	ScopeCode      string          `json:"scope,omitempty"`
	ScopeLevel     int             `json:"scope_level,omitempty"`
	Kind           asset.AssetKind `json:"kind"`
	Name           string          `json:"name"`
	Filename       string          `json:"filename"`
	ContentType    string          `json:"content_type,omitempty"`
	TotalSize      int64           `json:"total_size"`
	ChunkSize      int             `json:"chunk_size,omitempty"`
	ExpectedSHA256 string          `json:"expected_sha256,omitempty"`
}

type IDGenerator interface {
	NewToken() (string, error)
}

type WorkspaceAccessChecker interface {
	CanAccessWorkspace(ctx context.Context, actor iam.SubjectContext, workspaceID string) (bool, error)
}

type BlobObjectInfo struct {
	Key         string
	ContentType string
	SizeBytes   int64
}

type MirroredMedia struct {
	MediaURL    string
	StorageKey  string
	SHA256      string
	ContentType string
	SizeBytes   int64
}

type MediaMirror interface {
	MirrorExternalMedia(ctx context.Context, workspaceID, assetID, rawURL string) (MirroredMedia, error)
}

type BlobTransfer interface {
	PutStream(ctx context.Context, key string, r io.Reader, contentType string) (BlobObjectInfo, error)
	GetStream(ctx context.Context, key string) (io.ReadCloser, error)
	Stat(ctx context.Context, key string) (BlobObjectInfo, error)
	Delete(ctx context.Context, key string) error
}

type Store interface {
	ListAssets(ctx context.Context, workspaceID string) ([]asset.Asset, error)
	CreateAsset(ctx context.Context, a asset.Asset) (*asset.Asset, error)
}

// MediaLookupStore optionally resolves assets by storage key or media URL for object authorization.
type MediaLookupStore interface {
	GetAssetByMediaKey(ctx context.Context, key string) (*asset.Asset, error)
}

// AssetManageStore optionally retrieves and deletes individual assets.
type AssetManageStore interface {
	GetAssetByID(ctx context.Context, id string) (*asset.Asset, error)
	DeleteAsset(ctx context.Context, id string) error
}

// ReferenceFinder optionally locates cross-studio references to an asset's media URL.
type ReferenceFinder interface {
	FindAssetReferences(ctx context.Context, workspaceID, mediaURL string) ([]asset.AssetReference, error)
}

// UploadStore persists resumable chunk upload sessions and part manifests.
type UploadStore interface {
	CreateUploadSession(ctx context.Context, s asset.UploadSession) (*asset.UploadSession, error)
	GetUploadSession(ctx context.Context, uploadID string) (*asset.UploadSession, error)
	ListUploadParts(ctx context.Context, uploadID string) ([]asset.UploadPart, error)
	UpsertUploadPart(ctx context.Context, part asset.UploadPart) (*asset.UploadPart, error)
	UpdateUploadSessionStatus(ctx context.Context, uploadID string, status asset.UploadStatus, updatedAt time.Time) error
	CompleteUploadSession(ctx context.Context, uploadID string, finalAsset asset.Asset, version asset.AssetVersion) (*asset.Asset, error)
}
