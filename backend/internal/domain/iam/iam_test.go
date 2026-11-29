package iam_test

import (
	"strings"
	"testing"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

func TestEmailValidationAndDomainAllowlist(t *testing.T) {
	email, err := iam.NormalizeEmail("  Alice.Zhang@Studio.CORP.COM ")
	if err != nil {
		t.Fatalf("expected valid email, got %v", err)
	}
	if email != "alice.zhang@studio.corp.com" {
		t.Fatalf("unexpected normalized email: %q", email)
	}

	for _, bad := range []string{"", "no-at.com", "@corp.com", "alice@", "a..b@corp.com", ".a@corp.com", "a@localhost", "a b@corp.com"} {
		if _, err := iam.NormalizeEmail(bad); err == nil {
			t.Fatalf("expected invalid email error for %q", bad)
		}
	}

	// Empty allowlist allows any valid domain
	if err := iam.CheckEmailDomainAllowed(email, nil); err != nil {
		t.Fatalf("empty allowlist should allow email, got %v", err)
	}

	// Matching domain passes (case-insensitive, optional leading @)
	if err := iam.CheckEmailDomainAllowed(email, []string{"other.com", "@STUDIO.CORP.COM"}); err != nil {
		t.Fatalf("matching domain should pass, got %v", err)
	}

	// Non-matching domain returns 403 registration_domain_denied (no suffix-spoofing like evil-studio.corp.com)
	err = iam.CheckEmailDomainAllowed("attacker@evil-studio.corp.com", []string{"studio.corp.com"})
	if err == nil {
		t.Fatal("expected domain denial for evil-studio.corp.com")
	}
	iamErr, ok := err.(*iam.Error)
	if !ok || iamErr.HTTPStatus != 403 || iamErr.DiagnosticCode() != "registration_domain_denied" || iamErr.Field != "email" {
		t.Fatalf("unexpected domain error: %+v", err)
	}
}

func TestPasswordAndInputValidation(t *testing.T) {
	if err := iam.ValidatePassword("short11byte"); err == nil {
		t.Fatal("expected password <12 bytes to fail")
	}
	if err := iam.ValidatePassword("   \t\n         "); err == nil {
		t.Fatal("expected whitespace-only password to fail")
	}
	if err := iam.ValidatePassword(strings.Repeat("a", 129)); err == nil {
		t.Fatal("expected password >128 bytes to fail")
	}
	if err := iam.ValidatePassword("correct-horse-battery-staple"); err != nil {
		t.Fatalf("expected valid password, got %v", err)
	}

	if _, err := iam.ValidateDisplayName("  "); err == nil {
		t.Fatal("blank display name should fail")
	}
	if _, err := iam.ValidateDisplayName(strings.Repeat("设", 81)); err == nil {
		t.Fatal(">80 rune display name should fail")
	}
	if got, err := iam.ValidateDisplayName(" 张三 "); err != nil || got != "张三" {
		t.Fatalf("unexpected display name: %q, %v", got, err)
	}

	if err := iam.ValidateDataScope(0); err == nil {
		t.Fatal("scope 0 should fail")
	}
	if err := iam.ValidateDataScope(6); err == nil {
		t.Fatal("scope 6 should fail")
	}
	if err := iam.ValidateDataScope(iam.ScopeDeptAndChildren); err != nil {
		t.Fatalf("scope 4 should pass, got %v", err)
	}
}

func TestMaterializedPathTreeAndCycleDetection(t *testing.T) {
	root := iam.BuildAncestorsPath("", "dept_root")
	if root != "/dept_root/" {
		t.Fatalf("unexpected root path: %q", root)
	}
	brand := iam.BuildAncestorsPath(root, "dept_brand")
	visual := iam.BuildAncestorsPath(brand, "dept_visual")
	visualChild := iam.BuildAncestorsPath(visual, "dept_visual_1")
	sibling := iam.BuildAncestorsPath(root, "dept_brand_2")

	if !iam.IsDescendantOrSelf(brand, visualChild) {
		t.Fatal("expected dept_visual_1 to be descendant of dept_brand")
	}
	if iam.IsDescendantOrSelf(brand, sibling) {
		t.Fatal("trailing slash must prevent /dept_brand/ from matching /dept_brand_2/")
	}

	// Moving brand under itself or visualChild creates cycle
	if !iam.WouldCreateCycle(brand, brand) {
		t.Fatal("self-parent must be detected as cycle")
	}
	if !iam.WouldCreateCycle(brand, visualChild) {
		t.Fatal("reparenting into descendant must be detected as cycle")
	}
	if iam.WouldCreateCycle(brand, sibling) {
		t.Fatal("reparenting into sibling must NOT be a cycle")
	}

	// Reparent visual subtree from under brand to under sibling
	newVisualPrefix := iam.BuildAncestorsPath(sibling, "dept_visual")
	got := iam.ReparentSubtreePath(visual, newVisualPrefix, visualChild)
	want := "/dept_root/dept_brand_2/dept_visual/dept_visual_1/"
	if got != want {
		t.Fatalf("ReparentSubtreePath got %q, want %q", got, want)
	}

	// Trailing-slash normalization in ReparentSubtreePath must never rewrite sibling prefixes (dept_1 vs dept_10)
	if unchanged := iam.ReparentSubtreePath("/dept_root/dept_1", "/dept_root/dept_2/dept_1", "/dept_root/dept_10/"); unchanged != "/dept_root/dept_10/" {
		t.Fatalf("ReparentSubtreePath corrupted sibling prefix: got %q, want %q", unchanged, "/dept_root/dept_10/")
	}
	if reparentedSelf := iam.ReparentSubtreePath("/dept_root/dept_1", "/dept_root/dept_2/dept_1", "/dept_root/dept_1/"); reparentedSelf != "/dept_root/dept_2/dept_1/" {
		t.Fatalf("ReparentSubtreePath failed on self without trailing slash: got %q", reparentedSelf)
	}
	if reparentedChild := iam.ReparentSubtreePath("/dept_root/dept_1", "/dept_root/dept_2/dept_1", "/dept_root/dept_1/child/"); reparentedChild != "/dept_root/dept_2/dept_1/child/" {
		t.Fatalf("ReparentSubtreePath failed on child without trailing slash: got %q", reparentedChild)
	}
	if rootUnchanged := iam.ReparentSubtreePath("/", "/dept_root/dept_2/", "/dept_root/dept_1/"); rootUnchanged != "/dept_root/dept_1/" {
		t.Fatalf("ReparentSubtreePath with root oldPrefix must leave candidate unchanged, got %q", rootUnchanged)
	}
}

func TestFiveLevelDataScopeAndAvatarAdminLock(t *testing.T) {
	designerRole := iam.Role{
		Code:        "designer",
		DataScope:   iam.ScopeGroup,
		Permissions: []string{"menu:studio:canvas", "menu:studio:avatar", "avatar:studio:full_control"}, // injected avatar perms must be stripped!
		ResourceGrants: []iam.RoleResourceGrant{
			{ResourceType: iam.ResourceModelSlot, ResourceKey: "canvas.image_fast", Effect: iam.GrantAllow},
			{ResourceType: iam.ResourceModel, ResourceKey: "kling-video", Effect: iam.GrantAllow},
		},
	}
	denyVideoRole := iam.Role{
		Code:      "restricted",
		DataScope: iam.ScopeSelf,
		ResourceGrants: []iam.RoleResourceGrant{
			{ResourceType: iam.ResourceModel, ResourceKey: "kling-video", Effect: iam.GrantDeny},
		},
	}

	access := iam.ComputeEffectiveAccess([]iam.Role{designerRole, denyVideoRole})
	if access.IsSuperAdmin {
		t.Fatal("non-super_admin roles must not yield IsSuperAdmin=true")
	}
	if access.MaxDataScope != iam.ScopeGroup {
		t.Fatalf("expected max DataScope=2 (GROUP), got %d", access.MaxDataScope)
	}
	if iam.CanAccessAvatar(access) || iam.HasPermission(access, "menu:studio:avatar") || iam.HasPermission(access, "avatar:studio:full_control") {
		t.Fatal("non-super_admin must never receive avatar permissions even if present on role record")
	}
	if !iam.HasPermission(access, "menu:studio:canvas") {
		t.Fatal("expected menu:studio:canvas permission")
	}
	if !iam.CanAccessResource(access, iam.ResourceModelSlot, "canvas.image_fast") {
		t.Fatal("expected allow grant for canvas.image_fast")
	}
	if iam.CanAccessResource(access, iam.ResourceModel, "kling-video") {
		t.Fatal("explicit deny must override allow for kling-video")
	}

	// Super admin access
	superAccess := iam.ComputeEffectiveAccess([]iam.Role{{
		Code:        iam.RoleSuperAdminCode,
		DataScope:   iam.ScopeAllPublic,
		Permissions: []string{"menu:studio:avatar", "avatar:studio:full_control"},
	}})
	if !iam.CanAccessAvatar(superAccess) || !iam.HasPermission(superAccess, "avatar:anything") {
		t.Fatal("super_admin must have avatar access")
	}

	// Test all 5 DataScope levels
	makeSubject := func(scope iam.DataScope) iam.SubjectContext {
		return iam.SubjectContext{
			UserID:          "u1",
			PrimaryDeptID:   "d_brand",
			PrimaryDeptPath: "/dept_root/d_brand/",
			GroupIDs:        []string{"g1"},
			Access: iam.EffectiveAccess{
				MaxDataScope: scope,
			},
		}
	}

	ownRes := iam.ResourceAccessTarget{OwnerUserID: "u1", OwnerDeptID: "d_other", OwnerDeptPath: "/dept_root/d_other/"}
	groupRes := iam.ResourceAccessTarget{OwnerUserID: "u2", OwnerDeptID: "d_other", OwnerDeptPath: "/dept_root/d_other/", GroupIDs: []string{"g1"}}
	deptRes := iam.ResourceAccessTarget{OwnerUserID: "u2", OwnerDeptID: "d_brand", OwnerDeptPath: "/dept_root/d_brand/"}
	childDeptRes := iam.ResourceAccessTarget{OwnerUserID: "u2", OwnerDeptID: "d_sub", OwnerDeptPath: "/dept_root/d_brand/d_sub/"}
	publicRes := iam.ResourceAccessTarget{OwnerUserID: "u2", OwnerDeptID: "d_other", OwnerDeptPath: "/dept_root/d_other/", IsPublic: true}
	privateOtherRes := iam.ResourceAccessTarget{OwnerUserID: "u2", OwnerDeptID: "d_other", OwnerDeptPath: "/dept_root/d_other/", IsPublic: false}

	// Level 1: SELF
	s1 := makeSubject(iam.ScopeSelf)
	if !iam.CanAccessData(s1, ownRes) || iam.CanAccessData(s1, groupRes) {
		t.Fatal("ScopeSelf failed")
	}
	// Level 2: GROUP
	s2 := makeSubject(iam.ScopeGroup)
	if !iam.CanAccessData(s2, groupRes) || iam.CanAccessData(s2, deptRes) {
		t.Fatal("ScopeGroup failed")
	}
	// Level 3: DEPT
	s3 := makeSubject(iam.ScopeDept)
	if !iam.CanAccessData(s3, deptRes) || iam.CanAccessData(s3, childDeptRes) {
		t.Fatal("ScopeDept failed")
	}
	// Level 4: DEPT_AND_CHILDREN
	s4 := makeSubject(iam.ScopeDeptAndChildren)
	if !iam.CanAccessData(s4, childDeptRes) || iam.CanAccessData(s4, publicRes) {
		t.Fatal("ScopeDeptAndChildren failed")
	}
	// Level 5: ALL_PUBLIC
	s5 := makeSubject(iam.ScopeAllPublic)
	if !iam.CanAccessData(s5, publicRes) || iam.CanAccessData(s5, privateOtherRes) {
		t.Fatal("ScopeAllPublic failed")
	}
}

func TestExtendedValidatorsAndCatalogInvariants(t *testing.T) {
	// ValidateEmployeeNo
	if got, err := iam.ValidateEmployeeNo(nil); err != nil || got != nil {
		t.Fatalf("nil employee_no should yield nil, got %v, %v", got, err)
	}
	blank := "   "
	if got, err := iam.ValidateEmployeeNo(&blank); err != nil || got != nil {
		t.Fatalf("blank employee_no should yield nil, got %v, %v", got, err)
	}
	validEmp := " EMP-2026_01 "
	if got, err := iam.ValidateEmployeeNo(&validEmp); err != nil || got == nil || *got != "EMP-2026_01" {
		t.Fatalf("unexpected trimmed employee_no: %v, %v", got, err)
	}
	for _, bad := range []string{strings.Repeat("E", 65), "EMP 01", "EMP\t01", "EMP\x0001"} {
		b := bad
		if _, err := iam.ValidateEmployeeNo(&b); err == nil {
			t.Fatalf("expected ValidateEmployeeNo error for %q", bad)
		}
	}

	// ValidateDeptName
	if got, err := iam.ValidateDeptName("  品牌视觉部 "); err != nil || got != "品牌视觉部" {
		t.Fatalf("unexpected ValidateDeptName result: %q, %v", got, err)
	}
	for _, bad := range []string{"", "   ", strings.Repeat("部", 81), "部门\nA", "部门\rB", "部门\x00C"} {
		if _, err := iam.ValidateDeptName(bad); err == nil {
			t.Fatalf("expected ValidateDeptName error for %q", bad)
		}
	}

	// ValidateCode
	if got, err := iam.ValidateCode(" promo_618-A ", "code"); err != nil || got != "promo_618-A" {
		t.Fatalf("unexpected ValidateCode result: %q, %v", got, err)
	}
	for _, bad := range []string{"", "   ", strings.Repeat("a", 65), "bad.code", "bad code", "中文code"} {
		if _, err := iam.ValidateCode(bad, "code"); err == nil {
			t.Fatalf("expected ValidateCode error for %q", bad)
		} else if iamErr, ok := err.(*iam.Error); !ok || iamErr.Field != "code" {
			t.Fatalf("expected iam.Error with field=code, got %+v", err)
		}
	}

	// ValidateGroupMemberRole
	for _, role := range []iam.GroupMemberRole{iam.GroupMemberOwner, iam.GroupMemberLead, iam.GroupMemberMember} {
		if err := iam.ValidateGroupMemberRole(role); err != nil {
			t.Fatalf("expected valid group member role %q, got %v", role, err)
		}
	}
	if err := iam.ValidateGroupMemberRole("admin"); err == nil {
		t.Fatal("expected invalid group member role error")
	}

	// ValidateUserStatus
	for _, st := range []iam.UserStatus{iam.UserStatusPendingAssignment, iam.UserStatusActive, iam.UserStatusDisabled, iam.UserStatusLocked} {
		if err := iam.ValidateUserStatus(st); err != nil {
			t.Fatalf("expected valid user status %q, got %v", st, err)
		}
	}
	if err := iam.ValidateUserStatus("archived"); err == nil {
		t.Fatal("expected invalid user status error")
	}

	// ValidateDeptStatus
	for _, st := range []iam.DeptStatus{iam.DeptStatusActive, iam.DeptStatusDisabled} {
		if err := iam.ValidateDeptStatus(st); err != nil {
			t.Fatalf("expected valid dept status %q, got %v", st, err)
		}
	}
	if err := iam.ValidateDeptStatus("archived"); err == nil {
		t.Fatal("expected invalid dept status error")
	}

	// PermissionCatalog invariant: unique codes, avatar:* & menu:studio:avatar must be AdminOnly
	catalog := iam.PermissionCatalog()
	if len(catalog) == 0 {
		t.Fatal("PermissionCatalog must not be empty")
	}
	seen := make(map[string]bool, len(catalog))
	for _, item := range catalog {
		if seen[item.Code] {
			t.Fatalf("duplicate permission code in catalog: %q", item.Code)
		}
		seen[item.Code] = true
		if !iam.IsKnownPermission(item.Code) {
			t.Fatalf("IsKnownPermission returned false for catalog code %q", item.Code)
		}
		if iam.IsAvatarPermission(item.Code) && !item.AdminOnly {
			t.Fatalf("avatar permission %q MUST have AdminOnly=true", item.Code)
		}
	}
	if iam.IsKnownPermission("nonexistent:perm:code") {
		t.Fatal("IsKnownPermission must reject unknown code")
	}

	// DataScopeDefinitions invariant: levels 1..5 in canonical order
	scopes := iam.DataScopeDefinitions()
	wantCodes := []string{"SELF", "GROUP", "DEPT", "DEPT_AND_CHILDREN", "ALL_PUBLIC"}
	if len(scopes) != len(wantCodes) {
		t.Fatalf("expected %d DataScopeDefinitions, got %d", len(wantCodes), len(scopes))
	}
	for i, def := range scopes {
		wantLevel := iam.DataScope(i + 1)
		if def.Level != wantLevel || def.Code != wantCodes[i] || def.Label == "" {
			t.Fatalf("unexpected DataScopeDefinition at %d: %+v", i, def)
		}
	}
}
