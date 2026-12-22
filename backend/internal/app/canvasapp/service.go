package canvasapp

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"path"
	"sort"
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
	store            Store
	dispatcher       TaskDispatcher
	idGen            IDGenerator
	workspaceChecker WorkspaceAccessChecker
	taskReader       TaskStatusReader
	blobReader       BlobReader
	now              func() time.Time
}

func NewService(store Store, dispatcher TaskDispatcher, idGen IDGenerator) *Service {
	return &Service{
		store:      store,
		dispatcher: dispatcher,
		idGen:      idGen,
		now:        func() time.Time { return time.Now().UTC() },
	}
}

func (s *Service) SetWorkspaceChecker(checker WorkspaceAccessChecker) {
	s.workspaceChecker = checker
}

func (s *Service) SetTaskStatusReader(reader TaskStatusReader) {
	s.taskReader = reader
}

func (s *Service) SetBlobReader(reader BlobReader) {
	s.blobReader = reader
}

func (s *Service) checkWorkspaceAccess(ctx context.Context, actor iam.SubjectContext, workspaceID string) error {
	if s.workspaceChecker == nil || actor.Access.IsSuperAdmin {
		return nil
	}
	ws := strings.TrimSpace(workspaceID)
	if ws == "" {
		return nil
	}
	ok, err := s.workspaceChecker.CanAccessWorkspace(ctx, actor, ws)
	if err != nil {
		return err
	}
	if !ok {
		return iam.NewError(403, "permission_denied", "当前账号无权访问目标画布所属工作空间")
	}
	return nil
}

