-- 0008_avatar.sql: Self-developed digital human profiles, explainer video synthesis jobs, and anti-ban live broadcast state (Admin-Only, mandatory AI watermark).

CREATE TABLE IF NOT EXISTS avatar_profiles (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    owner_user_id TEXT NOT NULL,
    name TEXT NOT NULL,
    portrait_image_url TEXT NOT NULL DEFAULT '',
    base_video_url TEXT NOT NULL DEFAULT '',
    voice_id TEXT NOT NULL,
    preferred_engine TEXT NOT NULL CHECK (preferred_engine IN ('musetalk_1_5', 'echomimic_v2', 'flashhead_rtc')),
    ai_watermark_required BOOLEAN NOT NULL DEFAULT TRUE,
    status TEXT NOT NULL DEFAULT 'ready',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_avatar_profiles_workspace
    ON avatar_profiles (workspace_id, updated_at DESC);

CREATE TABLE IF NOT EXISTS avatar_jobs (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    owner_user_id TEXT NOT NULL,
    avatar_profile_id TEXT NOT NULL REFERENCES avatar_profiles(id) ON DELETE CASCADE,
    engine_mode TEXT NOT NULL CHECK (engine_mode IN ('musetalk_1_5', 'echomimic_v2', 'flashhead_rtc')),
    script_text TEXT NOT NULL,
    resolution TEXT NOT NULL DEFAULT '1080p',
    fps INT NOT NULL DEFAULT 25,
    ai_watermark_applied BOOLEAN NOT NULL DEFAULT TRUE,
    task_id TEXT NOT NULL DEFAULT '',
    output_url TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'queued',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_avatar_jobs_workspace
    ON avatar_jobs (workspace_id, updated_at DESC);

CREATE TABLE IF NOT EXISTS avatar_live_sessions (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    owner_user_id TEXT NOT NULL,
    avatar_profile_id TEXT NOT NULL REFERENCES avatar_profiles(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    output_mode TEXT NOT NULL CHECK (output_mode IN ('obs_clean', 'rtmp_push')),
    rtmp_target_url TEXT NOT NULL DEFAULT '',
    state TEXT NOT NULL CHECK (state IN ('idle', 'script_cruise', 'danmaku_interject', 'human_takeover', 'stopped')),
    script_queue JSONB NOT NULL DEFAULT '[]'::jsonb,
    danmaku_queue JSONB NOT NULL DEFAULT '[]'::jsonb,
    human_takeover_active BOOLEAN NOT NULL DEFAULT FALSE,
    ai_watermark_applied BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_avatar_live_workspace
    ON avatar_live_sessions (workspace_id, updated_at DESC);
