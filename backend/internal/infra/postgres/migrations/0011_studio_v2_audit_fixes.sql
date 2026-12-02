-- 0011_studio_v2_audit_fixes.sql: Workspace task index, immutable asset versions, resumable chunk uploads, drama generation runs, and org-path columns.

-- 1. Workspace-scoped task history index (BUG-04)
CREATE INDEX IF NOT EXISTS idx_ai_tasks_user_workspace_created
    ON ai_tasks (user_id, workspace_id, created_at DESC);

-- 2. Immutable asset metadata and version lineage (T-601)
ALTER TABLE enterprise_assets
    ADD COLUMN IF NOT EXISTS storage_key TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS sha256 TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS size_bytes BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS content_type TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS enterprise_asset_versions (
    asset_id TEXT NOT NULL REFERENCES enterprise_assets(id) ON DELETE CASCADE,
    version INT NOT NULL CHECK (version >= 1),
    media_url TEXT NOT NULL,
    storage_key TEXT NOT NULL DEFAULT '',
    sha256 TEXT NOT NULL DEFAULT '',
    size_bytes BIGINT NOT NULL DEFAULT 0,
    content_type TEXT NOT NULL DEFAULT '',
    created_by TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (asset_id, version)
);

INSERT INTO enterprise_asset_versions (asset_id, version, media_url, storage_key, sha256, size_bytes, content_type, created_by, created_at)
SELECT id, locked_version, media_url, storage_key, sha256, size_bytes, content_type, owner_user_id, created_at
FROM enterprise_assets
ON CONFLICT (asset_id, version) DO NOTHING;

-- 3. Resumable chunked upload sessions & parts (T-601)
CREATE TABLE IF NOT EXISTS studio_upload_sessions (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    owner_user_id TEXT NOT NULL,
    dept_id TEXT NOT NULL,
    dept_ancestors_path TEXT NOT NULL DEFAULT '',
    group_id TEXT NULL,
    scope_level INT NOT NULL CHECK (scope_level BETWEEN 1 AND 5),
    asset_kind TEXT NOT NULL CHECK (asset_kind IN ('character', 'scene', 'prop', 'brand', 'audio', 'image', 'video')),
    asset_name TEXT NOT NULL,
    filename TEXT NOT NULL,
    content_type TEXT NOT NULL DEFAULT 'application/octet-stream',
    total_size BIGINT NOT NULL CHECK (total_size > 0),
    chunk_size INT NOT NULL CHECK (chunk_size > 0),
    total_parts INT NOT NULL CHECK (total_parts >= 1),
    expected_sha256 TEXT NOT NULL DEFAULT '',
    storage_key TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'uploading', 'completed', 'cancelled', 'failed')),
    asset_id TEXT NOT NULL DEFAULT '',
    asset_version INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_studio_upload_sessions_owner_ws
    ON studio_upload_sessions (owner_user_id, workspace_id, updated_at DESC);

CREATE TABLE IF NOT EXISTS studio_upload_parts (
    upload_id TEXT NOT NULL REFERENCES studio_upload_sessions(id) ON DELETE CASCADE,
    part_number INT NOT NULL CHECK (part_number >= 1),
    byte_offset BIGINT NOT NULL CHECK (byte_offset >= 0),
    size_bytes BIGINT NOT NULL CHECK (size_bytes > 0),
    sha256 TEXT NOT NULL DEFAULT '',
    storage_key TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (upload_id, part_number)
);

-- 4. Drama synchronous LLM generation status persistence (240s timeout / navigation recovery)
CREATE TABLE IF NOT EXISTS drama_generation_runs (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    series_id TEXT NOT NULL REFERENCES drama_series(id) ON DELETE CASCADE,
    episode_id TEXT NOT NULL DEFAULT '',
    kind TEXT NOT NULL CHECK (kind IN ('script', 'storyboard')),
    status TEXT NOT NULL CHECK (status IN ('running', 'succeeded', 'failed')),
    prompt_summary TEXT NOT NULL DEFAULT '',
    model_code TEXT NOT NULL DEFAULT '',
    result_episode_id TEXT NOT NULL DEFAULT '',
    shot_count INT NOT NULL DEFAULT 0,
    error_message TEXT NOT NULL DEFAULT '',
    created_by TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at TIMESTAMPTZ NULL
);

CREATE INDEX IF NOT EXISTS idx_drama_generation_runs_series
    ON drama_generation_runs (series_id, created_at DESC);

-- 5. Align group_id / dept_ancestors_path across audio, drama, and editor tables (FR-601)
ALTER TABLE audio_voices
    ADD COLUMN IF NOT EXISTS group_id TEXT NULL,
    ADD COLUMN IF NOT EXISTS dept_ancestors_path TEXT NOT NULL DEFAULT '';

ALTER TABLE audio_dubbing_projects
    ADD COLUMN IF NOT EXISTS dept_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS dept_ancestors_path TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS group_id TEXT NULL;

ALTER TABLE audio_transcripts
    ADD COLUMN IF NOT EXISTS dept_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS dept_ancestors_path TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS group_id TEXT NULL;

ALTER TABLE drama_series
    ADD COLUMN IF NOT EXISTS dept_ancestors_path TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS group_id TEXT NULL;

ALTER TABLE editor_projects
    ADD COLUMN IF NOT EXISTS dept_ancestors_path TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS group_id TEXT NULL;
