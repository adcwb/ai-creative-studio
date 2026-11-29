package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/iamapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/envelope"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func (r *IAMRepo) ListDepartments(ctx context.Context, filter iamapp.ListDepartmentsFilter) ([]iam.Department, error) {
	query := `
		SELECT d.id, d.parent_id, d.ancestors_path, d.name, d.leader_user_id, d.sort_order,
		       d.status, d.is_pending_bucket, d.is_system, d.created_at, d.updated_at,
		       COUNT(u.id)::int AS member_count
		FROM iam_departments d
		LEFT JOIN iam_users u ON u.primary_dept_id = d.id
	`
	var args []any
	var where []string
	if filter.Status != nil {
		args = append(args, string(*filter.Status))
		where = append(where, fmt.Sprintf("d.status = $%d", len(args)))
	} else if !filter.IncludeDisabled {
		where = append(where, "d.status = 'active'")
	}
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " GROUP BY d.id ORDER BY d.sort_order ASC, d.ancestors_path ASC"

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, mapPgError(err)
	}
	defer rows.Close()

	out := []iam.Department{}
	for rows.Next() {
		var d iam.Department
		if err := rows.Scan(
			&d.ID, &d.ParentID, &d.AncestorsPath, &d.Name, &d.LeaderUserID, &d.SortOrder,
			&d.Status, &d.IsPendingBucket, &d.IsSystem, &d.CreatedAt, &d.UpdatedAt, &d.MemberCount,
		); err != nil {
			return nil, mapPgError(err)
		}
		out = append(out, d)
	}
	return out, mapPgError(rows.Err())
}

func (r *IAMRepo) GetDepartment(ctx context.Context, id string) (*iam.Department, error) {
	var d iam.Department
	err := r.pool.QueryRow(ctx, `
		SELECT d.id, d.parent_id, d.ancestors_path, d.name, d.leader_user_id, d.sort_order,
		       d.status, d.is_pending_bucket, d.is_system, d.created_at, d.updated_at,
		       (SELECT COUNT(*)::int FROM iam_users u WHERE u.primary_dept_id = d.id)
		FROM iam_departments d
		WHERE d.id = $1
	`, id).Scan(
		&d.ID, &d.ParentID, &d.AncestorsPath, &d.Name, &d.LeaderUserID, &d.SortOrder,
		&d.Status, &d.IsPendingBucket, &d.IsSystem, &d.CreatedAt, &d.UpdatedAt, &d.MemberCount,
	)
	if err != nil {
		return nil, mapPgError(err)
	}
	return &d, nil
}

func (r *IAMRepo) CreateDepartment(ctx context.Context, dept iam.Department, workspaceName string, audit iam.AuditLogEntry) (*iam.Department, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, mapPgError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		INSERT INTO iam_departments (
			id, parent_id, ancestors_path, name, leader_user_id, sort_order, status, is_pending_bucket, is_system, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
	`, dept.ID, dept.ParentID, dept.AncestorsPath, dept.Name, dept.LeaderUserID, dept.SortOrder, dept.Status, dept.IsPendingBucket, dept.IsSystem, dept.CreatedAt, dept.UpdatedAt); err != nil {
		return nil, mapPgError(err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO iam_workspaces (id, name, kind, dept_id, created_at, updated_at)
		VALUES ($1, $2, 'dept', $3, $4, $4)
	`, newRepoID("ws"), workspaceName, dept.ID, dept.CreatedAt); err != nil {
		return nil, mapPgError(err)
	}

	if err := insertAuditLogTx(ctx, tx, audit); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, mapPgError(err)
	}
	return r.GetDepartment(ctx, dept.ID)
}

