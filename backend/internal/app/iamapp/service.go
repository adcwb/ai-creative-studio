package iamapp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"sync"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

type wallClock struct{}

func (wallClock) Now() time.Time { return time.Now().UTC() }

// Service orchestrates IAM, authentication, org tree, groups, RBAC, and avatar admin guard use cases.
type Service struct {
	repo        Repository
	hasher      PasswordHasher
	tokens      TokenGenerator
	tokenHasher TokenHasher
	clock       Clock
	cfgMu       sync.RWMutex
	cfg         Config
	limiter     *rateLimiter
	dummyHash   string
}

// NewService creates a new IAM application Service.
func NewService(repo Repository, hasher PasswordHasher, tokens TokenGenerator, tokenHasher TokenHasher, cfg Config, clockOpt ...Clock) *Service {
	if cfg.SessionTTL <= 0 {
		cfg.SessionTTL = 12 * time.Hour
	}
	if tokenHasher == nil {
		tokenHasher = func(raw string) string {
			sum := sha256.Sum256([]byte(raw))
			return hex.EncodeToString(sum[:])
		}
	}
	var clk Clock = wallClock{}
	if len(clockOpt) > 0 && clockOpt[0] != nil {
		clk = clockOpt[0]
	}
	var dummy string
	if hasher != nil {
		if h, err := hasher.Hash("dummy-timing-guard-password-0000"); err == nil {
			dummy = h
		}
	}
	return &Service{
		repo:        repo,
		hasher:      hasher,
		tokens:      tokens,
		tokenHasher: tokenHasher,
		clock:       clk,
		cfg:         cfg,
		limiter:     newRateLimiter(cfg.RateLimitWindow, cfg.RateLimitMaxAttempts),
		dummyHash:   dummy,
	}
}

func (s *Service) effectiveAuthSettings(ctx context.Context) (iam.AuthSettings, error) {
	settings, err := s.repo.GetAuthSettings(ctx)
	if err != nil {
		return iam.AuthSettings{}, err
	}
	s.cfgMu.RLock()
	regOverride := s.cfg.RegistrationEnabledOverride
	domainsOverride := append([]string(nil), s.cfg.AllowedEmailDomainsOverride...)
	s.cfgMu.RUnlock()

	if regOverride != nil {
		settings.RegistrationEnabled = *regOverride
	}
	if len(domainsOverride) > 0 {
		out := make([]string, 0, len(domainsOverride))
		for _, d := range domainsOverride {
			trimmed := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(d), "@"))
			if trimmed != "" {
				out = append(out, trimmed)
			}
		}
		settings.AllowedEmailDomains = out
	}
	if settings.AllowedEmailDomains == nil {
		settings.AllowedEmailDomains = []string{}
	}
	return settings, nil
}

// UpdateRuntimeAuthConfig updates live registration toggle and allowed domains in memory.
func (s *Service) UpdateRuntimeAuthConfig(registrationEnabled *bool, allowedDomains []string) {
	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	s.cfg.RegistrationEnabledOverride = registrationEnabled
	if allowedDomains != nil {
		s.cfg.AllowedEmailDomainsOverride = append([]string(nil), allowedDomains...)
	} else {
		s.cfg.AllowedEmailDomainsOverride = nil
	}
}

// RecordSystemAudit writes an audit log entry for super-admin system configuration updates.
func (s *Service) RecordSystemAudit(ctx context.Context, actor *ResolvedSession, action, targetType, targetID string, meta map[string]any, metaReq RequestMeta) {
	if s.repo == nil {
		return
	}
	_ = s.repo.WriteAuditLog(ctx, newAuditEntry(actor, "", nil, action, targetType, targetID, meta, metaReq, s.clock.Now()))
}

