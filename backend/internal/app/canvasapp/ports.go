package canvasapp

import (
	"context"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/canvas"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

type CreateBoardInput struct {
	WorkspaceID string `json:"workspace_id"`
	Title       string `json:"title"`
}

type CreateNodeInput struct {
	NodeType canvas.NodeType `json:"node_type"`
	Title    string          `json:"title,omitempty"`
	PosX     float64         `json:"pos_x"`
	PosY     float64         `json:"pos_y"`
	Width    float64         `json:"width,omitempty"`
	Height   float64         `json:"height,omitempty"`
	Data     map[string]any  `json:"data_json,omitempty"`
}

type UpdateNodeInput struct {
	Title  *string        `json:"title,omitempty"`
	PosX   *float64       `json:"pos_x,omitempty"`
	PosY   *float64       `json:"pos_y,omitempty"`
	Width  *float64       `json:"width,omitempty"`
	Height *float64       `json:"height,omitempty"`
	Data   map[string]any `json:"data_json,omitempty"`
	Locked *bool          `json:"locked,omitempty"`
}

type CreateEdgeInput struct {
	SourceNodeID string          `json:"source_node_id"`
	TargetNodeID string          `json:"target_node_id"`
	EdgeKind     canvas.EdgeKind `json:"edge_kind,omitempty"`
	Label        string          `json:"label,omitempty"`
}

type InpaintRequest struct {
	Mode     string `json:"mode"` // inpaint | cutout
	Prompt   string `json:"prompt,omitempty"`
	MaskData string `json:"mask_data,omitempty"`
	SlotCode string `json:"slot_code,omitempty"`
}

// TaskDispatchRequest decouples canvasapp from catalogapp while routing through the Phase 2 gate.
type TaskDispatchRequest struct {
	IdempotencyKey      string
	WorkspaceID         string
	SlotCode            string
	CapabilityID        *string
	Prompt              string
	AspectRatio         string
	Resolution          string
	ReferenceImageCount int
	RequiresInpaintMask bool
	Extra               map[string]any
}

type TaskDispatcher interface {
	DispatchTask(ctx context.Context, actor iam.SubjectContext, req TaskDispatchRequest) (string, error)
}

type Store interface {
	ListBoards(ctx context.Context, workspaceID string) ([]canvas.Board, error)
	GetBoard(ctx context.Context, boardID string) (*canvas.Board, error)
	CreateBoard(ctx context.Context, board canvas.Board) (*canvas.Board, error)
	GetBoardSnapshot(ctx context.Context, boardID string) (*canvas.BoardSnapshot, error)

	CreateNode(ctx context.Context, node canvas.Node) (*canvas.Node, error)
	GetNode(ctx context.Context, boardID, nodeID string) (*canvas.Node, error)
	UpdateNode(ctx context.Context, node canvas.Node) (*canvas.Node, error)
	DeleteNode(ctx context.Context, boardID, nodeID string) error

	CreateEdge(ctx context.Context, edge canvas.Edge) (*canvas.Edge, error)
	DeleteEdge(ctx context.Context, boardID, edgeID string) error
}

type IDGenerator interface {
	NewToken() (string, error)
}