func (r *IAMRepo) UpdateDepartmentTree(ctx context.Context, id string, updater func(current iam.Department, parent *iam.Department) (iam.Department, error), targetParentID *string, workspaceName *string, audit iam.AuditLogEntry) (*iam.Department, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, mapPgError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var current iam.Department
	if err := tx.QueryRow(ctx, `
		SELECT id, parent_id, ancestors_path, name, leader_user_id, sort_order, status, is_pending_bucket, is_system, created_at, updated_at
		FROM iam_departments
		WHERE id = $1
		FOR UPDATE
	`, id).Scan(
		&current.ID, &current.ParentID, &current.AncestorsPath, &current.Name, &current.LeaderUserID, &current.SortOrder,
		&current.Status, &current.IsPendingBucket, &current.IsSystem, &current.CreatedAt, &current.UpdatedAt,
	); err != nil {
		return nil, mapPgError(err)
	}

	var parent *iam.Department
	if targetParentID != nil {
		var p iam.Department
		if err := tx.QueryRow(ctx, `
			SELECT id, parent_id, ancestors_path, name, leader_user_id, sort_order, status, is_pending_bucket, is_system, created_at, updated_at
			FROM iam_departments
			WHERE id = $1
			FOR UPDATE
		`, *targetParentID).Scan(
			&p.ID, &p.ParentID, &p.AncestorsPath, &p.Name, &p.LeaderUserID, &p.SortOrder,
			&p.Status, &p.IsPendingBucket, &p.IsSystem, &p.CreatedAt, &p.UpdatedAt,
		); err != nil {
			return nil, mapPgError(err)
		}
		parent = &p
	}

	updated, err := updater(current, parent)
	if err != nil {
		return nil, err
	}

	if updated.Status == iam.DeptStatusDisabled {
		var activeChildCount int
		if err := tx.QueryRow(ctx, `
			SELECT COUNT(*)
			FROM iam_departments
			WHERE ancestors_path LIKE $1 ESCAPE '\' AND id <> $2 AND status = 'active'
		`, escapeLike(current.AncestorsPath)+"%", updated.ID).Scan(&activeChildCount); err != nil {
			return nil, mapPgError(err)
		}
		if activeChildCount > 0 {
			return nil, iam.NewFieldError(409, "conflict", "该部门下仍有启用中的子部门，请先禁用或迁移子部门", "status")
		}
	}
	if updated.Status == iam.DeptStatusActive && updated.ParentID != nil && parent == nil {
		var parentStatus string
		if err := tx.QueryRow(ctx, `SELECT status FROM iam_departments WHERE id = $1 FOR SHARE`, *updated.ParentID).Scan(&parentStatus); err != nil {
			return nil, mapPgError(err)
		}
		if parentStatus == string(iam.DeptStatusDisabled) {
			return nil, iam.NewFieldError(409, "conflict", "上级部门已禁用，无法启用子部门", "status")
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE iam_departments
		SET parent_id = $1, ancestors_path = $2, name = $3, leader_user_id = $4, sort_order = $5, status = $6, updated_at = $7
		WHERE id = $8
	`, updated.ParentID, updated.AncestorsPath, updated.Name, updated.LeaderUserID, updated.SortOrder, updated.Status, updated.UpdatedAt, updated.ID); err != nil {
		return nil, mapPgError(err)
	}

	if updated.AncestorsPath != current.AncestorsPath {
		if _, err := tx.Exec(ctx, `
			UPDATE iam_departments
			SET ancestors_path = $1 || SUBSTRING(ancestors_path FROM CHAR_LENGTH($2) + 1),
			    updated_at = $3
			WHERE ancestors_path LIKE $4 ESCAPE '\' AND id <> $5
		`, updated.AncestorsPath, current.AncestorsPath, updated.UpdatedAt, escapeLike(current.AncestorsPath)+"%", updated.ID); err != nil {
			return nil, mapPgError(err)
		}
	}

	if workspaceName != nil {
		if _, err := tx.Exec(ctx, `
			UPDATE iam_workspaces SET name = $1, updated_at = $2 WHERE kind = 'dept' AND dept_id = $3
		`, *workspaceName, updated.UpdatedAt, updated.ID); err != nil {
			return nil, mapPgError(err)
		}
	}

	if err := insertAuditLogTx(ctx, tx, audit); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, mapPgError(err)
	}
	return r.GetDepartment(ctx, updated.ID)
}

func (r *IAMRepo) DeleteDepartment(ctx context.Context, id string, audit iam.AuditLogEntry) error {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return mapPgError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var isPending, isSystem bool
	if err := tx.QueryRow(ctx, `SELECT is_pending_bucket, is_system FROM iam_departments WHERE id = $1 FOR UPDATE`, id).Scan(&isPending, &isSystem); err != nil {
		return mapPgError(err)
	}
	if isPending || isSystem {
		return iam.NewError(409, "department_not_empty", "系统内置部门不可删除")
	}

	var childCount, memberCount int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM iam_departments WHERE parent_id = $1`, id).Scan(&childCount); err != nil {
		return mapPgError(err)
	}
	if childCount > 0 {
		return iam.NewError(409, "department_not_empty", "该部门下仍存在子部门，请先迁移或删除子部门")
	}
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM iam_users WHERE primary_dept_id = $1`, id).Scan(&memberCount); err != nil {
		return mapPgError(err)
	}
	if memberCount > 0 {
		return iam.NewError(409, "department_not_empty", "该部门下仍存在成员，请先迁移成员部门")
	}

	if _, err := tx.Exec(ctx, `DELETE FROM iam_departments WHERE id = $1`, id); err != nil {
		return mapPgError(err)
	}
	if err := insertAuditLogTx(ctx, tx, audit); err != nil {
		return err
	}
	return mapPgError(tx.Commit(ctx))
}

func (r *IAMRepo) ListUsers(ctx context.Context, filter iamapp.ListUsersFilter) ([]iam.User, int, error) {
	var where []string
	var args []any
	if filter.DeptID != "" {
		args = append(args, filter.DeptID)
		where = append(where, fmt.Sprintf("u.primary_dept_id = $%d", len(args)))
	}
	if filter.Status != nil {
		args = append(args, string(*filter.Status))
		where = append(where, fmt.Sprintf("u.status = $%d", len(args)))
	}
	if filter.Query != "" {
		args = append(args, "%"+escapeLike(filter.Query)+"%")
		p := len(args)
		where = append(where, fmt.Sprintf("(u.display_name ILIKE $%d ESCAPE '\\' OR u.email ILIKE $%d ESCAPE '\\' OR u.username ILIKE $%d ESCAPE '\\' OR COALESCE(u.employee_no, '') ILIKE $%d ESCAPE '\\')", p, p, p, p))
	}
	clause := ""
	if len(where) > 0 {
		clause = " WHERE " + strings.Join(where, " AND ")
	}

	var total int
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM iam_users u`+clause, args...).Scan(&total); err != nil {
		return nil, 0, mapPgError(err)
	}

	rows, err := r.pool.Query(ctx, `SELECT u.id FROM iam_users u`+clause+` ORDER BY u.created_at DESC`, args...)
	if err != nil {
		return nil, 0, mapPgError(err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, 0, mapPgError(err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, mapPgError(err)
	}
	rows.Close()

	out := make([]iam.User, 0, len(ids))
	for _, id := range ids {
		u, err := loadUserRow(ctx, r.pool, id)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *u)
	}
	return out, total, nil
}

func (r *IAMRepo) CountActiveSuperAdmins(ctx context.Context, excludeUserID string) (int, error) {
	var count int
	err := r.pool.QueryRow(ctx, `
		SELECT COUNT(DISTINCT u.id)
		FROM iam_users u
		LEFT JOIN iam_user_roles ur ON ur.user_id = u.id
		LEFT JOIN iam_roles r ON r.id = ur.role_id
		WHERE u.id <> $1 AND u.status = 'active' AND (u.is_super_admin = TRUE OR r.code = 'super_admin')
	`, excludeUserID).Scan(&count)
	return count, mapPgError(err)
}

func (r *IAMRepo) UpdateUserAssignment(ctx context.Context, userID string, input iamapp.UpdateUserAssignmentInput, audit iam.AuditLogEntry) (*iam.User, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, mapPgError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM iam_users WHERE id = $1 FOR UPDATE)`, userID).Scan(&exists); err != nil {
		return nil, mapPgError(err)
	}
	if !exists {
		return nil, iam.NewError(404, "not_found", "用户不存在")
	}

	now := audit.CreatedAt
	if input.PrimaryDeptID.Set {
		if _, err := tx.Exec(ctx, `UPDATE iam_users SET primary_dept_id = $1, updated_at = $2 WHERE id = $3`, input.PrimaryDeptID.Value, now, userID); err != nil {
			return nil, mapPgError(err)
		}
	}
	if input.Status != nil {
		if _, err := tx.Exec(ctx, `UPDATE iam_users SET status = $1, updated_at = $2 WHERE id = $3`, string(*input.Status), now, userID); err != nil {
			return nil, mapPgError(err)
		}
	}
	if input.DisplayName != nil {
		if _, err := tx.Exec(ctx, `UPDATE iam_users SET display_name = $1, updated_at = $2 WHERE id = $3`, *input.DisplayName, now, userID); err != nil {
			return nil, mapPgError(err)
		}
	}
	if input.EmployeeNo.Set {
		if _, err := tx.Exec(ctx, `UPDATE iam_users SET employee_no = $1, updated_at = $2 WHERE id = $3`, input.EmployeeNo.Value, now, userID); err != nil {
			return nil, mapPgError(err)
		}
	}
	if input.RoleIDs != nil {
		if _, err := tx.Exec(ctx, `DELETE FROM iam_user_roles WHERE user_id = $1`, userID); err != nil {
			return nil, mapPgError(err)
		}
		var hasSuper bool
		for _, rid := range *input.RoleIDs {
			if rid == iam.RoleSuperAdminID {
				hasSuper = true
			}
			if _, err := tx.Exec(ctx, `INSERT INTO iam_user_roles (user_id, role_id, created_at) VALUES ($1, $2, $3)`, userID, rid, now); err != nil {
				return nil, mapPgError(err)
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE iam_users SET is_super_admin = $1, updated_at = $2 WHERE id = $3`, hasSuper, now, userID); err != nil {
			return nil, mapPgError(err)
		}
	}
	if input.GroupIDs != nil {
		if _, err := tx.Exec(ctx, `DELETE FROM iam_group_members WHERE user_id = $1 AND NOT (group_id = ANY($2))`, userID, *input.GroupIDs); err != nil {
			return nil, mapPgError(err)
		}
		for _, gid := range *input.GroupIDs {
			if _, err := tx.Exec(ctx, `
				INSERT INTO iam_group_members (group_id, user_id, member_role, created_at)
				VALUES ($1, $2, 'member', $3)
				ON CONFLICT (group_id, user_id) DO NOTHING
			`, gid, userID, now); err != nil {
				return nil, mapPgError(err)
			}
		}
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

func (r *IAMRepo) ListGroups(ctx context.Context, filter iamapp.ListGroupsFilter) ([]iam.Group, error) {
	query := `
		SELECT g.id, g.name, g.code, g.description, g.owner_user_id, g.archived_at,
		       g.created_at, g.updated_at, COUNT(DISTINCT gm.user_id)::int AS member_count
		FROM iam_groups g
		LEFT JOIN iam_group_members gm ON gm.group_id = g.id
	`
	if !filter.IncludeArchived {
		query += ` WHERE g.archived_at IS NULL`
	}
	query += ` GROUP BY g.id ORDER BY g.created_at DESC`

	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, mapPgError(err)
	}
	defer rows.Close()

	out := []iam.Group{}
	for rows.Next() {
		var g iam.Group
		if err := rows.Scan(&g.ID, &g.Name, &g.Code, &g.Description, &g.OwnerUserID, &g.ArchivedAt, &g.CreatedAt, &g.UpdatedAt, &g.MemberCount); err != nil {
			return nil, mapPgError(err)
		}
		g.RoleIDs = []string{}
		out = append(out, g)
	}
	if err := rows.Err(); err != nil {
		return nil, mapPgError(err)
	}
	rows.Close()

	for i := range out {
		roleRows, err := r.pool.Query(ctx, `SELECT role_id FROM iam_group_roles WHERE group_id = $1 ORDER BY role_id`, out[i].ID)
		if err != nil {
			return nil, mapPgError(err)
		}
		for roleRows.Next() {
			var rid string
			if err := roleRows.Scan(&rid); err != nil {
				roleRows.Close()
				return nil, mapPgError(err)
			}
			out[i].RoleIDs = append(out[i].RoleIDs, rid)
		}
		if err := roleRows.Err(); err != nil {
			roleRows.Close()
			return nil, mapPgError(err)
		}
		roleRows.Close()
	}
	return out, nil
}

