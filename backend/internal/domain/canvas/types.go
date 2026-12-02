package canvas

import "time"

type NodeType string

const (
	NodePromptGenerator NodeType = "prompt_generator"
	NodeImageArtboard   NodeType = "image_artboard"
	NodePosterComposer  NodeType = "poster_composer"
	NodeComfyApp        NodeType = "comfy_app"
	NodeStickyNote      NodeType = "sticky_note"
)

type EdgeKind string

const (
	EdgeCharacterRef   EdgeKind = "character_ref"
	EdgeStyleRef       EdgeKind = "style_ref"
	EdgeCompositionRef EdgeKind = "composition_ref"
	EdgeGeneratedFrom  EdgeKind = "generated_from"
	EdgeComfyInput     EdgeKind = "comfy_input"
	EdgeReference      EdgeKind = "reference"
)

type Viewport struct {
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Zoom float64 `json:"zoom"`
}

type Board struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspace_id"`
	OwnerUserID string    `json:"owner_user_id"`
	DeptID      string    `json:"dept_id"`
	GroupID     *string   `json:"group_id,omitempty"`
	Title       string    `json:"title"`
	Viewport    Viewport  `json:"viewport_json"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type PosterLayer struct {
	ID            string  `json:"id"`
	Kind          string  `json:"kind"` // text | logo | shape
	Text          string  `json:"text,omitempty"`
	AssetURL      string  `json:"asset_url,omitempty"`
	X             float64 `json:"x"`
	Y             float64 `json:"y"`
	Width         float64 `json:"width"`
	Height        float64 `json:"height"`
	FontSize      int     `json:"font_size,omitempty"`
	Color         string  `json:"color,omitempty"`
	LetterSpacing float64 `json:"letter_spacing,omitempty"`
	LineHeight    float64 `json:"line_height,omitempty"`
	Locked        bool    `json:"locked"`
	ZIndex        int     `json:"z_index"`
}

type Node struct {
	ID        string         `json:"id"`
	BoardID   string         `json:"board_id"`
	NodeType  NodeType       `json:"node_type"`
	Title     string         `json:"title"`
	PosX      float64        `json:"pos_x"`
	PosY      float64        `json:"pos_y"`
	Width     float64        `json:"width"`
	Height    float64        `json:"height"`
	Data      map[string]any `json:"data_json"`
	Locked    bool           `json:"locked"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
}

type Edge struct {
	ID           string    `json:"id"`
	BoardID      string    `json:"board_id"`
	SourceNodeID string    `json:"source_node_id"`
	TargetNodeID string    `json:"target_node_id"`
	EdgeKind     EdgeKind  `json:"edge_kind"`
	Label        string    `json:"label,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

type BoardSnapshot struct {
	Board Board  `json:"board"`
	Nodes []Node `json:"nodes"`
	Edges []Edge `json:"edges"`
}

type ModelTarget struct {
	SlotCode     string  `json:"slot_code"`
	CapabilityID *string `json:"capability_id,omitempty"`
	Label        string  `json:"label,omitempty"`
}

type MultiModelGenerateRequest struct {
	IdempotencyKey      string        `json:"idempotency_key,omitempty"`
	SourceNodeID        string        `json:"source_node_id,omitempty"`
	Prompt              string        `json:"prompt"`
	AspectRatio         string        `json:"aspect_ratio,omitempty"`
	Resolution          string        `json:"resolution,omitempty"`
	ReferenceImageCount int           `json:"reference_image_count,omitempty"`
	ReferenceURLs       []string      `json:"reference_urls,omitempty"`
	Targets             []ModelTarget `json:"targets"`
}

type MultiModelGenerateResult struct {
	TaskIDs []string `json:"task_ids"`
	Nodes   []Node   `json:"nodes"`
	Edges   []Edge   `json:"edges"`
}

type LayeredExportPackage struct {
	FormatVersion string    `json:"format_version"`
	Board         Board     `json:"board"`
	Nodes         []Node    `json:"nodes"`
	Edges         []Edge    `json:"edges"`
	ExportedAt    time.Time `json:"exported_at"`
}
