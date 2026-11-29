-- 0006_drama.sql: Story Bible series, version-locked character/scene/prop assets, script paragraphs, and 10-element storyboard shots.

CREATE TABLE IF NOT EXISTS drama_series (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    owner_user_id TEXT NOT NULL,
    dept_id TEXT NOT NULL,
    title TEXT NOT NULL,
    world_setting TEXT NOT NULL DEFAULT '',
    style_guide TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_drama_series_workspace
    ON drama_series (workspace_id, updated_at DESC);

CREATE TABLE IF NOT EXISTS drama_assets (
    id TEXT PRIMARY KEY,
    series_id TEXT NOT NULL REFERENCES drama_series(id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('character', 'scene', 'prop')),
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    locked_version INT NOT NULL DEFAULT 1,
    ref_image_urls JSONB NOT NULL DEFAULT '[]'::jsonb,
    voice_id TEXT NOT NULL DEFAULT '',
    style_tokens JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_drama_assets_series
    ON drama_assets (series_id, kind);

CREATE TABLE IF NOT EXISTS drama_episodes (
    id TEXT PRIMARY KEY,
    series_id TEXT NOT NULL REFERENCES drama_series(id) ON DELETE CASCADE,
    episode_number INT NOT NULL DEFAULT 1,
    title TEXT NOT NULL,
    script_text TEXT NOT NULL DEFAULT '',
    paragraphs_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_drama_episodes_series
    ON drama_episodes (series_id, episode_number ASC);

CREATE TABLE IF NOT EXISTS drama_shots (
    id TEXT PRIMARY KEY,
    episode_id TEXT NOT NULL REFERENCES drama_episodes(id) ON DELETE CASCADE,
    sequence_no INT NOT NULL DEFAULT 1,
    source_paragraph_id TEXT NOT NULL DEFAULT '',
    title TEXT NOT NULL DEFAULT '',
    ten_elements_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    pinned_assets_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    candidates_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    selected_candidate_id TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'draft',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_drama_shots_episode
    ON drama_shots (episode_id, sequence_no ASC);
