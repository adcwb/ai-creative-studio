// Package iamapp implements Enterprise IAM, Org Tree, Cross-Dept Groups, 5-Level RBAC,
// Workspaces, and Avatar Admin-Lock use cases using pure domain types and Go stdlib.
package iamapp

import (
	"context"
	"encoding/json"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

// PasswordHasher abstracts Argon2id hashing and constant-time verification.
type PasswordHasher interface {
	Hash(password string) (string, error)
	Verify(password, encodedHash string) (bool, error)
}

// TokenGenerator abstracts cryptographically random URL-safe token generation.
type TokenGenerator interface {
	NewToken() (string, error)
}

// TokenHasher hashes raw session tokens before storage or lookup.
type TokenHasher func(raw string) string

// Clock abstracts time retrieval for deterministic testing.
type Clock interface {
	Now() time.Time
}

// Config configures authentication settings overrides, session lifetime, and rate limiting.
type Config struct {
	RegistrationEnabledOverride *bool
	AllowedEmailDomainsOverride []string
	SessionTTL                  time.Duration
	RateLimitWindow             time.Duration
	RateLimitMaxAttempts        int
}

// RequestMeta carries bounded request metadata from the transport layer.
type RequestMeta struct {
	RequestID string
	IPAddress string
}

// OptionalString distinguishes omitted JSON fields from explicit null or string values in PATCH payloads.
type OptionalString struct {
	Set   bool
	Value *string
}

func (o *OptionalString) UnmarshalJSON(data []byte) error {
	o.Set = true
	if string(data) == "null" {
		o.Value = nil
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	o.Value = &s
	return nil
}

// UserSummary matches the OpenAPI UserSummary schema.
type UserSummary struct {
	ID              string           `json:"id"`
	EmployeeNo      *string          `json:"employee_no"`
	Username        string           `json:"username"`
	DisplayName     string           `json:"display_name"`
	Email           string           `json:"email"`
	AvatarURL       *string          `json:"avatar_url"`
	PrimaryDeptID   *string          `json:"primary_dept_id"`
	PrimaryDeptName *string          `json:"primary_dept_name"`
	Status          iam.UserStatus   `json:"status"`
	AuthProvider    iam.AuthProvider `json:"auth_provider"`
	RoleCodes       []string         `json:"role_codes"`
	GroupIDs        []string         `json:"group_ids"`
	LastLoginAt     *time.Time       `json:"last_login_at"`
	CreatedAt       time.Time        `json:"created_at"`
}

// SessionPayload matches the OpenAPI SessionPayload schema.
type SessionPayload struct {
	Authenticated       bool            `json:"authenticated"`
	User                *UserSummary    `json:"user,omitempty"`
	Permissions         []string        `json:"permissions"`
	DataScope           iam.DataScope   `json:"data_scope"`
	IsSuperAdmin        bool            `json:"is_super_admin"`
	CSRFToken           string          `json:"csrf_token"`
	Workspaces          []iam.Workspace `json:"workspaces"`
	RegistrationEnabled bool            `json:"registration_enabled"`
	AllowedEmailDomains []string        `json:"allowed_email_domains"`
}

// ResolvedSession holds the authenticated user, session record, and computed access context.
type ResolvedSession struct {
	Session iam.Session
	User    iam.User
	Roles   []iam.Role
	Access  iam.EffectiveAccess
	Subject iam.SubjectContext
}

type RegisterInput struct {
	Email       string
	Password    string
	DisplayName string
	EmployeeNo  *string
}

type LoginInput struct {
	Identifier string
	Password   string
}

type ListDepartmentsFilter struct {
	Status          *iam.DeptStatus
	IncludeDisabled bool
}

type CreateDepartmentInput struct {
	ParentID     *string
	Name         string
	LeaderUserID *string
	SortOrder    int
}

type UpdateDepartmentInput struct {
	ParentID     OptionalString
	Name         *string
	LeaderUserID OptionalString
	SortOrder    *int
	Status       *iam.DeptStatus
}

type ListUsersFilter struct {
	DeptID string
	Status *iam.UserStatus
	Query  string
}

type UpdateUserAssignmentInput struct {
	PrimaryDeptID OptionalString
	RoleIDs       *[]string
	GroupIDs      *[]string
	Status        *iam.UserStatus
	DisplayName   *string
	EmployeeNo    OptionalString
}

type ListGroupsFilter struct {
	IncludeArchived bool
}

type CreateGroupInput struct {
	Name        string
	Code        string
	Description string
	OwnerUserID *string
	RoleIDs     []string
}

type UpdateGroupInput struct {
	Name        *string
	Description *string
	OwnerUserID OptionalString
	Archived    *bool
	RoleIDs     *[]string
}

type CreateRoleInput struct {
	Code           string
	Name           string
	Description    string
	DataScope      iam.DataScope
	Permissions    []string
	ResourceGrants []iam.RoleResourceGrant
}

type UpdateRoleInput struct {
	Name           *string
	Description    *string
	DataScope      *iam.DataScope
	Permissions    *[]string
	ResourceGrants *[]iam.RoleResourceGrant
}

type ListAuditLogsFilter struct {
	Action      string
	ActorUserID string
	Limit       int
	Offset      int
}

type PermissionCatalogResponse struct {
	Permissions []iam.PermissionCatalogItem `json:"permissions"`
	DataScopes  []iam.DataScopeDefinition   `json:"data_scopes"`
}

// RegisterSelfParams contains validated registration parameters for atomic persistence.
type RegisterSelfParams struct {
	UserID        string
	Username      string
	Email         string
	DisplayName   string
	EmployeeNo    *string
	PasswordHash  string
	WorkspaceID   string
	WorkspaceName string
	Session       iam.Session
	Audit         iam.AuditLogEntry
}

// Repository defines the transactional persistence boundary required by iamapp.
type Repository interface {
	GetAuthSettings(ctx context.Context) (iam.AuthSettings, error)

	RegisterSelf(ctx context.Context, params RegisterSelfParams) (*iam.User, []iam.Role, []iam.Workspace, error)
	GetUserByIdentifier(ctx context.Context, identifier string) (*iam.User, []iam.Role, error)
	GetUserByID(ctx context.Context, userID string) (*iam.User, []iam.Role, error)
	CreateSession(ctx context.Context, sess iam.Session, updateLastLogin bool) error
	GetSessionByTokenHash(ctx context.Context, tokenHash string) (*iam.Session, *iam.User, []iam.Role, error)
	RevokeSession(ctx context.Context, sessionID string, revokedAt time.Time) error

	ListWorkspacesForUser(ctx context.Context, userID string) ([]iam.Workspace, error)

	ListDepartments(ctx context.Context, filter ListDepartmentsFilter) ([]iam.Department, error)
	GetDepartment(ctx context.Context, id string) (*iam.Department, error)
	CreateDepartment(ctx context.Context, dept iam.Department, workspaceName string, audit iam.AuditLogEntry) (*iam.Department, error)
	UpdateDepartmentTree(ctx context.Context, id string, updater func(current iam.Department, parent *iam.Department) (iam.Department, error), targetParentID *string, workspaceName *string, audit iam.AuditLogEntry) (*iam.Department, error)
	DeleteDepartment(ctx context.Context, id string, audit iam.AuditLogEntry) error

	ListUsers(ctx context.Context, filter ListUsersFilter) ([]iam.User, int, error)
	CountActiveSuperAdmins(ctx context.Context, excludeUserID string) (int, error)
	UpdateUserAssignment(ctx context.Context, userID string, input UpdateUserAssignmentInput, audit iam.AuditLogEntry) (*iam.User, error)

	ListGroups(ctx context.Context, filter ListGroupsFilter) ([]iam.Group, error)
	GetGroup(ctx context.Context, id string) (*iam.Group, error)
	CreateGroup(ctx context.Context, group iam.Group, roleIDs []string, workspaceName string, audit iam.AuditLogEntry) (*iam.Group, error)
	UpdateGroup(ctx context.Context, id string, input UpdateGroupInput, archivedAt *time.Time, updateArchived bool, audit iam.AuditLogEntry) (*iam.Group, error)
	ListGroupMembers(ctx context.Context, groupID string) ([]iam.GroupMember, error)
	ReplaceGroupMembers(ctx context.Context, groupID string, members []iam.GroupMemberAssignment, audit iam.AuditLogEntry) ([]iam.GroupMember, error)

	ListRoles(ctx context.Context) ([]iam.Role, error)
	GetRole(ctx context.Context, id string) (*iam.Role, error)
	CreateRole(ctx context.Context, role iam.Role, audit iam.AuditLogEntry) (*iam.Role, error)
	UpdateRole(ctx context.Context, id string, input UpdateRoleInput, audit iam.AuditLogEntry) (*iam.Role, error)

	ListAuditLogs(ctx context.Context, filter ListAuditLogsFilter) ([]iam.AuditLogEntry, int, error)
	WriteAuditLog(ctx context.Context, entry iam.AuditLogEntry) error
}
