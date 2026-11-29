package iamapp_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/iamapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/crypto"
)

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

type fakeTokens struct {
	mu  sync.Mutex
	seq int
}

func (t *fakeTokens) NewToken() (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.seq++
	sum := sha256.Sum256([]byte("tok-" + string(rune('a'+t.seq)) + "-" + time.Now().String()))
	return hex.EncodeToString(sum[:]), nil
}

type memRepo struct {
	mu           sync.Mutex
	settings     iam.AuthSettings
	departments  map[string]iam.Department
	users        map[string]iam.User
	sessions     map[string]iam.Session
	groups       map[string]iam.Group
	groupMembers map[string][]iam.GroupMemberAssignment
	groupRoles   map[string][]string
	roles        map[string]iam.Role
	userRoles    map[string][]string
	workspaces   map[string]iam.Workspace
	audits       []iam.AuditLogEntry
}

func newMemRepo() *memRepo {
	now := time.Date(2026, 11, 28, 3, 0, 0, 0, time.UTC)
	rootID := iam.RootDepartmentID
	r := &memRepo{
		settings: iam.AuthSettings{
			RegistrationEnabled: true,
			AllowedEmailDomains: []string{},
			UpdatedAt:           now,
		},
		departments: map[string]iam.Department{
			iam.RootDepartmentID: {
				ID:            iam.RootDepartmentID,
				ParentID:      nil,
				AncestorsPath: "/dept_root/",
				Name:          "映创总部",
				SortOrder:     0,
				Status:        iam.DeptStatusActive,
				IsSystem:      true,
				CreatedAt:     now,
				UpdatedAt:     now,
			},
			iam.PendingDepartmentID: {
				ID:              iam.PendingDepartmentID,
				ParentID:        &rootID,
				AncestorsPath:   "/dept_root/dept_pending/",
				Name:            "待分配部门",
				SortOrder:       999,
				Status:          iam.DeptStatusActive,
				IsPendingBucket: true,
				IsSystem:        true,
				CreatedAt:       now,
				UpdatedAt:       now,
			},
		},
		users:        map[string]iam.User{},
		sessions:     map[string]iam.Session{},
		groups:       map[string]iam.Group{},
		groupMembers: map[string][]iam.GroupMemberAssignment{},
		groupRoles:   map[string][]string{},
		roles: map[string]iam.Role{
			iam.RoleSuperAdminID: {
				ID:             iam.RoleSuperAdminID,
				Code:           iam.RoleSuperAdminCode,
				Name:           "系统超级管理员",
				IsBuiltin:      true,
				DataScope:      iam.ScopeAllPublic,
				Permissions:    []string{"menu:studio:home", "menu:studio:avatar", "menu:admin:console", "iam:department:manage", "iam:user:manage", "iam:group:manage", "iam:role:manage", "iam:audit:read", "avatar:studio:full_control"},
				ResourceGrants: []iam.RoleResourceGrant{},
				CreatedAt:      now,
				UpdatedAt:      now,
			},
			iam.RoleDesignerID: {
				ID:             iam.RoleDesignerID,
				Code:           iam.RoleDesignerCode,
				Name:           "设计师",
				IsBuiltin:      true,
				DataScope:      iam.ScopeGroup,
				Permissions:    []string{"menu:studio:home", "menu:studio:canvas", "project:workspace:read", "project:workspace:write"},
				ResourceGrants: []iam.RoleResourceGrant{},
				CreatedAt:      now,
				UpdatedAt:      now,
			},
		},
		userRoles: map[string][]string{},
		workspaces: map[string]iam.Workspace{
			"ws_dept_root": {
				ID:     "ws_dept_root",
				Name:   "映创总部空间",
				Kind:   iam.WorkspaceDept,
				DeptID: &rootID,
			},
		},
	}
	return r
}

