package canvasapp

import (
	"context"
	"io"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/canvas"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

// BlobReader streams persisted media objects for layered ZIP export packaging.
type BlobReader interface {
	GetStream(ctx context.Context, key string) (io.ReadCloser, error)
}

type RunComfyNodeRequest struct {
	Prompt         string         `json:"prompt,omitempty"`
	NegativePrompt string         `json:"negative_prompt,omitempty"`
	Seed           *int64         `json:"seed,omitempty"`
	WorkflowJSON   map[string]any `json:"workflow_json,omitempty"`
	NodeOverrides  map[string]any `json:"node_overrides,omitempty"`
}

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

// TaskValidator optionally validates a single task request without dispatching or mutating state.
type TaskValidator interface {
	ValidateTask(ctx context.Context, actor iam.SubjectContext, req TaskDispatchRequest) (normalizedResolution string, err error)
}

// TaskCanceller optionally cancels an already-dispatched task during batch rollback compensation.
type TaskCanceller interface {
	CancelTask(ctx context.Context, actor iam.SubjectContext, taskID string) error
}

// WorkspaceAccessChecker verifies workspace membership for canvas operations.
type WorkspaceAccessChecker interface {
	CanAccessWorkspace(ctx context.Context, actor iam.SubjectContext, workspaceID string) (bool, error)
}

// TaskStatusSnapshot represents the reconciled state of an async task for a canvas node.
type TaskStatusSnapshot struct {
	TaskID       string
	Status       string
	MediaURL     string
	ModelCode    string
	ErrorMessage string
	LatencyMS    int
}

// TaskStatusReader reads async task status within an authorized workspace for board reconciliation.
type TaskStatusReader interface {
	GetTaskStatus(ctx context.Context, actor iam.SubjectContext, workspaceID, taskID string) (*TaskStatusSnapshot, error)
}

// InpaintResult carries the queued task and created derived artboard node/edge.
type InpaintResult struct {
	TaskID   string       `json:"task_id"`
	SlotCode string       `json:"slot_code"`
	Node     *canvas.Node `json:"node,omitempty"`
	Edge     *canvas.Edge `json:"edge,omitempty"`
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

// BoardLifecycleStore is an optional extension implemented by persistent canvas stores for board rename/delete.
type BoardLifecycleStore interface {
	UpdateBoardTitle(ctx context.Context, boardID, title string, updatedAt time.Time) (*canvas.Board, error)
	DeleteBoard(ctx context.Context, boardID string) error
}

type IDGenerator interface {
	NewToken() (string, error)
}
