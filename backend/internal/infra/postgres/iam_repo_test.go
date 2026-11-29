package postgres

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/iamapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/crypto"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestEmbedded0001IAMSQLContainsRequiredTablesAndSeeds(t *testing.T) {
	sub, err := fs.Sub(embeddedMigrations, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := fs.ReadFile(sub, "0001_iam.sql")
	if err != nil {
		t.Fatalf("failed to read 0001_iam.sql: %v", err)
	}
	sqlText := string(raw)

	requiredTables := []string{
		"iam_departments",
		"iam_users",
		"iam_sessions",
		"iam_groups",
		"iam_group_members",
		"iam_roles",
		"iam_role_permissions",
		"iam_role_resource_grants",
		"iam_user_roles",
		"iam_group_roles",
		"iam_workspaces",
		"iam_auth_settings",
		"iam_audit_logs",
	}
	for _, tbl := range requiredTables {
		if !strings.Contains(sqlText, "CREATE TABLE IF NOT EXISTS "+tbl) {
			t.Errorf("0001_iam.sql missing table %s", tbl)
		}
	}

	requiredSnippets := []string{
		"text_pattern_ops",
		"CHECK (data_scope BETWEEN 1 AND 5)",
		"is_pending_bucket",
		"idx_iam_workspaces_personal_user",
		"idx_iam_workspaces_dept",
		"idx_iam_workspaces_group",
		"ON CONFLICT",
		"'dept_root'",
		"'dept_pending'",
		"'role_super_admin'",
		"'role_dept_manager'",
		"'role_senior_designer'",
		"'role_designer'",
		"'role_reviewer'",
	}
	for _, snip := range requiredSnippets {
		if !strings.Contains(sqlText, snip) {
			t.Errorf("0001_iam.sql missing required DDL/seed snippet: %q", snip)
		}
	}

	// Verify avatar permissions only appear under role_super_admin seed
	for _, line := range strings.Split(sqlText, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "--") || strings.Contains(line, "INSERT INTO") {
			continue
		}
		if (strings.Contains(line, "menu:studio:avatar") || strings.Contains(line, "avatar:")) &&
			!strings.Contains(line, "role_super_admin") {
			t.Errorf("avatar permission found on non-super_admin line: %s", line)
		}
	}
}

func TestMapPgErrorAndHelpers(t *testing.T) {
	if got := escapeLike(`a\b%c_d`); got != `a\\b\%c\_d` {
		t.Fatalf("unexpected escapeLike: %q", got)
	}

	notFound := mapPgError(pgx.ErrNoRows).(*iam.Error)
	if notFound.HTTPStatus != 404 || notFound.Code != "not_found" {
		t.Fatalf("unexpected ErrNoRows mapping: %+v", notFound)
	}

	dupEmail := mapPgError(&pgconn.PgError{Code: "23505", ConstraintName: "idx_iam_users_email_lower"}).(*iam.Error)
	if dupEmail.HTTPStatus != 409 || dupEmail.Code != "email_already_exists" || dupEmail.Field != "email" {
		t.Fatalf("unexpected duplicate email mapping: %+v", dupEmail)
	}

	dupEmp := mapPgError(&pgconn.PgError{Code: "23505", ConstraintName: "idx_iam_users_employee_no"}).(*iam.Error)
	if dupEmp.HTTPStatus != 409 || dupEmp.Code != "conflict" || dupEmp.Field != "employee_no" {
		t.Fatalf("unexpected duplicate employee_no mapping: %+v", dupEmp)
	}

	fkErr := mapPgError(&pgconn.PgError{Code: "23503"}).(*iam.Error)
	if fkErr.HTTPStatus != 400 || fkErr.Code != "invalid_input" {
		t.Fatalf("unexpected FK error mapping: %+v", fkErr)
	}

	if _, err := (&IAMRepo{pool: nil}).BootstrapAdmin(context.Background(), BootstrapAdminInput{}); !errors.Is(err, ErrPoolUnavailable) {
		t.Fatalf("expected ErrPoolUnavailable for nil pool, got %v", err)
	}

	if got := deriveBootstrapUsername("Admin.Ops+tag!@corp.test", "usr_1234567890ab"); got != "admin_opstag_7890ab" {
		t.Fatalf("unexpected deriveBootstrapUsername with special chars: %q", got)
	}
	if got := deriveBootstrapUsername("++!@corp.test", "usr_abcdef"); got != "admin_abcdef" {
		t.Fatalf("unexpected deriveBootstrapUsername fallback: %q", got)
	}
	if got := deriveBootstrapUsername(strings.Repeat("a", 50)+"@corp.test", "usr_123456"); len(got) != 32+1+6 {
		t.Fatalf("expected truncated 32-char prefix + _ + 6-char suffix, got len=%d (%q)", len(got), got)
	}
}

