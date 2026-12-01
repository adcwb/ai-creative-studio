package canvasapp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/canvas"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

const (
	PermissionWorkspaceRead  = "project:workspace:read"
	PermissionWorkspaceWrite = "project:workspace:write"
)

// Service orchestrates T-301 infinite design canvas, multi-model concurrent compare,
// non-destructive poster layers, inpaint/cutout tasks, and layered export packages.
type Service struct {
	store      Store
	dispatcher TaskDispatcher
	idGen      IDGenerator
	now        func() time.Time
}

func NewService(store Store, dispatcher TaskDispatcher, idGen IDGenerator) *Service {
	return &Service{
		store:      store,
		dispatcher: dispatcher,
		idGen:      idGen,
		now:        func() time.Time { return time.Now().UTC() },
	}
}

func (s *Service) newID(prefix string) (string, error) {
	if s.idGen == nil {
		return "", canvas.NewError(500, "internal_error", "ID 生成器未初始化")
	}
	tok, err := s.idGen.NewToken()
	if err != nil {
		return "", canvas.NewError(500, "internal_error", "生成唯一标识失败")
	}
	if len(tok) > 16 {
		tok = tok[:16]
	}
	return prefix + tok, nil
}

func requireRead(actor iam.SubjectContext) error {
	if actor.UserID == "" {
		return iam.NewError(401, "authentication_required", "需要登录")
	}
	if !iam.HasPermission(actor.Access, PermissionWorkspaceRead) && !iam.HasPermission(actor.Access, PermissionWorkspaceWrite) {
		return iam.NewError(403, "permission_denied", "缺少画布读取权限")
	}
	return nil
}

func requireWrite(actor iam.SubjectContext) error {
	if actor.UserID == "" {
		return iam.NewError(401, "authentication_required", "需要登录")
	}
	if !iam.HasPermission(actor.Access, PermissionWorkspaceWrite) {
		return iam.NewError(403, "permission_denied", "缺少画布编辑权限")
	}
	return nil
}

func (s *Service) ListBoards(ctx context.Context, actor iam.SubjectContext, workspaceID string) ([]canvas.Board, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	wsID := strings.TrimSpace(workspaceID)
	if wsID == "" {
		wsID = "ws_default"
	}
	return s.store.ListBoards(ctx, wsID)
}

func (s *Service) CreateBoard(ctx context.Context, actor iam.SubjectContext, in CreateBoardInput) (*canvas.Board, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	title, err := canvas.ValidateBoardTitle(in.Title)
	if err != nil {
		return nil, err
	}
	wsID := strings.TrimSpace(in.WorkspaceID)
	if wsID == "" {
		wsID = "ws_default"
	}
	id, err := s.newID("brd_")
	if err != nil {
		return nil, err
	}
	deptID := actor.PrimaryDeptID
	if deptID == "" {
		deptID = iam.PendingDepartmentID
	}
	now := s.now()
	return s.store.CreateBoard(ctx, canvas.Board{
		ID:          id,
		WorkspaceID: wsID,
		OwnerUserID: actor.UserID,
		DeptID:      deptID,
		Title:       title,
		Viewport:    canvas.Viewport{X: 0, Y: 0, Zoom: 1},
		CreatedAt:   now,
		UpdatedAt:   now,
	})
}

func (s *Service) GetBoardSnapshot(ctx context.Context, actor iam.SubjectContext, boardID string) (*canvas.BoardSnapshot, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	return s.store.GetBoardSnapshot(ctx, boardID)
}

func (s *Service) CreateNode(ctx context.Context, actor iam.SubjectContext, boardID string, in CreateNodeInput) (*canvas.Node, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	if _, err := s.store.GetBoard(ctx, boardID); err != nil {
		return nil, err
	}
	if !canvas.IsValidNodeType(in.NodeType) {
		return nil, canvas.ErrInvalidInput("node_type", "不支持的画布节点类型")
	}
	id, err := s.newID("cnd_")
	if err != nil {
		return nil, err
	}
	w := in.Width
	if w <= 0 {
		w = 320
	}
	h := in.Height
	if h <= 0 {
		h = 260
	}
	data := in.Data
	if data == nil {
		data = map[string]any{}
	}
	now := s.now()
	return s.store.CreateNode(ctx, canvas.Node{
		ID:        id,
		BoardID:   boardID,
		NodeType:  in.NodeType,
		Title:     strings.TrimSpace(in.Title),
		PosX:      in.PosX,
		PosY:      in.PosY,
		Width:     w,
		Height:    h,
		Data:      data,
		CreatedAt: now,
		UpdatedAt: now,
	})
}

