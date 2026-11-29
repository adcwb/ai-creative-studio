package iamapp

import (
	"context"
	"strings"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

func (s *Service) ListDepartments(ctx context.Context, actor *ResolvedSession, filter ListDepartmentsFilter) ([]iam.Department, error) {
	if err := requireAdminConsoleRead(actor, "iam:department:manage"); err != nil {
		return nil, err
	}
	if filter.Status != nil {
		if err := iam.ValidateDeptStatus(*filter.Status); err != nil {
			return nil, err
		}
	}
	items, err := s.repo.ListDepartments(ctx, filter)
	if err != nil {
		return nil, err
	}
	if items == nil {
		return []iam.Department{}, nil
	}
	return items, nil
}

func (s *Service) CreateDepartment(ctx context.Context, actor *ResolvedSession, input CreateDepartmentInput, meta RequestMeta) (*iam.Department, error) {
	if err := requireAdminPermission(actor, "iam:department:manage"); err != nil {
		return nil, err
	}
	name, err := iam.ValidateDeptName(input.Name)
	if err != nil {
		return nil, err
	}

	parentID := iam.RootDepartmentID
	if input.ParentID != nil && strings.TrimSpace(*input.ParentID) != "" {
		parentID = strings.TrimSpace(*input.ParentID)
	}
	parent, err := s.repo.GetDepartment(ctx, parentID)
	if err != nil {
		return nil, err
	}
	if parent.IsPendingBucket {
		return nil, iam.NewFieldError(409, "conflict", "不允许在待分配部门下创建子部门", "parent_id")
	}
	if parent.Status == iam.DeptStatusDisabled {
		return nil, iam.NewFieldError(409, "conflict", "不能在已禁用的部门下创建或移动子部门", "parent_id")
	}

	var leaderID *string
	if input.LeaderUserID != nil && strings.TrimSpace(*input.LeaderUserID) != "" {
		lid := strings.TrimSpace(*input.LeaderUserID)
		if _, _, err := s.repo.GetUserByID(ctx, lid); err != nil {
			return nil, iam.NewFieldError(400, "invalid_input", "部门负责人用户不存在", "leader_user_id")
		}
		leaderID = &lid
	}

	now := s.clock.Now()
	id := newPrefixedID("dept")
	dept := iam.Department{
		ID:            id,
		ParentID:      &parent.ID,
		AncestorsPath: iam.BuildAncestorsPath(parent.AncestorsPath, id),
		Name:          name,
		LeaderUserID:  leaderID,
		SortOrder:     input.SortOrder,
		Status:        iam.DeptStatusActive,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	audit := newAuditEntry(actor, "", nil, "iam.department.create", "department", id, map[string]any{
		"name":      name,
		"parent_id": parent.ID,
	}, meta, now)

	return s.repo.CreateDepartment(ctx, dept, name+" 空间", audit)
}

func (s *Service) UpdateDepartment(ctx context.Context, actor *ResolvedSession, id string, input UpdateDepartmentInput, meta RequestMeta) (*iam.Department, error) {
	if err := requireAdminPermission(actor, "iam:department:manage"); err != nil {
		return nil, err
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, iam.NewError(400, "invalid_input", "部门 ID 不能为空")
	}

	var validatedName *string
	if input.Name != nil {
		n, err := iam.ValidateDeptName(*input.Name)
		if err != nil {
			return nil, err
		}
		validatedName = &n
	}
	if input.Status != nil {
		if err := iam.ValidateDeptStatus(*input.Status); err != nil {
			return nil, err
		}
	}
	var leaderSet bool
	var leaderVal *string
	if input.LeaderUserID.Set {
		leaderSet = true
		if input.LeaderUserID.Value != nil && strings.TrimSpace(*input.LeaderUserID.Value) != "" {
			lid := strings.TrimSpace(*input.LeaderUserID.Value)
			if _, _, err := s.repo.GetUserByID(ctx, lid); err != nil {
				return nil, iam.NewFieldError(400, "invalid_input", "部门负责人用户不存在", "leader_user_id")
			}
			leaderVal = &lid
		}
	}

	var targetParentID *string
	if input.ParentID.Set {
		if input.ParentID.Value == nil || strings.TrimSpace(*input.ParentID.Value) == "" {
			root := iam.RootDepartmentID
			targetParentID = &root
		} else {
			p := strings.TrimSpace(*input.ParentID.Value)
			targetParentID = &p
		}
	}

	if input.Status != nil {
		currentDept, err := s.repo.GetDepartment(ctx, id)
		if err != nil {
			return nil, err
		}
		if *input.Status == iam.DeptStatusDisabled {
			if currentDept.IsPendingBucket {
				return nil, iam.NewError(409, "conflict", "系统内置待分配部门不可禁用或移动")
			}
			if currentDept.IsSystem || currentDept.ID == iam.RootDepartmentID {
				return nil, iam.NewError(409, "conflict", "系统内置根部门不可禁用")
			}
			activeDepts, err := s.repo.ListDepartments(ctx, ListDepartmentsFilter{IncludeDisabled: false})
			if err != nil {
				return nil, err
			}
			for _, candidate := range activeDepts {
				if candidate.ID != currentDept.ID &&
					candidate.Status == iam.DeptStatusActive &&
					(iam.IsDescendantOrSelf(currentDept.AncestorsPath, candidate.AncestorsPath) ||
						(candidate.ParentID != nil && *candidate.ParentID == currentDept.ID)) {
					return nil, iam.NewFieldError(409, "conflict", "该部门下仍有启用中的子部门，请先禁用或迁移子部门", "status")
				}
			}
		}
		if *input.Status == iam.DeptStatusActive && !input.ParentID.Set && currentDept.ParentID != nil {
			parentDept, err := s.repo.GetDepartment(ctx, *currentDept.ParentID)
			if err != nil {
				return nil, err
			}
			if parentDept.Status == iam.DeptStatusDisabled {
				return nil, iam.NewFieldError(409, "conflict", "上级部门已禁用，无法启用子部门", "status")
			}
		}
	}

	now := s.clock.Now()
	var wsName *string
	if validatedName != nil {
		n := *validatedName + " 空间"
		wsName = &n
	}
	audit := newAuditEntry(actor, "", nil, "iam.department.update", "department", id, map[string]any{}, meta, now)

	return s.repo.UpdateDepartmentTree(ctx, id, func(current iam.Department, parent *iam.Department) (iam.Department, error) {
		if current.IsPendingBucket && (input.ParentID.Set || (input.Status != nil && *input.Status == iam.DeptStatusDisabled)) {
			return iam.Department{}, iam.NewError(409, "conflict", "系统内置待分配部门不可禁用或移动")
		}
		if (current.IsSystem || current.ID == iam.RootDepartmentID) && input.Status != nil && *input.Status == iam.DeptStatusDisabled {
			return iam.Department{}, iam.NewError(409, "conflict", "系统内置根部门不可禁用")
		}
		if (current.ParentID == nil || current.ID == iam.RootDepartmentID) && input.ParentID.Set {
			return iam.Department{}, iam.NewError(409, "conflict", "根部门不可设置上级部门")
		}
		updated := current
		if validatedName != nil {
			updated.Name = *validatedName
		}
		if leaderSet {
			updated.LeaderUserID = leaderVal
		}
		if input.SortOrder != nil {
			updated.SortOrder = *input.SortOrder
		}
		if input.Status != nil {
			updated.Status = *input.Status
		}
		if parent != nil {
			if parent.IsPendingBucket {
				return iam.Department{}, iam.NewFieldError(409, "conflict", "不能将部门移动至待分配部门下", "parent_id")
			}
			if parent.Status == iam.DeptStatusDisabled {
				return iam.Department{}, iam.NewFieldError(409, "conflict", "不能在已禁用的部门下创建或移动子部门", "parent_id")
			}
			if iam.WouldCreateCycle(current.AncestorsPath, parent.AncestorsPath) {
				return iam.Department{}, iam.NewFieldError(409, "department_cycle_denied", "不能将部门移动至其自身或下级子部门下", "parent_id")
			}
			pID := parent.ID
			updated.ParentID = &pID
			updated.AncestorsPath = iam.BuildAncestorsPath(parent.AncestorsPath, current.ID)
		}
		updated.UpdatedAt = now
		return updated, nil
	}, targetParentID, wsName, audit)
}

func (s *Service) DeleteDepartment(ctx context.Context, actor *ResolvedSession, id string, meta RequestMeta) error {
	if err := requireAdminPermission(actor, "iam:department:manage"); err != nil {
		return err
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return iam.NewError(400, "invalid_input", "部门 ID 不能为空")
	}
	dept, err := s.repo.GetDepartment(ctx, id)
	if err != nil {
		return err
	}
	if dept.IsSystem || dept.IsPendingBucket || dept.ID == iam.RootDepartmentID || dept.ID == iam.PendingDepartmentID {
		return iam.NewError(409, "department_not_empty", "系统内置部门不可删除")
	}
	now := s.clock.Now()
	audit := newAuditEntry(actor, "", nil, "iam.department.delete", "department", id, map[string]any{
		"name": dept.Name,
	}, meta, now)
	return s.repo.DeleteDepartment(ctx, id, audit)
}