func (s *Service) checkBoardAccess(ctx context.Context, actor iam.SubjectContext, boardID string) (*canvas.Board, error) {
	board, err := s.store.GetBoard(ctx, boardID)
	if err != nil {
		return nil, err
	}
	if err := s.checkWorkspaceAccess(ctx, actor, board.WorkspaceID); err != nil {
		return nil, err
	}
	return board, nil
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
	if err := s.checkWorkspaceAccess(ctx, actor, wsID); err != nil {
		return nil, err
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
	if err := s.checkWorkspaceAccess(ctx, actor, wsID); err != nil {
		return nil, err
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

func (s *Service) RenameBoard(ctx context.Context, actor iam.SubjectContext, boardID, rawTitle string) (*canvas.Board, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	if _, err := s.checkBoardAccess(ctx, actor, boardID); err != nil {
		return nil, err
	}
	title, err := canvas.ValidateBoardTitle(rawTitle)
	if err != nil {
		return nil, err
	}
	lifecycle, ok := s.store.(BoardLifecycleStore)
	if !ok {
		return nil, canvas.NewError(501, "unsupported", "当前画板存储不支持重命名操作")
	}
	return lifecycle.UpdateBoardTitle(ctx, boardID, title, s.now())
}

func (s *Service) DuplicateBoard(ctx context.Context, actor iam.SubjectContext, boardID, rawTitle string) (*canvas.Board, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	if _, err := s.checkBoardAccess(ctx, actor, boardID); err != nil {
		return nil, err
	}
	snap, err := s.store.GetBoardSnapshot(ctx, boardID)
	if err != nil {
		return nil, err
	}
	title := strings.TrimSpace(rawTitle)
	if title == "" {
		title = snap.Board.Title + " (副本)"
	}
	validatedTitle, err := canvas.ValidateBoardTitle(title)
	if err != nil {
		return nil, err
	}
	newBoardID, err := s.newID("brd_")
	if err != nil {
		return nil, err
	}
	deptID := actor.PrimaryDeptID
	if deptID == "" {
		deptID = snap.Board.DeptID
	}
	if deptID == "" {
		deptID = iam.PendingDepartmentID
	}
	now := s.now()
	created, err := s.store.CreateBoard(ctx, canvas.Board{
		ID:          newBoardID,
		WorkspaceID: snap.Board.WorkspaceID,
		OwnerUserID: actor.UserID,
		DeptID:      deptID,
		GroupID:     snap.Board.GroupID,
		Title:       validatedTitle,
		Viewport:    snap.Board.Viewport,
		CreatedAt:   now,
		UpdatedAt:   now,
	})
	if err != nil {
		return nil, err
	}

	nodeMap := make(map[string]string, len(snap.Nodes))
	for _, n := range snap.Nodes {
		nid, idErr := s.newID("cnd_")
		if idErr != nil {
			continue
		}
		nodeMap[n.ID] = nid
		_, _ = s.store.CreateNode(ctx, canvas.Node{
			ID:        nid,
			BoardID:   created.ID,
			NodeType:  n.NodeType,
			Title:     n.Title,
			PosX:      n.PosX,
			PosY:      n.PosY,
			Width:     n.Width,
			Height:    n.Height,
			Data:      n.Data,
			Locked:    n.Locked,
			CreatedAt: now,
			UpdatedAt: now,
		})
	}
	for _, e := range snap.Edges {
		srcID, okSrc := nodeMap[e.SourceNodeID]
		dstID, okDst := nodeMap[e.TargetNodeID]
		if !okSrc || !okDst {
			continue
		}
		eid, idErr := s.newID("ced_")
		if idErr != nil {
			continue
		}
		_, _ = s.store.CreateEdge(ctx, canvas.Edge{
			ID:           eid,
			BoardID:      created.ID,
			SourceNodeID: srcID,
			TargetNodeID: dstID,
			EdgeKind:     e.EdgeKind,
			Label:        e.Label,
			CreatedAt:    now,
		})
	}
	return created, nil
}

func (s *Service) DeleteBoard(ctx context.Context, actor iam.SubjectContext, boardID string) error {
	if err := requireWrite(actor); err != nil {
		return err
	}
	if _, err := s.checkBoardAccess(ctx, actor, boardID); err != nil {
		return err
	}
	lifecycle, ok := s.store.(BoardLifecycleStore)
	if !ok {
		return canvas.NewError(501, "unsupported", "当前画板存储不支持删除操作")
	}
	return lifecycle.DeleteBoard(ctx, boardID)
}

func firstNonEmptyString(data map[string]any, keys ...string) string {
	if data == nil {
		return ""
	}
	for _, k := range keys {
		if v, ok := data[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func (s *Service) reconcileBoardTasks(ctx context.Context, actor iam.SubjectContext, snap *canvas.BoardSnapshot) {
	if s.taskReader == nil || snap == nil {
		return
	}
	for i := range snap.Nodes {
		node := &snap.Nodes[i]
		if node.NodeType != canvas.NodeImageArtboard || node.Data == nil {
			continue
		}
		taskID := firstNonEmptyString(node.Data, "task_id")
		if taskID == "" {
			continue
		}
		curStatus := firstNonEmptyString(node.Data, "status")
		curImg := firstNonEmptyString(node.Data, "asset_url", "image_url", "original_asset_url")
		needsUpgrade := strings.HasPrefix(curImg, "http://") || strings.HasPrefix(curImg, "https://") || strings.HasPrefix(curImg, "s3://")
		if curStatus == "failed" || curStatus == "cancelled" || (curStatus == "succeeded" && curImg != "" && !needsUpgrade) {
			continue
		}
		st, err := s.taskReader.GetTaskStatus(ctx, actor, snap.Board.WorkspaceID, taskID)
		if err != nil || st == nil {
			continue
		}
		changed := false
		if st.Status != "" && st.Status != curStatus {
			node.Data["status"] = st.Status
			changed = true
		}
		if st.ModelCode != "" && firstNonEmptyString(node.Data, "model_code") == "" {
			node.Data["model_code"] = st.ModelCode
			changed = true
		}
		if st.MediaURL != "" && curImg != st.MediaURL {
			node.Data["asset_url"] = st.MediaURL
			node.Data["image_url"] = st.MediaURL
			node.Data["original_asset_url"] = st.MediaURL
			changed = true
		}
		if st.ErrorMessage != "" && firstNonEmptyString(node.Data, "error_message") != st.ErrorMessage {
			node.Data["error_message"] = st.ErrorMessage
			changed = true
		}
		if st.LatencyMS > 0 {
			node.Data["latency_ms"] = st.LatencyMS
		}
		if changed {
			node.UpdatedAt = s.now()
			if updated, upErr := s.store.UpdateNode(ctx, *node); upErr == nil && updated != nil {
				*node = *updated
			}
		}
	}
}

func (s *Service) GetBoardSnapshot(ctx context.Context, actor iam.SubjectContext, boardID string) (*canvas.BoardSnapshot, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	if _, err := s.checkBoardAccess(ctx, actor, boardID); err != nil {
		return nil, err
	}
	snap, err := s.store.GetBoardSnapshot(ctx, boardID)
	if err != nil {
		return nil, err
	}
	s.reconcileBoardTasks(ctx, actor, snap)
	return snap, nil
}

func (s *Service) CreateNode(ctx context.Context, actor iam.SubjectContext, boardID string, in CreateNodeInput) (*canvas.Node, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	if _, err := s.checkBoardAccess(ctx, actor, boardID); err != nil {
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
	if _, err := s.checkBoardAccess(ctx, actor, boardID); err != nil {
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
	if _, err := s.checkBoardAccess(ctx, actor, boardID); err != nil {
		return err
	}
	return s.store.DeleteNode(ctx, boardID, nodeID)
}

func (s *Service) UpdatePosterLayers(ctx context.Context, actor iam.SubjectContext, boardID, nodeID string, layers []canvas.PosterLayer) (*canvas.Node, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	if _, err := s.checkBoardAccess(ctx, actor, boardID); err != nil {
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
	if _, err := s.checkBoardAccess(ctx, actor, boardID); err != nil {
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
	if _, err := s.checkBoardAccess(ctx, actor, boardID); err != nil {
		return err
	}
	return s.store.DeleteEdge(ctx, boardID, edgeID)
}

func isReferenceEdgeKind(k canvas.EdgeKind) bool {
	return k == canvas.EdgeCharacterRef || k == canvas.EdgeStyleRef || k == canvas.EdgeCompositionRef || k == canvas.EdgeReference || k == canvas.EdgeComfyInput
}

// GenerateMultiModel fans out 1-4 concurrent generation tasks and creates side-by-side Artboard nodes + edges.
// It pre-validates all model targets before writing any task/node and compensates on partial failure.
func (s *Service) GenerateMultiModel(ctx context.Context, actor iam.SubjectContext, boardID string, req canvas.MultiModelGenerateRequest) (*canvas.MultiModelGenerateResult, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	if err := canvas.ValidateMultiModelRequest(req); err != nil {
		return nil, err
	}
	board, err := s.checkBoardAccess(ctx, actor, boardID)
	if err != nil {
		return nil, err
	}
	if s.dispatcher == nil {
		return nil, canvas.NewError(503, "provider_not_ready", "任务调度网关未就绪")
	}

	batchKey := strings.TrimSpace(req.IdempotencyKey)
	var snap *canvas.BoardSnapshot
	if existingSnap, snapErr := s.store.GetBoardSnapshot(ctx, boardID); snapErr == nil {
		snap = existingSnap
	}

	// Return existing nodes/tasks when retrying with the same batch idempotency key.
	if batchKey != "" && snap != nil {
		var matchedNodes []canvas.Node
		var matchedTaskIDs []string
		matchedNodeIDs := map[string]bool{}
		for _, n := range snap.Nodes {
			if n.Data != nil && firstNonEmptyString(n.Data, "batch_idempotency_key") == batchKey {
				matchedNodes = append(matchedNodes, n)
				matchedNodeIDs[n.ID] = true
				if tid := firstNonEmptyString(n.Data, "task_id"); tid != "" {
					matchedTaskIDs = append(matchedTaskIDs, tid)
				}
			}
		}
		if len(matchedNodes) == len(req.Targets) && len(matchedNodes) > 0 {
			var matchedEdges []canvas.Edge
			for _, e := range snap.Edges {
				if matchedNodeIDs[e.TargetNodeID] {
					matchedEdges = append(matchedEdges, e)
				}
			}
			return &canvas.MultiModelGenerateResult{
				TaskIDs: matchedTaskIDs,
				Nodes:   matchedNodes,
				Edges:   matchedEdges,
			}, nil
		}
	}

	// Collect connected reference image URLs (explicit + incoming reference edges to SourceNodeID)
	refSeen := map[string]bool{}
	var refURLs []string
	addRef := func(raw string) {
		u := strings.TrimSpace(raw)
		if u == "" || refSeen[u] {
			return
		}
		refSeen[u] = true
		refURLs = append(refURLs, u)
	}
	for _, u := range req.ReferenceURLs {
		addRef(u)
	}

	var baseX, baseY float64 = 420, 80
	var existingNodes []canvas.Node
	if snap != nil {
		existingNodes = snap.Nodes
	}
	if len(existingNodes) > 0 && req.SourceNodeID != "" {
		nodeByID := map[string]canvas.Node{}
		for _, n := range existingNodes {
			nodeByID[n.ID] = n
		}
		if src, ok := nodeByID[req.SourceNodeID]; ok {
			baseX = src.PosX + src.Width + 120
			baseY = src.PosY
		}
		if snap != nil {
			for _, e := range snap.Edges {
				if e.TargetNodeID == req.SourceNodeID && isReferenceEdgeKind(e.EdgeKind) {
					if refNode, ok := nodeByID[e.SourceNodeID]; ok {
						addRef(firstNonEmptyString(refNode.Data, "asset_url", "image_url", "original_asset_url"))
					}
				}
			}
		}
	} else if req.SourceNodeID != "" {
		if src, err := s.store.GetNode(ctx, boardID, req.SourceNodeID); err == nil {
			baseX = src.PosX + src.Width + 120
			baseY = src.PosY
		}
	}
	if len(existingNodes) > 0 {
		overlaps := func(x, y, w, h float64) bool {
			for _, n := range existingNodes {
				nw := n.Width
				if nw <= 0 {
					nw = 300
				}
				nh := n.Height
				if nh <= 0 {
					nh = 260
				}
				if x < n.PosX+nw+24 && x+w+24 > n.PosX && y < n.PosY+nh+24 && y+h+24 > n.PosY {
					return true
				}
			}
			return false
		}
		batchWidth := float64(max(1, len(req.Targets))*360 - 40)
		for step := 0; step < 12; step++ {
			if !overlaps(baseX, baseY, batchWidth, 300) {
				break
			}
			baseY += 340
		}
	}

	refCount := req.ReferenceImageCount
	if len(refURLs) > refCount {
		refCount = len(refURLs)
	}

	// Phase 1: Pre-validate ALL targets before any task enqueue or node write.
	prepared := make([]TaskDispatchRequest, 0, len(req.Targets))
	for idx, target := range req.Targets {
		idemTok := ""
		if batchKey != "" {
			idemTok = fmt.Sprintf("canvas_batch:%s:%d:%s", batchKey, idx, strings.TrimSpace(target.SlotCode))
		} else {
			var idErr error
			idemTok, idErr = s.newID("canvas_")
			if idErr != nil {
				return nil, idErr
			}
		}
		extra := map[string]any{
			"board_id":       boardID,
			"source_node_id": req.SourceNodeID,
			"compare_index":  idx,
		}
		if len(refURLs) > 0 {
			extra["reference_urls"] = refURLs
		}
		dReq := TaskDispatchRequest{
			IdempotencyKey:      idemTok,
			WorkspaceID:         board.WorkspaceID,
			SlotCode:            target.SlotCode,
			CapabilityID:        target.CapabilityID,
			Prompt:              req.Prompt,
			AspectRatio:         req.AspectRatio,
			Resolution:          req.Resolution,
			ReferenceImageCount: refCount,
			Extra:               extra,
		}
		if validator, ok := s.dispatcher.(TaskValidator); ok {
			if normRes, err := validator.ValidateTask(ctx, actor, dReq); err != nil {
				return nil, err
			} else if normRes != "" {
				dReq.Resolution = normRes
			}
		}
		prepared = append(prepared, dReq)
	}

	// Phase 2: Dispatch & persist with compensating rollback if any step fails.
	out := &canvas.MultiModelGenerateResult{}
	now := s.now()
	rollback := func() {
		for _, nid := range out.Nodes {
			_ = s.store.DeleteNode(ctx, boardID, nid.ID)
		}
		if canceller, ok := s.dispatcher.(TaskCanceller); ok {
			for _, tid := range out.TaskIDs {
				_ = canceller.CancelTask(ctx, actor, tid)
			}
		}
	}

	for idx, dReq := range prepared {
		target := req.Targets[idx]
		taskID, err := s.dispatcher.DispatchTask(ctx, actor, dReq)
		if err != nil {
			rollback()
			return nil, err
		}
		out.TaskIDs = append(out.TaskIDs, taskID)

		nodeID, err := s.newID("cnd_")
		if err != nil {
			rollback()
			return nil, err
		}
		label := strings.TrimSpace(target.Label)
		if label == "" {
			label = target.SlotCode
		}
		nodeData := map[string]any{
			"task_id":            taskID,
			"slot_code":          target.SlotCode,
			"model_label":        label,
			"prompt":             req.Prompt,
			"aspect_ratio":       req.AspectRatio,
			"resolution":         dReq.Resolution,
			"status":             "queued",
			"original_asset_url": "",
			"layers":             []canvas.PosterLayer{},
		}
		if batchKey != "" {
			nodeData["batch_idempotency_key"] = batchKey
		}
		if len(refURLs) > 0 {
			nodeData["reference_urls"] = refURLs
		}

		artNode, err := s.store.CreateNode(ctx, canvas.Node{
			ID:        nodeID,
			BoardID:   boardID,
			NodeType:  canvas.NodeImageArtboard,
			Title:     fmt.Sprintf("%s #%d", label, idx+1),
			PosX:      baseX + float64(idx*360),
			PosY:      baseY,
			Width:     320,
			Height:    300,
			Data:      nodeData,
			CreatedAt: now,
			UpdatedAt: now,
		})
		if err != nil {
			rollback()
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

// SubmitInpaintOrCutout dispatches non-destructive mask inpainting, cutout, upscale, outpaint, or object erase
// for an ImageArtboard node and creates a derived ImageArtboard node linked from the source node.
func (s *Service) SubmitInpaintOrCutout(ctx context.Context, actor iam.SubjectContext, boardID, nodeID string, req InpaintRequest) (*InpaintResult, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	switch mode {
	case "inpaint", "cutout", "upscale", "outpaint", "erase":
	default:
		return nil, canvas.ErrInvalidInput("mode", "仅支持 inpaint、cutout、upscale、outpaint 或 erase")
	}
	board, err := s.checkBoardAccess(ctx, actor, boardID)
	if err != nil {
		return nil, err
	}
	srcNode, err := s.store.GetNode(ctx, boardID, nodeID)
	if err != nil {
		return nil, err
	}
	srcURL := firstNonEmptyString(srcNode.Data, "asset_url", "image_url", "original_asset_url")
	if srcURL == "" {
		return nil, canvas.ErrInvalidInput("source_image", "源画板节点暂无可用图像产物，请等待生成完成或先拖入底图")
	}
	if s.dispatcher == nil {
		return nil, canvas.NewError(503, "provider_not_ready", "任务调度网关未就绪")
	}
	slot := strings.TrimSpace(req.SlotCode)
	expectedSlot := "canvas.image_inpaint"
	if mode == "cutout" {
		expectedSlot = "canvas.image_cutout"
	} else if mode == "upscale" || mode == "outpaint" {
		expectedSlot = "canvas.image_gen"
	}
	if slot != "" && slot != expectedSlot && !(mode == "upscale" || mode == "outpaint" || mode == "erase") {
		return nil, canvas.ErrInvalidInput("slot_code", "请选择与当前图像操作匹配的业务槽位")
	}
	if slot == "" {
		slot = expectedSlot
	}
	prompt := strings.TrimSpace(req.Prompt)
	switch mode {
	case "cutout":
		if prompt == "" {
			prompt = "Remove the background and preserve the main subject with a transparent background."
		}
	case "upscale":
		if prompt == "" {
			prompt = "Upscale this image to 2x higher resolution, sharply enhance fine details and textures while keeping composition, colors, and subject identity completely faithful."
		}
	case "outpaint":
		if prompt == "" {
			prompt = "Seamlessly outpaint and expand the canvas scene beyond its original borders, matching lighting, perspective, and artistic style naturally."
		}
	case "erase":
		if prompt == "" {
			prompt = "Remove the masked object seamlessly and reconstruct the natural background texture and lighting."
		}
	case "inpaint":
		if prompt == "" {
			return nil, canvas.ErrInvalidInput("prompt", "局部重绘必须输入替换内容提示词")
		}
	}
	if (mode == "inpaint" || mode == "erase") && !strings.HasPrefix(req.MaskData, "data:image/png;base64,") {
		return nil, canvas.ErrInvalidInput("mask_data", "请在原图上涂抹需要处理的区域")
	}
	targetRes := "1K"
	if mode == "upscale" {
		targetRes = "2K"
	}
	idem, err := s.newID("inp_")
	if err != nil {
		return nil, err
	}
	taskID, err := s.dispatcher.DispatchTask(ctx, actor, TaskDispatchRequest{
		IdempotencyKey:      idem,
		WorkspaceID:         board.WorkspaceID,
		SlotCode:            slot,
		Prompt:              prompt,
		AspectRatio:         firstNonEmptyString(srcNode.Data, "aspect_ratio"),
		Resolution:          targetRes,
		ReferenceImageCount: 1,
		RequiresInpaintMask: mode == "inpaint" || mode == "erase",
		Extra: map[string]any{
			"board_id":            boardID,
			"node_id":             nodeID,
			"mode":                mode,
			"mask_data":           req.MaskData,
			"source_image_url":    srcURL,
			"source_aspect_ratio": firstNonEmptyString(srcNode.Data, "aspect_ratio"),
			"reference_urls":      []string{srcURL},
		},
	})
	if err != nil {
		return nil, err
	}

	now := s.now()
	derivedID, idErr := s.newID("cnd_")
	if idErr != nil {
		return &InpaintResult{TaskID: taskID, SlotCode: slot}, nil
	}
	titlePrefix := map[string]string{
		"cutout":   "去背景结果",
		"inpaint":  "局部重绘结果",
		"upscale":  "超分 2x 结果",
		"outpaint": "智能扩图结果",
		"erase":    "智能消除结果",
	}[mode]
	derivedNode, nodeErr := s.store.CreateNode(ctx, canvas.Node{
		ID:       derivedID,
		BoardID:  boardID,
		NodeType: canvas.NodeImageArtboard,
		Title:    fmt.Sprintf("%s · %s", titlePrefix, srcNode.Title),
		PosX:     srcNode.PosX + srcNode.Width + 80,
		PosY:     srcNode.PosY + 40,
		Width:    320,
		Height:   300,
		Data: map[string]any{
			"task_id":            taskID,
			"slot_code":          slot,
			"mode":               mode,
			"prompt":             prompt,
			"source_node_id":     nodeID,
			"source_image_url":   srcURL,
			"status":             "queued",
			"original_asset_url": "",
		},
		CreatedAt: now,
		UpdatedAt: now,
	})
	if nodeErr != nil {
		return &InpaintResult{TaskID: taskID, SlotCode: slot}, nil
	}
	var derivedEdge *canvas.Edge
	if edgeID, eErr := s.newID("ced_"); eErr == nil {
		if edge, ceErr := s.store.CreateEdge(ctx, canvas.Edge{
			ID:           edgeID,
			BoardID:      boardID,
			SourceNodeID: nodeID,
			TargetNodeID: derivedNode.ID,
			EdgeKind:     canvas.EdgeGeneratedFrom,
			Label:        titlePrefix,
			CreatedAt:    now,
		}); ceErr == nil {
			derivedEdge = edge
		}
	}
	return &InpaintResult{
		TaskID:   taskID,
		SlotCode: slot,
		Node:     derivedNode,
		Edge:     derivedEdge,
	}, nil
}

// RunComfyNode executes a comfy_app node with its saved/provided workflow_json and incoming comfy_input edges.
func (s *Service) RunComfyNode(ctx context.Context, actor iam.SubjectContext, boardID, nodeID string, req RunComfyNodeRequest) (*InpaintResult, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	board, err := s.checkBoardAccess(ctx, actor, boardID)
	if err != nil {
		return nil, err
	}
	srcNode, err := s.store.GetNode(ctx, boardID, nodeID)
	if err != nil {
		return nil, err
	}
	if srcNode.NodeType != canvas.NodeComfyApp {
		return nil, canvas.ErrInvalidInput("node_type", "仅 ComfyUI 应用节点支持执行工作流")
	}
	if s.dispatcher == nil {
		return nil, canvas.NewError(503, "provider_not_ready", "任务调度网关未就绪")
	}
	wf := req.WorkflowJSON
	if len(wf) == 0 && srcNode.Data != nil {
		if saved, ok := srcNode.Data["workflow_json"].(map[string]any); ok {
			wf = saved
		}
	}
	if len(wf) == 0 {
		return nil, canvas.ErrInvalidInput("workflow_json", "请先在该 ComfyUI 节点中配置有效的 API 工作流 JSON")
	}
	// Persist latest workflow/prompt parameters on the node.
	if srcNode.Data == nil {
		srcNode.Data = map[string]any{}
	}
	if len(req.WorkflowJSON) > 0 {
		srcNode.Data["workflow_json"] = req.WorkflowJSON
	}
	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" {
		prompt = firstNonEmptyString(srcNode.Data, "prompt")
	}
	if prompt != "" {
		srcNode.Data["prompt"] = prompt
	}
	srcNode.UpdatedAt = s.now()
	_, _ = s.store.UpdateNode(ctx, *srcNode)

	var refURLs []string
	if snap, sErr := s.store.GetBoardSnapshot(ctx, boardID); sErr == nil && snap != nil {
		nodeByID := map[string]canvas.Node{}
		for _, n := range snap.Nodes {
			nodeByID[n.ID] = n
		}
		for _, e := range snap.Edges {
			if e.TargetNodeID == nodeID && isReferenceEdgeKind(e.EdgeKind) {
				if rn, ok := nodeByID[e.SourceNodeID]; ok {
					if u := firstNonEmptyString(rn.Data, "asset_url", "image_url", "original_asset_url"); u != "" {
						refURLs = append(refURLs, u)
					}
				}
			}
		}
	}

	idem, err := s.newID("comfy_")
	if err != nil {
		return nil, err
	}
	extra := map[string]any{
		"board_id":      boardID,
		"node_id":       nodeID,
		"workflow_json": wf,
	}
	if req.NegativePrompt != "" {
		extra["negative_prompt"] = req.NegativePrompt
	}
	if req.Seed != nil {
		extra["seed"] = *req.Seed
	}
	if len(req.NodeOverrides) > 0 {
		extra["node_overrides"] = req.NodeOverrides
	}
	if len(refURLs) > 0 {
		extra["reference_urls"] = refURLs
	}

	taskID, err := s.dispatcher.DispatchTask(ctx, actor, TaskDispatchRequest{
		IdempotencyKey:      idem,
		WorkspaceID:         board.WorkspaceID,
		SlotCode:            "canvas.comfy_workflow",
		Prompt:              prompt,
		ReferenceImageCount: len(refURLs),
		Extra:               extra,
	})
	if err != nil {
		return nil, err
	}
	now := s.now()
	derivedID, _ := s.newID("cnd_")
	derivedNode, nodeErr := s.store.CreateNode(ctx, canvas.Node{
		ID:       derivedID,
		BoardID:  boardID,
		NodeType: canvas.NodeImageArtboard,
		Title:    "ComfyUI 输出 · " + srcNode.Title,
		PosX:     srcNode.PosX + srcNode.Width + 90,
		PosY:     srcNode.PosY,
		Width:    320,
		Height:   300,
		Data: map[string]any{
			"task_id":        taskID,
			"slot_code":      "canvas.comfy_workflow",
			"mode":           "comfyui",
			"prompt":         prompt,
			"source_node_id": nodeID,
			"status":         "queued",
		},
		CreatedAt: now,
		UpdatedAt: now,
	})
	if nodeErr != nil {
		return &InpaintResult{TaskID: taskID, SlotCode: "canvas.comfy_workflow"}, nil
	}
	var derivedEdge *canvas.Edge
	if edgeID, eErr := s.newID("ced_"); eErr == nil {
		if edge, ceErr := s.store.CreateEdge(ctx, canvas.Edge{
			ID:           edgeID,
			BoardID:      boardID,
			SourceNodeID: nodeID,
			TargetNodeID: derivedNode.ID,
			EdgeKind:     canvas.EdgeGeneratedFrom,
			Label:        "ComfyUI",
			CreatedAt:    now,
		}); ceErr == nil {
			derivedEdge = edge
		}
	}
	return &InpaintResult{
		TaskID:   taskID,
		SlotCode: "canvas.comfy_workflow",
		Node:     derivedNode,
		Edge:     derivedEdge,
	}, nil
}

func (s *Service) ExportBoardPackage(ctx context.Context, actor iam.SubjectContext, boardID string) (*canvas.LayeredExportPackage, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	if _, err := s.checkBoardAccess(ctx, actor, boardID); err != nil {
		return nil, err
	}
	snap, err := s.GetBoardSnapshot(ctx, actor, boardID)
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

// ExportBoardZip builds a real layered design package (.zip) containing manifest.json,
// persisted image assets under assets/, and editable layered SVG files for poster_composer nodes.
func (s *Service) ExportBoardZip(ctx context.Context, actor iam.SubjectContext, boardID string) (string, []byte, error) {
	pkg, err := s.ExportBoardPackage(ctx, actor, boardID)
	if err != nil {
		return "", nil, err
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	writeEntry := func(name string, data []byte) error {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}

	assetPaths := map[string]string{}
	if s.blobReader != nil {
		const prefix = "/api/v1/media/"
		for _, node := range pkg.Nodes {
			rawURL := firstNonEmptyString(node.Data, "asset_url", "image_url", "original_asset_url")
			if rawURL == "" {
				continue
			}
			idx := strings.Index(rawURL, prefix)
			if idx < 0 {
				continue
			}
			key := path.Clean(strings.TrimLeft(rawURL[idx+len(prefix):], "/"))
			if !strings.HasPrefix(key, "assets/") && !strings.HasPrefix(key, "outputs/") {
				continue
			}
			rc, gErr := s.blobReader.GetStream(ctx, key)
			if gErr != nil {
				continue
			}
			data, rdErr := io.ReadAll(io.LimitReader(rc, 64<<20))
			_ = rc.Close()
			if rdErr != nil || len(data) == 0 {
				continue
			}
			ext := path.Ext(key)
			if ext == "" {
				ext = ".png"
			}
			rel := path.Join("assets", node.ID+ext)
			if err := writeEntry(rel, data); err == nil {
				assetPaths[node.ID] = rel
			}
		}
	}

	// Emit editable layered SVG for each poster_composer node.
	for _, node := range pkg.Nodes {
		if node.NodeType != canvas.NodePosterComposer {
			continue
		}
		svgBytes := buildPosterSVG(node, assetPaths[node.ID])
		_ = writeEntry(path.Join("posters", node.ID+".svg"), svgBytes)
	}

	manifest := map[string]any{
		"format_version": "studio-canvas-zip/v2",
		"board":          pkg.Board,
		"nodes":          pkg.Nodes,
		"edges":          pkg.Edges,
		"assets":         assetPaths,
		"exported_at":    pkg.ExportedAt,
	}
	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return "", nil, err
	}
	if err := writeEntry("manifest.json", manifestBytes); err != nil {
		return "", nil, err
	}
	if err := zw.Close(); err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("canvas-layered-%s.zip", pkg.Board.ID), buf.Bytes(), nil
}

func buildPosterSVG(node canvas.Node, baseRelPath string) []byte {
	w := int(node.Width)
	if w < 100 {
		w = 1080
	}
	h := int(node.Height)
	if h < 100 {
		h = 1440
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<?xml version="1.0" encoding="UTF-8"?>`+"\n")
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d">`+"\n", w, h, w, h)
	fmt.Fprintf(&b, `  <title>%s</title>`+"\n", html.EscapeString(node.Title))
	if baseRelPath != "" {
		fmt.Fprintf(&b, `  <image id="base_background" href="../%s" x="0" y="0" width="%d" height="%d" preserveAspectRatio="xMidYMid slice" />`+"\n", html.EscapeString(baseRelPath), w, h)
	} else {
		fmt.Fprintf(&b, `  <rect id="base_background" x="0" y="0" width="%d" height="%d" fill="#111827" />`+"\n", w, h)
	}
	if rawLayers, ok := node.Data["layers"]; ok {
		raw, _ := json.Marshal(rawLayers)
		var layers []canvas.PosterLayer
		if json.Unmarshal(raw, &layers) == nil {
			sort.SliceStable(layers, func(i, j int) bool { return layers[i].ZIndex < layers[j].ZIndex })
			for _, layer := range layers {
				switch layer.Kind {
				case "shape":
					fill := layer.Color
					if fill == "" {
						fill = "rgba(255,255,255,0.18)"
					}
					fmt.Fprintf(&b, `  <rect id="%s" x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s" />`+"\n",
						html.EscapeString(layer.ID), layer.X, layer.Y, max(1.0, layer.Width), max(1.0, layer.Height), html.EscapeString(fill))
				case "logo":
					if layer.AssetURL != "" {
						fmt.Fprintf(&b, `  <image id="%s" href="%s" x="%.1f" y="%.1f" width="%.1f" height="%.1f" />`+"\n",
							html.EscapeString(layer.ID), html.EscapeString(layer.AssetURL), layer.X, layer.Y, max(16.0, layer.Width), max(16.0, layer.Height))
					}
				default:
					color := layer.Color
					if color == "" {
						color = "#ffffff"
					}
					fs := layer.FontSize
					if fs <= 0 {
						fs = 32
					}
					fmt.Fprintf(&b, `  <text id="%s" x="%.1f" y="%.1f" font-family="Noto Sans CJK SC, sans-serif" font-size="%d" fill="%s">%s</text>`+"\n",
						html.EscapeString(layer.ID), layer.X, layer.Y+float64(fs), fs, html.EscapeString(color), html.EscapeString(layer.Text))
				}
			}
		}
	}
	b.WriteString("</svg>\n")
	return []byte(b.String())
}
