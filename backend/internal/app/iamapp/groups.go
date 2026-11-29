package iamapp

import (
	"context"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

func (s *Service) ListGroups(ctx context.Context, actor *ResolvedSession, filter ListGroupsFilter) ([]iam.Group, error) {
	if err := requireAdminConsoleRead(actor, "iam:group:manage"); err != nil {
		return nil, err
	}
	items, err := s.repo.ListGroups(ctx, filter)
	if err != nil {
		return nil, err
	}
	if items == nil {
		return []iam.Group{}, nil
	}
	for i := range items {
		items[i].RoleIDs = nonNilStrings(items[i].RoleIDs)
	}
	return items, nil
}

func (s *Service) CreateGroup(ctx context.Context, actor *ResolvedSession, input CreateGroupInput, meta RequestMeta) (*iam.Group, error) {
	if err := requireAdminPermission(actor, "iam:group:manage"); err != nil {
		return nil, err
	}
	name, err := iam.ValidateDeptName(input.Name)
	if err != nil {
		err.(*iam.Error).Field = "name"
		return nil, err
	}
	code, err := iam.ValidateCode(input.Code, "code")
	if err != nil {
		return nil, err
	}
	desc := strings.TrimSpace(input.Description)
	if len([]rune(desc)) > 500 {
		return nil, iam.NewFieldError(400, "invalid_input", "项目组描述不能超过 500 个字符", "description")
	}

	var ownerID *string
	if input.OwnerUserID != nil && strings.TrimSpace(*input.OwnerUserID) != "" {
		oid := strings.TrimSpace(*input.OwnerUserID)
		if _, _, err := s.repo.GetUserByID(ctx, oid); err != nil {
			return nil, iam.NewFieldError(400, "invalid_input", "项目组负责人不存在", "owner_user_id")
		}
		ownerID = &oid
	}

	roleIDs, err := s.validateGroupRoles(ctx, input.RoleIDs)
	if err != nil {
		return nil, err
	}

	now := s.clock.Now()
	id := newPrefixedID("grp")
	group := iam.Group{
		ID:          id,
		Name:        name,
		Code:        code,
		Description: desc,
		OwnerUserID: ownerID,
		RoleIDs:     roleIDs,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	audit := newAuditEntry(actor, "", nil, "iam.group.create", "group", id, map[string]any{
		"code": code,
		"name": name,
	}, meta, now)

	created, err := s.repo.CreateGroup(ctx, group, roleIDs, name+" 协作空间", audit)
	if err != nil {
		return nil, err
	}
	created.RoleIDs = nonNilStrings(created.RoleIDs)
	return created, nil
}

func (s *Service) UpdateGroup(ctx context.Context, actor *ResolvedSession, id string, input UpdateGroupInput, meta RequestMeta) (*iam.Group, error) {
	if err := requireAdminPermission(actor, "iam:group:manage"); err != nil {
		return nil, err
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, iam.NewError(400, "invalid_input", "项目组 ID 不能为空")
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
			return nil, iam.NewFieldError(400, "invalid_input", "项目组描述不能超过 500 个字符", "description")
		}
		input.Description = &desc
	}
	if input.OwnerUserID.Set && input.OwnerUserID.Value != nil {
		oid := strings.TrimSpace(*input.OwnerUserID.Value)
		if oid == "" {
			input.OwnerUserID.Value = nil
		} else {
			if _, _, err := s.repo.GetUserByID(ctx, oid); err != nil {
				return nil, iam.NewFieldError(400, "invalid_input", "项目组负责人不存在", "owner_user_id")
			}
			input.OwnerUserID.Value = &oid
		}
	}
	if input.RoleIDs != nil {
		validated, err := s.validateGroupRoles(ctx, *input.RoleIDs)
		if err != nil {
			return nil, err
		}
		input.RoleIDs = &validated
	}

	now := s.clock.Now()
	var archivedAt *time.Time
	var updateArchived bool
	if input.Archived != nil {
		updateArchived = true
		if *input.Archived {
			archivedAt = &now
		}
	}

	audit := newAuditEntry(actor, "", nil, "iam.group.update", "group", id, map[string]any{}, meta, now)
	updated, err := s.repo.UpdateGroup(ctx, id, input, archivedAt, updateArchived, audit)
	if err != nil {
		return nil, err
	}
	updated.RoleIDs = nonNilStrings(updated.RoleIDs)
	return updated, nil
}

func (s *Service) ListGroupMembers(ctx context.Context, actor *ResolvedSession, groupID string) ([]iam.GroupMember, error) {
	if err := requireAdminConsoleRead(actor, "iam:group:manage"); err != nil {
		return nil, err
	}
	groupID = strings.TrimSpace(groupID)
	if groupID == "" {
		return nil, iam.NewError(400, "invalid_input", "项目组 ID 不能为空")
	}
	if _, err := s.repo.GetGroup(ctx, groupID); err != nil {
		return nil, err
	}
	out, err := s.repo.ListGroupMembers(ctx, groupID)
	if err != nil {
		return nil, err
	}
	if out == nil {
		return []iam.GroupMember{}, nil
	}
	return out, nil
}

func (s *Service) SetGroupMembers(ctx context.Context, actor *ResolvedSession, groupID string, members []iam.GroupMemberAssignment, meta RequestMeta) ([]iam.GroupMember, error) {
	if err := requireAdminPermission(actor, "iam:group:manage"); err != nil {
		return nil, err
	}
	groupID = strings.TrimSpace(groupID)
	if groupID == "" {
		return nil, iam.NewError(400, "invalid_input", "项目组 ID 不能为空")
	}
	if _, err := s.repo.GetGroup(ctx, groupID); err != nil {
		return nil, err
	}

	seen := make(map[string]bool, len(members))
	cleaned := make([]iam.GroupMemberAssignment, 0, len(members))
	for _, m := range members {
		uid := strings.TrimSpace(m.UserID)
		if uid == "" {
			return nil, iam.NewFieldError(400, "invalid_input", "成员 user_id 不能为空", "members")
		}
		if seen[uid] {
			return nil, iam.NewFieldError(409, "membership_conflict", "同一项目组中不能重复添加同一成员", "members")
		}
		seen[uid] = true
		if err := iam.ValidateGroupMemberRole(m.MemberRole); err != nil {
			return nil, err
		}
		if _, _, err := s.repo.GetUserByID(ctx, uid); err != nil {
			return nil, iam.NewFieldError(400, "invalid_input", "成员用户不存在: "+uid, "members")
		}
		cleaned = append(cleaned, iam.GroupMemberAssignment{UserID: uid, MemberRole: m.MemberRole})
	}

	now := s.clock.Now()
	audit := newAuditEntry(actor, "", nil, "iam.group.members.replace", "group", groupID, map[string]any{
		"member_count": len(cleaned),
	}, meta, now)
	out, err := s.repo.ReplaceGroupMembers(ctx, groupID, cleaned, audit)
	if err != nil {
		return nil, err
	}
	if out == nil {
		return []iam.GroupMember{}, nil
	}
	return out, nil
}

func (s *Service) validateGroupRoles(ctx context.Context, roleIDs []string) ([]string, error) {
	deduped := uniqueNonEmpty(roleIDs)
	if len(deduped) == 0 {
		return []string{}, nil
	}
	roles, err := s.repo.ListRoles(ctx)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]iam.Role, len(roles))
	for _, r := range roles {
		byID[r.ID] = r
	}
	for _, rid := range deduped {
		r, ok := byID[rid]
		if !ok {
			return nil, iam.NewFieldError(400, "invalid_input", "指定角色不存在: "+rid, "role_ids")
		}
		if r.Code == iam.RoleSuperAdminCode {
			return nil, iam.NewError(403, "role_denied", "不允许将 super_admin 角色绑定至跨部门项目组")
		}
	}
	return deduped, nil
}