func (m *memRepo) seedAdmin(t *testing.T, hasher iamapp.PasswordHasher) iam.User {
	t.Helper()
	hash, err := hasher.Hash("admin-super-secret-123")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	deptID := iam.RootDepartmentID
	deptName := "映创总部"
	u := iam.User{
		ID:              "usr_admin",
		Username:        "admin",
		DisplayName:     "Super Admin",
		Email:           "admin@corp.test",
		PrimaryDeptID:   &deptID,
		PrimaryDeptName: &deptName,
		PrimaryDeptPath: "/dept_root/",
		AuthProvider:    iam.AuthProviderLocal,
		PasswordHash:    hash,
		Status:          iam.UserStatusActive,
		IsSuperAdmin:    true,
		RoleIDs:         []string{iam.RoleSuperAdminID},
		RoleCodes:       []string{iam.RoleSuperAdminCode},
		GroupIDs:        []string{},
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.users[u.ID] = u
	m.userRoles[u.ID] = []string{iam.RoleSuperAdminID}
	m.workspaces["ws_admin"] = iam.Workspace{ID: "ws_admin", Name: "Super Admin 的个人空间", Kind: iam.WorkspacePersonal}
	return u
}

func (m *memRepo) GetAuthSettings(context.Context) (iam.AuthSettings, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.settings, nil
}

func (m *memRepo) rolesForUserLocked(u iam.User) []iam.Role {
	seen := map[string]bool{}
	var out []iam.Role
	for _, rid := range m.userRoles[u.ID] {
		if r, ok := m.roles[rid]; ok && !seen[rid] {
			seen[rid] = true
			out = append(out, r)
		}
	}
	for gid, members := range m.groupMembers {
		g, gok := m.groups[gid]
		if !gok || g.ArchivedAt != nil {
			continue
		}
		for _, gm := range members {
			if gm.UserID == u.ID {
				for _, rid := range m.groupRoles[gid] {
					if r, ok := m.roles[rid]; ok && !seen[rid] {
						seen[rid] = true
						out = append(out, r)
					}
				}
			}
		}
	}
	return out
}

func (m *memRepo) enrichUserLocked(u iam.User) iam.User {
	roles := m.rolesForUserLocked(u)
	u.RoleIDs = make([]string, 0, len(roles))
	u.RoleCodes = make([]string, 0, len(roles))
	for _, r := range roles {
		u.RoleIDs = append(u.RoleIDs, r.ID)
		u.RoleCodes = append(u.RoleCodes, r.Code)
	}
	u.GroupIDs = []string{}
	for gid, members := range m.groupMembers {
		for _, gm := range members {
			if gm.UserID == u.ID {
				u.GroupIDs = append(u.GroupIDs, gid)
			}
		}
	}
	if u.PrimaryDeptID != nil {
		if d, ok := m.departments[*u.PrimaryDeptID]; ok {
			name := d.Name
			u.PrimaryDeptName = &name
			u.PrimaryDeptPath = d.AncestorsPath
		}
	}
	return u
}

func (m *memRepo) RegisterSelf(_ context.Context, params iamapp.RegisterSelfParams) (*iam.User, []iam.Role, []iam.Workspace, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, existing := range m.users {
		if strings.EqualFold(existing.Email, params.Email) {
			return nil, nil, nil, iam.NewFieldError(409, "email_already_exists", "该邮箱已注册", "email")
		}
		if params.EmployeeNo != nil && existing.EmployeeNo != nil && *existing.EmployeeNo == *params.EmployeeNo {
			return nil, nil, nil, iam.NewFieldError(409, "conflict", "该工号已被绑定", "employee_no")
		}
	}
	pendingID := iam.PendingDepartmentID
	u := iam.User{
		ID:            params.UserID,
		EmployeeNo:    params.EmployeeNo,
		Username:      params.Username,
		DisplayName:   params.DisplayName,
		Email:         params.Email,
		PrimaryDeptID: &pendingID,
		AuthProvider:  iam.AuthProviderLocal,
		PasswordHash:  params.PasswordHash,
		Status:        iam.UserStatusPendingAssignment,
		IsSuperAdmin:  false,
		CreatedAt:     params.Session.CreatedAt,
		UpdatedAt:     params.Session.CreatedAt,
	}
	m.users[u.ID] = u
	m.userRoles[u.ID] = []string{iam.RoleDesignerID}
	ws := iam.Workspace{ID: params.WorkspaceID, Name: params.WorkspaceName, Kind: iam.WorkspacePersonal}
	m.workspaces[ws.ID] = ws
	m.sessions[params.Session.TokenHash] = params.Session
	m.audits = append(m.audits, params.Audit)

	enriched := m.enrichUserLocked(u)
	roles := m.rolesForUserLocked(enriched)
	return &enriched, roles, []iam.Workspace{ws}, nil
}

func (m *memRepo) GetUserByIdentifier(_ context.Context, identifier string) (*iam.User, []iam.Role, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, u := range m.users {
		if strings.EqualFold(u.Email, identifier) || u.Username == identifier || (u.EmployeeNo != nil && *u.EmployeeNo == identifier) {
			enriched := m.enrichUserLocked(u)
			return &enriched, m.rolesForUserLocked(enriched), nil
		}
	}
	return nil, nil, iam.NewError(404, "not_found", "用户不存在")
}

func (m *memRepo) GetUserByID(_ context.Context, userID string) (*iam.User, []iam.Role, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[userID]
	if !ok {
		return nil, nil, iam.NewError(404, "not_found", "用户不存在")
	}
	enriched := m.enrichUserLocked(u)
	return &enriched, m.rolesForUserLocked(enriched), nil
}

func (m *memRepo) CreateSession(_ context.Context, sess iam.Session, updateLastLogin bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions[sess.TokenHash] = sess
	if updateLastLogin {
		if u, ok := m.users[sess.UserID]; ok {
			t := sess.CreatedAt
			u.LastLoginAt = &t
			m.users[u.ID] = u
		}
	}
	return nil
}

func (m *memRepo) GetSessionByTokenHash(_ context.Context, tokenHash string) (*iam.Session, *iam.User, []iam.Role, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[tokenHash]
	if !ok {
		return nil, nil, nil, iam.NewError(404, "not_found", "会话不存在")
	}
	u, ok := m.users[s.UserID]
	if !ok {
		return nil, nil, nil, iam.NewError(404, "not_found", "用户不存在")
	}
	enriched := m.enrichUserLocked(u)
	sCopy := s
	return &sCopy, &enriched, m.rolesForUserLocked(enriched), nil
}

func (m *memRepo) RevokeSession(_ context.Context, sessionID string, revokedAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, s := range m.sessions {
		if s.ID == sessionID {
			s.RevokedAt = &revokedAt
			m.sessions[k] = s
			return nil
		}
	}
	return nil
}

func (m *memRepo) ListWorkspacesForUser(_ context.Context, userID string) ([]iam.Workspace, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[userID]
	if !ok {
		return nil, iam.NewError(404, "not_found", "用户不存在")
	}
	var out []iam.Workspace
	for _, ws := range m.workspaces {
		if ws.Kind == iam.WorkspacePersonal && (ws.ID == "ws_admin" && u.ID == "usr_admin" || strings.Contains(ws.Name, u.DisplayName)) {
			out = append(out, ws)
		}
		if ws.Kind == iam.WorkspaceDept && ws.DeptID != nil && u.PrimaryDeptID != nil && *ws.DeptID == *u.PrimaryDeptID {
			d := m.departments[*ws.DeptID]
			if !d.IsPendingBucket && d.Status == iam.DeptStatusActive {
				out = append(out, ws)
			}
		}
		if ws.Kind == iam.WorkspaceGroup && ws.GroupID != nil {
			g := m.groups[*ws.GroupID]
			if g.ArchivedAt == nil {
				for _, gm := range m.groupMembers[*ws.GroupID] {
					if gm.UserID == userID {
						out = append(out, ws)
						break
					}
				}
			}
		}
	}
	return out, nil
}

func (m *memRepo) ListDepartments(_ context.Context, filter iamapp.ListDepartmentsFilter) ([]iam.Department, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []iam.Department
	for _, d := range m.departments {
		if !filter.IncludeDisabled && filter.Status == nil && d.Status == iam.DeptStatusDisabled {
			continue
		}
		if filter.Status != nil && d.Status != *filter.Status {
			continue
		}
		out = append(out, d)
	}
	slices.SortFunc(out, func(a, b iam.Department) int {
		return strings.Compare(a.AncestorsPath, b.AncestorsPath)
	})
	return out, nil
}

func (m *memRepo) GetDepartment(_ context.Context, id string) (*iam.Department, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.departments[id]
	if !ok {
		return nil, iam.NewError(404, "not_found", "部门不存在")
	}
	return &d, nil
}

func (m *memRepo) CreateDepartment(_ context.Context, dept iam.Department, workspaceName string, audit iam.AuditLogEntry) (*iam.Department, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, d := range m.departments {
		if d.Name == dept.Name && ((d.ParentID == nil && dept.ParentID == nil) || (d.ParentID != nil && dept.ParentID != nil && *d.ParentID == *dept.ParentID)) {
			return nil, iam.NewError(409, "conflict", "同级下已存在同名部门")
		}
	}
	m.departments[dept.ID] = dept
	did := dept.ID
	m.workspaces["ws_"+dept.ID] = iam.Workspace{ID: "ws_" + dept.ID, Name: workspaceName, Kind: iam.WorkspaceDept, DeptID: &did}
	m.audits = append(m.audits, audit)
	return &dept, nil
}

func (m *memRepo) UpdateDepartmentTree(_ context.Context, id string, updater func(current iam.Department, parent *iam.Department) (iam.Department, error), targetParentID *string, workspaceName *string, audit iam.AuditLogEntry) (*iam.Department, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, ok := m.departments[id]
	if !ok {
		return nil, iam.NewError(404, "not_found", "部门不存在")
	}
	var parent *iam.Department
	if targetParentID != nil {
		p, ok := m.departments[*targetParentID]
		if !ok {
			return nil, iam.NewError(404, "not_found", "目标上级部门不存在")
		}
		parent = &p
	}
	updated, err := updater(cur, parent)
	if err != nil {
		return nil, err
	}
	oldPrefix := cur.AncestorsPath
	newPrefix := updated.AncestorsPath
	m.departments[id] = updated
	if oldPrefix != newPrefix {
		for k, d := range m.departments {
			if k == id {
				continue
			}
			if strings.HasPrefix(d.AncestorsPath, oldPrefix) {
				d.AncestorsPath = iam.ReparentSubtreePath(oldPrefix, newPrefix, d.AncestorsPath)
				m.departments[k] = d
			}
		}
	}
	if workspaceName != nil {
		for wk, ws := range m.workspaces {
			if ws.Kind == iam.WorkspaceDept && ws.DeptID != nil && *ws.DeptID == id {
				ws.Name = *workspaceName
				m.workspaces[wk] = ws
			}
		}
	}
	m.audits = append(m.audits, audit)
	return &updated, nil
}

func (m *memRepo) DeleteDepartment(_ context.Context, id string, audit iam.AuditLogEntry) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.departments[id]; !ok {
		return iam.NewError(404, "not_found", "部门不存在")
	}
	for _, d := range m.departments {
		if d.ParentID != nil && *d.ParentID == id {
			return iam.NewError(409, "department_not_empty", "部门下仍存在子部门")
		}
	}
	for _, u := range m.users {
		if u.PrimaryDeptID != nil && *u.PrimaryDeptID == id {
			return iam.NewError(409, "department_not_empty", "部门下仍存在成员")
		}
	}
	delete(m.departments, id)
	delete(m.workspaces, "ws_"+id)
	m.audits = append(m.audits, audit)
	return nil
}

func (m *memRepo) ListUsers(_ context.Context, filter iamapp.ListUsersFilter) ([]iam.User, int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []iam.User
	for _, u := range m.users {
		if filter.DeptID != "" && (u.PrimaryDeptID == nil || *u.PrimaryDeptID != filter.DeptID) {
			continue
		}
		if filter.Status != nil && u.Status != *filter.Status {
			continue
		}
		if filter.Query != "" && !strings.Contains(strings.ToLower(u.DisplayName+u.Email), strings.ToLower(filter.Query)) {
			continue
		}
		out = append(out, m.enrichUserLocked(u))
	}
	return out, len(out), nil
}

