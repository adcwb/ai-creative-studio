-- PostgreSQL initialization for a new database.
-- Run with psql -v ON_ERROR_STOP=1 -d your_database -f init.sql.
-- The migration checksums match the original files embedded by studio-admin.

BEGIN;

SET LOCAL client_encoding = 'UTF8';

SELECT pg_advisory_xact_lock(728219201);

CREATE TABLE IF NOT EXISTS schema_migrations (
    version TEXT PRIMARY KEY,
    checksum TEXT NOT NULL,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 0001_iam.sql: Enterprise IAM, Department Materialized Path Tree, Cross-Dept Groups, 5-Level RBAC, Workspaces, Auth Settings, and Audit Logs.

CREATE TABLE IF NOT EXISTS iam_departments (
    id TEXT PRIMARY KEY,
    parent_id TEXT NULL REFERENCES iam_departments(id) ON DELETE RESTRICT,
    ancestors_path TEXT NOT NULL,
    name TEXT NOT NULL,
    leader_user_id TEXT NULL,
    sort_order INT NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    is_pending_bucket BOOLEAN NOT NULL DEFAULT FALSE,
    is_system BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_iam_departments_parent_name
    ON iam_departments (parent_id, name) NULLS NOT DISTINCT;
CREATE INDEX IF NOT EXISTS idx_iam_departments_ancestors_path
    ON iam_departments (ancestors_path text_pattern_ops);
CREATE INDEX IF NOT EXISTS idx_iam_departments_parent_id
    ON iam_departments (parent_id);

CREATE TABLE IF NOT EXISTS iam_users (
    id TEXT PRIMARY KEY,
    employee_no TEXT NULL,
    username TEXT NOT NULL UNIQUE,
    display_name TEXT NOT NULL,
    email TEXT NOT NULL,
    avatar_url TEXT NULL,
    primary_dept_id TEXT NULL REFERENCES iam_departments(id) ON DELETE RESTRICT,
    auth_provider TEXT NOT NULL DEFAULT 'local' CHECK (auth_provider IN ('local', 'oidc')),
    external_subject TEXT NULL,
    password_hash TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'pending_assignment' CHECK (status IN ('pending_assignment', 'active', 'disabled', 'locked')),
    is_super_admin BOOLEAN NOT NULL DEFAULT FALSE,
    last_login_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_iam_users_email_lower
    ON iam_users (LOWER(email));
CREATE UNIQUE INDEX IF NOT EXISTS idx_iam_users_employee_no
    ON iam_users (employee_no)
    WHERE employee_no IS NOT NULL AND employee_no <> '';
CREATE UNIQUE INDEX IF NOT EXISTS idx_iam_users_oidc_subject
    ON iam_users (auth_provider, external_subject)
    WHERE external_subject IS NOT NULL AND external_subject <> '';
CREATE INDEX IF NOT EXISTS idx_iam_users_dept_status
    ON iam_users (primary_dept_id, status);

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_iam_departments_leader'
    ) THEN
        ALTER TABLE iam_departments
            ADD CONSTRAINT fk_iam_departments_leader
            FOREIGN KEY (leader_user_id) REFERENCES iam_users(id) ON DELETE SET NULL;
    END IF;
END $$;

CREATE TABLE IF NOT EXISTS iam_sessions (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES iam_users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    csrf_token TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_iam_sessions_user_id
    ON iam_sessions (user_id);
CREATE INDEX IF NOT EXISTS idx_iam_sessions_expires_at
    ON iam_sessions (expires_at);

CREATE TABLE IF NOT EXISTS iam_groups (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    code TEXT NOT NULL UNIQUE,
    description TEXT NOT NULL DEFAULT '',
    owner_user_id TEXT NULL REFERENCES iam_users(id) ON DELETE SET NULL,
    archived_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS iam_group_members (
    group_id TEXT NOT NULL REFERENCES iam_groups(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL REFERENCES iam_users(id) ON DELETE CASCADE,
    member_role TEXT NOT NULL DEFAULT 'member' CHECK (member_role IN ('owner', 'lead', 'member')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (group_id, user_id)
);

CREATE INDEX IF NOT EXISTS idx_iam_group_members_user_id
    ON iam_group_members (user_id);

CREATE TABLE IF NOT EXISTS iam_roles (
    id TEXT PRIMARY KEY,
    code TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    is_builtin BOOLEAN NOT NULL DEFAULT FALSE,
    data_scope INT NOT NULL CHECK (data_scope BETWEEN 1 AND 5),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS iam_role_permissions (
    role_id TEXT NOT NULL REFERENCES iam_roles(id) ON DELETE CASCADE,
    permission_code TEXT NOT NULL,
    PRIMARY KEY (role_id, permission_code)
);

CREATE TABLE IF NOT EXISTS iam_role_resource_grants (
    role_id TEXT NOT NULL REFERENCES iam_roles(id) ON DELETE CASCADE,
    resource_type TEXT NOT NULL CHECK (resource_type IN ('model_slot', 'model', 'skill', 'mcp_server')),
    resource_key TEXT NOT NULL,
    effect TEXT NOT NULL CHECK (effect IN ('allow', 'deny')),
    PRIMARY KEY (role_id, resource_type, resource_key)
);

CREATE TABLE IF NOT EXISTS iam_user_roles (
    user_id TEXT NOT NULL REFERENCES iam_users(id) ON DELETE CASCADE,
    role_id TEXT NOT NULL REFERENCES iam_roles(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, role_id)
);

CREATE INDEX IF NOT EXISTS idx_iam_user_roles_role_id
    ON iam_user_roles (role_id);

CREATE TABLE IF NOT EXISTS iam_group_roles (
    group_id TEXT NOT NULL REFERENCES iam_groups(id) ON DELETE CASCADE,
    role_id TEXT NOT NULL REFERENCES iam_roles(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (group_id, role_id)
);

CREATE TABLE IF NOT EXISTS iam_workspaces (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('personal', 'dept', 'group')),
    owner_user_id TEXT NULL REFERENCES iam_users(id) ON DELETE CASCADE,
    dept_id TEXT NULL REFERENCES iam_departments(id) ON DELETE CASCADE,
    group_id TEXT NULL REFERENCES iam_groups(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT chk_iam_workspaces_owner CHECK (
        (kind = 'personal' AND owner_user_id IS NOT NULL AND dept_id IS NULL AND group_id IS NULL) OR
        (kind = 'dept' AND dept_id IS NOT NULL AND owner_user_id IS NULL AND group_id IS NULL) OR
        (kind = 'group' AND group_id IS NOT NULL AND owner_user_id IS NULL AND dept_id IS NULL)
    )
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_iam_workspaces_personal_user
    ON iam_workspaces (owner_user_id)
    WHERE kind = 'personal';
CREATE UNIQUE INDEX IF NOT EXISTS idx_iam_workspaces_dept
    ON iam_workspaces (dept_id)
    WHERE kind = 'dept';
CREATE UNIQUE INDEX IF NOT EXISTS idx_iam_workspaces_group
    ON iam_workspaces (group_id)
    WHERE kind = 'group';

CREATE TABLE IF NOT EXISTS iam_auth_settings (
    singleton BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (singleton),
    registration_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    allowed_email_domains TEXT[] NOT NULL DEFAULT '{}',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS iam_audit_logs (
    id TEXT PRIMARY KEY,
    actor_user_id TEXT NOT NULL,
    actor_email TEXT NULL,
    action TEXT NOT NULL,
    target_type TEXT NOT NULL,
    target_id TEXT NOT NULL,
    metadata_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    request_id TEXT NOT NULL DEFAULT '',
    ip_address TEXT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_iam_audit_logs_created_at
    ON iam_audit_logs (created_at DESC);
CREATE INDEX IF NOT EXISTS idx_iam_audit_logs_action_created_at
    ON iam_audit_logs (action, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_iam_audit_logs_actor_created_at
    ON iam_audit_logs (actor_user_id, created_at DESC);

-- Idempotent seed data

INSERT INTO iam_auth_settings (singleton, registration_enabled, allowed_email_domains)
VALUES (TRUE, TRUE, '{}')
ON CONFLICT (singleton) DO NOTHING;

INSERT INTO iam_departments (id, parent_id, ancestors_path, name, sort_order, status, is_pending_bucket, is_system)
VALUES
    ('dept_root', NULL, '/dept_root/', '映创总部', 0, 'active', FALSE, TRUE),
    ('dept_pending', 'dept_root', '/dept_root/dept_pending/', '待分配部门', 999, 'active', TRUE, TRUE)
ON CONFLICT (id) DO NOTHING;

INSERT INTO iam_workspaces (id, name, kind, dept_id)
VALUES ('ws_dept_root', '映创总部空间', 'dept', 'dept_root')
ON CONFLICT (id) DO NOTHING;

INSERT INTO iam_roles (id, code, name, description, is_builtin, data_scope)
VALUES
    ('role_super_admin', 'super_admin', '系统超级管理员', '拥有全平台管理、RBAC、模型算力与数字人演播厅独占控制权限', TRUE, 5),
    ('role_dept_manager', 'dept_manager', '部门主管', '管理本部门及子部门创意协作与资产发布', TRUE, 4),
    ('role_senior_designer', 'senior_designer', '资深设计师', '使用全部创作工作台并支持向本部门资产库发布素材', TRUE, 3),
    ('role_designer', 'designer', '设计师', '标准自主注册设计师基础角色，支持个人及所在项目组创作协作', TRUE, 2),
    ('role_reviewer', 'reviewer', '审片评审员', '查看与评审本部门漫剧、分镜和成片时间轴', TRUE, 3)
ON CONFLICT (id) DO NOTHING;

INSERT INTO iam_role_permissions (role_id, permission_code)
VALUES
    -- super_admin: full permissions including menu:studio:avatar & avatar:studio:full_control
    ('role_super_admin', 'menu:studio:home'),
    ('role_super_admin', 'menu:studio:canvas'),
    ('role_super_admin', 'menu:studio:drama'),
    ('role_super_admin', 'menu:studio:editor'),
    ('role_super_admin', 'menu:studio:audio'),
    ('role_super_admin', 'menu:studio:avatar'),
    ('role_super_admin', 'menu:admin:console'),
    ('role_super_admin', 'project:workspace:read'),
    ('role_super_admin', 'project:workspace:write'),
    ('role_super_admin', 'project:workspace:review'),
    ('role_super_admin', 'asset:library:read'),
    ('role_super_admin', 'asset:library:write'),
    ('role_super_admin', 'asset:library:publish_dept'),
    ('role_super_admin', 'asset:library:publish_company'),
    ('role_super_admin', 'catalog:model:execute'),
    ('role_super_admin', 'catalog:model:manage'),
    ('role_super_admin', 'agent:skill:execute'),
    ('role_super_admin', 'agent:skill:publish'),
    ('role_super_admin', 'agent:mcp:manage'),
    ('role_super_admin', 'iam:department:manage'),
    ('role_super_admin', 'iam:user:manage'),
    ('role_super_admin', 'iam:group:manage'),
    ('role_super_admin', 'iam:role:manage'),
    ('role_super_admin', 'iam:audit:read'),
    ('role_super_admin', 'avatar:studio:full_control'),

    -- dept_manager (scope=4: DEPT_AND_CHILDREN, no avatar:*, no menu:studio:avatar)
    ('role_dept_manager', 'menu:studio:home'),
    ('role_dept_manager', 'menu:studio:canvas'),
    ('role_dept_manager', 'menu:studio:drama'),
    ('role_dept_manager', 'menu:studio:editor'),
    ('role_dept_manager', 'menu:studio:audio'),
    ('role_dept_manager', 'project:workspace:read'),
    ('role_dept_manager', 'project:workspace:write'),
    ('role_dept_manager', 'project:workspace:review'),
    ('role_dept_manager', 'asset:library:read'),
    ('role_dept_manager', 'asset:library:write'),
    ('role_dept_manager', 'asset:library:publish_dept'),
    ('role_dept_manager', 'catalog:model:execute'),
    ('role_dept_manager', 'agent:skill:execute'),

    -- senior_designer (scope=3: DEPT)
    ('role_senior_designer', 'menu:studio:home'),
    ('role_senior_designer', 'menu:studio:canvas'),
    ('role_senior_designer', 'menu:studio:drama'),
    ('role_senior_designer', 'menu:studio:editor'),
    ('role_senior_designer', 'menu:studio:audio'),
    ('role_senior_designer', 'project:workspace:read'),
    ('role_senior_designer', 'project:workspace:write'),
    ('role_senior_designer', 'asset:library:read'),
    ('role_senior_designer', 'asset:library:write'),
    ('role_senior_designer', 'asset:library:publish_dept'),
    ('role_senior_designer', 'catalog:model:execute'),
    ('role_senior_designer', 'agent:skill:execute'),

    -- designer (scope=2: GROUP)
    ('role_designer', 'menu:studio:home'),
    ('role_designer', 'menu:studio:canvas'),
    ('role_designer', 'menu:studio:drama'),
    ('role_designer', 'menu:studio:editor'),
    ('role_designer', 'menu:studio:audio'),
    ('role_designer', 'project:workspace:read'),
    ('role_designer', 'project:workspace:write'),
    ('role_designer', 'asset:library:read'),
    ('role_designer', 'asset:library:write'),
    ('role_designer', 'catalog:model:execute'),
    ('role_designer', 'agent:skill:execute'),

    -- reviewer (scope=3: DEPT)
    ('role_reviewer', 'menu:studio:home'),
    ('role_reviewer', 'menu:studio:drama'),
    ('role_reviewer', 'menu:studio:editor'),
    ('role_reviewer', 'project:workspace:read'),
    ('role_reviewer', 'project:workspace:review'),
    ('role_reviewer', 'asset:library:read')
ON CONFLICT (role_id, permission_code) DO NOTHING;

-- 0002_catalog.sql: Four-layer model catalog, GPU compute node pool, single-tx leased task queue, and usage ledger.

CREATE TABLE IF NOT EXISTS ai_providers (
    id TEXT PRIMARY KEY,
    provider_code TEXT NOT NULL UNIQUE,
    display_name TEXT NOT NULL,
    protocol TEXT NOT NULL CHECK (protocol IN (
        'openai_chat', 'anthropic_messages', 'gemini_native',
        'ark_visual', 'minimax_video', 'kling_video', 'comfyui_http', 'autodl_comfyui'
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

-- 0003_agentic.sql: Enterprise SKILL.md repository, MCP client gateway, and Eino ADK copilot runs & interrupts.

CREATE TABLE IF NOT EXISTS agent_skills (
    id TEXT PRIMARY KEY,
    slug TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    category TEXT NOT NULL DEFAULT 'general',
    studio_domain TEXT NOT NULL DEFAULT 'all',
    description TEXT NOT NULL DEFAULT '',
    visibility_scope TEXT NOT NULL DEFAULT 'company' CHECK (visibility_scope IN ('company', 'dept', 'group')),
    allowed_dept_ids TEXT[] NOT NULL DEFAULT '{}'::text[],
    allowed_group_ids TEXT[] NOT NULL DEFAULT '{}'::text[],
    active_version_id TEXT NULL,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    created_by TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS agent_skill_versions (
    id TEXT PRIMARY KEY,
    skill_id TEXT NOT NULL REFERENCES agent_skills(id) ON DELETE CASCADE,
    semver TEXT NOT NULL,
    skill_markdown TEXT NOT NULL,
    input_schema_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    bound_tool_names TEXT[] NOT NULL DEFAULT '{}'::text[],
    example_io_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    published_by TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (skill_id, semver)
);

CREATE INDEX IF NOT EXISTS idx_agent_skill_versions_skill
    ON agent_skill_versions (skill_id, created_at DESC);

CREATE TABLE IF NOT EXISTS agent_mcp_servers (
    id TEXT PRIMARY KEY,
    server_code TEXT NOT NULL UNIQUE,
    display_name TEXT NOT NULL,
    transport TEXT NOT NULL CHECK (transport IN ('streamable_http', 'sse', 'stdio')),
    endpoint_url TEXT NOT NULL DEFAULT '',
    stdio_command TEXT NOT NULL DEFAULT '',
    stdio_args TEXT[] NOT NULL DEFAULT '{}'::text[],
    encrypted_auth_headers TEXT NOT NULL DEFAULT '',
    timeout_ms INT NOT NULL DEFAULT 15000 CHECK (timeout_ms >= 500),
    tool_allowlist TEXT[] NOT NULL DEFAULT '{}'::text[],
    allowed_role_codes TEXT[] NOT NULL DEFAULT '{}'::text[],
    discovered_tools_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    last_probe_at TIMESTAMPTZ NULL,
    last_probe_status TEXT NOT NULL DEFAULT 'unknown',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS agent_copilot_runs (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL,
    dept_id TEXT NOT NULL,
    workspace_id TEXT NOT NULL,
    studio_domain TEXT NOT NULL DEFAULT 'home',
    skill_slug TEXT NOT NULL DEFAULT '',
    prompt TEXT NOT NULL,
    inputs_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    status TEXT NOT NULL DEFAULT 'running' CHECK (status IN (
        'running', 'interrupted', 'completed', 'rejected', 'failed'
    )),
    events_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    output_text TEXT NOT NULL DEFAULT '',
    error_code TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_agent_copilot_runs_user
    ON agent_copilot_runs (user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS agent_interrupts (
    id TEXT PRIMARY KEY,
    run_id TEXT NOT NULL REFERENCES agent_copilot_runs(id) ON DELETE CASCADE,
    checkpoint_id TEXT NOT NULL UNIQUE,
    tool_name TEXT NOT NULL,
    title TEXT NOT NULL,
    summary TEXT NOT NULL,
    proposal_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
    decided_by TEXT NOT NULL DEFAULT '',
    decision_note TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    decided_at TIMESTAMPTZ NULL
);

CREATE INDEX IF NOT EXISTS idx_agent_interrupts_run
    ON agent_interrupts (run_id, created_at DESC);

CREATE TABLE IF NOT EXISTS agent_checkpoints (
    checkpoint_id TEXT PRIMARY KEY,
    payload BYTEA NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Built-in SKILL.md seed packages
INSERT INTO agent_skills (id, slug, name, category, studio_domain, description, visibility_scope, active_version_id, status, created_by)
VALUES
    ('skill_storyboard', 'storyboard-breakdown', '十要素分镜拆解', 'drama', 'drama', '将剧本文本拆解为景别、运镜、光影、情绪、对白等十要素导演分镜建议，写入前触发人工确认。', 'company', 'skv_storyboard_100', 'active', 'system'),
    ('skill_poster', 'poster-layout', '电商节日海报套版', 'canvas', 'canvas', '根据产品卖点、主色调与画面比例生成分层海报构图与文案排版方案。', 'company', 'skv_poster_100', 'active', 'system'),
    ('skill_polish', 'script-polish', '短剧台词与节奏润色', 'drama', 'drama', '面向短剧/漫剧前 3 秒留存与情绪张力优化台词，不自动覆盖原稿。', 'company', 'skv_polish_100', 'active', 'system'),
    ('skill_comfy', 'comfy-workflow-runner', 'ComfyUI 封装工作流调用', 'canvas', 'canvas', '读取算力池在线 ComfyUI 节点并生成安全参数模板，批量生图前触发算力确认卡。', 'company', 'skv_comfy_100', 'active', 'system')
ON CONFLICT (id) DO NOTHING;

INSERT INTO agent_skill_versions (id, skill_id, semver, skill_markdown, input_schema_json, bound_tool_names, published_by)
VALUES
    (
        'skv_storyboard_100',
        'skill_storyboard',
        '1.0.0',
        E'---\nname: 十要素分镜拆解\nslug: storyboard-breakdown\ncategory: drama\nstudio_domain: drama\ndescription: 将剧本文本拆解为十要素导演分镜结构。\ntools: [read_story_bible, batch_update_storyboard]\n---\n\n# 执行规范\n1. 先检索故事圣经中的角色、场景与连续性约束。\n2. 按景别、运镜、光影、情绪与对白拆解场次。\n3. 调用写入工具 batch_update_storyboard 前必须发起人机确认。',
        '{"type":"object","properties":{"episode_no":{"type":"string","title":"集数"},"shot_count":{"type":"string","title":"预期镜头数"}},"required":[]}'::jsonb,
        ARRAY['read_story_bible', 'batch_update_storyboard'],
        'system'
    ),
    (
        'skv_poster_100',
        'skill_poster',
        '1.0.0',
        E'---\nname: 电商节日海报套版\nslug: poster-layout\ncategory: canvas\nstudio_domain: canvas\ndescription: 根据卖点、色调与尺寸生成分层海报提案。\ntools: [inspect_canvas_layers, batch_generate_assets]\n---\n\n# 执行规范\n1. 检查当前画布尺寸与品牌主视觉规范。\n2. 规划主视觉焦距、主标题与行动号召区域。\n3. 发起批量出图前必须经过设计师确认参数。',
        '{"type":"object","properties":{"selling_point":{"type":"string","title":"核心卖点"},"palette":{"type":"string","title":"主色调"},"aspect_ratio":{"type":"string","title":"尺寸比例"}},"required":["selling_point"]}'::jsonb,
        ARRAY['inspect_canvas_layers', 'batch_generate_assets'],
        'system'
    ),
    (
        'skv_polish_100',
        'skill_polish',
        '1.0.0',
        E'---\nname: 短剧台词与节奏润色\nslug: script-polish\ncategory: drama\nstudio_domain: drama\ndescription: 强化戏剧冲突与口语节奏的台词建议。\ntools: [read_story_bible]\n---\n\n# 执行规范\n1. 保持角色人设与口癖一致。\n2. 给出 2-3 版节奏对比方案，由编剧自主采纳。',
        '{"type":"object","properties":{"tone":{"type":"string","title":"情绪基调"}},"required":[]}'::jsonb,
        ARRAY['read_story_bible'],
        'system'
    ),
    (
        'skv_comfy_100',
        'skill_comfy',
        '1.0.0',
        E'---\nname: ComfyUI 封装工作流调用\nslug: comfy-workflow-runner\ncategory: canvas\nstudio_domain: canvas\ndescription: 结合算力节点提交受控 ComfyUI 批量推理。\ntools: [query_compute_nodes, batch_generate_assets]\n---\n\n# 执行规范\n1. 确认目标 ComfyUI 算力节点与并发槽位可用。\n2. 在 batch_generate_assets 前提交清晰参数与批次确认卡。',
        '{"type":"object","properties":{"workflow_name":{"type":"string","title":"工作流模板名"},"batch_size":{"type":"string","title":"生成张数"}},"required":[]}'::jsonb,
        ARRAY['query_compute_nodes', 'batch_generate_assets'],
        'system'
    )
ON CONFLICT (id) DO NOTHING;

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

-- 0010_v2_completion_batch1.sql: Batch 1 permissions, modality constraints, canonical slots, and asset kinds.

-- B1: Register menu:studio:image and grant to creator roles (reviewer excluded).
INSERT INTO iam_role_permissions (role_id, permission_code)
VALUES
    ('role_super_admin', 'menu:studio:image'),
    ('role_dept_manager', 'menu:studio:image'),
    ('role_senior_designer', 'menu:studio:image'),
    ('role_designer', 'menu:studio:image')
ON CONFLICT (role_id, permission_code) DO NOTHING;

-- B2: Expand modality CHECK constraints to include image_cutout.
ALTER TABLE ai_model_capabilities DROP CONSTRAINT IF EXISTS ai_model_capabilities_modality_check;
ALTER TABLE ai_model_capabilities
    ADD CONSTRAINT ai_model_capabilities_modality_check CHECK (modality IN (
        'text_chat', 'image_generation', 'image_inpaint', 'image_cutout', 'video_generation',
        'audio_tts', 'audio_asr', 'avatar_lipsync', 'avatar_rtc'
    ));

ALTER TABLE ai_slot_bindings DROP CONSTRAINT IF EXISTS ai_slot_bindings_modality_check;
ALTER TABLE ai_slot_bindings
    ADD CONSTRAINT ai_slot_bindings_modality_check CHECK (modality IN (
        'text_chat', 'image_generation', 'image_inpaint', 'image_cutout', 'video_generation',
        'audio_tts', 'audio_asr', 'avatar_lipsync', 'avatar_rtc'
    ));

-- B2: Seed new canonical platform semantic slots.
INSERT INTO ai_slot_bindings (slot_code, display_name, modality)
VALUES
    ('image.prompt_enhance', '图像提示词增强', 'text_chat'),
    ('canvas.image_inpaint', '无限画布蒙版局部重绘', 'image_inpaint'),
    ('canvas.image_cutout', '无限画布服务端智能去背景', 'image_cutout'),
    ('drama.shot_image', '漫剧镜头首尾帧生成', 'image_generation')
ON CONFLICT (slot_code) DO NOTHING;

-- B6: Expand enterprise_assets.kind to include image and video.
ALTER TABLE enterprise_assets DROP CONSTRAINT IF EXISTS enterprise_assets_kind_check;
ALTER TABLE enterprise_assets
    ADD CONSTRAINT enterprise_assets_kind_check CHECK (kind IN (
        'character', 'scene', 'prop', 'brand', 'audio', 'image', 'video'
    ));

-- Record the migrations so studio-admin can verify their checksums.
INSERT INTO schema_migrations (version, checksum)
VALUES
    ('0001_iam.sql', '7bd22f696c5de55b91fdccf9dc1daa0ac533a513982085749464eb5532f82a47'),
    ('0002_catalog.sql', '97f2776098cd926ccaa7ab7e066e8b0cbf80bfa3465155a8078a2456c66714d7'),
    ('0003_agentic.sql', '6febc10386af22970683c88eb6ef716f6ba1bab18281d903a2be81661b7aba45'),
    ('0004_canvas.sql', '8b25ced4ebbea47e34d55f1de4c4c4e58635801aa99bdcf1f5bd194bcf751871'),
    ('0005_audio.sql', '2584acf941b95f390a4aa42e91f46911d2cbdee017ba0a7a1faf735c8c3cd9e0'),
    ('0006_drama.sql', '6c24ef066f20755a07d802a3b4fcb5ced39c1a8f83c08cbf6d0b7ba69b8f9842'),
    ('0007_editor.sql', '8550da37aa0ead121b4de7bf9b2541657702453165f4dd547b22406033c1360d'),
    ('0008_avatar.sql', 'e8ee7cd6146f78a4038c4b325574456856e394a6cf2f129818be60ad455feb3f'),
    ('0009_assets.sql', '4a98cdae09491f6520be021b2fc54dce52d8b405c4895432d1f1df180aac5a9a'),
    ('0010_v2_completion_batch1.sql', '6f4d5df5c2b96a3bdf3209eac1c6b8953779223cbf03e0ebe6310f05c8afded0');

INSERT INTO agent_skills (id, slug, name, category, studio_domain, description, visibility_scope, active_version_id, status, created_by)
VALUES
 ('skill_douyin_assistant', 'douyin-assistant', '抖音选题与账号联动', 'drama', 'drama', '通过内置 douyin-open-cli 读取已授权抖音作品、收藏对标与官方逐字稿，辅助漫剧选题与脚本改写。', 'company', 'skv_douyin_assistant_100', 'active', 'system'),
 ('skill_feishu_assistant', 'feishu-assistant', '飞书文档与知识库联动', 'drama', 'drama', '通过连接器中心调用内置 lark-cli 检索与读取飞书云文档、规划表及项目策划，辅助漫剧剧本创作与设定提取。', 'company', 'skv_feishu_assistant_100', 'active', 'system'),
 ('skill_xiaohongshu_assistant', 'xiaohongshu-assistant', '小红书热点与图文灵感', 'image', 'image', '通过连接器中心调用 xiaohongshu-cli 检索小红书爆款笔记与视觉构图参考，提炼生图提示词或短剧选题。', 'company', 'skv_xiaohongshu_assistant_100', 'active', 'system'),
 ('skill_studio_autopilot', 'studio-autopilot', '全站自动创作导演', 'general', 'home', '默认全站自动操作技能：根据自然语言自动跳转左侧工作台、填入提示词与参数，并在对话窗口持续汇报创作进度。', 'company', 'skv_studio_autopilot_100', 'active', 'system'),
 ('skill_visual_composition', 'visual-composition-architect', '通用视觉构图师', 'image', 'image', '跨模型通用的高采纳率图像美学编译规范，含光影焦段、多图参考锚定与单张精出成本纪律。', 'company', 'skv_visual_composition_100', 'active', 'system'),
 ('skill_drama_continuity', 'drama-continuity-director', '漫剧轴线与连载导演', 'drama', 'drama', '执行影视 180° 轴线规则、静动分镜解耦、角色视觉 DNA 锁定与跨集状态一致性核查。', 'company', 'skv_drama_continuity_100', 'active', 'system'),
 ('skill_motion_choreographer', 'cinematic-motion-choreographer', '电影运镜与音画编导', 'drama', 'drama', '控制 5-10 秒单一物理动作预算、标准运镜词法、首尾帧接力与对白口型/音效协同。', 'company', 'skv_motion_choreographer_100', 'active', 'system')
ON CONFLICT DO NOTHING;

INSERT INTO agent_skill_versions (id, skill_id, semver, skill_markdown, input_schema_json, bound_tool_names, published_by)
SELECT v.id, s.id, '1.0.0', v.markdown, '{"type":"object","properties":{"topic":{"type":"string","title":"创作主题或对标方向"}}}'::jsonb, ARRAY['douyin_auth_status','douyin_list_videos','douyin_list_favorites','douyin_extract_video_text','connector_list_available','connector_search_resources','connector_read_resource','studio_navigate','studio_create_image','studio_canvas_generate','studio_create_drama','studio_editor_action','studio_audio_generate'], 'system'
FROM (VALUES
 ('skv_douyin_assistant_100','skill_douyin_assistant',
  E'---\nname: 抖音选题与账号联动\nslug: douyin-assistant\ncategory: drama\nstudio_domain: drama\ndescription: 读取授权抖音账号的作品与收藏文案，提炼分镜节奏与脚本结构。\ntools: [douyin_auth_status, douyin_list_videos, douyin_list_favorites, douyin_extract_video_text]\n---\n先调用 douyin_auth_status 检查当前登录态。若尚未授权，引导用户在顶部「抖音连接」按钮扫码登录。已授权时按需拉取 douyin_list_videos 或 douyin_list_favorites，并对选定作品调用 douyin_extract_video_text 提取官方逐字稿，再拆解开场钩子、情绪转折与十要素分镜建议。'),
 ('skv_feishu_assistant_100','skill_feishu_assistant',
  E'---\nname: 飞书文档与知识库联动\nslug: feishu-assistant\ncategory: drama\nstudio_domain: drama\ndescription: 检索与读取已授权飞书云文档，辅助剧本拆解与设定归纳。\ntools: [connector_list_available, connector_search_resources, connector_read_resource]\n---\n先调用 connector_list_available 确认 feishu 连接器已启用并授权。若未授权，提示用户打开工作台「连接器中心」完成飞书扫码/OAuth 绑定。已授权时调用 connector_search_resources(code="feishu", query=...) 查找文档，并通过 connector_read_resource 提取正文整理成漫剧分镜草案。'),
 ('skv_xiaohongshu_assistant_100','skill_xiaohongshu_assistant',
  E'---\nname: 小红书热点与图文灵感\nslug: xiaohongshu-assistant\ncategory: image\nstudio_domain: image\ndescription: 检索小红书爆款图文笔记并提取视觉构图与文案灵感。\ntools: [connector_list_available, connector_search_resources, connector_read_resource]\n---\n先调用 connector_list_available 检查 xiaohongshu 连接器状态。已就绪时调用 connector_search_resources(code="xiaohongshu", query=...) 搜索相关笔记，再用 connector_read_resource 读取正文与参考配图，帮助用户提炼可执行的高质量生图提示词或视觉分镜参考。'),
 ('skv_studio_autopilot_100','skill_studio_autopilot',
  E'---\nname: 全站自动创作导演\nslug: studio-autopilot\ncategory: general\nstudio_domain: home\ndescription: 根据用户自然语言指令自动切换工作台、填写提示词与参数并发起创作，同时保持右侧对话窗口实时反馈。\ntools: [studio_navigate, studio_create_image, studio_canvas_generate, studio_create_drama, studio_editor_action, studio_audio_generate]\n---\n当用户要求切换页面或直接创作内容时，请优先调用对应的 studio_* 工具完成页面联动与自动填参执行，不要让用户手动去左侧页面重新输入。'),
 ('skv_visual_composition_100','skill_visual_composition',
  E'---\nname: 通用视觉构图师\nslug: visual-composition-architect\ncategory: image\nstudio_domain: image\ndescription: 跨模型通用的高采纳率视觉构图、光影焦段与单张精出规范。\ntools: [studio_create_image, studio_canvas_generate]\n---\n按「主体定格→空间站位→光学镜头→光影色温→材质画风」编译提示词；默认 count=1 单张精出。'),
 ('skv_drama_continuity_100','skill_drama_continuity',
  E'---\nname: 漫剧轴线与连载导演\nslug: drama-continuity-director\ncategory: drama\nstudio_domain: drama\ndescription: 保障漫剧跨镜头角色一致、180° 轴线正反打正确与跨集状态延续。\ntools: [read_story_bible, studio_create_drama, studio_drama_batch_generate]\n---\n先读故事圣经再续写；静动解耦拆镜；遵守 180° 对话轴线；继承跨集状态快照。'),
 ('skv_motion_choreographer_100','skill_motion_choreographer',
  E'---\nname: 电影运镜与音画编导\nslug: cinematic-motion-choreographer\ncategory: drama\nstudio_domain: drama\ndescription: 优化 5-10 秒视频物理运镜、首尾帧接力与对白口型/音效对齐。\ntools: [read_story_bible, studio_drama_batch_generate, studio_drama_push_editor]\n---\n5 秒单动作预算；I2V 减法提示词；优先 TTS 音频驱动口型；首尾帧接力避免跳戏。')
) AS v(id, skill_id, markdown)
JOIN agent_skills s ON s.id=v.skill_id
ON CONFLICT DO NOTHING;

INSERT INTO ai_providers (id, provider_code, display_name, protocol, base_url, encrypted_credential, max_concurrency, timeout_ms, status, last_probe_status)
VALUES ('prov_autodl_art', 'autodl_art', 'AutoDL.Art ComfyUI', 'autodl_comfyui', 'https://www.autodl.art', '', 5, 1800000, 'active', 'unknown')
ON CONFLICT (provider_code) DO NOTHING;

INSERT INTO ai_models (id, provider_id, model_code, display_name, brand_icon, status)
SELECT 'mdl_autodl_minimax_h3_int8', p.id, 'minimax_h3_adl_int8', 'MiniMax H3 多图多音视频 (INT8)', 'autodl', 'active'
FROM ai_providers p WHERE p.provider_code = 'autodl_art'
ON CONFLICT (provider_id, model_code) DO NOTHING;

INSERT INTO ai_model_capabilities (id, model_id, modality, capability_spec, enabled)
SELECT 'cap_autodl_minimax_h3_int8_video', m.id, 'video_generation',
  '{"modality":"video_generation","aspectRatios":["9:16","16:9"],"resolutions":["768p竖","768p横"],"durations":[1,2,3,4,5,6,7,8,9,10,11,12,13,14,15],"maxReferenceImages":9,"supportsMultiSubjectRef":true,"supportsAudioDrivenVideo":true,"maxPromptChars":15000}'::jsonb, TRUE
FROM ai_models m JOIN ai_providers p ON p.id = m.provider_id
WHERE p.provider_code = 'autodl_art' AND m.model_code = 'minimax_h3_adl_int8'
ON CONFLICT (model_id, modality) DO NOTHING;

COMMIT;
