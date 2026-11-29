package postgres

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/iamapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const bootstrapLockID int64 = 728219202

var (
	ErrAlreadyInitialized = errors.New("postgres: database already initialized with existing users")
	ErrSchemaNotMigrated  = errors.New("postgres: IAM schema/seeds missing; run studio-admin migrate first")
)

var _ iamapp.Repository = (*IAMRepo)(nil)

// IAMRepo provides PostgreSQL-backed transactional persistence for IAM, RBAC, Workspaces, and Audit Logs.
type IAMRepo struct {
	pool *pgxpool.Pool
}

// NewIAMRepo constructs an IAMRepo backed by pool.
func NewIAMRepo(pool *pgxpool.Pool) *IAMRepo {
	return &IAMRepo{pool: pool}
}

// BootstrapAdminInput carries validated arguments for initial super_admin creation.
type BootstrapAdminInput struct {
	Email        string
	DisplayName  string
	EmployeeNo   *string
	PasswordHash string
}

func newRepoID(prefix string) string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return prefix + "_" + hex.EncodeToString(b[:])
}

func deriveBootstrapUsername(email, userID string) string {
	local, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(email)), "@")
	var b strings.Builder
	for i := 0; i < len(local) && b.Len() < 32; i++ {
		c := local[i]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' || c == '-' {
			b.WriteByte(c)
		} else if c == '.' {
			b.WriteByte('_')
		}
	}
	prefix := b.String()
	if prefix == "" {
		prefix = "admin"
	}
	suffix := userID
	if len(suffix) > 6 {
		suffix = suffix[len(suffix)-6:]
	}
	return prefix + "_" + suffix
}

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

func mapPgError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return iam.NewError(404, "not_found", "目标记录不存在")
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			switch pgErr.ConstraintName {
			case "idx_iam_users_email_lower":
				return iam.NewFieldError(409, "email_already_exists", "该邮箱已注册", "email")
			case "idx_iam_users_employee_no":
				return iam.NewFieldError(409, "conflict", "该工号已被绑定", "employee_no")
			case "iam_groups_code_key":
				return iam.NewFieldError(409, "conflict", "项目组编码已存在", "code")
			case "iam_roles_code_key":
				return iam.NewFieldError(409, "conflict", "角色编码已存在", "code")
			case "idx_iam_departments_parent_name":
				return iam.NewFieldError(409, "conflict", "同级下已存在同名部门", "name")
			default:
				return iam.NewError(409, "conflict", "数据已存在或发生唯一性冲突")
			}
		case "23503":
			return iam.NewError(400, "invalid_input", "关联目标不存在")
		case "23514":
			return iam.NewError(400, "invalid_input", "输入值不满足约束条件")
		}
	}
	return iam.NewError(500, "storage_error", "数据库读写失败")
}