func (r *IAMRepo) GetGroup(ctx context.Context, id string) (*iam.Group, error) {
	var g iam.Group
	err := r.pool.QueryRow(ctx, `
		SELECT g.id, g.name, g.code, g.description, g.owner_user_id, g.archived_at,
		       g.created_at, g.updated_at,
		       (SELECT COUNT(*)::int FROM iam_group_members gm WHERE gm.group_id = g.id)
		FROM iam_groups g
		WHERE g.id = $1
	`, id).Scan(&g.ID, &g.Name, &g.Code, &g.Description, &g.OwnerUserID, &g.ArchivedAt, &g.CreatedAt, &g.UpdatedAt, &g.MemberCount)
	if err != nil {
		return nil, mapPgError(err)
	}
	g.RoleIDs = []string{}
	roleRows, err := r.pool.Query(ctx, `SELECT role_id FROM iam_group_roles WHERE group_id = $1 ORDER BY role_id`, id)
	if err != nil {
		return nil, mapPgError(err)
	}
	defer roleRows.Close()
	for roleRows.Next() {
		var rid string
		if err := roleRows.Scan(&rid); err != nil {
			return nil, mapPgError(err)
		}
		g.RoleIDs = append(g.RoleIDs, rid)
	}
	return &g, mapPgError(roleRows.Err())
}