func (s *Service) UpdateNode(ctx context.Context, actor iam.SubjectContext, boardID, nodeID string, in UpdateNodeInput) (*canvas.Node, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	existing, err := s.store.GetNode(ctx, boardID, nodeID)
	if err != nil {
		return nil, err
	}
	if in.Title != nil {
		existing.Title = strings.TrimSpace(*in.Title)
	}
	if in.PosX != nil {
		existing.PosX = *in.PosX
	}
	if in.PosY != nil {
		existing.PosY = *in.PosY
	}
	if in.Width != nil && *in.Width > 0 {
		existing.Width = *in.Width
	}
	if in.Height != nil && *in.Height > 0 {
		existing.Height = *in.Height
	}
	if in.Locked != nil {
		existing.Locked = *in.Locked
	}
	if in.Data != nil {
		// Preserve original_asset_url non-destructively unless explicitly initialized
		prevOrig := existing.Data["original_asset_url"]
		existing.Data = in.Data
		if prevOrig != nil && existing.Data["original_asset_url"] == nil {
			existing.Data["original_asset_url"] = prevOrig
		}
	}
	existing.UpdatedAt = s.now()
	return s.store.UpdateNode(ctx, *existing)
}

func (s *Service) DeleteNode(ctx context.Context, actor iam.SubjectContext, boardID, nodeID string) error {
	if err := requireWrite(actor); err != nil {
		return err
	}
	return s.store.DeleteNode(ctx, boardID, nodeID)
}

func (s *Service) UpdatePosterLayers(ctx context.Context, actor iam.SubjectContext, boardID, nodeID string, layers []canvas.PosterLayer) (*canvas.Node, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	validated, err := canvas.ValidatePosterLayers(layers)
	if err != nil {
		return nil, err
	}
	existing, err := s.store.GetNode(ctx, boardID, nodeID)
	if err != nil {
		return nil, err
	}
	existing.Data = canvas.MergePosterLayersNonDestructive(existing.Data, validated)
	existing.UpdatedAt = s.now()
	return s.store.UpdateNode(ctx, *existing)
}

func (s *Service) CreateEdge(ctx context.Context, actor iam.SubjectContext, boardID string, in CreateEdgeInput) (*canvas.Edge, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	kind := in.EdgeKind
	if kind == "" {
		kind = canvas.EdgeReference
	}
	if !canvas.IsValidEdgeKind(kind) {
		return nil, canvas.ErrInvalidInput("edge_kind", "不支持的参考连线类型")
	}
	if _, err := s.store.GetNode(ctx, boardID, in.SourceNodeID); err != nil {
		return nil, err
	}
	if _, err := s.store.GetNode(ctx, boardID, in.TargetNodeID); err != nil {
		return nil, err
	}
	id, err := s.newID("ced_")
	if err != nil {
		return nil, err
	}
	return s.store.CreateEdge(ctx, canvas.Edge{
		ID:           id,
		BoardID:      boardID,
		SourceNodeID: in.SourceNodeID,
		TargetNodeID: in.TargetNodeID,
		EdgeKind:     kind,
		Label:        strings.TrimSpace(in.Label),
		CreatedAt:    s.now(),
	})
}

func (s *Service) DeleteEdge(ctx context.Context, actor iam.SubjectContext, boardID, edgeID string) error {
	if err := requireWrite(actor); err != nil {
		return err
	}
	return s.store.DeleteEdge(ctx, boardID, edgeID)
}