// BootstrapAdmin atomically creates the sole initial super_admin user on an empty iam_users table.
func (r *IAMRepo) BootstrapAdmin(ctx context.Context, input BootstrapAdminInput) (*iam.User, error) {
	if r.pool == nil {
		return nil, ErrPoolUnavailable
	}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, mapPgError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, bootstrapLockID); err != nil {
		return nil, fmt.Errorf("acquire bootstrap lock: %w", err)
	}

	var userCount int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM iam_users`).Scan(&userCount); err != nil {
		return nil, fmt.Errorf("count iam_users: %w", err)
	}
	if userCount > 0 {
		return nil, ErrAlreadyInitialized
	}

	var rootExists, roleExists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM iam_departments WHERE id = $1)`, iam.RootDepartmentID).Scan(&rootExists); err != nil {
		return nil, err
	}
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM iam_roles WHERE id = $1)`, iam.RoleSuperAdminID).Scan(&roleExists); err != nil {
		return nil, err
	}
	if !rootExists || !roleExists {
		return nil, ErrSchemaNotMigrated
	}

	now := time.Now().UTC()
	userID := newRepoID("usr")
	username := deriveBootstrapUsername(input.Email, userID)

	if _, err := tx.Exec(ctx, `
		INSERT INTO iam_users (
			id, employee_no, username, display_name, email, primary_dept_id,
			auth_provider, password_hash, status, is_super_admin, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, 'local', $7, 'active', TRUE, $8, $8)
	`, userID, input.EmployeeNo, username, input.DisplayName, input.Email, iam.RootDepartmentID, input.PasswordHash, now); err != nil {
		return nil, mapPgError(err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO iam_user_roles (user_id, role_id, created_at)
		VALUES ($1, $2, $3)
	`, userID, iam.RoleSuperAdminID, now); err != nil {
		return nil, mapPgError(err)
	}

	wsID := newRepoID("ws")
	if _, err := tx.Exec(ctx, `
		INSERT INTO iam_workspaces (id, name, kind, owner_user_id, created_at, updated_at)
		VALUES ($1, $2, 'personal', $3, $4, $4)
	`, wsID, input.DisplayName+" 的个人空间", userID, now); err != nil {
		return nil, mapPgError(err)
	}

	audit := iam.AuditLogEntry{
		ID:          newRepoID("aud"),
		ActorUserID: userID,
		ActorEmail:  &input.Email,
		Action:      "iam.bootstrap_admin",
		TargetType:  "user",
		TargetID:    userID,
		Metadata:    map[string]any{"role": iam.RoleSuperAdminCode, "dept_id": iam.RootDepartmentID},
		RequestID:   "cli_bootstrap",
		CreatedAt:   now,
	}
	if err := insertAuditLogTx(ctx, tx, audit); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, mapPgError(err)
	}

	u, _, err := r.GetUserByID(ctx, userID)
	return u, err
}

func (r *IAMRepo) GetAuthSettings(ctx context.Context) (iam.AuthSettings, error) {
	var out iam.AuthSettings
	err := r.pool.QueryRow(ctx, `
		SELECT registration_enabled, allowed_email_domains, updated_at
		FROM iam_auth_settings
		WHERE singleton = TRUE
	`).Scan(&out.RegistrationEnabled, &out.AllowedEmailDomains, &out.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return iam.AuthSettings{RegistrationEnabled: true, AllowedEmailDomains: []string{}}, nil
		}
		return iam.AuthSettings{}, mapPgError(err)
	}
	if out.AllowedEmailDomains == nil {
		out.AllowedEmailDomains = []string{}
	}
	return out, nil
}