func (r *IAMRepo) CreateGroup(ctx context.Context, group iam.Group, roleIDs []string, workspaceName string, audit iam.AuditLogEntry) (*iam.Group, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, mapPgError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		INSERT INTO iam_groups (id, name, code, description, owner_user_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, group.ID, group.Name, group.Code, group.Description, group.OwnerUserID, group.CreatedAt, group.UpdatedAt); err != nil {
		return nil, mapPgError(err)
	}

	for _, rid := range roleIDs {
		if _, err := tx.Exec(ctx, `
			INSERT INTO iam_group_roles (group_id, role_id, created_at) VALUES ($1, $2, $3)
		`, group.ID, rid, group.CreatedAt); err != nil {
			return nil, mapPgError(err)
		}
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO iam_workspaces (id, name, kind, group_id, created_at, updated_at)
		VALUES ($1, $2, 'group', $3, $4, $4)
	`, newRepoID("ws"), workspaceName, group.ID, group.CreatedAt); err != nil {
		return nil, mapPgError(err)
	}

	if err := insertAuditLogTx(ctx, tx, audit); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, mapPgError(err)
	}
	return r.GetGroup(ctx, group.ID)
}

func (r *IAMRepo) UpdateGroup(ctx context.Context, id string, input iamapp.UpdateGroupInput, archivedAt *time.Time, updateArchived bool, audit iam.AuditLogEntry) (*iam.Group, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, mapPgError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM iam_groups WHERE id = $1 FOR UPDATE)`, id).Scan(&exists); err != nil {
		return nil, mapPgError(err)
	}
	if !exists {
		return nil, iam.NewError(404, "not_found", "项目组不存在")
	}

	now := audit.CreatedAt
	if input.Name != nil {
		if _, err := tx.Exec(ctx, `UPDATE iam_groups SET name = $1, updated_at = $2 WHERE id = $3`, *input.Name, now, id); err != nil {
			return nil, mapPgError(err)
		}
		if _, err := tx.Exec(ctx, `UPDATE iam_workspaces SET name = $1, updated_at = $2 WHERE kind = 'group' AND group_id = $3`, *input.Name+" 协作空间", now, id); err != nil {
			return nil, mapPgError(err)
		}
	}
	if input.Description != nil {
		if _, err := tx.Exec(ctx, `UPDATE iam_groups SET description = $1, updated_at = $2 WHERE id = $3`, *input.Description, now, id); err != nil {
			return nil, mapPgError(err)
		}
	}
	if input.OwnerUserID.Set {
		if _, err := tx.Exec(ctx, `UPDATE iam_groups SET owner_user_id = $1, updated_at = $2 WHERE id = $3`, input.OwnerUserID.Value, now, id); err != nil {
			return nil, mapPgError(err)
		}
	}
	if updateArchived {
		if _, err := tx.Exec(ctx, `UPDATE iam_groups SET archived_at = $1, updated_at = $2 WHERE id = $3`, archivedAt, now, id); err != nil {
			return nil, mapPgError(err)
		}
	}
	if input.RoleIDs != nil {
		if _, err := tx.Exec(ctx, `DELETE FROM iam_group_roles WHERE group_id = $1`, id); err != nil {
			return nil, mapPgError(err)
		}
		for _, rid := range *input.RoleIDs {
			if _, err := tx.Exec(ctx, `INSERT INTO iam_group_roles (group_id, role_id, created_at) VALUES ($1, $2, $3)`, id, rid, now); err != nil {
				return nil, mapPgError(err)
			}
		}
	}

	if err := insertAuditLogTx(ctx, tx, audit); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, mapPgError(err)
	}
	return r.GetGroup(ctx, id)
}

