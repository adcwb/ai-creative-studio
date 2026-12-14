package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/canvas"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// CanvasRepo implements canvasapp.Store over PostgreSQL using pgxpool.
type CanvasRepo struct {
	pool *pgxpool.Pool
}

func NewCanvasRepo(pool *pgxpool.Pool) *CanvasRepo {
	return &CanvasRepo{pool: pool}
}

func (r *CanvasRepo) ListBoards(ctx context.Context, workspaceID string) ([]canvas.Board, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, workspace_id, owner_user_id, dept_id, group_id, title, viewport_json, created_at, updated_at
FROM canvas_boards WHERE workspace_id = $1 ORDER BY updated_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []canvas.Board
	for rows.Next() {
		b, err := scanCanvasBoard(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *b)
	}
	return out, rows.Err()
}

func scanCanvasBoard(row pgx.Row) (*canvas.Board, error) {
	var b canvas.Board
	var vpRaw []byte
	if err := row.Scan(&b.ID, &b.WorkspaceID, &b.OwnerUserID, &b.DeptID, &b.GroupID, &b.Title, &vpRaw, &b.CreatedAt, &b.UpdatedAt); err != nil {
		return nil, err
	}
	b.Viewport = canvas.Viewport{Zoom: 1}
	if len(vpRaw) > 0 {
		_ = json.Unmarshal(vpRaw, &b.Viewport)
	}
	return &b, nil
}

func (r *CanvasRepo) GetBoard(ctx context.Context, boardID string) (*canvas.Board, error) {
	row := r.pool.QueryRow(ctx, `
SELECT id, workspace_id, owner_user_id, dept_id, group_id, title, viewport_json, created_at, updated_at
FROM canvas_boards WHERE id = $1`, boardID)
	b, err := scanCanvasBoard(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, canvas.ErrNotFound("画板不存在")
	}
	return b, err
}

