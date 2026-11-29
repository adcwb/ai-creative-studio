package assetapp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/asset"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

const (
	PermissionAssetRead      = "asset:library:read"
	PermissionAssetWrite     = "asset:library:write"
	PermissionPublishDept    = "asset:library:publish_dept"
	PermissionPublishCompany = "asset:library:publish_company"
	PermissionWorkspaceRead  = "project:workspace:read"
	PermissionWorkspaceWrite = "project:workspace:write"
)

type Service struct {
	store Store
	ids   IDGenerator
}

func NewService(store Store, ids IDGenerator) *Service {
	return &Service{store: store, ids: ids}
}

func (s *Service) newID(prefix string) (string, error) {
	if s.ids == nil {
		return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano()), nil
	}
	tok, err := s.ids.NewToken()
	if err != nil {
		return "", err
	}
	if len(tok) > 12 {
		tok = tok[:12]
	}
	return prefix + "_" + tok, nil
}

func canReadAssets(actor iam.SubjectContext) bool {
	return iam.HasPermission(actor.Access, PermissionAssetRead) ||
		iam.HasPermission(actor.Access, PermissionAssetWrite) ||
		iam.HasPermission(actor.Access, PermissionWorkspaceRead) ||
		iam.HasPermission(actor.Access, PermissionWorkspaceWrite)
}

func canWriteAssets(actor iam.SubjectContext) bool {
	return iam.HasPermission(actor.Access, PermissionAssetWrite) ||
		iam.HasPermission(actor.Access, PermissionWorkspaceWrite)
}

func (s *Service) ListAssets(ctx context.Context, actor iam.SubjectContext, workspaceID string) ([]asset.Asset, error) {
	if actor.UserID == "" {
		return nil, iam.NewError(401, "authentication_required", "需要登录")
	}
	if !canReadAssets(actor) {
		return nil, iam.NewError(403, "permission_denied", "缺少企业资产库读取权限")
	}
	all, err := s.store.ListAssets(ctx, strings.TrimSpace(workspaceID))
	if err != nil {
		return nil, err
	}
	if actor.Access.IsSuperAdmin {
		if all == nil {
			return []asset.Asset{}, nil
		}
		return all, nil
	}
	visible := make([]asset.Asset, 0, len(all))
	for _, item := range all {
		var groups []string
		if item.GroupID != nil && *item.GroupID != "" {
			groups = []string{*item.GroupID}
		}
		target := iam.ResourceAccessTarget{
			OwnerUserID:   item.OwnerUserID,
			OwnerDeptID:   item.DeptID,
			OwnerDeptPath: item.DeptAncestorsPath,
			GroupIDs:      groups,
			IsPublic:      item.ScopeLevel == int(iam.ScopeAllPublic),
			MinScope:      iam.DataScope(item.ScopeLevel),
		}
		if iam.CanAccessData(actor, target) {
			visible = append(visible, item)
		}
	}
	return visible, nil
}

func (s *Service) CreateAsset(ctx context.Context, actor iam.SubjectContext, in CreateAssetInput) (*asset.Asset, error) {
	if actor.UserID == "" {
		return nil, iam.NewError(401, "authentication_required", "需要登录")
	}
	if !canWriteAssets(actor) {
		return nil, iam.NewError(403, "permission_denied", "缺少企业资产保存权限")
	}
	id, err := s.newID("ast")
	if err != nil {
		return nil, err
	}
	wsID := strings.TrimSpace(in.WorkspaceID)
	if wsID == "" {
		wsID = "ws_default"
	}
	deptID := actor.PrimaryDeptID
	if deptID == "" {
		deptID = iam.PendingDepartmentID
	}
	now := time.Now().UTC()
	rec := asset.Asset{
		ID:                id,
		WorkspaceID:       wsID,
		OwnerUserID:       actor.UserID,
		DeptID:            deptID,
		DeptAncestorsPath: actor.PrimaryDeptPath,
		GroupID:           in.GroupID,
		ScopeLevel:        in.ScopeLevel,
		ScopeCode:         in.ScopeCode,
		Kind:              in.Kind,
		Name:              in.Name,
		MediaURL:          strings.TrimSpace(in.MediaURL),
		Meta:              strings.TrimSpace(in.Meta),
		LockedVersion:     1,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	if err := asset.ValidateAsset(&rec); err != nil {
		return nil, err
	}
	if rec.ScopeLevel == int(iam.ScopeDept) || rec.ScopeLevel == int(iam.ScopeDeptAndChildren) {
		if !iam.HasPermission(actor.Access, PermissionPublishDept) {
			return nil, iam.NewError(403, "permission_denied", "缺少向本部门发布资产权限")
		}
	}
	if rec.ScopeLevel == int(iam.ScopeAllPublic) {
		if !iam.HasPermission(actor.Access, PermissionPublishCompany) {
			return nil, iam.NewError(403, "permission_denied", "缺少向全公司公开资产库发布权限")
		}
	}
	return s.store.CreateAsset(ctx, rec)
}