func (r *IAMRepo) ListGroupMembers(ctx context.Context, groupID string) ([]iam.GroupMember, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT gm.user_id, u.display_name, u.email, u.employee_no, gm.member_role
		FROM iam_group_members gm
		JOIN iam_users u ON u.id = gm.user_id
		WHERE gm.group_id = $1
		ORDER BY gm.member_role, u.display_name
	`, groupID)
	if err != nil {
		return nil, mapPgError(err)
	}
	defer rows.Close()
	out := []iam.GroupMember{}
	for rows.Next() {
		var m iam.GroupMember
		if err := rows.Scan(&m.UserID, &m.DisplayName, &m.Email, &m.EmployeeNo, &m.MemberRole); err != nil {
			return nil, mapPgError(err)
		}
		out = append(out, m)
	}
	return out, mapPgError(rows.Err())
}

func (r *IAMRepo) ReplaceGroupMembers(ctx context.Context, groupID string, members []iam.GroupMemberAssignment, audit iam.AuditLogEntry) ([]iam.GroupMember, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, mapPgError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `DELETE FROM iam_group_members WHERE group_id = $1`, groupID); err != nil {
		return nil, mapPgError(err)
	}
	for _, m := range members {
		if _, err := tx.Exec(ctx, `
			INSERT INTO iam_group_members (group_id, user_id, member_role, created_at)
			VALUES ($1, $2, $3, $4)
		`, groupID, m.UserID, string(m.MemberRole), audit.CreatedAt); err != nil {
			return nil, mapPgError(err)
		}
	}
	if err := insertAuditLogTx(ctx, tx, audit); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, mapPgError(err)
	}

	return r.ListGroupMembers(ctx, groupID)
}

func (r *IAMRepo) ListRoles(ctx context.Context) ([]iam.Role, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, code, name, description, is_builtin, data_scope, created_at, updated_at
		FROM iam_roles
		ORDER BY is_builtin DESC, data_scope DESC, code ASC
	`)
	if err != nil {
		return nil, mapPgError(err)
	}
	defer rows.Close()
	return scanRolesAndDetails(ctx, r.pool, rows)
}

