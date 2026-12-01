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
	Meta              string    `json:"meta,omitempty"`
	LockedVersion     int       `json:"locked_version"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}