// GenerateMultiModel fans out 1-4 concurrent generation tasks and creates side-by-side Artboard nodes + edges.
func (s *Service) GenerateMultiModel(ctx context.Context, actor iam.SubjectContext, boardID string, req canvas.MultiModelGenerateRequest) (*canvas.MultiModelGenerateResult, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	if err := canvas.ValidateMultiModelRequest(req); err != nil {
		return nil, err
	}
	board, err := s.store.GetBoard(ctx, boardID)
	if err != nil {
		return nil, err
	}
	if s.dispatcher == nil {
		return nil, canvas.NewError(503, "provider_not_ready", "任务调度网关未就绪")
	}

	var baseX, baseY float64 = 420, 80
	if req.SourceNodeID != "" {
		if src, err := s.store.GetNode(ctx, boardID, req.SourceNodeID); err == nil {
			baseX = src.PosX + src.Width + 120
			baseY = src.PosY
		}
	}

	out := &canvas.MultiModelGenerateResult{}
	now := s.now()
	for idx, target := range req.Targets {
		idemTok, err := s.newID("canvas_")
		if err != nil {
			return nil, err
		}
		taskID, err := s.dispatcher.DispatchTask(ctx, actor, TaskDispatchRequest{
			IdempotencyKey:      idemTok,
			WorkspaceID:         board.WorkspaceID,
			SlotCode:            target.SlotCode,
			CapabilityID:        target.CapabilityID,
			Prompt:              req.Prompt,
			AspectRatio:         req.AspectRatio,
			Resolution:          req.Resolution,
			ReferenceImageCount: req.ReferenceImageCount,
			Extra: map[string]any{
				"board_id":       boardID,
				"source_node_id": req.SourceNodeID,
				"compare_index":  idx,
			},
		})
		if err != nil {
			return nil, err
		}
		out.TaskIDs = append(out.TaskIDs, taskID)

		nodeID, err := s.newID("cnd_")
		if err != nil {
			return nil, err
		}
		label := strings.TrimSpace(target.Label)
		if label == "" {
			label = target.SlotCode
		}
		artNode, err := s.store.CreateNode(ctx, canvas.Node{
			ID:       nodeID,
			BoardID:  boardID,
			NodeType: canvas.NodeImageArtboard,
			Title:    fmt.Sprintf("%s #%d", label, idx+1),
			PosX:     baseX + float64(idx*360),
			PosY:     baseY,
			Width:    320,
			Height:   300,
			Data: map[string]any{
				"task_id":            taskID,
				"slot_code":          target.SlotCode,
				"prompt":             req.Prompt,
				"aspect_ratio":       req.AspectRatio,
				"status":             "queued",
				"original_asset_url": "",
				"layers":             []canvas.PosterLayer{},
			},
			CreatedAt: now,
			UpdatedAt: now,
		})
		if err != nil {
			return nil, err
		}
		out.Nodes = append(out.Nodes, *artNode)

		if req.SourceNodeID != "" {
			edgeID, err := s.newID("ced_")
			if err == nil {
				edge, err := s.store.CreateEdge(ctx, canvas.Edge{
					ID:           edgeID,
					BoardID:      boardID,
					SourceNodeID: req.SourceNodeID,
					TargetNodeID: artNode.ID,
					EdgeKind:     canvas.EdgeGeneratedFrom,
					Label:        label,
					CreatedAt:    now,
				})
				if err == nil {
					out.Edges = append(out.Edges, *edge)
				}
			}
		}
	}
	return out, nil
}

// SubmitInpaintOrCutout dispatches non-destructive mask inpainting or background cutout for an ImageArtboard node.
func (s *Service) SubmitInpaintOrCutout(ctx context.Context, actor iam.SubjectContext, boardID, nodeID string, req InpaintRequest) (string, error) {
	if err := requireWrite(actor); err != nil {
		return "", err
	}
	if req.Mode != "inpaint" && req.Mode != "cutout" {
		return "", canvas.ErrInvalidInput("mode", "仅支持 inpaint（局部重绘）或 cutout（智能抠图）")
	}
	board, err := s.store.GetBoard(ctx, boardID)
	if err != nil {
		return "", err
	}
	if _, err := s.store.GetNode(ctx, boardID, nodeID); err != nil {
		return "", err
	}
	if s.dispatcher == nil {
		return "", canvas.NewError(503, "provider_not_ready", "任务调度网关未就绪")
	}
	slot := strings.TrimSpace(req.SlotCode)
	if slot == "" {
		if req.Mode == "cutout" {
			slot = "canvas.image_cutout"
		} else {
			slot = "canvas.image_inpaint"
		}
	}
	idem, err := s.newID("inp_")
	if err != nil {
		return "", err
	}
	return s.dispatcher.DispatchTask(ctx, actor, TaskDispatchRequest{
		IdempotencyKey:      idem,
		WorkspaceID:         board.WorkspaceID,
		SlotCode:            slot,
		Prompt:              strings.TrimSpace(req.Prompt),
		RequiresInpaintMask: req.Mode == "inpaint",
		Extra: map[string]any{
			"board_id":  boardID,
			"node_id":   nodeID,
			"mode":      req.Mode,
			"mask_data": req.MaskData,
		},
	})
}

func (s *Service) ExportBoardPackage(ctx context.Context, actor iam.SubjectContext, boardID string) (*canvas.LayeredExportPackage, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	snap, err := s.store.GetBoardSnapshot(ctx, boardID)
	if err != nil {
		return nil, err
	}
	return &canvas.LayeredExportPackage{
		FormatVersion: "studio-canvas-pkg/v1",
		Board:         snap.Board,
		Nodes:         snap.Nodes,
		Edges:         snap.Edges,
		ExportedAt:    s.now(),
	}, nil
}