func (r *IAMRepo) GetRole(ctx context.Context, id string) (*iam.Role, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, code, name, description, is_builtin, data_scope, created_at, updated_at
		FROM iam_roles
		WHERE id = $1
	`, id)
	if err != nil {
		return nil, mapPgError(err)
	}
	defer rows.Close()
	roles, err := scanRolesAndDetails(ctx, r.pool, rows)
	if err != nil {
		return nil, err
	}
	if len(roles) == 0 {
		return nil, iam.NewError(404, "not_found", "角色不存在")
	}
	return &roles[0], nil
}

func (r *IAMRepo) CreateRole(ctx context.Context, role iam.Role, audit iam.AuditLogEntry) (*iam.Role, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, mapPgError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		INSERT INTO iam_roles (id, code, name, description, is_builtin, data_scope, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, role.ID, role.Code, role.Name, role.Description, role.IsBuiltin, int(role.DataScope), role.CreatedAt, role.UpdatedAt); err != nil {
		return nil, mapPgError(err)
	}
	for _, p := range role.Permissions {
		if _, err := tx.Exec(ctx, `INSERT INTO iam_role_permissions (role_id, permission_code) VALUES ($1, $2)`, role.ID, p); err != nil {
			return nil, mapPgError(err)
		}
	}
	for _, g := range role.ResourceGrants {
		if _, err := tx.Exec(ctx, `
			INSERT INTO iam_role_resource_grants (role_id, resource_type, resource_key, effect) VALUES ($1, $2, $3, $4)
		`, role.ID, string(g.ResourceType), g.ResourceKey, string(g.Effect)); err != nil {
			return nil, mapPgError(err)
		}
	}
	if err := insertAuditLogTx(ctx, tx, audit); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, mapPgError(err)
	}
	return r.GetRole(ctx, role.ID)
}

func (r *IAMRepo) UpdateRole(ctx context.Context, id string, input iamapp.UpdateRoleInput, audit iam.AuditLogEntry) (*iam.Role, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, mapPgError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM iam_roles WHERE id = $1 FOR UPDATE)`, id).Scan(&exists); err != nil {
		return nil, mapPgError(err)
	}
	if !exists {
		return nil, iam.NewError(404, "not_found", "角色不存在")
	}

	now := audit.CreatedAt
	if input.Name != nil {
		if _, err := tx.Exec(ctx, `UPDATE iam_roles SET name = $1, updated_at = $2 WHERE id = $3`, *input.Name, now, id); err != nil {
			return nil, mapPgError(err)
		}
	}
	if input.Description != nil {
		if _, err := tx.Exec(ctx, `UPDATE iam_roles SET description = $1, updated_at = $2 WHERE id = $3`, *input.Description, now, id); err != nil {
			return nil, mapPgError(err)
		}
	}
	if input.DataScope != nil {
		if _, err := tx.Exec(ctx, `UPDATE iam_roles SET data_scope = $1, updated_at = $2 WHERE id = $3`, int(*input.DataScope), now, id); err != nil {
			return nil, mapPgError(err)
		}
	}
	if input.Permissions != nil {
		if _, err := tx.Exec(ctx, `DELETE FROM iam_role_permissions WHERE role_id = $1`, id); err != nil {
			return nil, mapPgError(err)
		}
		for _, p := range *input.Permissions {
			if _, err := tx.Exec(ctx, `INSERT INTO iam_role_permissions (role_id, permission_code) VALUES ($1, $2)`, id, p); err != nil {
				return nil, mapPgError(err)
			}
		}
	}
	if input.ResourceGrants != nil {
		if _, err := tx.Exec(ctx, `DELETE FROM iam_role_resource_grants WHERE role_id = $1`, id); err != nil {
			return nil, mapPgError(err)
		}
		for _, g := range *input.ResourceGrants {
			if _, err := tx.Exec(ctx, `
				INSERT INTO iam_role_resource_grants (role_id, resource_type, resource_key, effect) VALUES ($1, $2, $3, $4)
			`, id, string(g.ResourceType), g.ResourceKey, string(g.Effect)); err != nil {
				return nil, mapPgError(err)
			}
		}
	}

	if err := insertAuditLogTx(ctx, tx, audit); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, mapPgError(err)
	}
	return r.GetRole(ctx, id)
}

