package canvasapp

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"testing"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/canvas"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

type seqID struct {
	mu sync.Mutex
	n  int
}

func (g *seqID) NewToken() (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.n++
	return fmt.Sprintf("%016d", g.n), nil
}

type fakeCanvasStore struct {
	mu     sync.Mutex
	boards map[string]canvas.Board
	nodes  map[string]canvas.Node
	edges  map[string]canvas.Edge
}

func newFakeCanvasStore() *fakeCanvasStore {
	return &fakeCanvasStore{
		boards: map[string]canvas.Board{},
		nodes:  map[string]canvas.Node{},
		edges:  map[string]canvas.Edge{},
	}
}

func (f *fakeCanvasStore) ListBoards(_ context.Context, wsID string) ([]canvas.Board, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []canvas.Board
	for _, b := range f.boards {
		if b.WorkspaceID == wsID {
			out = append(out, b)
		}
	}
	return out, nil
}
func (f *fakeCanvasStore) GetBoard(_ context.Context, id string) (*canvas.Board, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, ok := f.boards[id]
	if !ok {
		return nil, canvas.ErrNotFound("not found")
	}
	return &b, nil
}
func (f *fakeCanvasStore) CreateBoard(_ context.Context, b canvas.Board) (*canvas.Board, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.boards[b.ID] = b
	return &b, nil
}
func (f *fakeCanvasStore) GetBoardSnapshot(_ context.Context, id string) (*canvas.BoardSnapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, ok := f.boards[id]
	if !ok {
		return nil, canvas.ErrNotFound("not found")
	}
	snap := &canvas.BoardSnapshot{Board: b}
	for _, n := range f.nodes {
		if n.BoardID == id {
			snap.Nodes = append(snap.Nodes, n)
		}
	}
	for _, e := range f.edges {
		if e.BoardID == id {
			snap.Edges = append(snap.Edges, e)
		}
	}
	sort.Slice(snap.Nodes, func(i, j int) bool { return snap.Nodes[i].ID < snap.Nodes[j].ID })
	sort.Slice(snap.Edges, func(i, j int) bool { return snap.Edges[i].ID < snap.Edges[j].ID })
	return snap, nil
}
func (f *fakeCanvasStore) CreateNode(_ context.Context, n canvas.Node) (*canvas.Node, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nodes[n.ID] = n
	return &n, nil
}
func (f *fakeCanvasStore) GetNode(_ context.Context, boardID, nodeID string) (*canvas.Node, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n, ok := f.nodes[nodeID]
	if !ok || n.BoardID != boardID {
		return nil, canvas.ErrNotFound("node not found")
	}
	return &n, nil
}
func (f *fakeCanvasStore) UpdateNode(_ context.Context, n canvas.Node) (*canvas.Node, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nodes[n.ID] = n
	return &n, nil
}
func (f *fakeCanvasStore) DeleteNode(_ context.Context, _, nodeID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.nodes, nodeID)
	for eid, edge := range f.edges {
		if edge.SourceNodeID == nodeID || edge.TargetNodeID == nodeID {
			delete(f.edges, eid)
		}
	}
	return nil
}
func (f *fakeCanvasStore) CreateEdge(_ context.Context, e canvas.Edge) (*canvas.Edge, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.edges[e.ID] = e
	return &e, nil
}
func (f *fakeCanvasStore) DeleteEdge(_ context.Context, _, edgeID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.edges, edgeID)
	return nil
}

type fakeDispatcher struct {
	calls []TaskDispatchRequest
}

func (d *fakeDispatcher) DispatchTask(_ context.Context, _ iam.SubjectContext, req TaskDispatchRequest) (string, error) {
	d.calls = append(d.calls, req)
	return fmt.Sprintf("tsk_%d", len(d.calls)), nil
}

