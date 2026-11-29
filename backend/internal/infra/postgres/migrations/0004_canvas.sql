-- 0004_canvas.sql: Infinite design canvas boards, spatial nodes, reference edges, and non-destructive poster layers.

CREATE TABLE IF NOT EXISTS canvas_boards (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    owner_user_id TEXT NOT NULL,
    dept_id TEXT NOT NULL,
    group_id TEXT NULL,
    title TEXT NOT NULL,
    viewport_json JSONB NOT NULL DEFAULT '{"x":0,"y":0,"zoom":1}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_canvas_boards_workspace_updated
    ON canvas_boards (workspace_id, updated_at DESC);

CREATE TABLE IF NOT EXISTS canvas_nodes (
    id TEXT PRIMARY KEY,
    board_id TEXT NOT NULL REFERENCES canvas_boards(id) ON DELETE CASCADE,
    node_type TEXT NOT NULL CHECK (node_type IN (
        'prompt_generator', 'image_artboard', 'poster_composer', 'comfy_app', 'sticky_note'
    )),
    title TEXT NOT NULL DEFAULT '',
    pos_x DOUBLE PRECISION NOT NULL DEFAULT 0,
    pos_y DOUBLE PRECISION NOT NULL DEFAULT 0,
    width DOUBLE PRECISION NOT NULL DEFAULT 320,
    height DOUBLE PRECISION NOT NULL DEFAULT 240,
    data_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    locked BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_canvas_nodes_board
    ON canvas_nodes (board_id, created_at ASC);

CREATE TABLE IF NOT EXISTS canvas_edges (
    id TEXT PRIMARY KEY,
    board_id TEXT NOT NULL REFERENCES canvas_boards(id) ON DELETE CASCADE,
    source_node_id TEXT NOT NULL REFERENCES canvas_nodes(id) ON DELETE CASCADE,
    target_node_id TEXT NOT NULL REFERENCES canvas_nodes(id) ON DELETE CASCADE,
    edge_kind TEXT NOT NULL DEFAULT 'reference' CHECK (edge_kind IN (
        'character_ref', 'style_ref', 'composition_ref', 'generated_from', 'comfy_input', 'reference'
    )),
    label TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_canvas_edges_board
    ON canvas_edges (board_id, created_at ASC);