func (r *IAMRepo) ListAuditLogs(ctx context.Context, filter iamapp.ListAuditLogsFilter) ([]iam.AuditLogEntry, int, error) {
	var where []string
	var args []any
	if filter.Action != "" {
		args = append(args, filter.Action)
		where = append(where, fmt.Sprintf("action = $%d", len(args)))
	}
	if filter.ActorUserID != "" {
		args = append(args, filter.ActorUserID)
		where = append(where, fmt.Sprintf("actor_user_id = $%d", len(args)))
	}
	clause := ""
	if len(where) > 0 {
		clause = " WHERE " + strings.Join(where, " AND ")
	}

	var total int
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM iam_audit_logs`+clause, args...).Scan(&total); err != nil {
		return nil, 0, mapPgError(err)
	}

	args = append(args, filter.Limit, filter.Offset)
	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT id, actor_user_id, actor_email, action, target_type, target_id, metadata_json::text, request_id, ip_address, created_at
		FROM iam_audit_logs %s
		ORDER BY created_at DESC
		LIMIT $%d OFFSET $%d
	`, clause, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, mapPgError(err)
	}
	defer rows.Close()

	out := []iam.AuditLogEntry{}
	for rows.Next() {
		var e iam.AuditLogEntry
		var rawMeta string
		if err := rows.Scan(&e.ID, &e.ActorUserID, &e.ActorEmail, &e.Action, &e.TargetType, &e.TargetID, &rawMeta, &e.RequestID, &e.IPAddress, &e.CreatedAt); err != nil {
			return nil, 0, mapPgError(err)
		}
		meta := map[string]any{}
		if rawMeta != "" {
			_ = json.Unmarshal([]byte(rawMeta), &meta)
		}
		e.Metadata = meta
		out = append(out, e)
	}
	return out, total, mapPgError(rows.Err())
}