func TestCanvasService_MultiModelCompareAndPosterLayers(t *testing.T) {
	ctx := context.Background()
	disp := &fakeDispatcher{}
	svc := NewService(newFakeCanvasStore(), disp, &seqID{})
	designer := iam.SubjectContext{
		UserID: "usr_des",
		Access: iam.EffectiveAccess{PermissionSet: map[string]bool{PermissionWorkspaceWrite: true}},
	}

	board, err := svc.CreateBoard(ctx, designer, CreateBoardInput{WorkspaceID: "ws_1", Title: "双十一主视觉画板"})
	if err != nil {
		t.Fatalf("CreateBoard failed: %v", err)
	}
	srcNode, err := svc.CreateNode(ctx, designer, board.ID, CreateNodeInput{
		NodeType: canvas.NodePromptGenerator,
		Title:    "Prompt Seed",
	})
	if err != nil {
		t.Fatal(err)
	}

	res, err := svc.GenerateMultiModel(ctx, designer, board.ID, canvas.MultiModelGenerateRequest{
		SourceNodeID: srcNode.ID,
		Prompt:       "minimal studio product shot",
		AspectRatio:  "16:9",
		Targets: []canvas.ModelTarget{
			{SlotCode: "canvas.image_fast", Label: "Flux Fast"},
			{SlotCode: "canvas.image_hq", Label: "Seedream HQ"},
		},
	})
	if err != nil {
		t.Fatalf("GenerateMultiModel failed: %v", err)
	}
	if len(res.TaskIDs) != 2 || len(res.Nodes) != 2 || len(res.Edges) != 2 {
		t.Fatalf("expected 2 parallel tasks, 2 artboards, 2 edges, got %#v", res)
	}

	// Simulate base image arrival then non-destructive poster layer edit
	poster, err := svc.CreateNode(ctx, designer, board.ID, CreateNodeInput{
		NodeType: canvas.NodePosterComposer,
		Title:    "Poster",
		Data:     map[string]any{"original_asset_url": "s3://assets/base.png"},
	})
	if err != nil {
		t.Fatal(err)
	}
	updated, err := svc.UpdatePosterLayers(ctx, designer, board.ID, poster.ID, []canvas.PosterLayer{
		{ID: "l1", Kind: "text", Text: "限时特惠", X: 20, Y: 30, Width: 200, Height: 48, ZIndex: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Data["original_asset_url"] != "s3://assets/base.png" {
		t.Fatalf("original_asset_url overwritten: %#v", updated.Data)
	}

	pkg, err := svc.ExportBoardPackage(ctx, designer, board.ID)
	if err != nil || len(pkg.Nodes) != 4 {
		t.Fatalf("expected 4 nodes in export package, got %v err=%v", len(pkg.Nodes), err)
	}
}

type validatingDispatcher struct {
	mu          sync.Mutex
	calls       []TaskDispatchRequest
	cancelled   []string
	failSlot    string
	failOnBatch string
	batchCount  int
	dispatchErr error
}

func (d *validatingDispatcher) ValidateTask(_ context.Context, _ iam.SubjectContext, req TaskDispatchRequest) (string, error) {
	if req.SlotCode == d.failSlot {
		return "", canvas.ErrInvalidInput("resolution", "incompatible model slot")
	}
	if req.Resolution == "1k" {
		return "1K", nil
	}
	return req.Resolution, nil
}

func (d *validatingDispatcher) DispatchTask(_ context.Context, _ iam.SubjectContext, req TaskDispatchRequest) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.dispatchErr != nil && d.failOnBatch != "" {
		d.batchCount++
		if d.batchCount > 1 {
			return "", d.dispatchErr
		}
	}
	d.calls = append(d.calls, req)
	return fmt.Sprintf("tsk_v_%d", len(d.calls)), nil
}

func (d *validatingDispatcher) CancelTask(_ context.Context, _ iam.SubjectContext, taskID string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.cancelled = append(d.cancelled, taskID)
	return nil
}

type fakeTaskReader struct {
	statuses map[string]TaskStatusSnapshot
}

func (r *fakeTaskReader) GetTaskStatus(_ context.Context, _ iam.SubjectContext, _, taskID string) (*TaskStatusSnapshot, error) {
	st, ok := r.statuses[taskID]
	if !ok {
		return nil, nil
	}
	return &st, nil
}

func TestCanvasService_PreValidationIdempotencyRollbackAndReconciliation(t *testing.T) {
	ctx := context.Background()
	store := newFakeCanvasStore()
	disp := &validatingDispatcher{failSlot: "canvas.bad_slot"}
	svc := NewService(store, disp, &seqID{})
	reader := &fakeTaskReader{statuses: map[string]TaskStatusSnapshot{}}
	svc.SetTaskStatusReader(reader)

	designer := iam.SubjectContext{
		UserID: "usr_des",
		Access: iam.EffectiveAccess{PermissionSet: map[string]bool{PermissionWorkspaceWrite: true, PermissionWorkspaceRead: true}},
	}
	board, err := svc.CreateBoard(ctx, designer, CreateBoardInput{WorkspaceID: "ws_1", Title: "校验测试画板"})
	if err != nil {
		t.Fatal(err)
	}

	// 1. Pre-validation fails on second target -> 0 tasks dispatched, 0 nodes created
	_, err = svc.GenerateMultiModel(ctx, designer, board.ID, canvas.MultiModelGenerateRequest{
		IdempotencyKey: "batch_fail_1",
		Prompt:         "studio shot",
		Resolution:     "1k",
		Targets: []canvas.ModelTarget{
			{SlotCode: "canvas.image_fast"},
			{SlotCode: "canvas.bad_slot"},
		},
	})
	if err == nil {
		t.Fatal("expected pre-validation error")
	}
	if len(disp.calls) != 0 || len(store.nodes) != 0 {
		t.Fatalf("expected zero tasks/nodes after failed pre-validation, got tasks=%d nodes=%d", len(disp.calls), len(store.nodes))
	}

	// 2. Valid batch with idempotency key -> retries reuse same nodes & tasks
	disp.failSlot = ""
	res1, err := svc.GenerateMultiModel(ctx, designer, board.ID, canvas.MultiModelGenerateRequest{
		IdempotencyKey: "batch_ok_1",
		Prompt:         "studio shot",
		Resolution:     "1k",
		Targets: []canvas.ModelTarget{
			{SlotCode: "canvas.image_fast", Label: "Fast"},
			{SlotCode: "canvas.image_hq", Label: "HQ"},
		},
	})
	if err != nil || len(res1.Nodes) != 2 {
		t.Fatalf("expected 2 generated nodes, got %+v err=%v", res1, err)
	}
	if res1.Nodes[0].Data["resolution"] != "1K" {
		t.Fatalf("expected canonical resolution 1K, got %v", res1.Nodes[0].Data["resolution"])
	}
	res2, err := svc.GenerateMultiModel(ctx, designer, board.ID, canvas.MultiModelGenerateRequest{
		IdempotencyKey: "batch_ok_1",
		Prompt:         "studio shot",
		Resolution:     "1k",
		Targets: []canvas.ModelTarget{
			{SlotCode: "canvas.image_fast", Label: "Fast"},
			{SlotCode: "canvas.image_hq", Label: "HQ"},
		},
	})
	if err != nil || len(disp.calls) != 2 || res2.Nodes[0].ID != res1.Nodes[0].ID {
		t.Fatalf("expected idempotent retry to reuse nodes without re-dispatching, calls=%d res2=%+v err=%v", len(disp.calls), res2, err)
	}

	// 3. Task status reconciliation updates node and persists on GetBoardSnapshot
	reader.statuses[res1.TaskIDs[0]] = TaskStatusSnapshot{
		TaskID:    res1.TaskIDs[0],
		Status:    "succeeded",
		MediaURL:  "/api/v1/media/outputs/ws_1/tsk_v_1.png",
		ModelCode: "qwen-image-3.0-pro",
		LatencyMS: 950,
	}
	snap, err := svc.GetBoardSnapshot(ctx, designer, board.ID)
	if err != nil {
		t.Fatal(err)
	}
	var reconciled canvas.Node
	for _, n := range snap.Nodes {
		if n.ID == res1.Nodes[0].ID {
			reconciled = n
		}
	}
	if reconciled.Data["status"] != "succeeded" || reconciled.Data["asset_url"] != "/api/v1/media/outputs/ws_1/tsk_v_1.png" {
		t.Fatalf("expected node reconciled with media URL, got %+v", reconciled.Data)
	}

	// 4. Cutout on reconciled node creates derived node + generated_from edge
	cutRes, err := svc.SubmitInpaintOrCutout(ctx, designer, board.ID, reconciled.ID, InpaintRequest{Mode: "cutout"})
	if err != nil || cutRes.Node == nil || cutRes.Edge == nil {
		t.Fatalf("expected derived node and edge on cutout, got %+v err=%v", cutRes, err)
	}

	// 5. DeleteNode removes node and cascades edges
	if err := svc.DeleteNode(ctx, designer, board.ID, reconciled.ID); err != nil {
		t.Fatal(err)
	}
	snapAfterDel, _ := svc.GetBoardSnapshot(ctx, designer, board.ID)
	for _, e := range snapAfterDel.Edges {
		if e.SourceNodeID == reconciled.ID || e.TargetNodeID == reconciled.ID {
			t.Fatalf("expected cascaded edge deletion, found dangling edge %+v", e)
		}
	}

	// 6. Mid-batch dispatch error rolls back earlier nodes and cancels earlier tasks
	disp.failOnBatch = "batch_rollback_1"
	disp.batchCount = 0
	disp.dispatchErr = fmt.Errorf("upstream busy")
	_, err = svc.GenerateMultiModel(ctx, designer, board.ID, canvas.MultiModelGenerateRequest{
		IdempotencyKey: "batch_rollback_1",
		Prompt:         "rollback test",
		Targets: []canvas.ModelTarget{
			{SlotCode: "canvas.image_fast"},
			{SlotCode: "canvas.image_hq"},
		},
	})
	if err == nil || len(disp.cancelled) != 1 {
		t.Fatalf("expected rollback cancellation of first task, cancelled=%v err=%v", disp.cancelled, err)
	}
}
