-- 0005_audio.sql: Enterprise voice library, zero-shot voice cloning, multi-character dubbing, and word-level ASR transcripts.

CREATE TABLE IF NOT EXISTS audio_voices (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    owner_user_id TEXT NOT NULL,
    dept_id TEXT NOT NULL,
    scope TEXT NOT NULL DEFAULT 'self' CHECK (scope IN ('self', 'group', 'dept', 'company')),
    name TEXT NOT NULL,
    language TEXT NOT NULL DEFAULT 'zh-CN',
    engine TEXT NOT NULL DEFAULT 'cosyvoice_2',
    reference_audio_url TEXT NOT NULL DEFAULT '',
    reference_duration_sec DOUBLE PRECISION NOT NULL DEFAULT 0,
    reference_transcript TEXT NOT NULL DEFAULT '',
    tags TEXT[] NOT NULL DEFAULT '{}'::text[],
    is_builtin BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_audio_voices_scope
    ON audio_voices (scope, dept_id, created_at DESC);

CREATE TABLE IF NOT EXISTS audio_dubbing_projects (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    owner_user_id TEXT NOT NULL,
    title TEXT NOT NULL,
    lines_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_audio_dubbing_workspace
    ON audio_dubbing_projects (workspace_id, updated_at DESC);

CREATE TABLE IF NOT EXISTS audio_transcripts (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    owner_user_id TEXT NOT NULL,
    title TEXT NOT NULL,
    source_media_url TEXT NOT NULL DEFAULT '',
    language TEXT NOT NULL DEFAULT 'zh-CN',
    hotwords TEXT[] NOT NULL DEFAULT '{}'::text[],
    diarization_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    segments_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    status TEXT NOT NULL DEFAULT 'ready' CHECK (status IN ('queued', 'processing', 'ready', 'failed')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_audio_transcripts_workspace
    ON audio_transcripts (workspace_id, updated_at DESC);

-- Built-in enterprise standard voices (idempotent seed)
INSERT INTO audio_voices (id, workspace_id, owner_user_id, dept_id, scope, name, language, engine, tags, is_builtin)
VALUES
    ('voice_corp_narrator', 'ws_dept_root', 'system', 'dept_root', 'company', '映创首席科普旁白（沉稳男声）', 'zh-CN', 'cosyvoice_2', ARRAY['科普', '旁白', '官方'], TRUE),
    ('voice_drama_hero', 'ws_dept_root', 'system', 'dept_root', 'company', '漫剧青年主角（明快张力）', 'zh-CN', 'cosyvoice_2', ARRAY['漫剧', '青年', '对话'], TRUE),
    ('voice_brand_warm', 'ws_dept_root', 'system', 'dept_root', 'company', '品牌亲和女声（温暖叙事）', 'zh-CN', 'cosyvoice_2', ARRAY['品牌', '产品', '女声'], TRUE)
ON CONFLICT (id) DO NOTHING;
