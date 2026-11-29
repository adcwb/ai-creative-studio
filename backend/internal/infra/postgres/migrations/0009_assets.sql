-- 0009_assets.sql: Enterprise scoped asset library across 5 visibility levels (SELF..ALL_PUBLIC).

CREATE TABLE IF NOT EXISTS enterprise_assets (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL DEFAULT 'ws_default',
    owner_user_id TEXT NOT NULL,
    dept_id TEXT NOT NULL,
    dept_ancestors_path TEXT NOT NULL DEFAULT '',
    group_id TEXT NULL,
    scope_level INT NOT NULL CHECK (scope_level BETWEEN 1 AND 5),
    kind TEXT NOT NULL CHECK (kind IN ('character', 'scene', 'prop', 'brand', 'audio')),
    name TEXT NOT NULL,
    media_url TEXT NOT NULL DEFAULT '',
    meta_text TEXT NOT NULL DEFAULT '',
    locked_version INT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_enterprise_assets_scope_updated
    ON enterprise_assets (scope_level, updated_at DESC);
