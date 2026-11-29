package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/healthapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/iamapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/crypto"
)

type httpTestTokens struct{}

func (httpTestTokens) NewToken() (string, error) { return crypto.RandomToken(32) }

type httpMockRepo struct {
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

func newHTTPMockRepo() *httpMockRepo {
	now := time.Date(2026, 11, 28, 3, 0, 0, 0, time.UTC)
	rootID := iam.RootDepartmentID
	return &httpMockRepo{
		settings: iam.AuthSettings{RegistrationEnabled: true, AllowedEmailDomains: []string{}, UpdatedAt: now},
		departments: map[string]iam.Department{
			iam.RootDepartmentID: {
				ID: iam.RootDepartmentID, ParentID: nil, AncestorsPath: "/dept_root/", Name: "映创总部",
				Status: iam.DeptStatusActive, IsSystem: true, CreatedAt: now, UpdatedAt: now,
			},
			iam.PendingDepartmentID: {
				ID: iam.PendingDepartmentID, ParentID: &rootID, AncestorsPath: "/dept_root/dept_pending/", Name: "待分配部门",
				SortOrder: 999, Status: iam.DeptStatusActive, IsPendingBucket: true, IsSystem: true, CreatedAt: now, UpdatedAt: now,
			},
		},
		users:        map[string]iam.User{},
		sessions:     map[string]iam.Session{},
		groups:       map[string]iam.Group{},
		groupMembers: map[string][]iam.GroupMemberAssignment{},
		groupRoles:   map[string][]string{},
		roles: map[string]iam.Role{
			iam.RoleSuperAdminID: {
				ID: iam.RoleSuperAdminID, Code: iam.RoleSuperAdminCode, Name: "系统超级管理员", IsBuiltin: true, DataScope: iam.ScopeAllPublic,
				Permissions: []string{"menu:studio:home", "menu:studio:avatar", "menu:admin:console", "iam:department:manage", "iam:user:manage", "iam:group:manage", "iam:role:manage", "iam:audit:read", "avatar:studio:full_control"},
				CreatedAt:   now, UpdatedAt: now,
			},
			iam.RoleDesignerID: {
				ID: iam.RoleDesignerID, Code: iam.RoleDesignerCode, Name: "设计师", IsBuiltin: true, DataScope: iam.ScopeGroup,
				Permissions: []string{"menu:studio:home", "menu:studio:canvas"},
				CreatedAt:   now, UpdatedAt: now,
			},
		},
		userRoles: map[string][]string{},
		workspaces: map[string]iam.Workspace{
			"ws_root": {ID: "ws_root", Name: "映创总部空间", Kind: iam.WorkspaceDept, DeptID: &rootID},
		},
	}
}

func (m *httpMockRepo) seedSuperAdmin(t *testing.T, hasher iamapp.PasswordHasher) {
	t.Helper()
	pwHash, err := hasher.Hash("super-admin-password-2026")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	root := iam.RootDepartmentID
	m.mu.Lock()
	defer m.mu.Unlock()
	m.users["usr_super"] = iam.User{
		ID: "usr_super", Username: "super", DisplayName: "Super Admin", Email: "admin@corp.test",
		PrimaryDeptID: &root, PrimaryDeptPath: "/dept_root/", AuthProvider: iam.AuthProviderLocal,
		PasswordHash: pwHash, Status: iam.UserStatusActive, IsSuperAdmin: true, CreatedAt: now, UpdatedAt: now,
	}
	m.userRoles["usr_super"] = []string{iam.RoleSuperAdminID}
	m.workspaces["ws_super"] = iam.Workspace{ID: "ws_super", Name: "Super Admin 的个人空间", Kind: iam.WorkspacePersonal}
}

func (m *httpMockRepo) rolesForUserLocked(userID string) []iam.Role {
	seen := map[string]bool{}
	var out []iam.Role
	for _, rid := range m.userRoles[userID] {
		if r, ok := m.roles[rid]; ok && !seen[rid] {
			seen[rid] = true
			out = append(out, r)
		}
	}
	for gid, members := range m.groupMembers {
		g := m.groups[gid]
		if g.ArchivedAt != nil {
			continue
		}
		for _, gm := range members {
			if gm.UserID == userID {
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

func (m *httpMockRepo) enrichLocked(u iam.User) iam.User {
	roles := m.rolesForUserLocked(u.ID)
	u.RoleIDs = []string{}
	u.RoleCodes = []string{}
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

func (m *httpMockRepo) GetAuthSettings(context.Context) (iam.AuthSettings, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.settings, nil
}

func (m *httpMockRepo) RegisterSelf(_ context.Context, p iamapp.RegisterSelfParams) (*iam.User, []iam.Role, []iam.Workspace, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, u := range m.users {
		if strings.EqualFold(u.Email, p.Email) {
			return nil, nil, nil, iam.NewFieldError(409, "email_already_exists", "该邮箱已注册", "email")
		}
	}
	pending := iam.PendingDepartmentID
	u := iam.User{
		ID: p.UserID, EmployeeNo: p.EmployeeNo, Username: p.Username, DisplayName: p.DisplayName,
		Email: p.Email, PrimaryDeptID: &pending, AuthProvider: iam.AuthProviderLocal,
		PasswordHash: p.PasswordHash, Status: iam.UserStatusPendingAssignment,
		CreatedAt: p.Session.CreatedAt, UpdatedAt: p.Session.CreatedAt,
	}
	m.users[u.ID] = u
	m.userRoles[u.ID] = []string{iam.RoleDesignerID}
	ws := iam.Workspace{ID: p.WorkspaceID, Name: p.WorkspaceName, Kind: iam.WorkspacePersonal}
	m.workspaces[ws.ID] = ws
	m.sessions[p.Session.TokenHash] = p.Session
	m.audits = append(m.audits, p.Audit)
	enr := m.enrichLocked(u)
	return &enr, m.rolesForUserLocked(u.ID), []iam.Workspace{ws}, nil
}

func (m *httpMockRepo) GetUserByIdentifier(_ context.Context, id string) (*iam.User, []iam.Role, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, u := range m.users {
		if strings.EqualFold(u.Email, id) || u.Username == id || (u.EmployeeNo != nil && *u.EmployeeNo == id) {
			enr := m.enrichLocked(u)
			return &enr, m.rolesForUserLocked(u.ID), nil
		}
	}
	return nil, nil, iam.NewError(404, "not_found", "用户不存在")
}

func (m *httpMockRepo) GetUserByID(_ context.Context, id string) (*iam.User, []iam.Role, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[id]
	if !ok {
		return nil, nil, iam.NewError(404, "not_found", "用户不存在")
	}
	enr := m.enrichLocked(u)
	return &enr, m.rolesForUserLocked(u.ID), nil
}

func (m *httpMockRepo) CreateSession(_ context.Context, sess iam.Session, updateLastLogin bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions[sess.TokenHash] = sess
	return nil
}

func (m *httpMockRepo) GetSessionByTokenHash(_ context.Context, hash string) (*iam.Session, *iam.User, []iam.Role, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[hash]
	if !ok {
		return nil, nil, nil, iam.NewError(404, "not_found", "会话不存在")
	}
	u := m.users[s.UserID]
	enr := m.enrichLocked(u)
	sc := s
	return &sc, &enr, m.rolesForUserLocked(u.ID), nil
}

func (m *httpMockRepo) RevokeSession(_ context.Context, sessionID string, revokedAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, s := range m.sessions {
		if s.ID == sessionID {
			s.RevokedAt = &revokedAt
			m.sessions[k] = s
		}
	}
	return nil
}

func (m *httpMockRepo) ListWorkspacesForUser(_ context.Context, userID string) ([]iam.Workspace, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u := m.users[userID]
	var out []iam.Workspace
	for _, ws := range m.workspaces {
		if ws.Kind == iam.WorkspacePersonal && (ws.ID == "ws_super" && u.ID == "usr_super" || strings.Contains(ws.Name, u.DisplayName)) {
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

func (m *httpMockRepo) ListDepartments(_ context.Context, filter iamapp.ListDepartmentsFilter) ([]iam.Department, error) {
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
	return out, nil
}

func (m *httpMockRepo) GetDepartment(_ context.Context, id string) (*iam.Department, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.departments[id]
	if !ok {
		return nil, iam.NewError(404, "not_found", "部门不存在")
	}
	return &d, nil
}

func (m *httpMockRepo) CreateDepartment(_ context.Context, dept iam.Department, wsName string, audit iam.AuditLogEntry) (*iam.Department, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.departments[dept.ID] = dept
	did := dept.ID
	m.workspaces["ws_"+dept.ID] = iam.Workspace{ID: "ws_" + dept.ID, Name: wsName, Kind: iam.WorkspaceDept, DeptID: &did}
	m.audits = append(m.audits, audit)
	return &dept, nil
}

func (m *httpMockRepo) UpdateDepartmentTree(_ context.Context, id string, updater func(iam.Department, *iam.Department) (iam.Department, error), targetParentID *string, wsName *string, audit iam.AuditLogEntry) (*iam.Department, error) {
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
	upd, err := updater(cur, parent)
	if err != nil {
		return nil, err
	}
	oldPrefix := cur.AncestorsPath
	m.departments[id] = upd
	if upd.AncestorsPath != oldPrefix {
		for k, d := range m.departments {
			if k != id && strings.HasPrefix(d.AncestorsPath, oldPrefix) {
				d.AncestorsPath = iam.ReparentSubtreePath(oldPrefix, upd.AncestorsPath, d.AncestorsPath)
				m.departments[k] = d
			}
		}
	}
	if wsName != nil {
		for wk, ws := range m.workspaces {
			if ws.Kind == iam.WorkspaceDept && ws.DeptID != nil && *ws.DeptID == id {
				ws.Name = *wsName
				m.workspaces[wk] = ws
			}
		}
	}
	m.audits = append(m.audits, audit)
	return &upd, nil
}

func (m *httpMockRepo) DeleteDepartment(_ context.Context, id string, audit iam.AuditLogEntry) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, d := range m.departments {
		if d.ParentID != nil && *d.ParentID == id {
			return iam.NewError(409, "department_not_empty", "存在子部门")
		}
	}
	for _, u := range m.users {
		if u.PrimaryDeptID != nil && *u.PrimaryDeptID == id {
			return iam.NewError(409, "department_not_empty", "存在部门成员")
		}
	}
	delete(m.departments, id)
	m.audits = append(m.audits, audit)
	return nil
}

func (m *httpMockRepo) ListUsers(_ context.Context, filter iamapp.ListUsersFilter) ([]iam.User, int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []iam.User
	for _, u := range m.users {
		if filter.Status != nil && u.Status != *filter.Status {
			continue
		}
		out = append(out, m.enrichLocked(u))
	}
	return out, len(out), nil
}

func (m *httpMockRepo) CountActiveSuperAdmins(_ context.Context, excludeID string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c := 0
	for _, u := range m.users {
		if u.ID != excludeID && u.Status == iam.UserStatusActive && (u.IsSuperAdmin || slices.Contains(m.userRoles[u.ID], iam.RoleSuperAdminID)) {
			c++
		}
	}
	return c, nil
}

func (m *httpMockRepo) UpdateUserAssignment(_ context.Context, userID string, input iamapp.UpdateUserAssignmentInput, audit iam.AuditLogEntry) (*iam.User, error) {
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
	enr := m.enrichLocked(u)
	return &enr, nil
}

func (m *httpMockRepo) ListGroups(_ context.Context, filter iamapp.ListGroupsFilter) ([]iam.Group, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []iam.Group
	for _, g := range m.groups {
		if !filter.IncludeArchived && g.ArchivedAt != nil {
			continue
		}
		out = append(out, g)
	}
	return out, nil
}

func (m *httpMockRepo) GetGroup(_ context.Context, id string) (*iam.Group, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	g, ok := m.groups[id]
	if !ok {
		return nil, iam.NewError(404, "not_found", "项目组不存在")
	}
	return &g, nil
}

func (m *httpMockRepo) CreateGroup(_ context.Context, g iam.Group, roleIDs []string, wsName string, audit iam.AuditLogEntry) (*iam.Group, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.groups[g.ID] = g
	m.groupRoles[g.ID] = roleIDs
	gid := g.ID
	m.workspaces["ws_"+g.ID] = iam.Workspace{ID: "ws_" + g.ID, Name: wsName, Kind: iam.WorkspaceGroup, GroupID: &gid}
	m.audits = append(m.audits, audit)
	return &g, nil
}

func (m *httpMockRepo) UpdateGroup(_ context.Context, id string, input iamapp.UpdateGroupInput, archivedAt *time.Time, updateArchived bool, audit iam.AuditLogEntry) (*iam.Group, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	g := m.groups[id]
	if input.Name != nil {
		g.Name = *input.Name
	}
	if updateArchived {
		g.ArchivedAt = archivedAt
	}
	m.groups[id] = g
	m.audits = append(m.audits, audit)
	return &g, nil
}

func (m *httpMockRepo) ListGroupMembers(_ context.Context, groupID string) ([]iam.GroupMember, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	assignments := m.groupMembers[groupID]
	out := make([]iam.GroupMember, 0, len(assignments))
	for _, a := range assignments {
		u := m.users[a.UserID]
		out = append(out, iam.GroupMember{UserID: u.ID, DisplayName: u.DisplayName, Email: u.Email, EmployeeNo: u.EmployeeNo, MemberRole: a.MemberRole})
	}
	return out, nil
}

func (m *httpMockRepo) ReplaceGroupMembers(_ context.Context, groupID string, members []iam.GroupMemberAssignment, audit iam.AuditLogEntry) ([]iam.GroupMember, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.groupMembers[groupID] = members
	var out []iam.GroupMember
	for _, a := range members {
		u := m.users[a.UserID]
		out = append(out, iam.GroupMember{UserID: u.ID, DisplayName: u.DisplayName, Email: u.Email, MemberRole: a.MemberRole})
	}
	m.audits = append(m.audits, audit)
	return out, nil
}

func (m *httpMockRepo) ListRoles(context.Context) ([]iam.Role, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []iam.Role
	for _, r := range m.roles {
		out = append(out, r)
	}
	return out, nil
}

func (m *httpMockRepo) GetRole(_ context.Context, id string) (*iam.Role, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.roles[id]
	if !ok {
		return nil, iam.NewError(404, "not_found", "角色不存在")
	}
	return &r, nil
}

func (m *httpMockRepo) CreateRole(_ context.Context, role iam.Role, audit iam.AuditLogEntry) (*iam.Role, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.roles[role.ID] = role
	m.audits = append(m.audits, audit)
	return &role, nil
}

func (m *httpMockRepo) UpdateRole(_ context.Context, id string, input iamapp.UpdateRoleInput, audit iam.AuditLogEntry) (*iam.Role, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.roles[id]
	if input.DataScope != nil {
		r.DataScope = *input.DataScope
	}
	if input.Permissions != nil {
		r.Permissions = *input.Permissions
	}
	m.roles[id] = r
	m.audits = append(m.audits, audit)
	return &r, nil
}

func (m *httpMockRepo) ListAuditLogs(_ context.Context, filter iamapp.ListAuditLogsFilter) ([]iam.AuditLogEntry, int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]iam.AuditLogEntry(nil), m.audits...), len(m.audits), nil
}

func (m *httpMockRepo) WriteAuditLog(_ context.Context, entry iam.AuditLogEntry) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.audits = append(m.audits, entry)
	return nil
}

func TestIAMAndAvatarHTTPEndpoints(t *testing.T) {
	repo := newHTTPMockRepo()
	hasher, err := crypto.NewArgon2HasherWithParams(crypto.Argon2Params{
		Memory: 4096, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32,
	})
	if err != nil {
		t.Fatal(err)
	}
	repo.seedSuperAdmin(t, hasher)

	regEnabled := true
	iamSvc := iamapp.NewService(repo, hasher, httpTestTokens{}, HashSessionToken, iamapp.Config{
		RegistrationEnabledOverride: &regEnabled,
		AllowedEmailDomainsOverride: []string{"corp.test"},
		SessionTTL:                  SessionCookieTTL,
	})

	origins := testTrustedOrigins(t)
	router := NewRouter(RouterConfig{
		HealthService:  healthapp.NewService("v2-test", nil),
		IAMService:     iamSvc,
		TrustedOrigins: origins,
		SecureCookie:   false,
	})

	// 1. Anonymous session returns 200 with non-null [] arrays
	recAnon := httptest.NewRecorder()
	router.ServeHTTP(recAnon, httptest.NewRequest(http.MethodGet, "/api/v1/auth/session", nil))
	if recAnon.Code != http.StatusOK {
		t.Fatalf("expected 200 on anon session, got %d", recAnon.Code)
	}
	if strings.Contains(recAnon.Body.String(), ":null") && strings.Contains(recAnon.Body.String(), `"permissions":null`) {
		t.Fatalf("arrays must serialize as [], not null: %s", recAnon.Body.String())
	}

	// 2. Anonymous avatar guard returns 401
	recAnonAvatar := httptest.NewRecorder()
	router.ServeHTTP(recAnonAvatar, httptest.NewRequest(http.MethodGet, "/api/v1/avatars", nil))
	if recAnonAvatar.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on anon /avatars, got %d", recAnonAvatar.Code)
	}

	// 3. Domain suffix rejection on self-registration -> 403 registration_domain_denied
	reqBadDomain := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(`{"email":"hacker@evil-corp.test","password":"long-password-1234","display_name":"Hacker"}`))
	reqBadDomain.Header.Set("Origin", "http://localhost:5173")
	reqBadDomain.Header.Set("Content-Type", "application/json")
	recBadDomain := httptest.NewRecorder()
	router.ServeHTTP(recBadDomain, reqBadDomain)
	if recBadDomain.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on disallowed domain, got %d: %s", recBadDomain.Code, recBadDomain.Body.String())
	}
	// Verify normalized Origin echoed
	if gotOrigin := recBadDomain.Header().Get("Access-Control-Allow-Origin"); gotOrigin != "http://localhost:5173" {
		t.Fatalf("unexpected ACAO header: %q", gotOrigin)
	}

	// 4. Valid self-registration -> 201 + HttpOnly cookie + pending_assignment
	reqReg := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(`{"email":"designer@corp.test","password":"designer-secret-2026","display_name":"设计师小王"}`))
	reqReg.Header.Set("Origin", "http://localhost:5173")
	reqReg.Header.Set("Content-Type", "application/json")
	recReg := httptest.NewRecorder()
	router.ServeHTTP(recReg, reqReg)
	if recReg.Code != http.StatusCreated {
		t.Fatalf("expected 201 on register, got %d: %s", recReg.Code, recReg.Body.String())
	}
	var designerSess iamapp.SessionPayload
	if err := json.Unmarshal(recReg.Body.Bytes(), &designerSess); err != nil {
		t.Fatal(err)
	}
	designerCookies := recReg.Result().Cookies()
	if len(designerCookies) != 1 || !designerCookies[0].HttpOnly {
		t.Fatalf("expected HttpOnly session cookie, got %+v", designerCookies)
	}

	// 5. Non-super_admin designer gets 403 avatar_admin_required on /api/v1/avatars and /api/v1/avatars/123
	for _, path := range []string{"/api/v1/avatars", "/api/v1/avatars/123"} {
		reqAv := httptest.NewRequest(http.MethodGet, path, nil)
		reqAv.AddCookie(designerCookies[0])
		recAv := httptest.NewRecorder()
		router.ServeHTTP(recAv, reqAv)
		if recAv.Code != http.StatusForbidden {
			t.Fatalf("designer on %s expected 403, got %d", path, recAv.Code)
		}
		var env ErrorEnvelope
		_ = json.Unmarshal(recAv.Body.Bytes(), &env)
		if env.Error.Code != "avatar_admin_required" {
			t.Fatalf("expected avatar_admin_required, got %q", env.Error.Code)
		}
	}

	// 6. Authenticated logout without CSRF or with duplicate X-CSRF-Token headers -> 403 csrf_denied
	reqLogoutDup := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	reqLogoutDup.Header.Set("Origin", "http://localhost:5173")
	reqLogoutDup.Header.Add("X-CSRF-Token", designerSess.CSRFToken)
	reqLogoutDup.Header.Add("X-CSRF-Token", designerSess.CSRFToken)
	reqLogoutDup.AddCookie(designerCookies[0])
	recLogoutDup := httptest.NewRecorder()
	router.ServeHTTP(recLogoutDup, reqLogoutDup)
	if recLogoutDup.Code != http.StatusForbidden {
		t.Fatalf("duplicate CSRF headers must be rejected with 403, got %d", recLogoutDup.Code)
	}

	// 7. Super admin login -> 200 -> can access /api/v1/avatars and manage depts/groups/roles/audit-logs
	reqLogin := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"identifier":"admin@corp.test","password":"super-admin-password-2026"}`))
	reqLogin.Header.Set("Origin", "http://localhost:5173")
	reqLogin.Header.Set("Content-Type", "application/json")
	recLogin := httptest.NewRecorder()
	router.ServeHTTP(recLogin, reqLogin)
	if recLogin.Code != http.StatusOK {
		t.Fatalf("expected 200 admin login, got %d: %s", recLogin.Code, recLogin.Body.String())
	}
	var adminSess iamapp.SessionPayload
	_ = json.Unmarshal(recLogin.Body.Bytes(), &adminSess)
	adminCookie := recLogin.Result().Cookies()[0]

	// Super admin passes /api/v1/avatars
	reqAdminAv := httptest.NewRequest(http.MethodGet, "/api/v1/avatars", nil)
	reqAdminAv.AddCookie(adminCookie)
	recAdminAv := httptest.NewRecorder()
	router.ServeHTTP(recAdminAv, reqAdminAv)
	if recAdminAv.Code != http.StatusOK || !strings.Contains(recAdminAv.Body.String(), `"phase_status":"placeholder"`) {
		t.Fatalf("super_admin expected 200 placeholder on /avatars, got %d: %s", recAdminAv.Code, recAdminAv.Body.String())
	}

	// NO POST /api/v1/admin/iam/users (must return 404 or 405)
	reqCreateUser := httptest.NewRequest(http.MethodPost, "/api/v1/admin/iam/users", bytes.NewBufferString(`{}`))
	reqCreateUser.Header.Set("Origin", "http://localhost:5173")
	reqCreateUser.Header.Set("Content-Type", "application/json")
	reqCreateUser.Header.Set("X-CSRF-Token", adminSess.CSRFToken)
	reqCreateUser.AddCookie(adminCookie)
	recCreateUser := httptest.NewRecorder()
	router.ServeHTTP(recCreateUser, reqCreateUser)
	if recCreateUser.Code != http.StatusNotFound && recCreateUser.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 404 or 405 for forbidden POST /admin/iam/users, got %d", recCreateUser.Code)
	}

	// Admin creates two departments, tests cycle rejection, assigns designer, creates group + members, updates role, logs out
	reqDept := httptest.NewRequest(http.MethodPost, "/api/v1/admin/iam/departments", strings.NewReader(`{"name":"影视制作部"}`))
	reqDept.Header.Set("Origin", "http://localhost:5173")
	reqDept.Header.Set("Content-Type", "application/json")
	reqDept.Header.Set("X-CSRF-Token", adminSess.CSRFToken)
	reqDept.AddCookie(adminCookie)
	recDept := httptest.NewRecorder()
	router.ServeHTTP(recDept, reqDept)
	if recDept.Code != http.StatusCreated {
		t.Fatalf("expected 201 CreateDepartment, got %d: %s", recDept.Code, recDept.Body.String())
	}
	var createdDept iam.Department
	_ = json.Unmarshal(recDept.Body.Bytes(), &createdDept)

	reqDeptChild := httptest.NewRequest(http.MethodPost, "/api/v1/admin/iam/departments", strings.NewReader(`{"parent_id":"`+createdDept.ID+`","name":"后期组"}`))
	reqDeptChild.Header.Set("Origin", "http://localhost:5173")
	reqDeptChild.Header.Set("Content-Type", "application/json")
	reqDeptChild.Header.Set("X-CSRF-Token", adminSess.CSRFToken)
	reqDeptChild.AddCookie(adminCookie)
	recDeptChild := httptest.NewRecorder()
	router.ServeHTTP(recDeptChild, reqDeptChild)
	if recDeptChild.Code != http.StatusCreated {
		t.Fatalf("expected 201 CreateDepartment child, got %d", recDeptChild.Code)
	}
	var childDept iam.Department
	_ = json.Unmarshal(recDeptChild.Body.Bytes(), &childDept)

	// Cycle rejection on PATCH department
	reqCycle := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/iam/departments/"+createdDept.ID, strings.NewReader(`{"parent_id":"`+childDept.ID+`"}`))
	reqCycle.Header.Set("Origin", "http://localhost:5173")
	reqCycle.Header.Set("Content-Type", "application/json")
	reqCycle.Header.Set("X-CSRF-Token", adminSess.CSRFToken)
	reqCycle.AddCookie(adminCookie)
	recCycle := httptest.NewRecorder()
	router.ServeHTTP(recCycle, reqCycle)
	if recCycle.Code != http.StatusConflict {
		t.Fatalf("expected 409 department_cycle_denied, got %d: %s", recCycle.Code, recCycle.Body.String())
	}

	// Assign designer user to createdDept and active status
	reqAssign := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/iam/users/"+designerSess.User.ID, strings.NewReader(`{"primary_dept_id":"`+createdDept.ID+`","status":"active"}`))
	reqAssign.Header.Set("Origin", "http://localhost:5173")
	reqAssign.Header.Set("Content-Type", "application/json")
	reqAssign.Header.Set("X-CSRF-Token", adminSess.CSRFToken)
	reqAssign.AddCookie(adminCookie)
	recAssign := httptest.NewRecorder()
	router.ServeHTTP(recAssign, reqAssign)
	if recAssign.Code != http.StatusOK {
		t.Fatalf("expected 200 UpdateUserAssignment, got %d: %s", recAssign.Code, recAssign.Body.String())
	}

	// Designer now sees personal + dept workspace
	reqWS := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces", nil)
	reqWS.AddCookie(designerCookies[0])
	recWS := httptest.NewRecorder()
	router.ServeHTTP(recWS, reqWS)
	if recWS.Code != http.StatusOK || !strings.Contains(recWS.Body.String(), `"kind":"dept"`) {
		t.Fatalf("expected 200 workspaces with dept workspace, got %d: %s", recWS.Code, recWS.Body.String())
	}

	// Delete non-empty child after deleting child succeeds, parent fails while user assigned
	reqDelParent := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/iam/departments/"+createdDept.ID, nil)
	reqDelParent.Header.Set("Origin", "http://localhost:5173")
	reqDelParent.Header.Set("X-CSRF-Token", adminSess.CSRFToken)
	reqDelParent.AddCookie(adminCookie)
	recDelParent := httptest.NewRecorder()
	router.ServeHTTP(recDelParent, reqDelParent)
	if recDelParent.Code != http.StatusConflict {
		t.Fatalf("expected 409 department_not_empty, got %d", recDelParent.Code)
	}

	reqDelChild := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/iam/departments/"+childDept.ID, nil)
	reqDelChild.Header.Set("Origin", "http://localhost:5173")
	reqDelChild.Header.Set("X-CSRF-Token", adminSess.CSRFToken)
	reqDelChild.AddCookie(adminCookie)
	recDelChild := httptest.NewRecorder()
	router.ServeHTTP(recDelChild, reqDelChild)
	if recDelChild.Code != http.StatusOK {
		t.Fatalf("expected 200 DeleteDepartment leaf, got %d: %s", recDelChild.Code, recDelChild.Body.String())
	}

	// Group CRUD + Replace members
	reqGroup := httptest.NewRequest(http.MethodPost, "/api/v1/admin/iam/groups", strings.NewReader(`{"name":"品牌组","code":"brand_team"}`))
	reqGroup.Header.Set("Origin", "http://localhost:5173")
	reqGroup.Header.Set("Content-Type", "application/json")
	reqGroup.Header.Set("X-CSRF-Token", adminSess.CSRFToken)
	reqGroup.AddCookie(adminCookie)
	recGroup := httptest.NewRecorder()
	router.ServeHTTP(recGroup, reqGroup)
	if recGroup.Code != http.StatusCreated {
		t.Fatalf("expected 201 CreateGroup, got %d: %s", recGroup.Code, recGroup.Body.String())
	}
	var grp iam.Group
	_ = json.Unmarshal(recGroup.Body.Bytes(), &grp)

	reqMembers := httptest.NewRequest(http.MethodPut, "/api/v1/admin/iam/groups/"+grp.ID+"/members", strings.NewReader(`{"members":[{"user_id":"`+designerSess.User.ID+`","member_role":"lead"}]}`))
	reqMembers.Header.Set("Origin", "http://localhost:5173")
	reqMembers.Header.Set("Content-Type", "application/json")
	reqMembers.Header.Set("X-CSRF-Token", adminSess.CSRFToken)
	reqMembers.AddCookie(adminCookie)
	recMembers := httptest.NewRecorder()
	router.ServeHTTP(recMembers, reqMembers)
	if recMembers.Code != http.StatusOK {
		t.Fatalf("expected 200 SetGroupMembers, got %d: %s", recMembers.Code, recMembers.Body.String())
	}

	reqListMembers := httptest.NewRequest(http.MethodGet, "/api/v1/admin/iam/groups/"+grp.ID+"/members", nil)
	reqListMembers.AddCookie(adminCookie)
	recListMembers := httptest.NewRecorder()
	router.ServeHTTP(recListMembers, reqListMembers)
	if recListMembers.Code != http.StatusOK {
		t.Fatalf("expected 200 ListGroupMembers, got %d: %s", recListMembers.Code, recListMembers.Body.String())
	}
	var listMembersResp struct {
		GroupID string            `json:"group_id"`
		Members []iam.GroupMember `json:"members"`
	}
	if err := json.Unmarshal(recListMembers.Body.Bytes(), &listMembersResp); err != nil {
		t.Fatalf("decode ListGroupMembers: %v", err)
	}
	if len(listMembersResp.Members) != 1 || listMembersResp.Members[0].MemberRole != iam.GroupMemberLead {
		t.Fatalf("expected persisted member_role=lead, got %+v", listMembersResp.Members)
	}

	reqListMembersDenied := httptest.NewRequest(http.MethodGet, "/api/v1/admin/iam/groups/"+grp.ID+"/members", nil)
	reqListMembersDenied.AddCookie(designerCookies[0])
	recListMembersDenied := httptest.NewRecorder()
	router.ServeHTTP(recListMembersDenied, reqListMembersDenied)
	if recListMembersDenied.Code != http.StatusForbidden {
		t.Fatalf("expected 403 ListGroupMembers for non-admin, got %d", recListMembersDenied.Code)
	}

	// Custom role cannot receive avatar:* permissions
	reqBadRole := httptest.NewRequest(http.MethodPost, "/api/v1/admin/iam/roles", strings.NewReader(`{"code":"custom_mgr","name":"Custom","data_scope":3,"permissions":["avatar:studio:full_control"]}`))
	reqBadRole.Header.Set("Origin", "http://localhost:5173")
	reqBadRole.Header.Set("Content-Type", "application/json")
	reqBadRole.Header.Set("X-CSRF-Token", adminSess.CSRFToken)
	reqBadRole.AddCookie(adminCookie)
	recBadRole := httptest.NewRecorder()
	router.ServeHTTP(recBadRole, reqBadRole)
	if recBadRole.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on granting avatar:* to custom role, got %d", recBadRole.Code)
	}

	// Valid logout with CSRF clears cookie
	reqLogoutOK := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	reqLogoutOK.Header.Set("Origin", "http://localhost:5173")
	reqLogoutOK.Header.Set("X-CSRF-Token", designerSess.CSRFToken)
	reqLogoutOK.AddCookie(designerCookies[0])
	recLogoutOK := httptest.NewRecorder()
	router.ServeHTTP(recLogoutOK, reqLogoutOK)
	if recLogoutOK.Code != http.StatusOK || recLogoutOK.Result().Cookies()[0].MaxAge != -1 {
		t.Fatalf("expected 200 logout with cleared cookie, got %d", recLogoutOK.Code)
	}

	// Exercise remaining GET/PATCH admin + avatar/{id} + authenticated session routes
	for _, tc := range []struct {
		method string
		path   string
		body   string
		want   int
	}{
		{http.MethodGet, "/api/v1/auth/session", "", http.StatusOK},
		{http.MethodGet, "/api/v1/avatars/av_123", "", http.StatusOK},
		{http.MethodGet, "/api/v1/admin/iam/departments?include_disabled=true", "", http.StatusOK},
		{http.MethodGet, "/api/v1/admin/iam/users?status=active", "", http.StatusOK},
		{http.MethodGet, "/api/v1/admin/iam/groups?include_archived=true", "", http.StatusOK},
		{http.MethodPatch, "/api/v1/admin/iam/groups/" + grp.ID, `{"name":"品牌视觉专项组"}`, http.StatusOK},
		{http.MethodGet, "/api/v1/admin/iam/roles", "", http.StatusOK},
		{http.MethodPatch, "/api/v1/admin/iam/roles/" + iam.RoleDesignerID, `{"data_scope":3}`, http.StatusOK},
	} {
		var bodyReader *strings.Reader
		var req *http.Request
		if tc.body != "" {
			bodyReader = strings.NewReader(tc.body)
			req = httptest.NewRequest(tc.method, tc.path, bodyReader)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Origin", "http://localhost:5173")
			req.Header.Set("X-CSRF-Token", adminSess.CSRFToken)
		} else {
			req = httptest.NewRequest(tc.method, tc.path, nil)
		}
		req.AddCookie(adminCookie)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Fatalf("%s %s expected %d, got %d: %s", tc.method, tc.path, tc.want, rec.Code, rec.Body.String())
		}
	}

	// Nil IAMService fails closed with 503 on IAM routes while healthz stays 200
	routerNoDB := NewRouter(RouterConfig{
		HealthService:  healthapp.NewService("v2-test", nil),
		TrustedOrigins: origins,
	})
	recNoDB := httptest.NewRecorder()
	routerNoDB.ServeHTTP(recNoDB, httptest.NewRequest(http.MethodGet, "/api/v1/auth/session", nil))
	if recNoDB.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when IAMService is nil, got %d", recNoDB.Code)
	}

	reqPerms := httptest.NewRequest(http.MethodGet, "/api/v1/admin/iam/permissions", nil)
	reqPerms.AddCookie(adminCookie)
	recPerms := httptest.NewRecorder()
	router.ServeHTTP(recPerms, reqPerms)
	if recPerms.Code != http.StatusOK || !strings.Contains(recPerms.Body.String(), `"data_scopes"`) {
		t.Fatalf("expected 200 permissions catalog, got %d", recPerms.Code)
	}

	reqAudit := httptest.NewRequest(http.MethodGet, "/api/v1/admin/iam/audit-logs", nil)
	reqAudit.AddCookie(adminCookie)
	recAudit := httptest.NewRecorder()
	router.ServeHTTP(recAudit, reqAudit)
	if recAudit.Code != http.StatusOK || !strings.Contains(recAudit.Body.String(), `"iam.department.create"`) {
		t.Fatalf("expected 200 audit logs with iam.department.create, got %d: %s", recAudit.Code, recAudit.Body.String())
	}

	// DecodeJSON nil body guard
	reqNilBody, _ := http.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	reqNilBody.Header.Set("Origin", "http://localhost:5173")
	reqNilBody.Header.Set("Content-Type", "application/json")
	recNilBody := httptest.NewRecorder()
	router.ServeHTTP(recNilBody, reqNilBody)
	if recNilBody.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on nil body, got %d", recNilBody.Code)
	}
}

func TestIAMHTTPEdgeCasesAndRBACFlows(t *testing.T) {
	repo := newHTTPMockRepo()
	hasher, err := crypto.NewArgon2HasherWithParams(crypto.Argon2Params{
		Memory: 4096, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32,
	})
	if err != nil {
		t.Fatal(err)
	}
	repo.seedSuperAdmin(t, hasher)

	regEnabled := true
	iamSvc := iamapp.NewService(repo, hasher, httpTestTokens{}, HashSessionToken, iamapp.Config{
		RegistrationEnabledOverride: &regEnabled,
		AllowedEmailDomainsOverride: []string{"corp.test"},
		SessionTTL:                  SessionCookieTTL,
		RateLimitMaxAttempts:        100,
	})
	origins := testTrustedOrigins(t)
	router := NewRouter(RouterConfig{
		HealthService:  healthapp.NewService("v2-test", nil),
		IAMService:     iamSvc,
		TrustedOrigins: origins,
		SecureCookie:   false,
	})

	// (d) Unauthenticated GET /api/v1/workspaces -> 401 authentication_required
	recUnauthWS := httptest.NewRecorder()
	router.ServeHTTP(recUnauthWS, httptest.NewRequest(http.MethodGet, "/api/v1/workspaces", nil))
	if recUnauthWS.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on unauthenticated /workspaces, got %d", recUnauthWS.Code)
	}
	var unauthEnv ErrorEnvelope
	_ = json.Unmarshal(recUnauthWS.Body.Bytes(), &unauthEnv)
	if unauthEnv.Error.Code != "authentication_required" {
		t.Fatalf("expected authentication_required, got %q", unauthEnv.Error.Code)
	}

	// Register designer with employee_no (also tests nullable/valid employee_no)
	reqReg := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(`{"email":"emp100@corp.test","password":"designer-secret-2026","display_name":"设计师李四","employee_no":"EMP-100"}`))
	reqReg.Header.Set("Origin", "http://localhost:5173")
	reqReg.Header.Set("Content-Type", "application/json")
	recReg := httptest.NewRecorder()
	router.ServeHTTP(recReg, reqReg)
	if recReg.Code != http.StatusCreated {
		t.Fatalf("expected 201 register, got %d: %s", recReg.Code, recReg.Body.String())
	}
	var designerSess iamapp.SessionPayload
	_ = json.Unmarshal(recReg.Body.Bytes(), &designerSess)
	designerCookie := recReg.Result().Cookies()[0]

	// Also verify null employee_no accepted on RegisterRequest
	reqRegNull := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(`{"email":"emp101@corp.test","password":"designer-secret-2026","display_name":"设计师王五","employee_no":null}`))
	reqRegNull.Header.Set("Origin", "http://localhost:5173")
	reqRegNull.Header.Set("Content-Type", "application/json")
	recRegNull := httptest.NewRecorder()
	router.ServeHTTP(recRegNull, reqRegNull)
	if recRegNull.Code != http.StatusCreated {
		t.Fatalf("expected 201 register with null employee_no, got %d: %s", recRegNull.Code, recRegNull.Body.String())
	}

	// (a) Non-admin hitting /api/v1/admin/iam/* -> 403 permission_denied
	for _, tc := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/api/v1/admin/iam/departments", ""},
		{http.MethodPost, "/api/v1/admin/iam/departments", `{"name":"x"}`},
		{http.MethodGet, "/api/v1/admin/iam/users", ""},
		{http.MethodGet, "/api/v1/admin/iam/groups", ""},
		{http.MethodPost, "/api/v1/admin/iam/groups", `{"name":"x","code":"x"}`},
		{http.MethodGet, "/api/v1/admin/iam/roles", ""},
		{http.MethodPost, "/api/v1/admin/iam/roles", `{"code":"x","name":"x","data_scope":1,"permissions":[]}`},
		{http.MethodGet, "/api/v1/admin/iam/permissions", ""},
		{http.MethodGet, "/api/v1/admin/iam/audit-logs", ""},
	} {
		var req *http.Request
		if tc.body != "" {
			req = httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Origin", "http://localhost:5173")
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-CSRF-Token", designerSess.CSRFToken)
		} else {
			req = httptest.NewRequest(tc.method, tc.path, nil)
		}
		req.AddCookie(designerCookie)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("designer %s %s expected 403, got %d: %s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
		var env ErrorEnvelope
		_ = json.Unmarshal(rec.Body.Bytes(), &env)
		if env.Error.Code != "permission_denied" {
			t.Fatalf("designer %s %s expected permission_denied, got %q", tc.method, tc.path, env.Error.Code)
		}
	}

	// (c) Non-admin POST /api/v1/avatars/webrtc/signal -> 403 avatar_admin_required
	reqDesignerSignal := httptest.NewRequest(http.MethodPost, "/api/v1/avatars/webrtc/signal", strings.NewReader(`{"sdp":"v=0"}`))
	reqDesignerSignal.Header.Set("Origin", "http://localhost:5173")
	reqDesignerSignal.Header.Set("Content-Type", "application/json")
	reqDesignerSignal.Header.Set("X-CSRF-Token", designerSess.CSRFToken)
	reqDesignerSignal.AddCookie(designerCookie)
	recDesignerSignal := httptest.NewRecorder()
	router.ServeHTTP(recDesignerSignal, reqDesignerSignal)
	if recDesignerSignal.Code != http.StatusForbidden {
		t.Fatalf("designer POST /avatars/webrtc/signal expected 403, got %d: %s", recDesignerSignal.Code, recDesignerSignal.Body.String())
	}
	var avEnv ErrorEnvelope
	_ = json.Unmarshal(recDesignerSignal.Body.Bytes(), &avEnv)
	if avEnv.Error.Code != "avatar_admin_required" {
		t.Fatalf("expected avatar_admin_required, got %q", avEnv.Error.Code)
	}

	// Super admin login
	reqLogin := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"identifier":"admin@corp.test","password":"super-admin-password-2026"}`))
	reqLogin.Header.Set("Origin", "http://localhost:5173")
	reqLogin.Header.Set("Content-Type", "application/json")
	recLogin := httptest.NewRecorder()
	router.ServeHTTP(recLogin, reqLogin)
	if recLogin.Code != http.StatusOK {
		t.Fatalf("admin login failed: %d", recLogin.Code)
	}
	var adminSess iamapp.SessionPayload
	_ = json.Unmarshal(recLogin.Body.Bytes(), &adminSess)
	adminCookie := recLogin.Result().Cookies()[0]

	// (c2) Super admin POST /api/v1/avatars/webrtc/signal -> 405 method_not_allowed
	reqAdminSignal := httptest.NewRequest(http.MethodPost, "/api/v1/avatars/webrtc/signal", strings.NewReader(`{"sdp":"v=0"}`))
	reqAdminSignal.Header.Set("Origin", "http://localhost:5173")
	reqAdminSignal.Header.Set("Content-Type", "application/json")
	reqAdminSignal.Header.Set("X-CSRF-Token", adminSess.CSRFToken)
	reqAdminSignal.AddCookie(adminCookie)
	recAdminSignal := httptest.NewRecorder()
	router.ServeHTTP(recAdminSignal, reqAdminSignal)
	if recAdminSignal.Code != http.StatusMethodNotAllowed {
		t.Fatalf("super_admin POST /avatars/webrtc/signal expected 405, got %d: %s", recAdminSignal.Code, recAdminSignal.Body.String())
	}

	// (b) Bulk import routes MUST NOT exist (404/405)
	for _, importPath := range []string{"/api/v1/admin/iam/users/import", "/api/v1/admin/iam/users/bulk-import"} {
		reqImp := httptest.NewRequest(http.MethodPost, importPath, strings.NewReader(`{}`))
		reqImp.Header.Set("Origin", "http://localhost:5173")
		reqImp.Header.Set("Content-Type", "application/json")
		reqImp.Header.Set("X-CSRF-Token", adminSess.CSRFToken)
		reqImp.AddCookie(adminCookie)
		recImp := httptest.NewRecorder()
		router.ServeHTTP(recImp, reqImp)
		if recImp.Code != http.StatusNotFound && recImp.Code != http.StatusMethodNotAllowed {
			t.Fatalf("expected 404 or 405 for forbidden %s, got %d", importPath, recImp.Code)
		}
	}

	// (e) Valid POST /api/v1/admin/iam/roles -> 201 with non-null slices; invalid data_scope: 6 -> 400 invalid_data_scope
	reqCreateRole := httptest.NewRequest(http.MethodPost, "/api/v1/admin/iam/roles", strings.NewReader(`{"code":"drama_lead","name":"漫剧主管","data_scope":4,"permissions":["menu:studio:drama"]}`))
	reqCreateRole.Header.Set("Origin", "http://localhost:5173")
	reqCreateRole.Header.Set("Content-Type", "application/json")
	reqCreateRole.Header.Set("X-CSRF-Token", adminSess.CSRFToken)
	reqCreateRole.AddCookie(adminCookie)
	recCreateRole := httptest.NewRecorder()
	router.ServeHTTP(recCreateRole, reqCreateRole)
	if recCreateRole.Code != http.StatusCreated {
		t.Fatalf("expected 201 CreateRole, got %d: %s", recCreateRole.Code, recCreateRole.Body.String())
	}
	if strings.Contains(recCreateRole.Body.String(), `"permissions":null`) || strings.Contains(recCreateRole.Body.String(), `"resource_grants":null`) {
		t.Fatalf("role slices must not be null: %s", recCreateRole.Body.String())
	}
	var createdRole iam.Role
	_ = json.Unmarshal(recCreateRole.Body.Bytes(), &createdRole)

	reqBadScope := httptest.NewRequest(http.MethodPost, "/api/v1/admin/iam/roles", strings.NewReader(`{"code":"bad_scope","name":"Bad","data_scope":6,"permissions":[]}`))
	reqBadScope.Header.Set("Origin", "http://localhost:5173")
	reqBadScope.Header.Set("Content-Type", "application/json")
	reqBadScope.Header.Set("X-CSRF-Token", adminSess.CSRFToken)
	reqBadScope.AddCookie(adminCookie)
	recBadScope := httptest.NewRecorder()
	router.ServeHTTP(recBadScope, reqBadScope)
	if recBadScope.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 invalid_data_scope, got %d", recBadScope.Code)
	}
	var scopeEnv ErrorEnvelope
	_ = json.Unmarshal(recBadScope.Body.Bytes(), &scopeEnv)
	if scopeEnv.Error.Code != "invalid_data_scope" {
		t.Fatalf("expected invalid_data_scope, got %q", scopeEnv.Error.Code)
	}

	// (f) PATCH /api/v1/admin/iam/departments/{id} valid reparent updating child ancestors_path
	postJSON := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Origin", "http://localhost:5173")
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-CSRF-Token", adminSess.CSRFToken)
		req.AddCookie(adminCookie)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	var dA, dB, dC, dTarget iam.Department
	_ = json.Unmarshal(postJSON(http.MethodPost, "/api/v1/admin/iam/departments", `{"name":"部门A"}`).Body.Bytes(), &dA)
	_ = json.Unmarshal(postJSON(http.MethodPost, "/api/v1/admin/iam/departments", `{"parent_id":"`+dA.ID+`","name":"部门B"}`).Body.Bytes(), &dB)
	_ = json.Unmarshal(postJSON(http.MethodPost, "/api/v1/admin/iam/departments", `{"parent_id":"`+dB.ID+`","name":"部门C"}`).Body.Bytes(), &dC)
	_ = json.Unmarshal(postJSON(http.MethodPost, "/api/v1/admin/iam/departments", `{"name":"目标部"}`).Body.Bytes(), &dTarget)

	recReparent := postJSON(http.MethodPatch, "/api/v1/admin/iam/departments/"+dB.ID, `{"parent_id":"`+dTarget.ID+`"}`)
	if recReparent.Code != http.StatusOK {
		t.Fatalf("expected 200 reparent, got %d: %s", recReparent.Code, recReparent.Body.String())
	}
	updatedC, err := repo.GetDepartment(context.Background(), dC.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantCPath := "/dept_root/" + dTarget.ID + "/" + dB.ID + "/" + dC.ID + "/"
	if updatedC.AncestorsPath != wantCPath {
		t.Fatalf("reparented child ancestors_path = %q, want %q", updatedC.AncestorsPath, wantCPath)
	}

	// (g) PATCH /api/v1/admin/iam/users/{id} assigning group_ids + role_ids and verifying GET /api/v1/auth/session
	var grp iam.Group
	recGrp := postJSON(http.MethodPost, "/api/v1/admin/iam/groups", `{"name":"跨部门漫剧组","code":"cross_drama"}`)
	if recGrp.Code != http.StatusCreated {
		t.Fatalf("CreateGroup failed: %d: %s", recGrp.Code, recGrp.Body.String())
	}
	_ = json.Unmarshal(recGrp.Body.Bytes(), &grp)

	recAssign := postJSON(http.MethodPatch, "/api/v1/admin/iam/users/"+designerSess.User.ID, `{"primary_dept_id":"`+dTarget.ID+`","status":"active","group_ids":["`+grp.ID+`"],"role_ids":["`+iam.RoleDesignerID+`","`+createdRole.ID+`"]}`)
	if recAssign.Code != http.StatusOK {
		t.Fatalf("UpdateUserAssignment failed: %d: %s", recAssign.Code, recAssign.Body.String())
	}
	reqSessAfter := httptest.NewRequest(http.MethodGet, "/api/v1/auth/session", nil)
	reqSessAfter.AddCookie(designerCookie)
	recSessAfter := httptest.NewRecorder()
	router.ServeHTTP(recSessAfter, reqSessAfter)
	if recSessAfter.Code != http.StatusOK {
		t.Fatalf("GET /auth/session failed: %d", recSessAfter.Code)
	}
	var mergedSess iamapp.SessionPayload
	_ = json.Unmarshal(recSessAfter.Body.Bytes(), &mergedSess)
	if mergedSess.DataScope != iam.ScopeDeptAndChildren || !slices.Contains(mergedSess.Permissions, "menu:studio:drama") || !slices.Contains(mergedSess.User.GroupIDs, grp.ID) {
		t.Fatalf("expected merged permissions, ScopeDeptAndChildren, and group_id in session, got %+v", mergedSess)
	}

	// (h) POST /api/v1/auth/login via employee_no, 401 authentication_failed, and 403 user_disabled
	reqEmpLogin := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"identifier":"EMP-100","password":"designer-secret-2026"}`))
	reqEmpLogin.Header.Set("Origin", "http://localhost:5173")
	reqEmpLogin.Header.Set("Content-Type", "application/json")
	recEmpLogin := httptest.NewRecorder()
	router.ServeHTTP(recEmpLogin, reqEmpLogin)
	if recEmpLogin.Code != http.StatusOK {
		t.Fatalf("login by employee_no expected 200, got %d: %s", recEmpLogin.Code, recEmpLogin.Body.String())
	}

	reqBadPw := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"identifier":"EMP-100","password":"wrong-password"}`))
	reqBadPw.Header.Set("Origin", "http://localhost:5173")
	reqBadPw.Header.Set("Content-Type", "application/json")
	recBadPw := httptest.NewRecorder()
	router.ServeHTTP(recBadPw, reqBadPw)
	if recBadPw.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password expected 401, got %d", recBadPw.Code)
	}
	var badPwEnv ErrorEnvelope
	_ = json.Unmarshal(recBadPw.Body.Bytes(), &badPwEnv)
	if badPwEnv.Error.Code != "authentication_failed" {
		t.Fatalf("expected authentication_failed, got %q", badPwEnv.Error.Code)
	}

	recDisable := postJSON(http.MethodPatch, "/api/v1/admin/iam/users/"+designerSess.User.ID, `{"status":"disabled"}`)
	if recDisable.Code != http.StatusOK {
		t.Fatalf("disable user failed: %d", recDisable.Code)
	}
	reqDisabledLogin := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"identifier":"EMP-100","password":"designer-secret-2026"}`))
	reqDisabledLogin.Header.Set("Origin", "http://localhost:5173")
	reqDisabledLogin.Header.Set("Content-Type", "application/json")
	recDisabledLogin := httptest.NewRecorder()
	router.ServeHTTP(recDisabledLogin, reqDisabledLogin)
	if recDisabledLogin.Code != http.StatusForbidden {
		t.Fatalf("disabled user login expected 403, got %d", recDisabledLogin.Code)
	}
	var disEnv ErrorEnvelope
	_ = json.Unmarshal(recDisabledLogin.Body.Bytes(), &disEnv)
	if disEnv.Error.Code != "user_disabled" {
		t.Fatalf("expected user_disabled, got %q", disEnv.Error.Code)
	}

	// (i) Delegated iam:user:manage non-super_admin cannot mutate a super_admin target (403 role_denied)
	pwHash2, err := hasher.Hash("super-admin-password-2026")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	rootID := iam.RootDepartmentID
	repo.mu.Lock()
	repo.users["usr_super2"] = iam.User{
		ID: "usr_super2", Username: "super2", DisplayName: "Super Admin 2", Email: "super2@corp.test",
		PrimaryDeptID: &rootID, PrimaryDeptPath: "/dept_root/", AuthProvider: iam.AuthProviderLocal,
		PasswordHash: pwHash2, Status: iam.UserStatusActive, IsSuperAdmin: true, CreatedAt: now, UpdatedAt: now,
	}
	repo.userRoles["usr_super2"] = []string{iam.RoleSuperAdminID}
	repo.mu.Unlock()

	recOrgRole := postJSON(http.MethodPost, "/api/v1/admin/iam/roles", `{"code":"delegated_user_mgr","name":"用户管理专员","data_scope":3,"permissions":["menu:admin:console","iam:user:manage"]}`)
	if recOrgRole.Code != http.StatusCreated {
		t.Fatalf("CreateRole delegated_user_mgr failed: %d: %s", recOrgRole.Code, recOrgRole.Body.String())
	}
	var orgRole iam.Role
	_ = json.Unmarshal(recOrgRole.Body.Bytes(), &orgRole)

	reqRegOrg := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(`{"email":"orgadmin@corp.test","password":"orgadmin-secret-2026","display_name":"用户管理员"}`))
	reqRegOrg.Header.Set("Origin", "http://localhost:5173")
	reqRegOrg.Header.Set("Content-Type", "application/json")
	recRegOrg := httptest.NewRecorder()
	router.ServeHTTP(recRegOrg, reqRegOrg)
	if recRegOrg.Code != http.StatusCreated {
		t.Fatalf("register orgadmin failed: %d: %s", recRegOrg.Code, recRegOrg.Body.String())
	}
	var orgSess iamapp.SessionPayload
	_ = json.Unmarshal(recRegOrg.Body.Bytes(), &orgSess)
	orgCookie := recRegOrg.Result().Cookies()[0]

	recAssignOrg := postJSON(http.MethodPatch, "/api/v1/admin/iam/users/"+orgSess.User.ID, `{"status":"active","role_ids":["`+orgRole.ID+`"]}`)
	if recAssignOrg.Code != http.StatusOK {
		t.Fatalf("assign delegated_user_mgr failed: %d: %s", recAssignOrg.Code, recAssignOrg.Body.String())
	}

	for _, body := range []string{
		`{"role_ids":["` + iam.RoleDesignerID + `"]}`,
		`{"status":"disabled"}`,
	} {
		reqMutSuper := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/iam/users/usr_super", strings.NewReader(body))
		reqMutSuper.Header.Set("Origin", "http://localhost:5173")
		reqMutSuper.Header.Set("Content-Type", "application/json")
		reqMutSuper.Header.Set("X-CSRF-Token", orgSess.CSRFToken)
		reqMutSuper.AddCookie(orgCookie)
		recMutSuper := httptest.NewRecorder()
		router.ServeHTTP(recMutSuper, reqMutSuper)
		if recMutSuper.Code != http.StatusForbidden {
			t.Fatalf("delegated iam:user:manage mutating super_admin (%s) expected 403, got %d: %s", body, recMutSuper.Code, recMutSuper.Body.String())
		}
		var env ErrorEnvelope
		_ = json.Unmarshal(recMutSuper.Body.Bytes(), &env)
		if env.Error.Code != "role_denied" {
			t.Fatalf("expected role_denied, got %q", env.Error.Code)
		}
	}

	// (j) Department disable/enable hierarchy invariant over HTTP
	var parentDept iam.Department
	recCreateParent := postJSON(http.MethodPost, "/api/v1/admin/iam/departments", `{"name":"树校验父部门"}`)
	if recCreateParent.Code != http.StatusCreated {
		t.Fatalf("create parent dept failed: %d: %s", recCreateParent.Code, recCreateParent.Body.String())
	}
	_ = json.Unmarshal(recCreateParent.Body.Bytes(), &parentDept)

	var childDept iam.Department
	recCreateChild := postJSON(http.MethodPost, "/api/v1/admin/iam/departments", `{"name":"树校验子部门","parent_id":"`+parentDept.ID+`"}`)
	if recCreateChild.Code != http.StatusCreated {
		t.Fatalf("create child dept failed: %d: %s", recCreateChild.Code, recCreateChild.Body.String())
	}
	_ = json.Unmarshal(recCreateChild.Body.Bytes(), &childDept)

	recDisableParentFail := postJSON(http.MethodPatch, "/api/v1/admin/iam/departments/"+parentDept.ID, `{"status":"disabled"}`)
	if recDisableParentFail.Code != http.StatusConflict {
		t.Fatalf("disabling parent with active child expected 409, got %d: %s", recDisableParentFail.Code, recDisableParentFail.Body.String())
	}
	var disParentEnv ErrorEnvelope
	_ = json.Unmarshal(recDisableParentFail.Body.Bytes(), &disParentEnv)
	if disParentEnv.Error.Code != "conflict" {
		t.Fatalf("expected conflict, got %q", disParentEnv.Error.Code)
	}

	if rec := postJSON(http.MethodPatch, "/api/v1/admin/iam/departments/"+childDept.ID, `{"status":"disabled"}`); rec.Code != http.StatusOK {
		t.Fatalf("disabling child dept failed: %d: %s", rec.Code, rec.Body.String())
	}
	if rec := postJSON(http.MethodPatch, "/api/v1/admin/iam/departments/"+parentDept.ID, `{"status":"disabled"}`); rec.Code != http.StatusOK {
		t.Fatalf("disabling parent dept after child failed: %d: %s", rec.Code, rec.Body.String())
	}

	recEnableChildFail := postJSON(http.MethodPatch, "/api/v1/admin/iam/departments/"+childDept.ID, `{"status":"active"}`)
	if recEnableChildFail.Code != http.StatusConflict {
		t.Fatalf("re-enabling child without parent_id under disabled parent expected 409, got %d: %s", recEnableChildFail.Code, recEnableChildFail.Body.String())
	}
	var enChildEnv ErrorEnvelope
	_ = json.Unmarshal(recEnableChildFail.Body.Bytes(), &enChildEnv)
	if enChildEnv.Error.Code != "conflict" {
		t.Fatalf("expected conflict, got %q", enChildEnv.Error.Code)
	}

	if rec := postJSON(http.MethodPatch, "/api/v1/admin/iam/departments/"+parentDept.ID, `{"status":"active"}`); rec.Code != http.StatusOK {
		t.Fatalf("re-enabling parent dept failed: %d: %s", rec.Code, rec.Body.String())
	}
	if rec := postJSON(http.MethodPatch, "/api/v1/admin/iam/departments/"+childDept.ID, `{"status":"active"}`); rec.Code != http.StatusOK {
		t.Fatalf("re-enabling child dept after parent failed: %d: %s", rec.Code, rec.Body.String())
	}

	// (k) Last active super_admin transitioning to status: "pending_assignment" -> 409 conflict
	if rec := postJSON(http.MethodPatch, "/api/v1/admin/iam/users/usr_super2", `{"status":"disabled"}`); rec.Code != http.StatusOK {
		t.Fatalf("disabling peer usr_super2 failed: %d: %s", rec.Code, rec.Body.String())
	}
	recLastPending := postJSON(http.MethodPatch, "/api/v1/admin/iam/users/usr_super", `{"status":"pending_assignment"}`)
	if recLastPending.Code != http.StatusConflict {
		t.Fatalf("last active super_admin pending_assignment expected 409, got %d: %s", recLastPending.Code, recLastPending.Body.String())
	}
	var lastPendingEnv ErrorEnvelope
	_ = json.Unmarshal(recLastPending.Body.Bytes(), &lastPendingEnv)
	if lastPendingEnv.Error.Code != "conflict" {
		t.Fatalf("expected conflict, got %q", lastPendingEnv.Error.Code)
	}
}