func (r *IAMRepo) RegisterSelf(ctx context.Context, params iamapp.RegisterSelfParams) (*iam.User, []iam.Role, []iam.Workspace, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, nil, nil, mapPgError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	now := params.Session.CreatedAt
	if _, err := tx.Exec(ctx, `
		INSERT INTO iam_users (
			id, employee_no, username, display_name, email, primary_dept_id,
			auth_provider, password_hash, status, is_super_admin, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, 'local', $7, 'pending_assignment', FALSE, $8, $8)
	`, params.UserID, params.EmployeeNo, params.Username, params.DisplayName, params.Email, iam.PendingDepartmentID, params.PasswordHash, now); err != nil {
		return nil, nil, nil, mapPgError(err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO iam_user_roles (user_id, role_id, created_at)
		VALUES ($1, $2, $3)
	`, params.UserID, iam.RoleDesignerID, now); err != nil {
		return nil, nil, nil, mapPgError(err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO iam_workspaces (id, name, kind, owner_user_id, created_at, updated_at)
		VALUES ($1, $2, 'personal', $3, $4, $4)
	`, params.WorkspaceID, params.WorkspaceName, params.UserID, now); err != nil {
		return nil, nil, nil, mapPgError(err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO iam_sessions (id, user_id, token_hash, csrf_token, expires_at, created_at, last_seen_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, params.Session.ID, params.Session.UserID, params.Session.TokenHash, params.Session.CSRFToken, params.Session.ExpiresAt, params.Session.CreatedAt, params.Session.LastSeenAt); err != nil {
		return nil, nil, nil, mapPgError(err)
	}

	if err := insertAuditLogTx(ctx, tx, params.Audit); err != nil {
		return nil, nil, nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, nil, nil, mapPgError(err)
	}

	user, roles, err := r.GetUserByID(ctx, params.UserID)
	if err != nil {
		return nil, nil, nil, err
	}
	workspaces, err := r.ListWorkspacesForUser(ctx, params.UserID)
	if err != nil {
		return nil, nil, nil, err
	}
	return user, roles, workspaces, nil
}

func (r *IAMRepo) GetUserByIdentifier(ctx context.Context, identifier string) (*iam.User, []iam.Role, error) {
	var userID string
	err := r.pool.QueryRow(ctx, `
		SELECT id
		FROM iam_users
		WHERE LOWER(email) = LOWER($1) OR username = $1 OR employee_no = $1
		LIMIT 1
	`, identifier).Scan(&userID)
	if err != nil {
		return nil, nil, mapPgError(err)
	}
	return r.GetUserByID(ctx, userID)
}

func (r *IAMRepo) GetUserByID(ctx context.Context, userID string) (*iam.User, []iam.Role, error) {
	u, err := loadUserRow(ctx, r.pool, userID)
	if err != nil {
		return nil, nil, err
	}
	roles, err := loadEffectiveRolesForUser(ctx, r.pool, userID)
	if err != nil {
		return nil, nil, err
	}
	return u, roles, nil
}

func (r *IAMRepo) CreateSession(ctx context.Context, sess iam.Session, updateLastLogin bool) error {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return mapPgError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		INSERT INTO iam_sessions (id, user_id, token_hash, csrf_token, expires_at, created_at, last_seen_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, sess.ID, sess.UserID, sess.TokenHash, sess.CSRFToken, sess.ExpiresAt, sess.CreatedAt, sess.LastSeenAt); err != nil {
		return mapPgError(err)
	}
	if updateLastLogin {
		if _, err := tx.Exec(ctx, `
			UPDATE iam_users SET last_login_at = $1, updated_at = $1 WHERE id = $2
		`, sess.CreatedAt, sess.UserID); err != nil {
			return mapPgError(err)
		}
	}
	return mapPgError(tx.Commit(ctx))
}

func (r *IAMRepo) GetSessionByTokenHash(ctx context.Context, tokenHash string) (*iam.Session, *iam.User, []iam.Role, error) {
	var s iam.Session
	err := r.pool.QueryRow(ctx, `
		SELECT id, user_id, token_hash, csrf_token, expires_at, revoked_at, created_at, last_seen_at
		FROM iam_sessions
		WHERE token_hash = $1
	`, tokenHash).Scan(&s.ID, &s.UserID, &s.TokenHash, &s.CSRFToken, &s.ExpiresAt, &s.RevokedAt, &s.CreatedAt, &s.LastSeenAt)
	if err != nil {
		return nil, nil, nil, mapPgError(err)
	}
	u, roles, err := r.GetUserByID(ctx, s.UserID)
	if err != nil {
		return nil, nil, nil, err
	}
	return &s, u, roles, nil
}

func (r *IAMRepo) RevokeSession(ctx context.Context, sessionID string, revokedAt time.Time) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE iam_sessions SET revoked_at = $1 WHERE id = $2 AND revoked_at IS NULL
	`, revokedAt, sessionID)
	return mapPgError(err)
}

func (r *IAMRepo) ListWorkspacesForUser(ctx context.Context, userID string) ([]iam.Workspace, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT w.id, w.name, w.kind, w.dept_id, w.group_id, 'owner'::text AS role
		FROM iam_workspaces w
		WHERE w.kind = 'personal' AND w.owner_user_id = $1

		UNION ALL

		SELECT w.id, w.name, w.kind, w.dept_id, w.group_id, NULL::text AS role
		FROM iam_workspaces w
		JOIN iam_users u ON u.primary_dept_id = w.dept_id
		JOIN iam_departments d ON d.id = w.dept_id
		WHERE w.kind = 'dept' AND u.id = $1 AND d.is_pending_bucket = FALSE AND d.status = 'active'

		UNION ALL

		SELECT w.id, w.name, w.kind, w.dept_id, w.group_id, gm.member_role AS role
		FROM iam_workspaces w
		JOIN iam_groups g ON g.id = w.group_id
		JOIN iam_group_members gm ON gm.group_id = g.id
		WHERE w.kind = 'group' AND gm.user_id = $1 AND g.archived_at IS NULL
	`, userID)
	if err != nil {
		return nil, mapPgError(err)
	}
	defer rows.Close()

	out := []iam.Workspace{}
	for rows.Next() {
		var ws iam.Workspace
		if err := rows.Scan(&ws.ID, &ws.Name, &ws.Kind, &ws.DeptID, &ws.GroupID, &ws.Role); err != nil {
			return nil, mapPgError(err)
		}
		out = append(out, ws)
	}
	return out, mapPgError(rows.Err())
}

type rowQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func loadUserRow(ctx context.Context, q rowQuerier, userID string) (*iam.User, error) {
	var u iam.User
	var deptPath *string
	err := q.QueryRow(ctx, `
		SELECT u.id, u.employee_no, u.username, u.display_name, u.email, u.avatar_url,
		       u.primary_dept_id, d.name, d.ancestors_path, u.auth_provider, u.external_subject,
		       u.password_hash, u.status, u.is_super_admin, u.last_login_at, u.created_at, u.updated_at
		FROM iam_users u
		LEFT JOIN iam_departments d ON d.id = u.primary_dept_id
		WHERE u.id = $1
	`, userID).Scan(
		&u.ID, &u.EmployeeNo, &u.Username, &u.DisplayName, &u.Email, &u.AvatarURL,
		&u.PrimaryDeptID, &u.PrimaryDeptName, &deptPath, &u.AuthProvider, &u.ExternalSubject,
		&u.PasswordHash, &u.Status, &u.IsSuperAdmin, &u.LastLoginAt, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		return nil, mapPgError(err)
	}
	if deptPath != nil {
		u.PrimaryDeptPath = *deptPath
	}
	u.RoleIDs, u.RoleCodes, err = loadUserDirectRoleRefs(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	u.GroupIDs, err = loadUserGroupIDs(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func loadUserDirectRoleRefs(ctx context.Context, q rowQuerier, userID string) ([]string, []string, error) {
	rows, err := q.Query(ctx, `
		SELECT r.id, r.code
		FROM iam_user_roles ur
		JOIN iam_roles r ON r.id = ur.role_id
		WHERE ur.user_id = $1
		ORDER BY r.code
	`, userID)
	if err != nil {
		return nil, nil, mapPgError(err)
	}
	defer rows.Close()
	ids := []string{}
	codes := []string{}
	for rows.Next() {
		var id, code string
		if err := rows.Scan(&id, &code); err != nil {
			return nil, nil, mapPgError(err)
		}
		ids = append(ids, id)
		codes = append(codes, code)
	}
	return ids, codes, mapPgError(rows.Err())
}

func loadUserGroupIDs(ctx context.Context, q rowQuerier, userID string) ([]string, error) {
	rows, err := q.Query(ctx, `
		SELECT gm.group_id
		FROM iam_group_members gm
		JOIN iam_groups g ON g.id = gm.group_id
		WHERE gm.user_id = $1 AND g.archived_at IS NULL
		ORDER BY gm.group_id
	`, userID)
	if err != nil {
		return nil, mapPgError(err)
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var gid string
		if err := rows.Scan(&gid); err != nil {
			return nil, mapPgError(err)
		}
		ids = append(ids, gid)
	}
	return ids, mapPgError(rows.Err())
}

func loadEffectiveRolesForUser(ctx context.Context, q rowQuerier, userID string) ([]iam.Role, error) {
	rows, err := q.Query(ctx, `
		SELECT DISTINCT r.id, r.code, r.name, r.description, r.is_builtin, r.data_scope, r.created_at, r.updated_at
		FROM iam_roles r
		WHERE r.id IN (
			SELECT ur.role_id FROM iam_user_roles ur WHERE ur.user_id = $1
			UNION
			SELECT gr.role_id
			FROM iam_group_roles gr
			JOIN iam_group_members gm ON gm.group_id = gr.group_id
			JOIN iam_groups g ON g.id = gr.group_id
			WHERE gm.user_id = $1 AND g.archived_at IS NULL
		)
		ORDER BY r.code
	`, userID)
	if err != nil {
		return nil, mapPgError(err)
	}
	defer rows.Close()
	return scanRolesAndDetails(ctx, q, rows)
}

func scanRolesAndDetails(ctx context.Context, q rowQuerier, rows pgx.Rows) ([]iam.Role, error) {
	roles := []iam.Role{}
	for rows.Next() {
		var r iam.Role
		if err := rows.Scan(&r.ID, &r.Code, &r.Name, &r.Description, &r.IsBuiltin, &r.DataScope, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, mapPgError(err)
		}
		r.Permissions = []string{}
		r.ResourceGrants = []iam.RoleResourceGrant{}
		roles = append(roles, r)
	}
	if err := rows.Err(); err != nil {
		return nil, mapPgError(err)
	}
	rows.Close()

	for i := range roles {
		pRows, err := q.Query(ctx, `SELECT permission_code FROM iam_role_permissions WHERE role_id = $1 ORDER BY permission_code`, roles[i].ID)
		if err != nil {
			return nil, mapPgError(err)
		}
		for pRows.Next() {
			var code string
			if err := pRows.Scan(&code); err != nil {
				pRows.Close()
				return nil, mapPgError(err)
			}
			roles[i].Permissions = append(roles[i].Permissions, code)
		}
		if err := pRows.Err(); err != nil {
			pRows.Close()
			return nil, mapPgError(err)
		}
		pRows.Close()

		gRows, err := q.Query(ctx, `SELECT resource_type, resource_key, effect FROM iam_role_resource_grants WHERE role_id = $1 ORDER BY resource_type, resource_key`, roles[i].ID)
		if err != nil {
			return nil, mapPgError(err)
		}
		for gRows.Next() {
			var g iam.RoleResourceGrant
			if err := gRows.Scan(&g.ResourceType, &g.ResourceKey, &g.Effect); err != nil {
				gRows.Close()
				return nil, mapPgError(err)
			}
			roles[i].ResourceGrants = append(roles[i].ResourceGrants, g)
		}
		if err := gRows.Err(); err != nil {
			gRows.Close()
			return nil, mapPgError(err)
		}
		gRows.Close()
	}
	return roles, nil
}

func insertAuditLogTx(ctx context.Context, tx pgx.Tx, entry iam.AuditLogEntry) error {
	meta := entry.Metadata
	if meta == nil {
		meta = map[string]any{}
	}
	rawMeta, err := json.Marshal(meta)
	if err != nil {
		rawMeta = []byte("{}")
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO iam_audit_logs (
			id, actor_user_id, actor_email, action, target_type, target_id, metadata_json, request_id, ip_address, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb, $8, $9, $10)
	`, entry.ID, entry.ActorUserID, entry.ActorEmail, entry.Action, entry.TargetType, entry.TargetID, string(rawMeta), entry.RequestID, entry.IPAddress, entry.CreatedAt)
	return mapPgError(err)
}
