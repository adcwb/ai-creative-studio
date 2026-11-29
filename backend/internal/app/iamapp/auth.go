package iamapp

import (
	"context"
	"errors"
	"strings"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

// GetSession resolves the current browser session (never failing for anonymous callers).
func (s *Service) GetSession(ctx context.Context, rawToken string) (SessionPayload, error) {
	settings, err := s.effectiveAuthSettings(ctx)
	if err != nil {
		return SessionPayload{}, err
	}
	payload := SessionPayload{
		Authenticated:       false,
		Permissions:         []string{},
		DataScope:           iam.ScopeNone,
		IsSuperAdmin:        false,
		CSRFToken:           "",
		Workspaces:          []iam.Workspace{},
		RegistrationEnabled: settings.RegistrationEnabled,
		AllowedEmailDomains: nonNilStrings(settings.AllowedEmailDomains),
	}

	resolved, err := s.ResolveSession(ctx, rawToken)
	if err != nil || resolved == nil {
		return payload, nil
	}

	workspaces, err := s.repo.ListWorkspacesForUser(ctx, resolved.User.ID)
	if err != nil {
		return SessionPayload{}, err
	}
	summary := toUserSummary(resolved.User)
	payload.Authenticated = true
	payload.User = &summary
	payload.Permissions = nonNilStrings(resolved.Access.Permissions)
	payload.DataScope = resolved.Access.MaxDataScope
	payload.IsSuperAdmin = resolved.Access.IsSuperAdmin
	payload.CSRFToken = resolved.Session.CSRFToken
	payload.Workspaces = nonNilWorkspaces(workspaces)
	return payload, nil
}

// ResolveSession validates rawToken against stored non-revoked, non-expired sessions.
func (s *Service) ResolveSession(ctx context.Context, rawToken string) (*ResolvedSession, error) {
	if strings.TrimSpace(rawToken) == "" {
		return nil, nil
	}
	tokenHash := s.tokenHasher(rawToken)
	sess, user, roles, err := s.repo.GetSessionByTokenHash(ctx, tokenHash)
	if err != nil {
		var iamErr *iam.Error
		if errors.As(err, &iamErr) && iamErr.Code == "not_found" {
			return nil, nil
		}
		return nil, err
	}
	if sess == nil || user == nil {
		return nil, nil
	}
	now := s.clock.Now()
	if sess.RevokedAt != nil || !now.Before(sess.ExpiresAt) {
		return nil, nil
	}
	if user.Status == iam.UserStatusDisabled || user.Status == iam.UserStatusLocked {
		return nil, nil
	}
	access := computeAccess(*user, roles)
	deptID := ""
	if user.PrimaryDeptID != nil {
		deptID = *user.PrimaryDeptID
	}
	return &ResolvedSession{
		Session: *sess,
		User:    *user,
		Roles:   roles,
		Access:  access,
		Subject: iam.SubjectContext{
			UserID:          user.ID,
			PrimaryDeptID:   deptID,
			PrimaryDeptPath: user.PrimaryDeptPath,
			GroupIDs:        nonNilStrings(user.GroupIDs),
			Access:          access,
		},
	}, nil
}

// Register handles employee self-registration (no admin-create-user or bulk import).
func (s *Service) Register(ctx context.Context, input RegisterInput, meta RequestMeta) (SessionPayload, string, iam.Session, error) {
	now := s.clock.Now()
	if meta.IPAddress != "" && !s.limiter.Allow("reg:ip:"+meta.IPAddress, now) {
		return SessionPayload{}, "", iam.Session{}, iam.NewError(429, "auth_rate_limit", "注册请求过于频繁，请稍后再试")
	}

	settings, err := s.effectiveAuthSettings(ctx)
	if err != nil {
		return SessionPayload{}, "", iam.Session{}, err
	}
	if !settings.RegistrationEnabled {
		return SessionPayload{}, "", iam.Session{}, iam.NewError(403, "registration_disabled", "当前系统未开启自主注册，请联系管理员")
	}

	email, err := iam.NormalizeEmail(input.Email)
	if err != nil {
		return SessionPayload{}, "", iam.Session{}, err
	}
	if err := iam.CheckEmailDomainAllowed(email, settings.AllowedEmailDomains); err != nil {
		return SessionPayload{}, "", iam.Session{}, err
	}
	if err := iam.ValidatePassword(input.Password); err != nil {
		return SessionPayload{}, "", iam.Session{}, err
	}
	displayName, err := iam.ValidateDisplayName(input.DisplayName)
	if err != nil {
		return SessionPayload{}, "", iam.Session{}, err
	}
	empNo, err := iam.ValidateEmployeeNo(input.EmployeeNo)
	if err != nil {
		return SessionPayload{}, "", iam.Session{}, err
	}

	pwHash, err := s.hasher.Hash(input.Password)
	if err != nil {
		return SessionPayload{}, "", iam.Session{}, iam.NewError(500, "auth_storage_error", "密码处理失败")
	}
	rawToken, err := s.tokens.NewToken()
	if err != nil {
		return SessionPayload{}, "", iam.Session{}, iam.NewError(500, "auth_storage_error", "生成会话令牌失败")
	}
	csrfToken, err := s.tokens.NewToken()
	if err != nil {
		return SessionPayload{}, "", iam.Session{}, iam.NewError(500, "auth_storage_error", "生成校验令牌失败")
	}

	userID := newPrefixedID("usr")
	username := deriveUsername(email, userID)
	sess := iam.Session{
		ID:         newPrefixedID("ses"),
		UserID:     userID,
		TokenHash:  s.tokenHasher(rawToken),
		CSRFToken:  csrfToken,
		ExpiresAt:  now.Add(s.cfg.SessionTTL),
		CreatedAt:  now,
		LastSeenAt: now,
	}
	audit := newAuditEntry(nil, userID, &email, "auth.register", "user", userID, map[string]any{
		"dept_id": iam.PendingDepartmentID,
		"role":    iam.RoleDesignerCode,
	}, meta, now)

	user, roles, workspaces, err := s.repo.RegisterSelf(ctx, RegisterSelfParams{
		UserID:        userID,
		Username:      username,
		Email:         email,
		DisplayName:   displayName,
		EmployeeNo:    empNo,
		PasswordHash:  pwHash,
		WorkspaceID:   newPrefixedID("ws"),
		WorkspaceName: displayName + " 的个人空间",
		Session:       sess,
		Audit:         audit,
	})
	if err != nil {
		return SessionPayload{}, "", iam.Session{}, err
	}

	access := computeAccess(*user, roles)
	summary := toUserSummary(*user)
	return SessionPayload{
		Authenticated:       true,
		User:                &summary,
		Permissions:         nonNilStrings(access.Permissions),
		DataScope:           access.MaxDataScope,
		IsSuperAdmin:        access.IsSuperAdmin,
		CSRFToken:           sess.CSRFToken,
		Workspaces:          nonNilWorkspaces(workspaces),
		RegistrationEnabled: settings.RegistrationEnabled,
		AllowedEmailDomains: nonNilStrings(settings.AllowedEmailDomains),
	}, rawToken, sess, nil
}

// Login authenticates an employee by email, username, or employee_no using constant-time Argon2id verification.
func (s *Service) Login(ctx context.Context, input LoginInput, meta RequestMeta) (SessionPayload, string, iam.Session, error) {
	now := s.clock.Now()
	identifier := strings.TrimSpace(input.Identifier)
	if identifier == "" {
		return SessionPayload{}, "", iam.Session{}, iam.NewFieldError(400, "invalid_input", "请输入邮箱、用户名或工号", "identifier")
	}
	if input.Password == "" {
		return SessionPayload{}, "", iam.Session{}, iam.NewFieldError(400, "invalid_input", "请输入登录密码", "password")
	}
	if meta.IPAddress != "" && !s.limiter.Allow("login:ip:"+meta.IPAddress, now) {
		return SessionPayload{}, "", iam.Session{}, iam.NewError(429, "auth_rate_limit", "登录尝试过于频繁，请稍后再试")
	}
	if !s.limiter.Allow("login:id:"+strings.ToLower(identifier), now) {
		return SessionPayload{}, "", iam.Session{}, iam.NewError(429, "auth_rate_limit", "登录尝试过于频繁，请稍后再试")
	}

	user, roles, err := s.repo.GetUserByIdentifier(ctx, identifier)
	if err != nil {
		var iamErr *iam.Error
		if errors.As(err, &iamErr) && iamErr.Code == "not_found" {
			if s.dummyHash != "" {
				_, _ = s.hasher.Verify(input.Password, s.dummyHash)
			}
			return SessionPayload{}, "", iam.Session{}, iam.NewError(401, "authentication_failed", "账号或密码错误")
		}
		return SessionPayload{}, "", iam.Session{}, err
	}
	if user == nil || user.PasswordHash == "" {
		if s.dummyHash != "" {
			_, _ = s.hasher.Verify(input.Password, s.dummyHash)
		}
		return SessionPayload{}, "", iam.Session{}, iam.NewError(401, "authentication_failed", "账号或密码错误")
	}

	matched, verifyErr := s.hasher.Verify(input.Password, user.PasswordHash)
	if verifyErr != nil || !matched {
		return SessionPayload{}, "", iam.Session{}, iam.NewError(401, "authentication_failed", "账号或密码错误")
	}

	if user.Status == iam.UserStatusDisabled || user.Status == iam.UserStatusLocked {
		return SessionPayload{}, "", iam.Session{}, iam.NewError(403, "user_disabled", "该账号已被禁用或锁定，请联系系统管理员")
	}

	rawToken, err := s.tokens.NewToken()
	if err != nil {
		return SessionPayload{}, "", iam.Session{}, iam.NewError(500, "auth_storage_error", "生成会话令牌失败")
	}
	csrfToken, err := s.tokens.NewToken()
	if err != nil {
		return SessionPayload{}, "", iam.Session{}, iam.NewError(500, "auth_storage_error", "生成校验令牌失败")
	}

	sess := iam.Session{
		ID:         newPrefixedID("ses"),
		UserID:     user.ID,
		TokenHash:  s.tokenHasher(rawToken),
		CSRFToken:  csrfToken,
		ExpiresAt:  now.Add(s.cfg.SessionTTL),
		CreatedAt:  now,
		LastSeenAt: now,
	}
	if err := s.repo.CreateSession(ctx, sess, true); err != nil {
		return SessionPayload{}, "", iam.Session{}, err
	}
	user.LastLoginAt = &now

	_ = s.repo.WriteAuditLog(ctx, newAuditEntry(nil, user.ID, &user.Email, "auth.login", "user", user.ID, map[string]any{}, meta, now))

	settings, err := s.effectiveAuthSettings(ctx)
	if err != nil {
		return SessionPayload{}, "", iam.Session{}, err
	}
	workspaces, err := s.repo.ListWorkspacesForUser(ctx, user.ID)
	if err != nil {
		return SessionPayload{}, "", iam.Session{}, err
	}

	access := computeAccess(*user, roles)
	summary := toUserSummary(*user)
	return SessionPayload{
		Authenticated:       true,
		User:                &summary,
		Permissions:         nonNilStrings(access.Permissions),
		DataScope:           access.MaxDataScope,
		IsSuperAdmin:        access.IsSuperAdmin,
		CSRFToken:           sess.CSRFToken,
		Workspaces:          nonNilWorkspaces(workspaces),
		RegistrationEnabled: settings.RegistrationEnabled,
		AllowedEmailDomains: nonNilStrings(settings.AllowedEmailDomains),
	}, rawToken, sess, nil
}

// Logout revokes the active session and records an audit event.
func (s *Service) Logout(ctx context.Context, actor *ResolvedSession, meta RequestMeta) error {
	if actor == nil {
		return iam.NewError(401, "authentication_required", "未登录或会话已失效")
	}
	now := s.clock.Now()
	if err := s.repo.RevokeSession(ctx, actor.Session.ID, now); err != nil {
		return err
	}
	_ = s.repo.WriteAuditLog(ctx, newAuditEntry(actor, actor.User.ID, &actor.User.Email, "auth.logout", "session", actor.Session.ID, map[string]any{}, meta, now))
	return nil
}

func deriveUsername(email, userID string) string {
	local, _, _ := strings.Cut(email, "@")
	var b strings.Builder
	for i := 0; i < len(local) && b.Len() < 32; i++ {
		c := local[i]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' || c == '-' {
			b.WriteByte(c)
		} else if c == '.' {
			b.WriteByte('_')
		}
	}
	prefix := b.String()
	if prefix == "" {
		prefix = "user"
	}
	suffix := userID
	if len(suffix) > 6 {
		suffix = suffix[len(suffix)-6:]
	}
	return prefix + "_" + suffix
}
