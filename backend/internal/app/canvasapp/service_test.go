package canvasapp

import (
	"context"
	"fmt"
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