func (r *IAMRepo) WriteAuditLog(ctx context.Context, entry iam.AuditLogEntry) error {
	meta := entry.Metadata
	if meta == nil {
		meta = map[string]any{}
	}
	rawMeta, err := json.Marshal(meta)
	if err != nil {
		rawMeta = []byte("{}")
	}
	_, err = r.pool.Exec(ctx, `
		INSERT INTO iam_audit_logs (
			id, actor_user_id, actor_email, action, target_type, target_id, metadata_json, request_id, ip_address, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb, $8, $9, $10)
	`, entry.ID, entry.ActorUserID, entry.ActorEmail, entry.Action, entry.TargetType, entry.TargetID, string(rawMeta), entry.RequestID, entry.IPAddress, entry.CreatedAt)
	return mapPgError(err)
}

// RotatePhase2KEK rotates envelope-encrypted credential columns in Phase 2 tables if present.
// In Phase 1 (before ai_providers / agent_mcp_servers migrations exist), it reports 0 rotated cleanly.
func RotatePhase2KEK(ctx context.Context, pool *pgxpool.Pool, keyring envelope.Keyring, newKEK []byte, newKeyID string) (int, bool, error) {
	if pool == nil {
		return 0, false, ErrPoolUnavailable
	}
	var hasProviders, hasMCP bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('public.ai_providers') IS NOT NULL`).Scan(&hasProviders); err != nil {
		return 0, false, err
	}
	if err := pool.QueryRow(ctx, `SELECT to_regclass('public.agent_mcp_servers') IS NOT NULL`).Scan(&hasMCP); err != nil {
		return 0, false, err
	}
	if !hasProviders && !hasMCP {
		return 0, false, nil
	}

	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return 0, true, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rotated := 0
	rotateTable := func(table, col, aadPrefix string) error {
		rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT id, %s FROM %s WHERE %s IS NOT NULL AND %s <> '' FOR UPDATE`, col, table, col, col))
		if err != nil {
			return err
		}
		type item struct {
			id  string
			raw string
		}
		var list []item
		for rows.Next() {
			var it item
			if err := rows.Scan(&it.id, &it.raw); err != nil {
				rows.Close()
				return err
			}
			list = append(list, it)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()

		for _, it := range list {
			var env envelope.Envelope
			if err := json.Unmarshal([]byte(it.raw), &env); err != nil {
				return err
			}
			next, err := envelope.Rotate(keyring, newKEK, newKeyID, &env, []byte(aadPrefix+it.id))
			if err != nil {
				return err
			}
			rawNext, err := json.Marshal(next)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s SET %s = $1, updated_at = $2 WHERE id = $3`, table, col), string(rawNext), time.Now().UTC(), it.id); err != nil {
				return err
			}
			rotated++
		}
		return nil
	}

	if hasProviders {
		if err := rotateTable("ai_providers", "encrypted_credential", "ai_provider:"); err != nil {
			return 0, true, err
		}
	}
	if hasMCP {
		if err := rotateTable("agent_mcp_servers", "encrypted_auth_headers", "agent_mcp_server:"); err != nil {
			return 0, true, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, true, err
	}
	return rotated, true, nil
}
