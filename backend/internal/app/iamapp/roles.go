package iamapp

import (
	"context"
	"slices"
	"strings"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

func (s *Service) ListRoles(ctx context.Context, actor *ResolvedSession) ([]iam.Role, error) {
	if err := requireAdminConsoleRead(actor, "iam:role:manage"); err != nil {
		return nil, err
	}
	roles, err := s.repo.ListRoles(ctx)
	if err != nil {
		return nil, err
	}
	if roles == nil {
		return []iam.Role{}, nil
	}
	for i := range roles {
		roles[i].Permissions = nonNilStrings(roles[i].Permissions)
		roles[i].ResourceGrants = nonNilGrants(roles[i].ResourceGrants)
	}
	return roles, nil
}

func (s *Service) CreateRole(ctx context.Context, actor *ResolvedSession, input CreateRoleInput, meta RequestMeta) (*iam.Role, error) {
	if err := requireAdminPermission(actor, "iam:role:manage"); err != nil {
		return nil, err
	}
	code, err := iam.ValidateCode(input.Code, "code")
	if err != nil {
		return nil, err
	}
	if code == iam.RoleSuperAdminCode {
		return nil, iam.NewFieldError(403, "role_denied", "不能新建内置 super_admin 角色", "code")
	}
	name, err := iam.ValidateDeptName(input.Name)
	if err != nil {
		err.(*iam.Error).Field = "name"
		return nil, err
	}
	desc := strings.TrimSpace(input.Description)
	if len([]rune(desc)) > 500 {
		return nil, iam.NewFieldError(400, "invalid_input", "角色描述不能超过 500 个字符", "description")
	}
	if err := iam.ValidateDataScope(input.DataScope); err != nil {
		return nil, err
	}
	perms, err := validateRolePermissions(code, input.Permissions)
	if err != nil {
		return nil, err
	}
	grants, err := validateResourceGrants(input.ResourceGrants)
	if err != nil {
		return nil, err
	}

	now := s.clock.Now()
	id := newPrefixedID("role")
	role := iam.Role{
		ID:             id,
		Code:           code,
		Name:           name,
		Description:    desc,
		IsBuiltin:      false,
		DataScope:      input.DataScope,
		Permissions:    perms,
		ResourceGrants: grants,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	audit := newAuditEntry(actor, "", nil, "iam.role.create", "role", id, map[string]any{
		"code":       code,
		"data_scope": input.DataScope,
	}, meta, now)

	created, err := s.repo.CreateRole(ctx, role, audit)
	if err != nil {
		return nil, err
	}
	created.Permissions = nonNilStrings(created.Permissions)
	created.ResourceGrants = nonNilGrants(created.ResourceGrants)
	return created, nil
}

func (s *Service) UpdateRole(ctx context.Context, actor *ResolvedSession, id string, input UpdateRoleInput, meta RequestMeta) (*iam.Role, error) {
	if err := requireAdminPermission(actor, "iam:role:manage"); err != nil {
		return nil, err
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, iam.NewError(400, "invalid_input", "角色 ID 不能为空")
	}
	existing, err := s.repo.GetRole(ctx, id)
	if err != nil {
		return nil, err
	}
	if existing.Code == iam.RoleSuperAdminCode && !actor.Access.IsSuperAdmin {
		return nil, iam.NewError(403, "role_denied", "仅超级管理员可修改 super_admin 角色")
	}

	if input.Name != nil {
		n, err := iam.ValidateDeptName(*input.Name)
		if err != nil {
			err.(*iam.Error).Field = "name"
			return nil, err
		}
		input.Name = &n
	}
	if input.Description != nil {
		desc := strings.TrimSpace(*input.Description)
		if len([]rune(desc)) > 500 {
			return nil, iam.NewFieldError(400, "invalid_input", "角色描述不能超过 500 个字符", "description")
		}
		input.Description = &desc
	}
	if input.DataScope != nil {
		if err := iam.ValidateDataScope(*input.DataScope); err != nil {
			return nil, err
		}
		if existing.Code == iam.RoleSuperAdminCode && *input.DataScope != iam.ScopeAllPublic {
			return nil, iam.NewFieldError(409, "conflict", "super_admin 数据范围必须保持为全公司级别", "data_scope")
		}
	}
	if input.Permissions != nil {
		perms, err := validateRolePermissions(existing.Code, *input.Permissions)
		if err != nil {
			return nil, err
		}
		if existing.Code == iam.RoleSuperAdminCode {
			if !slices.Contains(perms, "avatar:studio:full_control") || !slices.Contains(perms, "menu:admin:console") {
				return nil, iam.NewFieldError(409, "conflict", "不能移除 super_admin 的核心管理或数字人控制权限", "permissions")
			}
		}
		input.Permissions = &perms
	}
	if input.ResourceGrants != nil {
		grants, err := validateResourceGrants(*input.ResourceGrants)
		if err != nil {
			return nil, err
		}
		input.ResourceGrants = &grants
	}

	now := s.clock.Now()
	audit := newAuditEntry(actor, "", nil, "iam.role.update", "role", id, map[string]any{
		"code": existing.Code,
	}, meta, now)

	updated, err := s.repo.UpdateRole(ctx, id, input, audit)
	if err != nil {
		return nil, err
	}
	updated.Permissions = nonNilStrings(updated.Permissions)
	updated.ResourceGrants = nonNilGrants(updated.ResourceGrants)
	return updated, nil
}

func (s *Service) ListPermissions(_ context.Context, actor *ResolvedSession) (PermissionCatalogResponse, error) {
	if err := requireAdminConsoleRead(actor, "iam:role:manage"); err != nil {
		return PermissionCatalogResponse{}, err
	}
	return PermissionCatalogResponse{
		Permissions: iam.PermissionCatalog(),
		DataScopes:  iam.DataScopeDefinitions(),
	}, nil
}

func (s *Service) ListAuditLogs(ctx context.Context, actor *ResolvedSession, filter ListAuditLogsFilter) ([]iam.AuditLogEntry, int, error) {
	if err := requireAdminConsoleRead(actor, "iam:audit:read"); err != nil {
		return nil, 0, err
	}
	if filter.Limit <= 0 {
		filter.Limit = 50
	}
	if filter.Limit > 200 {
		filter.Limit = 200
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	filter.Action = strings.TrimSpace(filter.Action)
	filter.ActorUserID = strings.TrimSpace(filter.ActorUserID)

	items, total, err := s.repo.ListAuditLogs(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if items == nil {
		return []iam.AuditLogEntry{}, total, nil
	}
	for i := range items {
		if items[i].Metadata == nil {
			items[i].Metadata = map[string]any{}
		}
	}
	return items, total, nil
}

// CheckAvatarAccess strictly restricts /api/v1/avatars* to super_admin sessions.
func (s *Service) CheckAvatarAccess(actor *ResolvedSession) error {
	if err := requireAuthenticated(actor); err != nil {
		return err
	}
	if !iam.CanAccessAvatar(actor.Access) {
		return iam.NewError(403, "avatar_admin_required", "数字人演播厅现阶段仅限系统管理员访问")
	}
	return nil
}

func validateRolePermissions(roleCode string, permissions []string) ([]string, error) {
	deduped := uniqueNonEmpty(permissions)
	for _, p := range deduped {
		if iam.IsAvatarPermission(p) && roleCode != iam.RoleSuperAdminCode {
			return nil, iam.NewFieldError(403, "avatar_admin_required", "数字人相关权限（avatar:* / menu:studio:avatar）仅允许绑定至 super_admin 角色", "permissions")
		}
		if !iam.IsKnownPermission(p) {
			return nil, iam.NewFieldError(400, "invalid_input", "未知权限码: "+p, "permissions")
		}
	}
	return deduped, nil
}

func validateResourceGrants(grants []iam.RoleResourceGrant) ([]iam.RoleResourceGrant, error) {
	out := make([]iam.RoleResourceGrant, 0, len(grants))
	seen := make(map[string]bool, len(grants))
	for _, g := range grants {
		switch g.ResourceType {
		case iam.ResourceModelSlot, iam.ResourceModel, iam.ResourceSkill, iam.ResourceMCPServer:
		default:
			return nil, iam.NewFieldError(400, "invalid_input", "无效的资源授权类型", "resource_grants")
		}
		key := strings.TrimSpace(g.ResourceKey)
		if key == "" || len(key) > 128 {
			return nil, iam.NewFieldError(400, "invalid_input", "资源键不能为空且长度不超过 128", "resource_grants")
		}
		if g.Effect != iam.GrantAllow && g.Effect != iam.GrantDeny {
			return nil, iam.NewFieldError(400, "invalid_input", "授权效果必须为 allow 或 deny", "resource_grants")
		}
		dedupKey := string(g.ResourceType) + "\x00" + key
		if seen[dedupKey] {
			continue
		}
		seen[dedupKey] = true
		out = append(out, iam.RoleResourceGrant{
			ResourceType: g.ResourceType,
			ResourceKey:  key,
			Effect:       g.Effect,
		})
	}
	return out, nil
}