func TestIAMRepoIntegrationWithPostgres(t *testing.T) {
	dsn := os.Getenv("STUDIO_POSTGRES_TEST_DSN")
	if dsn == "" {
		t.Skip("STUDIO_POSTGRES_TEST_DSN not set; skipping live PostgreSQL IAMRepo integration test")
	}

	ctx := context.Background()
	pool, err := OpenPool(ctx, dsn, 4)
	if err != nil {
		t.Fatalf("OpenPool failed: %v", err)
	}
	defer pool.Close()

	if err := Migrate(ctx, pool); err != nil {
		t.Fatalf("Migrate failed: %v", err)
	}

	repo := NewIAMRepo(pool)
	hasher := crypto.NewArgon2Hasher()
	hash, err := hasher.Hash("bootstrap-admin-secret-2026")
	if err != nil {
		t.Fatal(err)
	}

	// Only run destructive bootstrap test if DB is currently empty
	var count int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM iam_users`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count == 0 {
		admin, err := repo.BootstrapAdmin(ctx, BootstrapAdminInput{
			Email:        "bootstrap+ops@corp.test",
			DisplayName:  "Bootstrap Admin",
			PasswordHash: hash,
		})
		if err != nil {
			t.Fatalf("BootstrapAdmin failed: %v", err)
		}
		if !admin.IsSuperAdmin || strings.Contains(admin.Username, "+") {
			t.Fatalf("expected IsSuperAdmin=true and sanitized username, got %+v", admin)
		}
		if _, err := repo.BootstrapAdmin(ctx, BootstrapAdminInput{
			Email:        "second@corp.test",
			DisplayName:  "Second",
			PasswordHash: hash,
		}); !errors.Is(err, ErrAlreadyInitialized) {
			t.Fatalf("expected ErrAlreadyInitialized on second bootstrap, got %v", err)
		}
	}

	depts, err := repo.ListDepartments(ctx, iamapp.ListDepartmentsFilter{IncludeDisabled: true})
	if err != nil || len(depts) < 2 {
		t.Fatalf("expected seeded departments, got %d (err=%v)", len(depts), err)
	}

	// Exercise RegisterSelf, CreateDepartment + UpdateDepartmentTree (subtree reparent),
	// CreateGroup + ReplaceGroupMembers, UpdateUserAssignment, and ListWorkspacesForUser.
	now := time.Now().UTC()
	suffix := newRepoID("it")
	userID := "usr_" + suffix
	email := "it_" + suffix + "@corp.test"
	sessID := "ses_" + suffix
	wsPersonalID := "ws_" + suffix
	deptA := "dept_a_" + suffix
	deptB := "dept_b_" + suffix
	deptC := "dept_c_" + suffix
	deptTarget := "dept_t_" + suffix
	grpID := "grp_" + suffix
	rootID := iam.RootDepartmentID

	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM iam_group_members WHERE group_id = $1`, grpID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM iam_groups WHERE id = $1`, grpID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM iam_sessions WHERE id = $1`, sessID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM iam_user_roles WHERE user_id = $1`, userID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM iam_workspaces WHERE id = $1 OR dept_id = ANY($2) OR group_id = $3`, wsPersonalID, []string{deptA, deptB, deptC, deptTarget}, grpID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM iam_users WHERE id = $1`, userID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM iam_departments WHERE id = ANY($1)`, []string{deptC, deptB, deptA, deptTarget})
	})

	regUser, _, regWS, err := repo.RegisterSelf(ctx, iamapp.RegisterSelfParams{
		UserID:        userID,
		Username:      "it_" + suffix,
		Email:         email,
		DisplayName:   "IT Designer",
		PasswordHash:  hash,
		WorkspaceID:   wsPersonalID,
		WorkspaceName: "IT Designer 的个人空间",
		Session: iam.Session{
			ID:         sessID,
			UserID:     userID,
			TokenHash:  "tokhash_" + suffix,
			CSRFToken:  "csrf_" + suffix,
			ExpiresAt:  now.Add(12 * time.Hour),
			CreatedAt:  now,
			LastSeenAt: now,
		},
		Audit: iam.AuditLogEntry{
			ID:          newRepoID("aud"),
			ActorUserID: userID,
			ActorEmail:  &email,
			Action:      "auth.register",
			TargetType:  "user",
			TargetID:    userID,
			Metadata:    map[string]any{},
			RequestID:   "req_it",
			CreatedAt:   now,
		},
	})
	if err != nil || regUser.Status != iam.UserStatusPendingAssignment || len(regWS) != 1 {
		t.Fatalf("RegisterSelf failed: user=%+v ws=%+v err=%v", regUser, regWS, err)
	}

	makeAudit := func(action, targetType, targetID string) iam.AuditLogEntry {
		return iam.AuditLogEntry{
			ID:          newRepoID("aud"),
			ActorUserID: userID,
			Action:      action,
			TargetType:  targetType,
			TargetID:    targetID,
			Metadata:    map[string]any{},
			RequestID:   "req_it",
			CreatedAt:   now,
		}
	}

	if _, err := repo.CreateDepartment(ctx, iam.Department{
		ID: deptA, ParentID: &rootID, AncestorsPath: "/dept_root/" + deptA + "/", Name: "DeptA-" + suffix,
		Status: iam.DeptStatusActive, CreatedAt: now, UpdatedAt: now,
	}, "DeptA WS", makeAudit("iam.department.create", "department", deptA)); err != nil {
		t.Fatalf("CreateDepartment A failed: %v", err)
	}
	if _, err := repo.CreateDepartment(ctx, iam.Department{
		ID: deptB, ParentID: &deptA, AncestorsPath: "/dept_root/" + deptA + "/" + deptB + "/", Name: "DeptB-" + suffix,
		Status: iam.DeptStatusActive, CreatedAt: now, UpdatedAt: now,
	}, "DeptB WS", makeAudit("iam.department.create", "department", deptB)); err != nil {
		t.Fatalf("CreateDepartment B failed: %v", err)
	}
	if _, err := repo.CreateDepartment(ctx, iam.Department{
		ID: deptC, ParentID: &deptB, AncestorsPath: "/dept_root/" + deptA + "/" + deptB + "/" + deptC + "/", Name: "DeptC-" + suffix,
		Status: iam.DeptStatusActive, CreatedAt: now, UpdatedAt: now,
	}, "DeptC WS", makeAudit("iam.department.create", "department", deptC)); err != nil {
		t.Fatalf("CreateDepartment C failed: %v", err)
	}
	if _, err := repo.CreateDepartment(ctx, iam.Department{
		ID: deptTarget, ParentID: &rootID, AncestorsPath: "/dept_root/" + deptTarget + "/", Name: "DeptTarget-" + suffix,
		Status: iam.DeptStatusActive, CreatedAt: now, UpdatedAt: now,
	}, "DeptTarget WS", makeAudit("iam.department.create", "department", deptTarget)); err != nil {
		t.Fatalf("CreateDepartment Target failed: %v", err)
	}

	wsRenamed := "DeptB-Renamed 空间"
	if _, err := repo.UpdateDepartmentTree(ctx, deptB, func(cur iam.Department, parent *iam.Department) (iam.Department, error) {
		upd := cur
		upd.ParentID = &parent.ID
		upd.AncestorsPath = iam.BuildAncestorsPath(parent.AncestorsPath, cur.ID)
		upd.Name = "DeptB-Renamed-" + suffix
		upd.UpdatedAt = now
		return upd, nil
	}, &deptTarget, &wsRenamed, makeAudit("iam.department.update", "department", deptB)); err != nil {
		t.Fatalf("UpdateDepartmentTree failed: %v", err)
	}

	gotC, err := repo.GetDepartment(ctx, deptC)
	if err != nil {
		t.Fatalf("GetDepartment C failed: %v", err)
	}
	wantCPath := "/dept_root/" + deptTarget + "/" + deptB + "/" + deptC + "/"
	if gotC.AncestorsPath != wantCPath {
		t.Fatalf("child ancestors_path = %q, want %q", gotC.AncestorsPath, wantCPath)
	}

	if _, err := repo.CreateGroup(ctx, iam.Group{
		ID: grpID, Name: "Group-" + suffix, Code: "grp_" + suffix, CreatedAt: now, UpdatedAt: now,
	}, []string{iam.RoleDesignerID}, "Group WS "+suffix, makeAudit("iam.group.create", "group", grpID)); err != nil {
		t.Fatalf("CreateGroup failed: %v", err)
	}
	if members, err := repo.ReplaceGroupMembers(ctx, grpID, []iam.GroupMemberAssignment{
		{UserID: userID, MemberRole: iam.GroupMemberLead},
	}, makeAudit("iam.group.members.replace", "group", grpID)); err != nil || len(members) != 1 {
		t.Fatalf("ReplaceGroupMembers failed: len=%d err=%v", len(members), err)
	}

	activeStatus := iam.UserStatusActive
	if _, err := repo.UpdateUserAssignment(ctx, userID, iamapp.UpdateUserAssignmentInput{
		PrimaryDeptID: iamapp.OptionalString{Set: true, Value: &deptB},
		Status:        &activeStatus,
		GroupIDs:      &[]string{grpID},
	}, makeAudit("iam.user.assign", "user", userID)); err != nil {
		t.Fatalf("UpdateUserAssignment failed: %v", err)
	}

	workspaces, err := repo.ListWorkspacesForUser(ctx, userID)
	if err != nil || len(workspaces) != 3 {
		t.Fatalf("expected 3 workspaces (personal + dept + group), got %+v (err=%v)", workspaces, err)
	}
}
