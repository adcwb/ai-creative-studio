-- 0007_editor.sql: Multi-track timeline editor projects with WebCodecs preview metadata, ducking config, and Jianying draft export state.

CREATE TABLE IF NOT EXISTS editor_projects (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    owner_user_id TEXT NOT NULL,
    dept_id TEXT NOT NULL,
    title TEXT NOT NULL,
    fps INT NOT NULL DEFAULT 25,
    width INT NOT NULL DEFAULT 1920,
    height INT NOT NULL DEFAULT 1080,
    tracks_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    ducking_json JSONB NOT NULL DEFAULT '{"enabled":true,"target_db":-14,"attack_ms":120,"release_ms":280}'::jsonb,
    last_render_task_id TEXT NOT NULL DEFAULT '',
    last_render_url TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_editor_projects_workspace
    ON editor_projects (workspace_id, updated_at DESC);