func (r *CanvasRepo) CreateBoard(ctx context.Context, board canvas.Board) (*canvas.Board, error) {
	vpRaw, _ := json.Marshal(board.Viewport)
	_, err := r.pool.Exec(ctx, `
INSERT INTO canvas_boards (id, workspace_id, owner_user_id, dept_id, group_id, title, viewport_json, created_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7::jsonb,$8,$9)`,
		board.ID, board.WorkspaceID, board.OwnerUserID, board.DeptID, board.GroupID, board.Title, string(vpRaw), board.CreatedAt, board.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return r.GetBoard(ctx, board.ID)
}

func (r *CanvasRepo) GetBoardSnapshot(ctx context.Context, boardID string) (*canvas.BoardSnapshot, error) {
	b, err := r.GetBoard(ctx, boardID)
	if err != nil {
		return nil, err
	}
	nRows, err := r.pool.Query(ctx, `
SELECT id, board_id, node_type, title, pos_x, pos_y, width, height, data_json, locked, created_at, updated_at
FROM canvas_nodes WHERE board_id = $1 ORDER BY created_at ASC`, boardID)
	if err != nil {
		return nil, err
	}
	defer nRows.Close()
	nodes := []canvas.Node{}
	for nRows.Next() {
		n, err := scanCanvasNode(nRows)
		if err != nil {
			return nil, err
		}
		nodes = append(nodes, *n)
	}
	if err := nRows.Err(); err != nil {
		return nil, err
	}

	eRows, err := r.pool.Query(ctx, `
SELECT id, board_id, source_node_id, target_node_id, edge_kind, label, created_at
FROM canvas_edges WHERE board_id = $1 ORDER BY created_at ASC`, boardID)
	if err != nil {
		return nil, err
	}
	defer eRows.Close()
	edges := []canvas.Edge{}
	for eRows.Next() {
		var e canvas.Edge
		var kind string
		if err := eRows.Scan(&e.ID, &e.BoardID, &e.SourceNodeID, &e.TargetNodeID, &kind, &e.Label, &e.CreatedAt); err != nil {
			return nil, err
		}
		e.EdgeKind = canvas.EdgeKind(kind)
		edges = append(edges, e)
	}
	return &canvas.BoardSnapshot{Board: *b, Nodes: nodes, Edges: edges}, eRows.Err()
}

func scanCanvasNode(row pgx.Row) (*canvas.Node, error) {
	var n canvas.Node
	var nt string
	var dataRaw []byte
	if err := row.Scan(&n.ID, &n.BoardID, &nt, &n.Title, &n.PosX, &n.PosY, &n.Width, &n.Height, &dataRaw, &n.Locked, &n.CreatedAt, &n.UpdatedAt); err != nil {
		return nil, err
	}
	n.NodeType = canvas.NodeType(nt)
	n.Data = map[string]any{}
	if len(dataRaw) > 0 {
		_ = json.Unmarshal(dataRaw, &n.Data)
	}
	return &n, nil
}

func (r *CanvasRepo) CreateNode(ctx context.Context, node canvas.Node) (*canvas.Node, error) {
	dataRaw, _ := json.Marshal(node.Data)
	_, err := r.pool.Exec(ctx, `
INSERT INTO canvas_nodes (id, board_id, node_type, title, pos_x, pos_y, width, height, data_json, locked, created_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9::jsonb,$10,$11,$12)`,
		node.ID, node.BoardID, string(node.NodeType), node.Title, node.PosX, node.PosY, node.Width, node.Height, string(dataRaw), node.Locked, node.CreatedAt, node.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return r.GetNode(ctx, node.BoardID, node.ID)
}

func (r *CanvasRepo) GetNode(ctx context.Context, boardID, nodeID string) (*canvas.Node, error) {
	row := r.pool.QueryRow(ctx, `
SELECT id, board_id, node_type, title, pos_x, pos_y, width, height, data_json, locked, created_at, updated_at
FROM canvas_nodes WHERE board_id = $1 AND id = $2`, boardID, nodeID)
	n, err := scanCanvasNode(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, canvas.ErrNotFound("画布节点不存在")
	}
	return n, err
}

func (r *CanvasRepo) UpdateNode(ctx context.Context, node canvas.Node) (*canvas.Node, error) {
	dataRaw, _ := json.Marshal(node.Data)
	tag, err := r.pool.Exec(ctx, `
UPDATE canvas_nodes
SET title=$1, pos_x=$2, pos_y=$3, width=$4, height=$5, data_json=$6::jsonb, locked=$7, updated_at=$8
WHERE board_id=$9 AND id=$10`,
		node.Title, node.PosX, node.PosY, node.Width, node.Height, string(dataRaw), node.Locked, node.UpdatedAt, node.BoardID, node.ID,
	)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, canvas.ErrNotFound("画布节点不存在")
	}
	return r.GetNode(ctx, node.BoardID, node.ID)
}

func (r *CanvasRepo) DeleteNode(ctx context.Context, boardID, nodeID string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM canvas_nodes WHERE board_id=$1 AND id=$2`, boardID, nodeID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return canvas.ErrNotFound("画布节点不存在")
	}
	return nil
}

func (r *CanvasRepo) CreateEdge(ctx context.Context, edge canvas.Edge) (*canvas.Edge, error) {
	_, err := r.pool.Exec(ctx, `
INSERT INTO canvas_edges (id, board_id, source_node_id, target_node_id, edge_kind, label, created_at)
VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		edge.ID, edge.BoardID, edge.SourceNodeID, edge.TargetNodeID, string(edge.EdgeKind), edge.Label, edge.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &edge, nil
}

func (r *CanvasRepo) DeleteEdge(ctx context.Context, boardID, edgeID string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM canvas_edges WHERE board_id=$1 AND id=$2`, boardID, edgeID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return canvas.ErrNotFound("画布连线不存在")
	}
	return nil
}

func (r *CanvasRepo) UpdateBoardTitle(ctx context.Context, boardID, title string, updatedAt time.Time) (*canvas.Board, error) {
	tag, err := r.pool.Exec(ctx, `UPDATE canvas_boards SET title=$2, updated_at=$3 WHERE id=$1`, boardID, title, updatedAt)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, canvas.ErrNotFound("画板不存在")
	}
	return r.GetBoard(ctx, boardID)
}

func (r *CanvasRepo) DeleteBoard(ctx context.Context, boardID string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `DELETE FROM canvas_edges WHERE board_id=$1`, boardID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM canvas_nodes WHERE board_id=$1`, boardID); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `DELETE FROM canvas_boards WHERE id=$1`, boardID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return canvas.ErrNotFound("画板不存在")
	}
	return tx.Commit(ctx)
}
