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
