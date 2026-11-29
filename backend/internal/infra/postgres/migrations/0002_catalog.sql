-- 0002_catalog.sql: Four-layer model catalog, GPU compute node pool, single-tx leased task queue, and usage ledger.

CREATE TABLE IF NOT EXISTS ai_providers (
    id TEXT PRIMARY KEY,
    provider_code TEXT NOT NULL UNIQUE,
    display_name TEXT NOT NULL,
    protocol TEXT NOT NULL CHECK (protocol IN (
        'openai_chat', 'anthropic_messages', 'gemini_native',
        'ark_visual', 'minimax_video', 'kling_video', 'comfyui_http'
    )),
    base_url TEXT NOT NULL,
    encrypted_credential TEXT NOT NULL DEFAULT '',
    max_concurrency INT NOT NULL DEFAULT 10 CHECK (max_concurrency >= 1),
    timeout_ms INT NOT NULL DEFAULT 60000 CHECK (timeout_ms >= 1000),
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    last_probe_at TIMESTAMPTZ NULL,
    last_probe_status TEXT NOT NULL DEFAULT 'unknown',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS compute_nodes (
    id TEXT PRIMARY KEY,
    node_code TEXT NOT NULL UNIQUE,
    display_name TEXT NOT NULL,
    node_type TEXT NOT NULL CHECK (node_type IN ('comfyui', 'voice_worker', 'avatar_worker')),
    endpoint_url TEXT NOT NULL,
    webrtc_url TEXT NOT NULL DEFAULT '',
    gpu_info_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    supported_engines TEXT[] NOT NULL DEFAULT '{}'::text[],
    max_slots INT NOT NULL DEFAULT 1 CHECK (max_slots >= 1),
    active_leases INT NOT NULL DEFAULT 0 CHECK (active_leases >= 0),
    last_heartbeat_at TIMESTAMPTZ NULL,
    status TEXT NOT NULL DEFAULT 'offline' CHECK (status IN ('online', 'draining', 'offline')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_compute_nodes_type_status
    ON compute_nodes (node_type, status);

CREATE TABLE IF NOT EXISTS ai_models (
    id TEXT PRIMARY KEY,
    provider_id TEXT NOT NULL REFERENCES ai_providers(id) ON DELETE RESTRICT,
    model_code TEXT NOT NULL,
    display_name TEXT NOT NULL,
    brand_icon TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (provider_id, model_code)
);

CREATE TABLE IF NOT EXISTS ai_model_capabilities (
    id TEXT PRIMARY KEY,
    model_id TEXT NOT NULL REFERENCES ai_models(id) ON DELETE CASCADE,
    modality TEXT NOT NULL CHECK (modality IN (
        'text_chat', 'image_generation', 'image_inpaint', 'video_generation',
        'audio_tts', 'audio_asr', 'avatar_lipsync', 'avatar_rtc'
    )),
    capability_spec JSONB NOT NULL DEFAULT '{}'::jsonb,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (model_id, modality)
);

CREATE INDEX IF NOT EXISTS idx_ai_model_capabilities_modality
    ON ai_model_capabilities (modality, enabled);

CREATE TABLE IF NOT EXISTS ai_slot_bindings (
    slot_code TEXT PRIMARY KEY,
    display_name TEXT NOT NULL,
    modality TEXT NOT NULL CHECK (modality IN (
        'text_chat', 'image_generation', 'image_inpaint', 'video_generation',
        'audio_tts', 'audio_asr', 'avatar_lipsync', 'avatar_rtc'
    )),
    primary_capability_id TEXT NULL REFERENCES ai_model_capabilities(id) ON DELETE SET NULL,
    candidate_capability_ids TEXT[] NOT NULL DEFAULT '{}'::text[],
    fallback_capability_id TEXT NULL REFERENCES ai_model_capabilities(id) ON DELETE SET NULL,
    updated_by TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS ai_tasks (
    id TEXT PRIMARY KEY,
    idempotency_key TEXT NOT NULL,
    user_id TEXT NOT NULL,
    dept_id TEXT NOT NULL,
    group_id TEXT NULL,
    workspace_id TEXT NOT NULL,
    slot_code TEXT NOT NULL,
    capability_id TEXT NULL,
    node_id TEXT NULL REFERENCES compute_nodes(id) ON DELETE SET NULL,
    status TEXT NOT NULL DEFAULT 'queued' CHECK (status IN (
        'queued', 'leased', 'running', 'succeeded', 'failed', 'cancelled'
    )),
    priority INT NOT NULL DEFAULT 0,
    payload_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    result_json JSONB NULL,
    error_code TEXT NOT NULL DEFAULT '',
    error_message TEXT NOT NULL DEFAULT '',
    lease_token TEXT NOT NULL DEFAULT '',
    lease_expires_at TIMESTAMPTZ NULL,
    attempt INT NOT NULL DEFAULT 0,
    max_attempts INT NOT NULL DEFAULT 3 CHECK (max_attempts >= 1),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at TIMESTAMPTZ NULL,
    UNIQUE (user_id, idempotency_key)
);

CREATE INDEX IF NOT EXISTS idx_ai_tasks_claim
    ON ai_tasks (status, lease_expires_at, priority DESC, created_at ASC);
CREATE INDEX IF NOT EXISTS idx_ai_tasks_user_created
    ON ai_tasks (user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS ai_usage_ledger (
    id TEXT PRIMARY KEY,
    task_id TEXT NULL REFERENCES ai_tasks(id) ON DELETE SET NULL,
    dept_id TEXT NOT NULL,
    group_id TEXT NULL,
    user_id TEXT NOT NULL,
    model_id TEXT NOT NULL,
    slot_code TEXT NOT NULL,
    latency_ms INT NOT NULL DEFAULT 0,
    input_tokens INT NOT NULL DEFAULT 0,
    output_tokens INT NOT NULL DEFAULT 0,
    media_seconds DOUBLE PRECISION NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_ai_usage_ledger_dept_created
    ON ai_usage_ledger (dept_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_ai_usage_ledger_user_created
    ON ai_usage_ledger (user_id, created_at DESC);

-- Standard platform semantic slots (idempotent seed)
INSERT INTO ai_slot_bindings (slot_code, display_name, modality)
VALUES
    ('copilot.planner', 'AI 导演副驾主控推理', 'text_chat'),
    ('canvas.image_fast', '无限画布快速草图生图', 'image_generation'),
    ('canvas.image_hq', '无限画布高清主图/海报生成', 'image_generation'),
    ('drama.script_writer', '漫剧故事圣经与剧本拆解', 'text_chat'),
    ('drama.storyboard_director', '十要素分镜导演编排', 'text_chat'),
    ('drama.shot_video', '漫剧分镜图生/文生视频', 'video_generation'),
    ('audio.tts_clone', '声音实验室零样本语音合成', 'audio_tts'),
    ('audio.asr_transcribe', '声音实验室字级时间戳转录', 'audio_asr'),
    ('avatar.lipsync_hd', '数字人演播厅高清口型合成 (Admin-Only)', 'avatar_lipsync'),
    ('avatar.realtime_rtc', '数字人 WebRTC 实时双工口型 (Admin-Only)', 'avatar_rtc')
ON CONFLICT (slot_code) DO NOTHING;
