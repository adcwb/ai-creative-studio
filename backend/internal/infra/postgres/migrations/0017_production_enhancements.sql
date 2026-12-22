-- 0017_production_enhancements.sql
-- Server-side persistence for copywriting drafts, creative templates, durable workflow runs, and editable agent profiles.

CREATE TABLE IF NOT EXISTS copywriting_drafts (
    id             TEXT PRIMARY KEY,
    workspace_id   TEXT NOT NULL,
    owner_user_id  TEXT NOT NULL,
    template       TEXT NOT NULL DEFAULT 'short_video',
    topic          TEXT NOT NULL,
    audience       TEXT NOT NULL DEFAULT '',
    target_length  INT  NOT NULL DEFAULT 300,
    reference_text TEXT NOT NULL DEFAULT '',
    output_text    TEXT NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_copywriting_drafts_ws_updated
    ON copywriting_drafts (workspace_id, updated_at DESC);

CREATE TABLE IF NOT EXISTS creative_templates (
    id              TEXT PRIMARY KEY,
    workspace_id    TEXT NOT NULL,
    owner_user_id   TEXT NOT NULL,
    category        TEXT NOT NULL DEFAULT 'image',
    title           TEXT NOT NULL,
    prompt          TEXT NOT NULL,
    aspect_ratio    TEXT NOT NULL DEFAULT '16:9',
    negative_prompt TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_creative_templates_ws_created
    ON creative_templates (workspace_id, created_at DESC);

CREATE TABLE IF NOT EXISTS workflow_runs (
    id            TEXT PRIMARY KEY,
    workspace_id  TEXT NOT NULL,
    owner_user_id TEXT NOT NULL,
    title         TEXT NOT NULL,
    brief         TEXT NOT NULL DEFAULT '',
    aspect_ratio  TEXT NOT NULL DEFAULT '9:16',
    steps_json    JSONB NOT NULL DEFAULT '[]'::jsonb,
    status        TEXT NOT NULL DEFAULT 'queued',
    error_message TEXT NOT NULL DEFAULT '',
    result_json   JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at  TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_workflow_runs_ws_created
    ON workflow_runs (workspace_id, created_at DESC);

CREATE TABLE IF NOT EXISTS agent_profiles (
    id                TEXT PRIMARY KEY,
    slug              TEXT NOT NULL UNIQUE,
    name              TEXT NOT NULL,
    description       TEXT NOT NULL DEFAULT '',
    studio_domain     TEXT NOT NULL DEFAULT 'general',
    slot_code         TEXT NOT NULL DEFAULT 'copilot.planner',
    system_prompt     TEXT NOT NULL DEFAULT '',
    temperature       DOUBLE PRECISION NOT NULL DEFAULT 0.7,
    max_iterations    INT NOT NULL DEFAULT 8,
    bound_skill_slugs TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[],
    bound_mcp_codes   TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[],
    status            TEXT NOT NULL DEFAULT 'active',
    created_by        TEXT NOT NULL DEFAULT '',
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE editor_projects
    ADD COLUMN IF NOT EXISTS subtitle_style_json JSONB;
