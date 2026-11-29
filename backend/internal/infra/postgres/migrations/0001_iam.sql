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
