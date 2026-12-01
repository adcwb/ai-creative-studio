package iam

import "time"

// Well-known system IDs seeded by 0001_iam.sql.
const (
	RootDepartmentID    = "dept_root"
	PendingDepartmentID = "dept_pending"

	RoleSuperAdminID     = "role_super_admin"
	RoleDeptManagerID    = "role_dept_manager"
	RoleSeniorDesignerID = "role_senior_designer"
	RoleDesignerID       = "role_designer"
	RoleReviewerID       = "role_reviewer"

	RoleSuperAdminCode = "super_admin"
	RoleDesignerCode   = "designer"
)

// DataScope defines the 5-level enterprise data visibility hierarchy.
type DataScope int

const (
	ScopeNone            DataScope = 0
	ScopeSelf            DataScope = 1
	ScopeGroup           DataScope = 2
	ScopeDept            DataScope = 3
	ScopeDeptAndChildren DataScope = 4
	ScopeAllPublic       DataScope = 5
)

// DataScopeDefinition describes a DataScope level for UI/OpenAPI catalogs.
type DataScopeDefinition struct {
	Level DataScope `json:"level"`
	Code  string    `json:"code"`
	Label string    `json:"label"`
}

// DataScopeDefinitions returns the canonical 5-level DataScope catalog.
func DataScopeDefinitions() []DataScopeDefinition {
	return []DataScopeDefinition{
		{Level: ScopeSelf, Code: "SELF", Label: "仅本人"},
		{Level: ScopeGroup, Code: "GROUP", Label: "所在项目组"},
		{Level: ScopeDept, Code: "DEPT", Label: "本部门"},
		{Level: ScopeDeptAndChildren, Code: "DEPT_AND_CHILDREN", Label: "本部门及子部门"},
		{Level: ScopeAllPublic, Code: "ALL_PUBLIC", Label: "全公司公开资产"},
	}
}

type UserStatus string

const (
	UserStatusPendingAssignment UserStatus = "pending_assignment"
	UserStatusActive            UserStatus = "active"
	UserStatusDisabled          UserStatus = "disabled"
	UserStatusLocked            UserStatus = "locked"
)

type AuthProvider string

const (
	AuthProviderLocal AuthProvider = "local"
	AuthProviderOIDC  AuthProvider = "oidc"
)

type DeptStatus string

const (
	DeptStatusActive   DeptStatus = "active"
	DeptStatusDisabled DeptStatus = "disabled"
)

type GroupMemberRole string

const (
	GroupMemberOwner  GroupMemberRole = "owner"
	GroupMemberLead   GroupMemberRole = "lead"
	GroupMemberMember GroupMemberRole = "member"
)

type ResourceType string

const (
	ResourceModelSlot ResourceType = "model_slot"
	ResourceModel     ResourceType = "model"
	ResourceSkill     ResourceType = "skill"
	ResourceMCPServer ResourceType = "mcp_server"
)

type GrantEffect string

const (
	GrantAllow GrantEffect = "allow"
	GrantDeny  GrantEffect = "deny"
)

type WorkspaceKind string

const (
	WorkspacePersonal WorkspaceKind = "personal"
	WorkspaceDept     WorkspaceKind = "dept"
	WorkspaceGroup    WorkspaceKind = "group"
)