func (m *memRepo) CountActiveSuperAdmins(_ context.Context, excludeUserID string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cnt := 0
	for _, u := range m.users {
		if u.ID == excludeUserID || u.Status != iam.UserStatusActive {
			continue
		}
		if u.IsSuperAdmin || slices.Contains(m.userRoles[u.ID], iam.RoleSuperAdminID) {
			cnt++
		}
	}
	return cnt, nil
}

func (m *memRepo) UpdateUserAssignment(_ context.Context, userID string, input iamapp.UpdateUserAssignmentInput, audit iam.AuditLogEntry) (*iam.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[userID]
	if !ok {
		return nil, iam.NewError(404, "not_found", "用户不存在")
	}
	if input.PrimaryDeptID.Set {
		u.PrimaryDeptID = input.PrimaryDeptID.Value
	}
	if input.Status != nil {
		u.Status = *input.Status
	}
	if input.DisplayName != nil {
		u.DisplayName = *input.DisplayName
	}
	if input.EmployeeNo.Set {
		u.EmployeeNo = input.EmployeeNo.Value
	}
	if input.RoleIDs != nil {
		m.userRoles[userID] = *input.RoleIDs
		u.IsSuperAdmin = slices.Contains(*input.RoleIDs, iam.RoleSuperAdminID)
	}
	if input.GroupIDs != nil {
		targetSet := map[string]bool{}
		for _, gid := range *input.GroupIDs {
			targetSet[gid] = true
		}
		for gid := range m.groups {
			var next []iam.GroupMemberAssignment
			var had bool
			for _, gm := range m.groupMembers[gid] {
				if gm.UserID == userID {
					had = true
					if targetSet[gid] {
						next = append(next, gm)
					}
				} else {
					next = append(next, gm)
				}
			}
			if targetSet[gid] && !had {
				next = append(next, iam.GroupMemberAssignment{UserID: userID, MemberRole: iam.GroupMemberMember})
			}
			m.groupMembers[gid] = next
		}
	}
	m.users[userID] = u
	m.audits = append(m.audits, audit)
	enriched := m.enrichUserLocked(u)
	return &enriched, nil
}

func (m *memRepo) ListGroups(_ context.Context, filter iamapp.ListGroupsFilter) ([]iam.Group, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []iam.Group
	for _, g := range m.groups {
		if !filter.IncludeArchived && g.ArchivedAt != nil {
			continue
		}
		g.RoleIDs = m.groupRoles[g.ID]
		g.MemberCount = len(m.groupMembers[g.ID])
		out = append(out, g)
	}
	return out, nil
}

func (m *memRepo) GetGroup(_ context.Context, id string) (*iam.Group, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	g, ok := m.groups[id]
	if !ok {
		return nil, iam.NewError(404, "not_found", "项目组不存在")
	}
	g.RoleIDs = m.groupRoles[g.ID]
	g.MemberCount = len(m.groupMembers[g.ID])
	return &g, nil
}

func (m *memRepo) CreateGroup(_ context.Context, group iam.Group, roleIDs []string, workspaceName string, audit iam.AuditLogEntry) (*iam.Group, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, g := range m.groups {
		if g.Code == group.Code {
			return nil, iam.NewError(409, "conflict", "项目组编码已存在")
		}
	}
	m.groups[group.ID] = group
	m.groupRoles[group.ID] = roleIDs
	gid := group.ID
	m.workspaces["ws_"+group.ID] = iam.Workspace{ID: "ws_" + group.ID, Name: workspaceName, Kind: iam.WorkspaceGroup, GroupID: &gid}
	m.audits = append(m.audits, audit)
	return &group, nil
}

func (m *memRepo) UpdateGroup(_ context.Context, id string, input iamapp.UpdateGroupInput, archivedAt *time.Time, updateArchived bool, audit iam.AuditLogEntry) (*iam.Group, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	g, ok := m.groups[id]
	if !ok {
		return nil, iam.NewError(404, "not_found", "项目组不存在")
	}
	if input.Name != nil {
		g.Name = *input.Name
	}
	if input.Description != nil {
		g.Description = *input.Description
	}
	if input.OwnerUserID.Set {
		g.OwnerUserID = input.OwnerUserID.Value
	}
	if updateArchived {
		g.ArchivedAt = archivedAt
	}
	if input.RoleIDs != nil {
		m.groupRoles[id] = *input.RoleIDs
	}
	m.groups[id] = g
	g.RoleIDs = m.groupRoles[id]
	g.MemberCount = len(m.groupMembers[id])
	m.audits = append(m.audits, audit)
	return &g, nil
}

func (m *memRepo) ListGroupMembers(_ context.Context, groupID string) ([]iam.GroupMember, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	assignments := m.groupMembers[groupID]
	out := make([]iam.GroupMember, 0, len(assignments))
	for _, a := range assignments {
		u := m.users[a.UserID]
		out = append(out, iam.GroupMember{
			UserID:      u.ID,
			DisplayName: u.DisplayName,
			Email:       u.Email,
			EmployeeNo:  u.EmployeeNo,
			MemberRole:  a.MemberRole,
		})
	}
	return out, nil
}

func (m *memRepo) ReplaceGroupMembers(_ context.Context, groupID string, members []iam.GroupMemberAssignment, audit iam.AuditLogEntry) ([]iam.GroupMember, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.groupMembers[groupID] = members
	out := make([]iam.GroupMember, 0, len(members))
	for _, a := range members {
		u := m.users[a.UserID]
		out = append(out, iam.GroupMember{
			UserID:      u.ID,
			DisplayName: u.DisplayName,
			Email:       u.Email,
			EmployeeNo:  u.EmployeeNo,
			MemberRole:  a.MemberRole,
		})
	}
	m.audits = append(m.audits, audit)
	return out, nil
}

func (m *memRepo) ListRoles(context.Context) ([]iam.Role, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []iam.Role
	for _, r := range m.roles {
		out = append(out, r)
	}
	return out, nil
}

func (m *memRepo) GetRole(_ context.Context, id string) (*iam.Role, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.roles[id]
	if !ok {
		return nil, iam.NewError(404, "not_found", "角色不存在")
	}
	return &r, nil
}

func (m *memRepo) CreateRole(_ context.Context, role iam.Role, audit iam.AuditLogEntry) (*iam.Role, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.roles {
		if r.Code == role.Code {
			return nil, iam.NewError(409, "conflict", "角色编码已存在")
		}
	}
	m.roles[role.ID] = role
	m.audits = append(m.audits, audit)
	return &role, nil
}

func (m *memRepo) UpdateRole(_ context.Context, id string, input iamapp.UpdateRoleInput, audit iam.AuditLogEntry) (*iam.Role, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.roles[id]
	if !ok {
		return nil, iam.NewError(404, "not_found", "角色不存在")
	}
	if input.Name != nil {
		r.Name = *input.Name
	}
	if input.Description != nil {
		r.Description = *input.Description
	}
	if input.DataScope != nil {
		r.DataScope = *input.DataScope
	}
	if input.Permissions != nil {
		r.Permissions = *input.Permissions
	}
	if input.ResourceGrants != nil {
		r.ResourceGrants = *input.ResourceGrants
	}
	m.roles[id] = r
	m.audits = append(m.audits, audit)
	return &r, nil
}

func (m *memRepo) ListAuditLogs(_ context.Context, filter iamapp.ListAuditLogsFilter) ([]iam.AuditLogEntry, int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var matched []iam.AuditLogEntry
	for i := len(m.audits) - 1; i >= 0; i-- {
		a := m.audits[i]
		if filter.Action != "" && a.Action != filter.Action {
			continue
		}
		if filter.ActorUserID != "" && a.ActorUserID != filter.ActorUserID {
			continue
		}
		matched = append(matched, a)
	}
	total := len(matched)
	if filter.Offset >= total {
		return []iam.AuditLogEntry{}, total, nil
	}
	end := filter.Offset + filter.Limit
	if end > total {
		end = total
	}
	return matched[filter.Offset:end], total, nil
}

func (m *memRepo) WriteAuditLog(_ context.Context, entry iam.AuditLogEntry) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.audits = append(m.audits, entry)
	return nil
}

