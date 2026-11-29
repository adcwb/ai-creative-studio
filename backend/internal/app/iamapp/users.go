package iamapp

import (
	"context"
	"slices"
	"strings"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

func (s *Service) ListUsers(ctx context.Context, actor *ResolvedSession, filter ListUsersFilter) ([]UserSummary, int, error) {
	if err := requireAdminConsoleRead(actor, "iam:user:manage"); err != nil {
		return nil, 0, err
	}
	if filter.Status != nil {
		if err := iam.ValidateUserStatus(*filter.Status); err != nil {
			return nil, 0, err
		}
	}
	filter.DeptID = strings.TrimSpace(filter.DeptID)
	filter.Query = strings.TrimSpace(filter.Query)

	users, total, err := s.repo.ListUsers(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	out := make([]UserSummary, 0, len(users))
	for _, u := range users {
		out = append(out, toUserSummary(u))
	}
	return out, total, nil
}

func (s *Service) UpdateUserAssignment(ctx context.Context, actor *ResolvedSession, userID string, input UpdateUserAssignmentInput, meta RequestMeta) (*UserSummary, error) {
	if err := requireAdminPermission(actor, "iam:user:manage"); err != nil {
		return nil, err
	}
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, iam.NewError(400, "invalid_input", "用户 ID 不能为空")
	}

	target, targetRoles, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	targetWasSuperAdmin := target.IsSuperAdmin || slices.Contains(target.RoleIDs, iam.RoleSuperAdminID)
	for _, r := range targetRoles {
		if r.Code == iam.RoleSuperAdminCode {
			targetWasSuperAdmin = true
			break
		}
	}
	if targetWasSuperAdmin && !actor.Access.IsSuperAdmin {
		return nil, iam.NewError(403, "role_denied", "仅超级管理员可变更超级管理员账号状态或角色")
	}

	if input.Status != nil {
		if err := iam.ValidateUserStatus(*input.Status); err != nil {
			return nil, err
		}
		if actor.User.ID == userID && *input.Status != iam.UserStatusActive {
			return nil, iam.NewFieldError(409, "conflict", "不能将当前登录的管理员账号变更为非启用状态", "status")
		}
	}
	if input.DisplayName != nil {
		n, err := iam.ValidateDisplayName(*input.DisplayName)
		if err != nil {
			return nil, err
		}
		input.DisplayName = &n
	}
	if input.EmployeeNo.Set {
		emp, err := iam.ValidateEmployeeNo(input.EmployeeNo.Value)
		if err != nil {
			return nil, err
		}
		input.EmployeeNo.Value = emp
	}
	if input.PrimaryDeptID.Set && input.PrimaryDeptID.Value != nil {
		deptID := strings.TrimSpace(*input.PrimaryDeptID.Value)
		if deptID == "" {
			input.PrimaryDeptID.Value = nil
		} else {
			dept, err := s.repo.GetDepartment(ctx, deptID)
			if err != nil {
				return nil, iam.NewFieldError(400, "invalid_input", "指定主部门不存在", "primary_dept_id")
			}
			if dept.Status == iam.DeptStatusDisabled {
				return nil, iam.NewFieldError(409, "conflict", "不能将成员分配至已禁用的部门", "primary_dept_id")
			}
			input.PrimaryDeptID.Value = &deptID
		}
	}

	if input.RoleIDs != nil {
		deduped := uniqueNonEmpty(*input.RoleIDs)
		roles, err := s.repo.ListRoles(ctx)
		if err != nil {
			return nil, err
		}
		byID := make(map[string]iam.Role, len(roles))
		for _, r := range roles {
			byID[r.ID] = r
		}
		var willHaveSuperAdmin bool
		for _, rid := range deduped {
			r, ok := byID[rid]
			if !ok {
				return nil, iam.NewFieldError(400, "invalid_input", "指定角色不存在: "+rid, "role_ids")
			}
			if r.Code == iam.RoleSuperAdminCode {
				willHaveSuperAdmin = true
				if !actor.Access.IsSuperAdmin {
					return nil, iam.NewError(403, "role_denied", "仅超级管理员可授予 super_admin 角色")
				}
			}
		}
		if targetWasSuperAdmin && !willHaveSuperAdmin {
			otherCount, err := s.repo.CountActiveSuperAdmins(ctx, target.ID)
			if err != nil {
				return nil, err
			}
			if otherCount == 0 {
				return nil, iam.NewError(409, "role_in_use", "系统必须至少保留一名活跃的超级管理员")
			}
		}
		input.RoleIDs = &deduped
	}

	if targetWasSuperAdmin && input.Status != nil && *input.Status != iam.UserStatusActive {
		otherCount, err := s.repo.CountActiveSuperAdmins(ctx, target.ID)
		if err != nil {
			return nil, err
		}
		if otherCount == 0 {
			return nil, iam.NewError(409, "conflict", "不能将系统最后一名活跃超级管理员变更为非启用状态")
		}
	}

	if input.GroupIDs != nil {
		dedupedGroups := uniqueNonEmpty(*input.GroupIDs)
		groups, err := s.repo.ListGroups(ctx, ListGroupsFilter{IncludeArchived: true})
		if err != nil {
			return nil, err
		}
		knownGroups := make(map[string]bool, len(groups))
		for _, g := range groups {
			knownGroups[g.ID] = true
		}
		for _, gid := range dedupedGroups {
			if !knownGroups[gid] {
				return nil, iam.NewFieldError(400, "invalid_input", "指定项目组不存在: "+gid, "group_ids")
			}
		}
		input.GroupIDs = &dedupedGroups
	}

	now := s.clock.Now()
	audit := newAuditEntry(actor, "", nil, "iam.user.assign", "user", userID, map[string]any{}, meta, now)
	updated, err := s.repo.UpdateUserAssignment(ctx, userID, input, audit)
	if err != nil {
		return nil, err
	}
	summary := toUserSummary(*updated)
	return &summary, nil
}

func uniqueNonEmpty(in []string) []string {
	out := make([]string, 0, len(in))
	for _, raw := range in {
		v := strings.TrimSpace(raw)
		if v == "" || slices.Contains(out, v) {
			continue
		}
		out = append(out, v)
	}
	return out
}
