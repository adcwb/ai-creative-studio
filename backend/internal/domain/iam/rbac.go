package iam

import (
	"slices"
	"strings"
)

// EffectiveAccess represents the merged permissions, maximum DataScope, super-admin flag,
// and resource grants across all active roles bound to a user directly or via non-archived groups.
type EffectiveAccess struct {
	Permissions    []string
	PermissionSet  map[string]bool
	MaxDataScope   DataScope
	IsSuperAdmin   bool
	ResourceGrants []RoleResourceGrant
}

// SubjectContext carries the resolved organizational identity and EffectiveAccess of an actor.
type SubjectContext struct {
	UserID          string
	PrimaryDeptID   string
	PrimaryDeptPath string
	GroupIDs        []string
	Access          EffectiveAccess
}

// ActorContext is an alias for SubjectContext.
type ActorContext = SubjectContext

// ResourceAccessTarget describes a data entity's ownership and visibility attributes for DataScope evaluation.
type ResourceAccessTarget struct {
	OwnerUserID   string
	OwnerDeptID   string
	OwnerDeptPath string
	GroupIDs      []string
	MinScope      DataScope
	IsPublic      bool
}

// ResourceTarget is an alias for ResourceAccessTarget.
type ResourceTarget = ResourceAccessTarget

// IsAvatarPermission returns true for any digital human menu or action permission.
func IsAvatarPermission(code string) bool {
	c := strings.TrimSpace(code)
	return c == "menu:studio:avatar" || strings.HasPrefix(c, "avatar:")
}

// ComputeEffectiveAccess merges permissions (union), DataScope (max 1..5), super_admin status,
// and resource grants (explicit deny overrides allow for identical resource_type + resource_key).
func ComputeEffectiveAccess(roles []Role) EffectiveAccess {
	permSet := make(map[string]bool)
	grantMap := make(map[string]RoleResourceGrant)
	maxScope := ScopeNone
	isSuperAdmin := false

	for _, r := range roles {
		if r.Code == RoleSuperAdminCode {
			isSuperAdmin = true
		}
		if r.DataScope > maxScope && r.DataScope <= ScopeAllPublic {
			maxScope = r.DataScope
		}
		for _, p := range r.Permissions {
			if p != "" {
				permSet[p] = true
			}
		}
		for _, g := range r.ResourceGrants {
			key := string(g.ResourceType) + "\x00" + g.ResourceKey
			existing, exists := grantMap[key]
			if !exists || g.Effect == GrantDeny || existing.Effect != GrantDeny {
				grantMap[key] = g
			}
		}
	}

	// Enforce avatar:* super_admin lock even during effective permission computation.
	if !isSuperAdmin {
		for p := range permSet {
			if IsAvatarPermission(p) {
				delete(permSet, p)
			}
		}
	}

	perms := make([]string, 0, len(permSet))
	for p := range permSet {
		perms = append(perms, p)
	}
	slices.Sort(perms)

	grants := make([]RoleResourceGrant, 0, len(grantMap))
	for _, g := range grantMap {
		grants = append(grants, g)
	}
	slices.SortFunc(grants, func(a, b RoleResourceGrant) int {
		if a.ResourceType != b.ResourceType {
			return strings.Compare(string(a.ResourceType), string(b.ResourceType))
		}
		return strings.Compare(a.ResourceKey, b.ResourceKey)
	})

	return EffectiveAccess{
		Permissions:    perms,
		PermissionSet:  permSet,
		MaxDataScope:   maxScope,
		IsSuperAdmin:   isSuperAdmin,
		ResourceGrants: grants,
	}
}

// HasPermission checks whether EffectiveAccess grants the specified permission code.
// Any avatar:* or menu:studio:avatar permission strictly requires IsSuperAdmin.
func HasPermission(access EffectiveAccess, permission string) bool {
	if IsAvatarPermission(permission) {
		return CanAccessAvatar(access)
	}
	if access.IsSuperAdmin {
		return true
	}
	return access.PermissionSet[permission]
}

// CanAccessAvatar strictly enforces that only super_admin users holding avatar control permissions
// can access digital human menus, routes, or APIs.
func CanAccessAvatar(access EffectiveAccess) bool {
	if !access.IsSuperAdmin {
		return false
	}
	return access.PermissionSet["avatar:studio:full_control"] || access.PermissionSet["menu:studio:avatar"]
}

// CanAccessResource evaluates model_slot / model / skill / mcp_server whitelist grants.
// Explicit deny always overrides allow; wildcard "*" is supported as a resource_key fallback.
func CanAccessResource(access EffectiveAccess, resType ResourceType, resKey string) bool {
	var hasAllow bool
	for _, g := range access.ResourceGrants {
		if g.ResourceType != resType {
			continue
		}
		if g.ResourceKey == resKey || g.ResourceKey == "*" {
			if g.Effect == GrantDeny {
				return false
			}
			if g.Effect == GrantAllow {
				hasAllow = true
			}
		}
	}
	if hasAllow {
		return true
	}
	return access.IsSuperAdmin
}

// CanAccessData evaluates the 5-level DataScope visibility rules:
// 1: SELF, 2: GROUP, 3: DEPT, 4: DEPT_AND_CHILDREN, 5: ALL_PUBLIC.
func CanAccessData(subject SubjectContext, target ResourceAccessTarget) bool {
	scope := subject.Access.MaxDataScope
	if scope < ScopeSelf {
		return false
	}
	if target.MinScope > ScopeNone && scope < target.MinScope {
		return false
	}

	// Level 1: SELF (creator/owner can always see their own resources)
	if subject.UserID != "" && subject.UserID == target.OwnerUserID {
		return true
	}
	if scope == ScopeSelf {
		return false
	}

	// Level 2: GROUP (any shared cross-department project group)
	if hasIntersection(subject.GroupIDs, target.GroupIDs) {
		return true
	}
	if scope == ScopeGroup {
		return false
	}

	// Level 3: DEPT (same primary department)
	if subject.PrimaryDeptID != "" && subject.PrimaryDeptID == target.OwnerDeptID {
		return true
	}
	if scope == ScopeDept {
		return false
	}

	// Level 4: DEPT_AND_CHILDREN (materialized path subtree)
	if subject.PrimaryDeptPath != "" && target.OwnerDeptPath != "" &&
		IsDescendantOrSelf(subject.PrimaryDeptPath, target.OwnerDeptPath) {
		return true
	}
	if scope == ScopeDeptAndChildren {
		return false
	}

	// Level 5: ALL_PUBLIC (enterprise-wide public assets)
	return target.IsPublic
}

func hasIntersection(a, b []string) bool {
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	for _, x := range a {
		if x == "" {
			continue
		}
		for _, y := range b {
			if x == y {
				return true
			}
		}
	}
	return false
}