func newTestHasher(t *testing.T) *crypto.Argon2Hasher {
	t.Helper()
	h, err := crypto.NewArgon2HasherWithParams(crypto.Argon2Params{
		Memory:      4096,
		Iterations:  1,
		Parallelism: 1,
		SaltLength:  16,
		KeyLength:   32,
	})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestSelfRegistrationDomainAllowlistAndOrgFlow(t *testing.T) {
	ctx := context.Background()
	repo := newMemRepo()
	hasher := newTestHasher(t)
	clk := &fakeClock{now: time.Date(2026, 11, 28, 4, 0, 0, 0, time.UTC)}
	regEnabled := true
	svc := iamapp.NewService(repo, hasher, &fakeTokens{}, nil, iamapp.Config{
		RegistrationEnabledOverride: &regEnabled,
		AllowedEmailDomainsOverride: []string{"corp.test"},
		SessionTTL:                  12 * time.Hour,
	}, clk)

	meta := iamapp.RequestMeta{RequestID: "req_1", IPAddress: "127.0.0.1"}

	// Domain rejected
	_, _, _, err := svc.Register(ctx, iamapp.RegisterInput{
		Email:       "outsider@gmail.com",
		Password:    "valid-long-password-123",
		DisplayName: "Outsider",
	}, meta)
	if err == nil || err.(*iam.Error).Code != "registration_domain_denied" {
		t.Fatalf("expected registration_domain_denied, got %v", err)
	}

	// Valid self-registration -> lands in dept_pending + pending_assignment + role_designer + personal workspace
	sessPayload, rawTok, _, err := svc.Register(ctx, iamapp.RegisterInput{
		Email:       "designer1@corp.test",
		Password:    "designer-password-2026",
		DisplayName: "设计师甲",
	}, meta)
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	if !sessPayload.Authenticated || sessPayload.User == nil || *sessPayload.User.PrimaryDeptID != iam.PendingDepartmentID {
		t.Fatalf("unexpected registered user: %+v", sessPayload)
	}
	if sessPayload.User.Status != iam.UserStatusPendingAssignment || sessPayload.IsSuperAdmin || len(sessPayload.Workspaces) != 1 {
		t.Fatalf("unexpected session state: %+v", sessPayload)
	}

	// Designer cannot access /avatars or admin endpoints
	designerActor, err := svc.ResolveSession(ctx, rawTok)
	if err != nil || designerActor == nil {
		t.Fatalf("ResolveSession failed: %v", err)
	}
	if err := svc.CheckAvatarAccess(designerActor); err == nil || err.(*iam.Error).Code != "avatar_admin_required" {
		t.Fatalf("expected avatar_admin_required for designer, got %v", err)
	}
	if _, err := svc.ListDepartments(ctx, designerActor, iamapp.ListDepartmentsFilter{}); err == nil || err.(*iam.Error).Code != "permission_denied" {
		t.Fatalf("expected permission_denied for designer, got %v", err)
	}

	// Seed admin and log in
	repo.seedAdmin(t, hasher)
	adminPayload, adminTok, _, err := svc.Login(ctx, iamapp.LoginInput{
		Identifier: "admin@corp.test",
		Password:   "admin-super-secret-123",
	}, meta)
	if err != nil || !adminPayload.IsSuperAdmin {
		t.Fatalf("admin login failed: %+v, err=%v", adminPayload, err)
	}
	adminActor, err := svc.ResolveSession(ctx, adminTok)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.CheckAvatarAccess(adminActor); err != nil {
		t.Fatalf("super_admin must pass CheckAvatarAccess, got %v", err)
	}

	// Create dept tree & test cycle rejection + subtree reparent
	brandDept, err := svc.CreateDepartment(ctx, adminActor, iamapp.CreateDepartmentInput{Name: "品牌视觉部"}, meta)
	if err != nil {
		t.Fatalf("CreateDepartment failed: %v", err)
	}
	subDept, err := svc.CreateDepartment(ctx, adminActor, iamapp.CreateDepartmentInput{ParentID: &brandDept.ID, Name: "电商设计组"}, meta)
	if err != nil {
		t.Fatalf("CreateDepartment child failed: %v", err)
	}
	_, err = svc.UpdateDepartment(ctx, adminActor, brandDept.ID, iamapp.UpdateDepartmentInput{
		ParentID: iamapp.OptionalString{Set: true, Value: &subDept.ID},
	}, meta)
	if err == nil || err.(*iam.Error).Code != "department_cycle_denied" {
		t.Fatalf("expected department_cycle_denied, got %v", err)
	}

	// Non-empty dept cannot be deleted
	if err := svc.DeleteDepartment(ctx, adminActor, brandDept.ID, meta); err == nil || err.(*iam.Error).Code != "department_not_empty" {
		t.Fatalf("expected department_not_empty, got %v", err)
	}

	// Cannot grant avatar:* to non-super_admin role
	_, err = svc.CreateRole(ctx, adminActor, iamapp.CreateRoleInput{
		Code:        "sneaky_role",
		Name:        "Sneaky",
		DataScope:   iam.ScopeDept,
		Permissions: []string{"menu:studio:avatar"},
	}, meta)
	if err == nil || err.(*iam.Error).Code != "avatar_admin_required" {
		t.Fatalf("expected avatar_admin_required when creating non-super_admin role with avatar perm, got %v", err)
	}

	// Create cross-dept group and assign designer1
	grp, err := svc.CreateGroup(ctx, adminActor, iamapp.CreateGroupInput{
		Name: "618 大促专项组",
		Code: "promo_618",
	}, meta)
	if err != nil {
		t.Fatalf("CreateGroup failed: %v", err)
	}
	members, err := svc.SetGroupMembers(ctx, adminActor, grp.ID, []iam.GroupMemberAssignment{
		{UserID: sessPayload.User.ID, MemberRole: iam.GroupMemberLead},
	}, meta)
	if err != nil || len(members) != 1 {
		t.Fatalf("SetGroupMembers failed: %v", err)
	}
	wsList, err := svc.ListWorkspaces(ctx, designerActor)
	if err != nil || len(wsList) != 2 {
		t.Fatalf("expected personal + group workspace (2), got %+v (err=%v)", wsList, err)
	}

	// Logout revokes session
	if err := svc.Logout(ctx, designerActor, meta); err != nil {
		t.Fatalf("Logout failed: %v", err)
	}
	afterLogout, err := svc.ResolveSession(ctx, rawTok)
	if err != nil || afterLogout != nil {
		t.Fatalf("expected nil session after logout, got %+v, err=%v", afterLogout, err)
	}
}

func TestAuthRateLimitDisabledRegistrationAndLoginFailures(t *testing.T) {
	ctx := context.Background()
	hasher := newTestHasher(t)
	clk := &fakeClock{now: time.Date(2026, 11, 28, 5, 0, 0, 0, time.UTC)}

	// 1. Registration disabled -> 403 registration_disabled
	repoDisabled := newMemRepo()
	regFalse := false
	svcDisabled := iamapp.NewService(repoDisabled, hasher, &fakeTokens{}, nil, iamapp.Config{
		RegistrationEnabledOverride: &regFalse,
	}, clk)
	_, _, _, err := svcDisabled.Register(ctx, iamapp.RegisterInput{
		Email:       "u1@corp.test",
		Password:    "valid-password-2026",
		DisplayName: "User 1",
	}, iamapp.RequestMeta{IPAddress: "10.0.0.1"})
	if err == nil || err.(*iam.Error).Code != "registration_disabled" || err.(*iam.Error).HTTPStatus != 403 {
		t.Fatalf("expected 403 registration_disabled, got %v", err)
	}

	// 2. Rate limiting on Register & Login -> 429 auth_rate_limit
	repo := newMemRepo()
	repo.seedAdmin(t, hasher)
	regTrue := true
	svc := iamapp.NewService(repo, hasher, &fakeTokens{}, nil, iamapp.Config{
		RegistrationEnabledOverride: &regTrue,
		RateLimitWindow:             time.Minute,
		RateLimitMaxAttempts:        2,
	}, clk)

	regMeta := iamapp.RequestMeta{RequestID: "req_rl", IPAddress: "10.0.0.2"}
	for i := 0; i < 2; i++ {
		_, _, _, err = svc.Register(ctx, iamapp.RegisterInput{
			Email:       "bad", // counts against reg:ip:10.0.0.2 before validation
			Password:    "valid-password-2026",
			DisplayName: "RL",
		}, regMeta)
		if err == nil || err.(*iam.Error).HTTPStatus != 400 {
			t.Fatalf("attempt %d expected 400 invalid_input, got %v", i, err)
		}
	}
	_, _, _, err = svc.Register(ctx, iamapp.RegisterInput{
		Email:       "u2@corp.test",
		Password:    "valid-password-2026",
		DisplayName: "RL Blocked",
	}, regMeta)
	if err == nil || err.(*iam.Error).HTTPStatus != 429 || err.(*iam.Error).Code != "auth_rate_limit" {
		t.Fatalf("expected 429 auth_rate_limit on Register, got %v", err)
	}

	// Login failures: 401 wrong password & unknown user, then 429 auth_rate_limit
	loginMeta := iamapp.RequestMeta{RequestID: "req_login", IPAddress: "10.0.0.3"}
	_, _, _, err = svc.Login(ctx, iamapp.LoginInput{Identifier: "nonexistent@corp.test", Password: "wrong-password-123"}, loginMeta)
	if err == nil || err.(*iam.Error).HTTPStatus != 401 || err.(*iam.Error).Code != "authentication_failed" {
		t.Fatalf("expected 401 authentication_failed for unknown user, got %v", err)
	}
	_, _, _, err = svc.Login(ctx, iamapp.LoginInput{Identifier: "admin@corp.test", Password: "wrong-password-123"}, loginMeta)
	if err == nil || err.(*iam.Error).HTTPStatus != 401 || err.(*iam.Error).Code != "authentication_failed" {
		t.Fatalf("expected 401 authentication_failed for wrong password, got %v", err)
	}
	_, _, _, err = svc.Login(ctx, iamapp.LoginInput{Identifier: "admin@corp.test", Password: "admin-super-secret-123"}, loginMeta)
	if err == nil || err.(*iam.Error).HTTPStatus != 429 || err.(*iam.Error).Code != "auth_rate_limit" {
		t.Fatalf("expected 429 auth_rate_limit on Login, got %v", err)
	}

	// 3. Disabled and locked users receive 403 user_disabled on Login
	repo2 := newMemRepo()
	admin := repo2.seedAdmin(t, hasher)
	svc2 := iamapp.NewService(repo2, hasher, &fakeTokens{}, nil, iamapp.Config{
		RegistrationEnabledOverride: &regTrue,
		RateLimitMaxAttempts:        50,
	}, clk)
	_, _, _, err = svc2.Register(ctx, iamapp.RegisterInput{
		Email:       "worker1@corp.test",
		Password:    "worker-password-2026",
		DisplayName: "Worker 1",
	}, iamapp.RequestMeta{IPAddress: "10.0.0.4"})
	if err != nil {
		t.Fatalf("register worker1 failed: %v", err)
	}
	_, adminTok, _, err := svc2.Login(ctx, iamapp.LoginInput{
		Identifier: admin.Email,
		Password:   "admin-super-secret-123",
	}, iamapp.RequestMeta{IPAddress: "10.0.0.4"})
	if err != nil {
		t.Fatalf("admin login failed: %v", err)
	}
	adminActor, err := svc2.ResolveSession(ctx, adminTok)
	if err != nil {
		t.Fatal(err)
	}
	users, _, err := svc2.ListUsers(ctx, adminActor, iamapp.ListUsersFilter{Query: "worker1@corp.test"})
	if err != nil || len(users) != 1 {
		t.Fatalf("ListUsers failed: %+v, err=%v", users, err)
	}
	disabledStatus := iam.UserStatusDisabled
	if _, err := svc2.UpdateUserAssignment(ctx, adminActor, users[0].ID, iamapp.UpdateUserAssignmentInput{Status: &disabledStatus}, iamapp.RequestMeta{}); err != nil {
		t.Fatalf("disable user failed: %v", err)
	}
	_, _, _, err = svc2.Login(ctx, iamapp.LoginInput{
		Identifier: "worker1@corp.test",
		Password:   "worker-password-2026",
	}, iamapp.RequestMeta{IPAddress: "10.0.0.4"})
	if err == nil || err.(*iam.Error).HTTPStatus != 403 || err.(*iam.Error).Code != "user_disabled" {
		t.Fatalf("expected 403 user_disabled for disabled user, got %v", err)
	}
	lockedStatus := iam.UserStatusLocked
	if _, err := svc2.UpdateUserAssignment(ctx, adminActor, users[0].ID, iamapp.UpdateUserAssignmentInput{Status: &lockedStatus}, iamapp.RequestMeta{}); err != nil {
		t.Fatalf("lock user failed: %v", err)
	}
	_, _, _, err = svc2.Login(ctx, iamapp.LoginInput{
		Identifier: "worker1@corp.test",
		Password:   "worker-password-2026",
	}, iamapp.RequestMeta{IPAddress: "10.0.0.4"})
	if err == nil || err.(*iam.Error).HTTPStatus != 403 || err.(*iam.Error).Code != "user_disabled" {
		t.Fatalf("expected 403 user_disabled for locked user, got %v", err)
	}
}

func TestDepartmentTreeReparentAndSystemDeptGuards(t *testing.T) {
	ctx := context.Background()
	repo := newMemRepo()
	hasher := newTestHasher(t)
	clk := &fakeClock{now: time.Date(2026, 11, 28, 6, 0, 0, 0, time.UTC)}
	svc := iamapp.NewService(repo, hasher, &fakeTokens{}, nil, iamapp.Config{RateLimitMaxAttempts: 50}, clk)

	repo.seedAdmin(t, hasher)
	_, adminTok, _, err := svc.Login(ctx, iamapp.LoginInput{
		Identifier: "admin@corp.test",
		Password:   "admin-super-secret-123",
	}, iamapp.RequestMeta{})
	if err != nil {
		t.Fatal(err)
	}
	adminActor, err := svc.ResolveSession(ctx, adminTok)
	if err != nil {
		t.Fatal(err)
	}
	meta := iamapp.RequestMeta{RequestID: "req_dept"}

	// Protect dept_root and dept_pending from disabling or moving
	disabled := iam.DeptStatusDisabled
	if _, err := svc.UpdateDepartment(ctx, adminActor, iam.RootDepartmentID, iamapp.UpdateDepartmentInput{Status: &disabled}, meta); err == nil || err.(*iam.Error).HTTPStatus != 409 || err.(*iam.Error).Code != "conflict" {
		t.Fatalf("expected 409 conflict when disabling dept_root, got %v", err)
	}
	if _, err := svc.UpdateDepartment(ctx, adminActor, iam.PendingDepartmentID, iamapp.UpdateDepartmentInput{Status: &disabled}, meta); err == nil || err.(*iam.Error).HTTPStatus != 409 || err.(*iam.Error).Code != "conflict" {
		t.Fatalf("expected 409 conflict when disabling dept_pending, got %v", err)
	}

	// Build 3-level subtree: deptA -> deptB -> deptC, plus sibling deptTarget
	deptA, err := svc.CreateDepartment(ctx, adminActor, iamapp.CreateDepartmentInput{Name: "创作中心"}, meta)
	if err != nil {
		t.Fatal(err)
	}
	deptB, err := svc.CreateDepartment(ctx, adminActor, iamapp.CreateDepartmentInput{ParentID: &deptA.ID, Name: "视觉设计部"}, meta)
	if err != nil {
		t.Fatal(err)
	}
	deptC, err := svc.CreateDepartment(ctx, adminActor, iamapp.CreateDepartmentInput{ParentID: &deptB.ID, Name: "三维动效组"}, meta)
	if err != nil {
		t.Fatal(err)
	}
	deptTarget, err := svc.CreateDepartment(ctx, adminActor, iamapp.CreateDepartmentInput{Name: "数字营销部"}, meta)
	if err != nil {
		t.Fatal(err)
	}

	// Cannot move dept_root or dept_pending under deptTarget
	if _, err := svc.UpdateDepartment(ctx, adminActor, iam.RootDepartmentID, iamapp.UpdateDepartmentInput{
		ParentID: iamapp.OptionalString{Set: true, Value: &deptTarget.ID},
	}, meta); err == nil || err.(*iam.Error).HTTPStatus != 409 || err.(*iam.Error).Code != "conflict" {
		t.Fatalf("expected 409 conflict when moving dept_root, got %v", err)
	}
	if _, err := svc.UpdateDepartment(ctx, adminActor, iam.PendingDepartmentID, iamapp.UpdateDepartmentInput{
		ParentID: iamapp.OptionalString{Set: true, Value: &deptTarget.ID},
	}, meta); err == nil || err.(*iam.Error).HTTPStatus != 409 || err.(*iam.Error).Code != "conflict" {
		t.Fatalf("expected 409 conflict when moving dept_pending, got %v", err)
	}

	// Reparent deptB (with child deptC) under deptTarget + rename deptB (updates dept workspace name)
	newName := "品牌视觉部"
	updatedB, err := svc.UpdateDepartment(ctx, adminActor, deptB.ID, iamapp.UpdateDepartmentInput{
		ParentID: iamapp.OptionalString{Set: true, Value: &deptTarget.ID},
		Name:     &newName,
	}, meta)
	if err != nil {
		t.Fatalf("UpdateDepartment reparent failed: %v", err)
	}
	wantBPath := "/dept_root/" + deptTarget.ID + "/" + deptB.ID + "/"
	if updatedB.AncestorsPath != wantBPath {
		t.Fatalf("updatedB.AncestorsPath = %q, want %q", updatedB.AncestorsPath, wantBPath)
	}
	gotC, err := repo.GetDepartment(ctx, deptC.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantCPath := wantBPath + deptC.ID + "/"
	if gotC.AncestorsPath != wantCPath {
		t.Fatalf("child deptC.AncestorsPath = %q, want %q", gotC.AncestorsPath, wantCPath)
	}
	// Verify dept workspace renamed
	wsNameFound := false
	for _, ws := range repo.workspaces {
		if ws.Kind == iam.WorkspaceDept && ws.DeptID != nil && *ws.DeptID == deptB.ID && ws.Name == "品牌视觉部 空间" {
			wsNameFound = true
		}
	}
	if !wsNameFound {
		t.Fatalf("expected deptB workspace to be renamed to '品牌视觉部 空间'")
	}
}

func TestUserAssignmentGuardsGroupArchiveAndAdminReadRoutes(t *testing.T) {
	ctx := context.Background()
	repo := newMemRepo()
	hasher := newTestHasher(t)
	clk := &fakeClock{now: time.Date(2026, 11, 28, 7, 0, 0, 0, time.UTC)}
	regTrue := true
	svc := iamapp.NewService(repo, hasher, &fakeTokens{}, nil, iamapp.Config{
		RegistrationEnabledOverride: &regTrue,
		RateLimitMaxAttempts:        50,
	}, clk)

	admin := repo.seedAdmin(t, hasher)
	_, adminTok, _, err := svc.Login(ctx, iamapp.LoginInput{
		Identifier: admin.Email,
		Password:   "admin-super-secret-123",
	}, iamapp.RequestMeta{})
	if err != nil {
		t.Fatal(err)
	}
	adminActor, err := svc.ResolveSession(ctx, adminTok)
	if err != nil {
		t.Fatal(err)
	}
	meta := iamapp.RequestMeta{RequestID: "req_rbac"}

	// Register userA and userB
	regA, tokA, _, err := svc.Register(ctx, iamapp.RegisterInput{
		Email:       "orgmgr@corp.test",
		Password:    "orgmgr-password-2026",
		DisplayName: "组织管理员",
	}, meta)
	if err != nil {
		t.Fatal(err)
	}
	regB, tokB, _, err := svc.Register(ctx, iamapp.RegisterInput{
		Email:       "member@corp.test",
		Password:    "member-password-2026",
		DisplayName: "普通设计师",
	}, meta)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Last active super_admin protection: cannot remove super_admin role or disable/self-disable
	designerOnly := []string{iam.RoleDesignerID}
	if _, err := svc.UpdateUserAssignment(ctx, adminActor, admin.ID, iamapp.UpdateUserAssignmentInput{RoleIDs: &designerOnly}, meta); err == nil || err.(*iam.Error).HTTPStatus != 409 || err.(*iam.Error).Code != "role_in_use" {
		t.Fatalf("expected 409 role_in_use when stripping last super_admin, got %v", err)
	}
	disabledUser := iam.UserStatusDisabled
	if _, err := svc.UpdateUserAssignment(ctx, adminActor, admin.ID, iamapp.UpdateUserAssignmentInput{Status: &disabledUser}, meta); err == nil || err.(*iam.Error).HTTPStatus != 409 || err.(*iam.Error).Code != "conflict" {
		t.Fatalf("expected 409 conflict on self-disable, got %v", err)
	}

	// Create a second super_admin (regB) so self-disable vs last-super_admin can be distinguished,
	// then strip regB back to designer and test disabled department guard + non-super_admin granting super_admin.
	orgRole, err := svc.CreateRole(ctx, adminActor, iamapp.CreateRoleInput{
		Code:        "org_admin",
		Name:        "组织管理专员",
		DataScope:   iam.ScopeDeptAndChildren,
		Permissions: []string{"menu:admin:console", "iam:user:manage"},
	}, meta)
	if err != nil {
		t.Fatal(err)
	}
	activeStatus := iam.UserStatusActive
	orgRoleIDs := []string{orgRole.ID}
	if _, err := svc.UpdateUserAssignment(ctx, adminActor, regA.User.ID, iamapp.UpdateUserAssignmentInput{
		RoleIDs: &orgRoleIDs,
		Status:  &activeStatus,
	}, meta); err != nil {
		t.Fatal(err)
	}
	orgActor, err := svc.ResolveSession(ctx, tokA)
	if err != nil {
		t.Fatal(err)
	}

	// Non-super_admin cannot grant super_admin role -> 403 role_denied
	superRoleIDs := []string{iam.RoleSuperAdminID}
	if _, err := svc.UpdateUserAssignment(ctx, orgActor, regB.User.ID, iamapp.UpdateUserAssignmentInput{
		RoleIDs: &superRoleIDs,
	}, meta); err == nil || err.(*iam.Error).HTTPStatus != 403 || err.(*iam.Error).Code != "role_denied" {
		t.Fatalf("expected 403 role_denied when non-super_admin grants super_admin, got %v", err)
	}

	// Cannot assign user to disabled department -> 409 conflict
	disabledDept, err := svc.CreateDepartment(ctx, adminActor, iamapp.CreateDepartmentInput{Name: "已撤销部门"}, meta)
	if err != nil {
		t.Fatal(err)
	}
	disabledDeptSt := iam.DeptStatusDisabled
	if _, err := svc.UpdateDepartment(ctx, adminActor, disabledDept.ID, iamapp.UpdateDepartmentInput{Status: &disabledDeptSt}, meta); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateUserAssignment(ctx, adminActor, regB.User.ID, iamapp.UpdateUserAssignmentInput{
		PrimaryDeptID: iamapp.OptionalString{Set: true, Value: &disabledDept.ID},
	}, meta); err == nil || err.(*iam.Error).HTTPStatus != 409 || err.(*iam.Error).Code != "conflict" {
		t.Fatalf("expected 409 conflict when assigning user to disabled department, got %v", err)
	}

	// 2. Group rejects super_admin role on CreateGroup and UpdateGroup -> 403 role_denied
	if _, err := svc.CreateGroup(ctx, adminActor, iamapp.CreateGroupInput{
		Name:    "特权组",
		Code:    "priv_grp",
		RoleIDs: []string{iam.RoleSuperAdminID},
	}, meta); err == nil || err.(*iam.Error).HTTPStatus != 403 || err.(*iam.Error).Code != "role_denied" {
		t.Fatalf("expected 403 role_denied on CreateGroup with super_admin, got %v", err)
	}

	// Create custom role for group (granting menu:studio:drama and ScopeDept)
	dramaRole, err := svc.CreateRole(ctx, adminActor, iamapp.CreateRoleInput{
		Code:        "drama_collab",
		Name:        "漫剧协作",
		DataScope:   iam.ScopeDept,
		Permissions: []string{"menu:studio:drama"},
	}, meta)
	if err != nil {
		t.Fatal(err)
	}
	grp, err := svc.CreateGroup(ctx, adminActor, iamapp.CreateGroupInput{
		Name:    "漫剧项目组",
		Code:    "drama_team",
		RoleIDs: []string{dramaRole.ID},
	}, meta)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateGroup(ctx, adminActor, grp.ID, iamapp.UpdateGroupInput{
		RoleIDs: &superRoleIDs,
	}, meta); err == nil || err.(*iam.Error).HTTPStatus != 403 || err.(*iam.Error).Code != "role_denied" {
		t.Fatalf("expected 403 role_denied on UpdateGroup with super_admin, got %v", err)
	}

	// Assign regB to group -> sees group workspace and inherits dramaRole permission & ScopeDept
	if _, err := svc.SetGroupMembers(ctx, adminActor, grp.ID, []iam.GroupMemberAssignment{
		{UserID: regB.User.ID, MemberRole: iam.GroupMemberMember},
	}, meta); err != nil {
		t.Fatal(err)
	}
	memberActor, err := svc.ResolveSession(ctx, tokB)
	if err != nil {
		t.Fatal(err)
	}
	if !iam.HasPermission(memberActor.Access, "menu:studio:drama") || memberActor.Access.MaxDataScope != iam.ScopeDept {
		t.Fatalf("expected group role permissions & ScopeDept, got %+v", memberActor.Access)
	}
	wsBefore, err := svc.ListWorkspaces(ctx, memberActor)
	if err != nil || len(wsBefore) != 2 {
		t.Fatalf("expected 2 workspaces before archive, got %+v (err=%v)", wsBefore, err)
	}

	// Archive group -> hides group workspace & revokes group-inherited roles on ResolveSession
	archived := true
	if _, err := svc.UpdateGroup(ctx, adminActor, grp.ID, iamapp.UpdateGroupInput{Archived: &archived}, meta); err != nil {
		t.Fatal(err)
	}
	memberAfter, err := svc.ResolveSession(ctx, tokB)
	if err != nil {
		t.Fatal(err)
	}
	if iam.HasPermission(memberAfter.Access, "menu:studio:drama") || memberAfter.Access.MaxDataScope != iam.ScopeGroup {
		t.Fatalf("expected group-inherited role revoked after archive, got %+v", memberAfter.Access)
	}
	wsAfter, err := svc.ListWorkspaces(ctx, memberAfter)
	if err != nil || len(wsAfter) != 1 {
		t.Fatalf("expected 1 personal workspace after group archive, got %+v (err=%v)", wsAfter, err)
	}

	// 3. ListUsers, ListRoles, ListPermissions, ListAuditLogs happy & 403 paths
	if _, _, err := svc.ListUsers(ctx, memberAfter, iamapp.ListUsersFilter{}); err == nil || err.(*iam.Error).Code != "permission_denied" {
		t.Fatalf("expected permission_denied on ListUsers for designer, got %v", err)
	}
	if _, err := svc.ListRoles(ctx, memberAfter); err == nil || err.(*iam.Error).Code != "permission_denied" {
		t.Fatalf("expected permission_denied on ListRoles for designer, got %v", err)
	}
	if _, err := svc.ListPermissions(ctx, memberAfter); err == nil || err.(*iam.Error).Code != "permission_denied" {
		t.Fatalf("expected permission_denied on ListPermissions for designer, got %v", err)
	}
	if _, _, err := svc.ListAuditLogs(ctx, memberAfter, iamapp.ListAuditLogsFilter{}); err == nil || err.(*iam.Error).Code != "permission_denied" {
		t.Fatalf("expected permission_denied on ListAuditLogs for designer, got %v", err)
	}

	if listedUsers, totalUsers, err := svc.ListUsers(ctx, adminActor, iamapp.ListUsersFilter{}); err != nil || totalUsers < 3 || len(listedUsers) < 3 {
		t.Fatalf("admin ListUsers failed: len=%d total=%d err=%v", len(listedUsers), totalUsers, err)
	}
	if listedRoles, err := svc.ListRoles(ctx, adminActor); err != nil || len(listedRoles) < 4 {
		t.Fatalf("admin ListRoles failed: len=%d err=%v", len(listedRoles), err)
	}
	if catalog, err := svc.ListPermissions(ctx, adminActor); err != nil || len(catalog.Permissions) == 0 || len(catalog.DataScopes) != 5 {
		t.Fatalf("admin ListPermissions failed: %+v err=%v", catalog, err)
	}
	if logs, totalLogs, err := svc.ListAuditLogs(ctx, adminActor, iamapp.ListAuditLogsFilter{Limit: 10}); err != nil || totalLogs == 0 || len(logs) == 0 {
		t.Fatalf("admin ListAuditLogs failed: len=%d total=%d err=%v", len(logs), totalLogs, err)
	}
}

func TestSuperAdminProtectionAndDisabledParentDeptGuards(t *testing.T) {
	ctx := context.Background()
	repo := newMemRepo()
	hasher := newTestHasher(t)
	clk := &fakeClock{now: time.Date(2026, 11, 28, 8, 0, 0, 0, time.UTC)}
	regTrue := true
	svc := iamapp.NewService(repo, hasher, &fakeTokens{}, nil, iamapp.Config{
		RegistrationEnabledOverride: &regTrue,
		RateLimitMaxAttempts:        50,
	}, clk)

	// Seed 2 active super_admins: usr_super1 and usr_super2
	pwHash, err := hasher.Hash("super-admin-password-2026")
	if err != nil {
		t.Fatal(err)
	}
	now := clk.Now()
	rootID := iam.RootDepartmentID
	seedSuper := func(id, username, email, displayName string) {
		repo.mu.Lock()
		defer repo.mu.Unlock()
		repo.users[id] = iam.User{
			ID: id, Username: username, DisplayName: displayName, Email: email,
			PrimaryDeptID: &rootID, PrimaryDeptPath: "/dept_root/",
			AuthProvider: iam.AuthProviderLocal, PasswordHash: pwHash,
			Status: iam.UserStatusActive, IsSuperAdmin: true,
			CreatedAt: now, UpdatedAt: now,
		}
		repo.userRoles[id] = []string{iam.RoleSuperAdminID}
		repo.workspaces["ws_"+id] = iam.Workspace{ID: "ws_" + id, Name: displayName + " 的个人空间", Kind: iam.WorkspacePersonal}
	}
	seedSuper("usr_super1", "super1", "super1@corp.test", "Super Admin 1")
	seedSuper("usr_super2", "super2", "super2@corp.test", "Super Admin 2")

	_, super2Tok, _, err := svc.Login(ctx, iamapp.LoginInput{
		Identifier: "super2@corp.test",
		Password:   "super-admin-password-2026",
	}, iamapp.RequestMeta{})
	if err != nil {
		t.Fatal(err)
	}
	super2Actor, err := svc.ResolveSession(ctx, super2Tok)
	if err != nil {
		t.Fatal(err)
	}

	meta := iamapp.RequestMeta{RequestID: "req_guard"}

	// Create delegated org_admin role with menu:admin:console + iam:user:manage (NOT super_admin)
	orgAdminRole, err := svc.CreateRole(ctx, super2Actor, iamapp.CreateRoleInput{
		Code:        "org_admin_delegated",
		Name:        "Delegated User Admin",
		DataScope:   iam.ScopeDeptAndChildren,
		Permissions: []string{"menu:admin:console", "iam:user:manage"},
	}, meta)
	if err != nil {
		t.Fatal(err)
	}
	regOrg, orgTok, _, err := svc.Register(ctx, iamapp.RegisterInput{
		Email:       "delegated@corp.test",
		Password:    "delegated-password-2026",
		DisplayName: "Delegated Admin",
	}, meta)
	if err != nil {
		t.Fatal(err)
	}
	activeStatus := iam.UserStatusActive
	orgRoleIDs := []string{orgAdminRole.ID}
	if _, err := svc.UpdateUserAssignment(ctx, super2Actor, regOrg.User.ID, iamapp.UpdateUserAssignmentInput{
		RoleIDs: &orgRoleIDs,
		Status:  &activeStatus,
	}, meta); err != nil {
		t.Fatal(err)
	}
	orgAdminActor, err := svc.ResolveSession(ctx, orgTok)
	if err != nil {
		t.Fatal(err)
	}

	// Non-super_admin (org_admin) CANNOT strip role_super_admin from usr_super1 even though usr_super2 exists -> 403 role_denied
	designerOnly := []string{iam.RoleDesignerID}
	if _, err := svc.UpdateUserAssignment(ctx, orgAdminActor, "usr_super1", iamapp.UpdateUserAssignmentInput{
		RoleIDs: &designerOnly,
	}, meta); err == nil || err.(*iam.Error).HTTPStatus != 403 || err.(*iam.Error).Code != "role_denied" {
		t.Fatalf("expected 403 role_denied when org_admin strips super_admin role, got %v", err)
	}

	// Non-super_admin (org_admin) CANNOT disable usr_super1 even though usr_super2 exists -> 403 role_denied
	disabledUser := iam.UserStatusDisabled
	if _, err := svc.UpdateUserAssignment(ctx, orgAdminActor, "usr_super1", iamapp.UpdateUserAssignmentInput{
		Status: &disabledUser,
	}, meta); err == nil || err.(*iam.Error).HTTPStatus != 403 || err.(*iam.Error).Code != "role_denied" {
		t.Fatalf("expected 403 role_denied when org_admin disables super_admin, got %v", err)
	}

	// Peer super_admin (usr_super2) CAN demote usr_super1 because usr_super2 remains active
	updatedSuper1, err := svc.UpdateUserAssignment(ctx, super2Actor, "usr_super1", iamapp.UpdateUserAssignmentInput{
		RoleIDs: &designerOnly,
	}, meta)
	if err != nil {
		t.Fatalf("super_admin usr_super2 should be able to demote usr_super1 when usr_super2 remains active, got %v", err)
	}
	if slices.Contains(updatedSuper1.RoleCodes, iam.RoleSuperAdminCode) {
		t.Fatalf("expected super_admin role removed from usr_super1, got %+v", updatedSuper1.RoleCodes)
	}

	// Cannot create or reparent a department under a disabled parent department -> 409 conflict
	disabledParent, err := svc.CreateDepartment(ctx, super2Actor, iamapp.CreateDepartmentInput{Name: "已停用父部门"}, meta)
	if err != nil {
		t.Fatal(err)
	}
	activeDept, err := svc.CreateDepartment(ctx, super2Actor, iamapp.CreateDepartmentInput{Name: "待移动活跃部门"}, meta)
	if err != nil {
		t.Fatal(err)
	}
	disabledDeptStatus := iam.DeptStatusDisabled
	if _, err := svc.UpdateDepartment(ctx, super2Actor, disabledParent.ID, iamapp.UpdateDepartmentInput{Status: &disabledDeptStatus}, meta); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.CreateDepartment(ctx, super2Actor, iamapp.CreateDepartmentInput{
		ParentID: &disabledParent.ID,
		Name:     "禁用父部门下子部门",
	}, meta); err == nil || err.(*iam.Error).HTTPStatus != 409 || err.(*iam.Error).Code != "conflict" {
		t.Fatalf("expected 409 conflict when creating department under disabled parent, got %v", err)
	}

	if _, err := svc.UpdateDepartment(ctx, super2Actor, activeDept.ID, iamapp.UpdateDepartmentInput{
		ParentID: iamapp.OptionalString{Set: true, Value: &disabledParent.ID},
	}, meta); err == nil || err.(*iam.Error).HTTPStatus != 409 || err.(*iam.Error).Code != "conflict" {
		t.Fatalf("expected 409 conflict when reparenting department under disabled parent, got %v", err)
	}

	// Disabling a parent with an active child -> 409 conflict; disable child first then parent -> OK;
	// re-enabling child without parent_id while parent is disabled -> 409 conflict; re-enable parent then child -> OK.
	parentNode, err := svc.CreateDepartment(ctx, super2Actor, iamapp.CreateDepartmentInput{Name: "父部门节点"}, meta)
	if err != nil {
		t.Fatal(err)
	}
	childNode, err := svc.CreateDepartment(ctx, super2Actor, iamapp.CreateDepartmentInput{
		ParentID: &parentNode.ID,
		Name:     "子部门节点",
	}, meta)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateDepartment(ctx, super2Actor, parentNode.ID, iamapp.UpdateDepartmentInput{Status: &disabledDeptStatus}, meta); err == nil || err.(*iam.Error).HTTPStatus != 409 || err.(*iam.Error).Code != "conflict" {
		t.Fatalf("expected 409 conflict when disabling parent with active child, got %v", err)
	}
	if _, err := svc.UpdateDepartment(ctx, super2Actor, childNode.ID, iamapp.UpdateDepartmentInput{Status: &disabledDeptStatus}, meta); err != nil {
		t.Fatalf("expected disabling child dept to succeed, got %v", err)
	}
	if _, err := svc.UpdateDepartment(ctx, super2Actor, parentNode.ID, iamapp.UpdateDepartmentInput{Status: &disabledDeptStatus}, meta); err != nil {
		t.Fatalf("expected disabling parent dept after child disabled to succeed, got %v", err)
	}
	activeDeptStatus := iam.DeptStatusActive
	if _, err := svc.UpdateDepartment(ctx, super2Actor, childNode.ID, iamapp.UpdateDepartmentInput{Status: &activeDeptStatus}, meta); err == nil || err.(*iam.Error).HTTPStatus != 409 || err.(*iam.Error).Code != "conflict" {
		t.Fatalf("expected 409 conflict when re-enabling child without parent_id under disabled parent, got %v", err)
	}
	if _, err := svc.UpdateDepartment(ctx, super2Actor, parentNode.ID, iamapp.UpdateDepartmentInput{Status: &activeDeptStatus}, meta); err != nil {
		t.Fatalf("expected re-enabling parent dept to succeed, got %v", err)
	}
	if _, err := svc.UpdateDepartment(ctx, super2Actor, childNode.ID, iamapp.UpdateDepartmentInput{Status: &activeDeptStatus}, meta); err != nil {
		t.Fatalf("expected re-enabling child dept after parent enabled to succeed, got %v", err)
	}

	// Last active super_admin transitioning to pending_assignment (self and peer) -> 409 conflict
	pendingStatus := iam.UserStatusPendingAssignment
	if _, err := svc.UpdateUserAssignment(ctx, super2Actor, "usr_super2", iamapp.UpdateUserAssignmentInput{
		Status: &pendingStatus,
	}, meta); err == nil || err.(*iam.Error).HTTPStatus != 409 || err.(*iam.Error).Code != "conflict" {
		t.Fatalf("expected 409 conflict when last active super_admin self-transitions to pending_assignment, got %v", err)
	}

	// Re-promote usr_super1 as pending_assignment super_admin (not active), so usr_super2 remains the sole active super_admin,
	// then usr_super1 attempts to transition peer usr_super2 to pending_assignment -> 409 conflict.
	superRoleIDs := []string{iam.RoleSuperAdminID}
	if _, err := svc.UpdateUserAssignment(ctx, super2Actor, "usr_super1", iamapp.UpdateUserAssignmentInput{
		RoleIDs: &superRoleIDs,
		Status:  &pendingStatus,
	}, meta); err != nil {
		t.Fatalf("expected setting peer usr_super1 to pending_assignment super_admin to succeed while usr_super2 is active, got %v", err)
	}
	_, super1Tok, _, err := svc.Login(ctx, iamapp.LoginInput{
		Identifier: "super1@corp.test",
		Password:   "super-admin-password-2026",
	}, meta)
	if err != nil {
		t.Fatal(err)
	}
	super1Actor, err := svc.ResolveSession(ctx, super1Tok)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateUserAssignment(ctx, super1Actor, "usr_super2", iamapp.UpdateUserAssignmentInput{
		Status: &pendingStatus,
	}, meta); err == nil || err.(*iam.Error).HTTPStatus != 409 || err.(*iam.Error).Code != "conflict" {
		t.Fatalf("expected 409 conflict when peer transitions last active super_admin to pending_assignment, got %v", err)
	}
}