func toUserSummary(u iam.User) UserSummary {
	roleCodes := u.RoleCodes
	if roleCodes == nil {
		roleCodes = []string{}
	}
	groupIDs := u.GroupIDs
	if groupIDs == nil {
		groupIDs = []string{}
	}
	return UserSummary{
		ID:              u.ID,
		EmployeeNo:      u.EmployeeNo,
		Username:        u.Username,
		DisplayName:     u.DisplayName,
		Email:           u.Email,
		AvatarURL:       u.AvatarURL,
		PrimaryDeptID:   u.PrimaryDeptID,
		PrimaryDeptName: u.PrimaryDeptName,
		Status:          u.Status,
		AuthProvider:    u.AuthProvider,
		RoleCodes:       roleCodes,
		GroupIDs:        groupIDs,
		LastLoginAt:     u.LastLoginAt,
		CreatedAt:       u.CreatedAt,
	}
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func nonNilWorkspaces(w []iam.Workspace) []iam.Workspace {
	if w == nil {
		return []iam.Workspace{}
	}
	return w
}

func nonNilGrants(g []iam.RoleResourceGrant) []iam.RoleResourceGrant {
	if g == nil {
		return []iam.RoleResourceGrant{}
	}
	return g
}

func newPrefixedID(prefix string) string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return prefix + "_" + hex.EncodeToString(b[:])
}

func computeAccess(u iam.User, roles []iam.Role) iam.EffectiveAccess {
	access := iam.ComputeEffectiveAccess(roles)
	if u.IsSuperAdmin {
		access.IsSuperAdmin = true
		if access.MaxDataScope < iam.ScopeAllPublic {
			access.MaxDataScope = iam.ScopeAllPublic
		}
		if access.PermissionSet == nil {
			access.PermissionSet = map[string]bool{}
		}
		for _, p := range iam.PermissionCatalog() {
			access.PermissionSet[p.Code] = true
		}
		all := make([]string, 0, len(access.PermissionSet))
		for p := range access.PermissionSet {
			all = append(all, p)
		}
		// Keep deterministic sorted list via ComputeEffectiveAccess-like order.
		access.Permissions = sortStrings(all)
	}
	return access
}

func sortStrings(in []string) []string {
	out := make([]string, len(in))
	copy(out, in)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

func requireAuthenticated(actor *ResolvedSession) error {
	if actor == nil {
		return iam.NewError(401, "authentication_required", "请先登录后再执行此操作")
	}
	if actor.User.Status == iam.UserStatusDisabled || actor.User.Status == iam.UserStatusLocked {
		return iam.NewError(403, "user_disabled", "账号已被禁用或锁定")
	}
	return nil
}

func requireAdminPermission(actor *ResolvedSession, perm string) error {
	if err := requireAuthenticated(actor); err != nil {
		return err
	}
	if actor.Access.IsSuperAdmin {
		return nil
	}
	if iam.HasPermission(actor.Access, perm) {
		return nil
	}
	return iam.NewError(403, "permission_denied", "当前角色无权执行该企业管理操作")
}

func requireAdminConsoleRead(actor *ResolvedSession, specificPerm string) error {
	if err := requireAuthenticated(actor); err != nil {
		return err
	}
	if actor.Access.IsSuperAdmin ||
		iam.HasPermission(actor.Access, "menu:admin:console") ||
		iam.HasPermission(actor.Access, specificPerm) {
		return nil
	}
	return iam.NewError(403, "permission_denied", "当前角色无权访问企业管理台")
}

func newAuditEntry(actor *ResolvedSession, actorUserID string, actorEmail *string, action, targetType, targetID string, metadata map[string]any, meta RequestMeta, now time.Time) iam.AuditLogEntry {
	if metadata == nil {
		metadata = map[string]any{}
	}
	if actor != nil {
		actorUserID = actor.User.ID
		email := actor.User.Email
		actorEmail = &email
	}
	var ipPtr *string
	if meta.IPAddress != "" {
		ip := meta.IPAddress
		ipPtr = &ip
	}
	return iam.AuditLogEntry{
		ID:          newPrefixedID("aud"),
		ActorUserID: actorUserID,
		ActorEmail:  actorEmail,
		Action:      action,
		TargetType:  targetType,
		TargetID:    targetID,
		Metadata:    metadata,
		RequestID:   meta.RequestID,
		IPAddress:   ipPtr,
		CreatedAt:   now,
	}
}
