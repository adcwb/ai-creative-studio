package asset

import "time"

type AssetKind string

const (
	KindCharacter AssetKind = "character"
	KindScene     AssetKind = "scene"
	KindProp      AssetKind = "prop"
	KindBrand     AssetKind = "brand"
	KindAudio     AssetKind = "audio"
	KindImage     AssetKind = "image"
	KindVideo     AssetKind = "video"
)

type Asset struct {
	ID                string    `json:"id"`
	WorkspaceID       string    `json:"workspace_id"`
	OwnerUserID       string    `json:"owner_user_id"`
	DeptID            string    `json:"dept_id"`
	DeptAncestorsPath string    `json:"dept_ancestors_path,omitempty"`
	GroupID           *string   `json:"group_id,omitempty"`
	ScopeLevel        int       `json:"scope_level"` // 1:self 2:group 3:dept 4:dept_tree 5:company
	ScopeCode         string    `json:"scope"`       // self | group | dept | company
	Kind              AssetKind `json:"kind"`
	Name              string    `json:"name"`
	MediaURL          string    `json:"media_url"`
	StorageKey        string    `json:"storage_key,omitempty"`
	SHA256            string    `json:"sha256,omitempty"`
	SizeBytes         int64     `json:"size_bytes,omitempty"`
	ContentType       string    `json:"content_type,omitempty"`
	Meta              string    `json:"meta,omitempty"`
	LockedVersion     int       `json:"locked_version"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type AssetVersion struct {
	AssetID     string    `json:"asset_id"`
	Version     int       `json:"version"`
	MediaURL    string    `json:"media_url"`
	StorageKey  string    `json:"storage_key,omitempty"`
	SHA256      string    `json:"sha256,omitempty"`
	SizeBytes   int64     `json:"size_bytes,omitempty"`
	ContentType string    `json:"content_type,omitempty"`
	CreatedBy   string    `json:"created_by,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

type UploadStatus string

const (
	UploadStatusPending   UploadStatus = "pending"
	UploadStatusUploading UploadStatus = "uploading"
	UploadStatusCompleted UploadStatus = "completed"
	UploadStatusCancelled UploadStatus = "cancelled"
	UploadStatusFailed    UploadStatus = "failed"
)

type UploadSession struct {
	ID                string       `json:"id"`
	WorkspaceID       string       `json:"workspace_id"`
	OwnerUserID       string       `json:"owner_user_id"`
	DeptID            string       `json:"dept_id"`
	DeptAncestorsPath string       `json:"dept_ancestors_path,omitempty"`
	GroupID           *string      `json:"group_id,omitempty"`
	ScopeLevel        int          `json:"scope_level"`
	ScopeCode         string       `json:"scope"`
	AssetKind         AssetKind    `json:"asset_kind"`
	AssetName         string       `json:"asset_name"`
	Filename          string       `json:"filename"`
	ContentType       string       `json:"content_type"`
	TotalSize         int64        `json:"total_size"`
	ChunkSize         int          `json:"chunk_size"`
	TotalParts        int          `json:"total_parts"`
	ExpectedSHA256    string       `json:"expected_sha256,omitempty"`
	StorageKey        string       `json:"storage_key"`
	Status            UploadStatus `json:"status"`
	AssetID           string       `json:"asset_id,omitempty"`
	AssetVersion      int          `json:"asset_version,omitempty"`
	CreatedAt         time.Time    `json:"created_at"`
	UpdatedAt         time.Time    `json:"updated_at"`
}

type UploadPart struct {
	UploadID   string    `json:"upload_id"`
	PartNumber int       `json:"part_number"`
	ByteOffset int64     `json:"byte_offset"`
	SizeBytes  int64     `json:"size_bytes"`
	SHA256     string    `json:"sha256,omitempty"`
	StorageKey string    `json:"storage_key"`
	CreatedAt  time.Time `json:"created_at"`
}

type UploadSessionDetail struct {
	Session       UploadSession `json:"session"`
	UploadedParts []UploadPart  `json:"uploaded_parts"`
	Asset         *Asset        `json:"asset,omitempty"`
}

// AssetReference records where a library asset media URL is referenced across creative studios.
type AssetReference struct {
	Module      string `json:"module"` // canvas | drama_asset | drama_shot | editor
	TargetID    string `json:"target_id"`
	TargetTitle string `json:"target_title"`
	Detail      string `json:"detail,omitempty"`
}