type User struct {
	ID              string
	EmployeeNo      *string
	Username        string
	DisplayName     string
	Email           string
	AvatarURL       *string
	PrimaryDeptID   *string
	PrimaryDeptName *string
	PrimaryDeptPath string
	AuthProvider    AuthProvider
	ExternalSubject *string
	PasswordHash    string
	Status          UserStatus
	IsSuperAdmin    bool
	RoleIDs         []string
	RoleCodes       []string
	GroupIDs        []string
	LastLoginAt     *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type Department struct {
	ID              string     `json:"id"`
	ParentID        *string    `json:"parent_id"`
	AncestorsPath   string     `json:"ancestors_path"`
	Name            string     `json:"name"`
	LeaderUserID    *string    `json:"leader_user_id"`
	SortOrder       int        `json:"sort_order"`
	Status          DeptStatus `json:"status"`
	IsPendingBucket bool       `json:"-"`
	IsSystem        bool       `json:"-"`
	MemberCount     int        `json:"member_count"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

type Group struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Code        string     `json:"code"`
	Description string     `json:"description"`
	OwnerUserID *string    `json:"owner_user_id"`
	ArchivedAt  *time.Time `json:"archived_at"`
	MemberCount int        `json:"member_count"`
	RoleIDs     []string   `json:"role_ids"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type GroupMember struct {
	UserID      string          `json:"user_id"`
	DisplayName string          `json:"display_name"`
	Email       string          `json:"email"`
	EmployeeNo  *string         `json:"employee_no"`
	MemberRole  GroupMemberRole `json:"member_role"`
}

type GroupMemberAssignment struct {
	UserID     string          `json:"user_id"`
	MemberRole GroupMemberRole `json:"member_role"`
}

type RoleResourceGrant struct {
	ResourceType ResourceType `json:"resource_type"`
	ResourceKey  string       `json:"resource_key"`
	Effect       GrantEffect  `json:"effect"`
}

type Role struct {
	ID             string              `json:"id"`
	Code           string              `json:"code"`
	Name           string              `json:"name"`
	Description    string              `json:"description"`
	IsBuiltin      bool                `json:"is_builtin"`
	DataScope      DataScope           `json:"data_scope"`
	Permissions    []string            `json:"permissions"`
	ResourceGrants []RoleResourceGrant `json:"resource_grants"`
	CreatedAt      time.Time           `json:"created_at"`
	UpdatedAt      time.Time           `json:"updated_at"`
}

type Workspace struct {
	ID      string        `json:"id"`
	Name    string        `json:"name"`
	Kind    WorkspaceKind `json:"kind"`
	DeptID  *string       `json:"dept_id"`
	GroupID *string       `json:"group_id"`
	Role    *string       `json:"role"`
}

type Session struct {
	ID         string
	UserID     string
	TokenHash  string
	CSRFToken  string
	ExpiresAt  time.Time
	RevokedAt  *time.Time
	CreatedAt  time.Time
	LastSeenAt time.Time
}

type AuthSettings struct {
	RegistrationEnabled bool
	AllowedEmailDomains []string
	UpdatedAt           time.Time
}

type AuditLogEntry struct {
	ID          string         `json:"id"`
	ActorUserID string         `json:"actor_user_id"`
	ActorEmail  *string        `json:"actor_email"`
	Action      string         `json:"action"`
	TargetType  string         `json:"target_type"`
	TargetID    string         `json:"target_id"`
	Metadata    map[string]any `json:"metadata"`
	RequestID   string         `json:"request_id"`
	IPAddress   *string        `json:"ip_address"`
	CreatedAt   time.Time      `json:"created_at"`
}

// AuditEvent is an alias for AuditLogEntry for domain event recording.
type AuditEvent = AuditLogEntry

type PermissionCatalogItem struct {
	Code        string `json:"code"`
	Domain      string `json:"domain"`
	Resource    string `json:"resource"`
	Action      string `json:"action"`
	Description string `json:"description"`
	AdminOnly   bool   `json:"admin_only"`
}

var permissionCatalog = []PermissionCatalogItem{
	{Code: "menu:studio:home", Domain: "menu", Resource: "studio", Action: "home", Description: "访问创作灵感首页", AdminOnly: false},
	{Code: "menu:studio:image", Domain: "menu", Resource: "studio", Action: "image", Description: "访问图像创作工作台", AdminOnly: false},
	{Code: "menu:studio:canvas", Domain: "menu", Resource: "studio", Action: "canvas", Description: "访问无限设计画布", AdminOnly: false},
	{Code: "menu:studio:drama", Domain: "menu", Resource: "studio", Action: "drama", Description: "访问漫剧与短剧工坊", AdminOnly: false},
	{Code: "menu:studio:editor", Domain: "menu", Resource: "studio", Action: "editor", Description: "访问有声实时剪辑台", AdminOnly: false},
	{Code: "menu:studio:audio", Domain: "menu", Resource: "studio", Action: "audio", Description: "访问声音实验室", AdminOnly: false},
	{Code: "menu:studio:avatar", Domain: "menu", Resource: "studio", Action: "avatar", Description: "访问数字人演播厅（仅限系统管理员）", AdminOnly: true},
	{Code: "menu:admin:console", Domain: "menu", Resource: "admin", Action: "console", Description: "访问企业管理控制台", AdminOnly: true},
	{Code: "project:workspace:read", Domain: "project", Resource: "workspace", Action: "read", Description: "查看所属工作空间项目与资产", AdminOnly: false},
	{Code: "project:workspace:write", Domain: "project", Resource: "workspace", Action: "write", Description: "创建与编辑所属工作空间作品", AdminOnly: false},
	{Code: "project:workspace:review", Domain: "project", Resource: "workspace", Action: "review", Description: "批注与审片确认工作空间作品", AdminOnly: false},
	{Code: "asset:library:read", Domain: "asset", Resource: "library", Action: "read", Description: "浏览可见范围内的企业资产库", AdminOnly: false},
	{Code: "asset:library:write", Domain: "asset", Resource: "library", Action: "write", Description: "保存个人及项目组资产", AdminOnly: false},
	{Code: "asset:library:publish_dept", Domain: "asset", Resource: "library", Action: "publish_dept", Description: "向本部门公开资产库发布资产", AdminOnly: false},
	{Code: "asset:library:publish_company", Domain: "asset", Resource: "library", Action: "publish_company", Description: "向全公司公开资产库发布资产", AdminOnly: true},
	{Code: "catalog:model:execute", Domain: "catalog", Resource: "model", Action: "execute", Description: "调用已授权的模型槽位执行生成", AdminOnly: false},
	{Code: "catalog:model:manage", Domain: "catalog", Resource: "model", Action: "manage", Description: "配置供应商网关、GPU节点与模型能力目录", AdminOnly: true},
	{Code: "agent:skill:execute", Domain: "agent", Resource: "skill", Action: "execute", Description: "调用已发布的 SKILL.md 创作技能", AdminOnly: false},
	{Code: "agent:skill:publish", Domain: "agent", Resource: "skill", Action: "publish", Description: "编写与发布企业 SKILL.md 技能包", AdminOnly: true},
	{Code: "agent:mcp:manage", Domain: "agent", Resource: "mcp", Action: "manage", Description: "注册与管理企业 MCP Server 网关", AdminOnly: true},
	{Code: "iam:department:manage", Domain: "iam", Resource: "department", Action: "manage", Description: "维护企业部门树结构", AdminOnly: true},
	{Code: "iam:user:manage", Domain: "iam", Resource: "user", Action: "manage", Description: "分配员工部门、项目组、角色与状态", AdminOnly: true},
	{Code: "iam:group:manage", Domain: "iam", Resource: "group", Action: "manage", Description: "管理跨部门项目组及成员", AdminOnly: true},
	{Code: "iam:role:manage", Domain: "iam", Resource: "role", Action: "manage", Description: "配置角色权限矩阵与五级数据范围", AdminOnly: true},
	{Code: "iam:audit:read", Domain: "iam", Resource: "audit", Action: "read", Description: "查询 IAM 安全审计日志", AdminOnly: true},
	{Code: "avatar:studio:full_control", Domain: "avatar", Resource: "studio", Action: "full_control", Description: "数字人演播厅全权控制（仅限 super_admin）", AdminOnly: true},
}

// PermissionCatalog returns a copy of the canonical permission catalog.
func PermissionCatalog() []PermissionCatalogItem {
	out := make([]PermissionCatalogItem, len(permissionCatalog))
	copy(out, permissionCatalog)
	return out
}

// IsKnownPermission reports whether code exists in the canonical permission catalog.
func IsKnownPermission(code string) bool {
	for _, item := range permissionCatalog {
		if item.Code == code {
			return true
		}
	}
	return false
}
