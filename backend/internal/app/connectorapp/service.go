package connectorapp

import (
	"context"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/connector"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

const PermissionMCPManage = "agent:mcp:manage"

// Service coordinates platform-wide connector lifecycle governance, per-user isolated auth,
// and unified resource ingestion across external CLIs.
type Service struct {
	registry Registry
	store    StateStore
	audit    AuditWriter
	idGen    IDGenerator
	now      func() time.Time
}

func NewService(registry Registry, store StateStore, idGen IDGenerator) *Service {
	return &Service{
		registry: registry,
		store:    store,
		idGen:    idGen,
		now:      func() time.Time { return time.Now().UTC() },
	}
}

func (s *Service) SetAuditWriter(audit AuditWriter) {
	s.audit = audit
}

func requireAuthenticated(actor iam.SubjectContext) error {
	if strings.TrimSpace(actor.UserID) == "" {
		return iam.NewError(401, "authentication_required", "需要登录")
	}
	return nil
}

func requireAdminManage(actor iam.SubjectContext) error {
	if err := requireAuthenticated(actor); err != nil {
		return err
	}
	if !actor.Access.IsSuperAdmin && !iam.HasPermission(actor.Access, PermissionMCPManage) {
		return iam.NewError(403, "permission_denied", "缺少连接器与外部 CLI 运维权限")
	}
	return nil
}

func (s *Service) recordAudit(ctx context.Context, actor iam.SubjectContext, action, targetID string, meta map[string]any) {
	if s.audit == nil || s.idGen == nil {
		return
	}
	tok, err := s.idGen.NewToken()
	if err != nil {
		return
	}
	if len(tok) > 16 {
		tok = tok[:16]
	}
	_ = s.audit.WriteAuditLog(ctx, iam.AuditLogEntry{
		ID:          "aud_" + tok,
		ActorUserID: actor.UserID,
		Action:      action,
		TargetType:  "connector",
		TargetID:    targetID,
		Metadata:    meta,
		CreatedAt:   s.now(),
	})
}

func (s *Service) resolveDriver(code string) (Driver, connector.ConfigState, error) {
	clean, err := connector.SanitizeCode(code)
	if err != nil {
		return nil, connector.ConfigState{}, err
	}
	if s.registry == nil {
		return nil, connector.ConfigState{}, connector.NewError(503, "provider_not_ready", "连接器注册表尚未初始化")
	}
	drv, ok := s.registry.Get(clean)
	if !ok || drv == nil {
		return nil, connector.ConfigState{}, connector.NewError(404, "connector_not_found", "未找到指定连接器: "+clean)
	}
	cfg := connector.ConfigState{Code: clean, Enabled: true}
	if s.store != nil {
		if saved, exists := s.store.Get(clean); exists {
			cfg = saved
			cfg.Code = clean
		}
	}
	return drv, cfg, nil
}

func (s *Service) resolveEnabledDriver(code string) (Driver, connector.ConfigState, error) {
	drv, cfg, err := s.resolveDriver(code)
	if err != nil {
		return nil, connector.ConfigState{}, err
	}
	if !cfg.Enabled {
		return nil, connector.ConfigState{}, connector.NewError(403, "connector_disabled", "该连接器已被管理员停用")
	}
	return drv, cfg, nil
}

func (s *Service) ListAdminConnectors(ctx context.Context, actor iam.SubjectContext) ([]connector.StatusReport, error) {
	if err := requireAdminManage(actor); err != nil {
		return nil, err
	}
	if s.registry == nil {
		return []connector.StatusReport{}, nil
	}
	userSeg := connector.SanitizeUserSegment(actor.UserID)
	drivers := s.registry.List()
	out := make([]connector.StatusReport, 0, len(drivers))
	for _, drv := range drivers {
		meta := drv.Meta()
		cfg := connector.ConfigState{Code: meta.Code, Enabled: true}
		if s.store != nil {
			if saved, ok := s.store.Get(meta.Code); ok {
				cfg = saved
				cfg.Code = meta.Code
			}
		}
		st, err := drv.Status(ctx, userSeg, cfg)
		if err != nil {
			st = connector.StatusReport{
				Meta:           meta,
				Enabled:        cfg.Enabled,
				BinaryOverride: cfg.BinaryOverride,
				Message:        err.Error(),
			}
		}
		out = append(out, st)
	}
	return out, nil
}

func (s *Service) InstallConnector(ctx context.Context, actor iam.SubjectContext, code string) (connector.StatusReport, error) {
	if err := requireAdminManage(actor); err != nil {
		return connector.StatusReport{}, err
	}
	drv, cfg, err := s.resolveDriver(code)
	if err != nil {
		return connector.StatusReport{}, err
	}
	report, err := drv.InstallOrUpgrade(ctx, cfg)
	if err != nil {
		return connector.StatusReport{}, err
	}
	s.recordAudit(ctx, actor, "agent.connector.install", cfg.Code, map[string]any{
		"version":     report.Version,
		"binary_path": report.BinaryPath,
	})
	return report, nil
}

func (s *Service) UpdateConnectorConfig(ctx context.Context, actor iam.SubjectContext, code string, in connector.UpdateConfigInput) (connector.StatusReport, error) {
	if err := requireAdminManage(actor); err != nil {
		return connector.StatusReport{}, err
	}
	drv, cfg, err := s.resolveDriver(code)
	if err != nil {
		return connector.StatusReport{}, err
	}
	if in.Enabled != nil {
		cfg.Enabled = *in.Enabled
	}
	if in.BinaryOverride != nil {
		ov := strings.TrimSpace(*in.BinaryOverride)
		if strings.ContainsAny(ov, "\r\n;|&$`") {
			return connector.StatusReport{}, connector.NewFieldError(400, "invalid_input", "CLI 路径覆盖不允许包含特殊控制字符", "binary_override")
		}
		cfg.BinaryOverride = ov
	}
	if in.Notes != nil {
		cfg.Notes = strings.TrimSpace(*in.Notes)
	}
	if in.OAuthAppID != nil {
		appID := strings.TrimSpace(*in.OAuthAppID)
		if strings.ContainsAny(appID, "\r\n;|&$`") {
			return connector.StatusReport{}, connector.NewFieldError(400, "invalid_input", "OAuth App ID 不允许包含控制字符", "oauth_app_id")
		}
		cfg.OAuthAppID = appID
	}
	if in.OAuthAppSecret != nil {
		sec := strings.TrimSpace(*in.OAuthAppSecret)
		if sec == "__CLEAR__" {
			cfg.OAuthAppSecret = ""
		} else if sec != "" {
			if strings.ContainsAny(sec, "\r\n") {
				return connector.StatusReport{}, connector.NewFieldError(400, "invalid_input", "OAuth App Secret 不允许包含换行符", "oauth_app_secret")
			}
			cfg.OAuthAppSecret = sec
		}
	}
	if in.OAuthRedirectURI != nil {
		redir := strings.TrimSpace(*in.OAuthRedirectURI)
		if strings.ContainsAny(redir, "\r\n;|&$`") {
			return connector.StatusReport{}, connector.NewFieldError(400, "invalid_input", "OAuth 回调地址不允许包含特殊控制字符", "oauth_redirect_uri")
		}
		cfg.OAuthRedirectURI = redir
	}
	cfg.UpdatedAt = s.now()
	if s.store != nil {
		if err := s.store.Upsert(cfg); err != nil {
			return connector.StatusReport{}, connector.NewError(500, "storage_error", "保存连接器配置失败")
		}
	}
	s.recordAudit(ctx, actor, "agent.connector.update", cfg.Code, map[string]any{
		"enabled":          cfg.Enabled,
		"binary_override":  cfg.BinaryOverride,
		"oauth_configured": cfg.OAuthAppID != "" && cfg.OAuthAppSecret != "",
	})
	return drv.Status(ctx, connector.SanitizeUserSegment(actor.UserID), cfg)
}

func (s *Service) ListUserConnectors(ctx context.Context, actor iam.SubjectContext) ([]connector.StatusReport, error) {
	if err := requireAuthenticated(actor); err != nil {
		return nil, err
	}
	if s.registry == nil {
		return []connector.StatusReport{}, nil
	}
	userSeg := connector.SanitizeUserSegment(actor.UserID)
	drivers := s.registry.List()
	out := make([]connector.StatusReport, 0, len(drivers))
	for _, drv := range drivers {
		meta := drv.Meta()
		cfg := connector.ConfigState{Code: meta.Code, Enabled: true}
		if s.store != nil {
			if saved, ok := s.store.Get(meta.Code); ok {
				cfg = saved
				cfg.Code = meta.Code
			}
		}
		if !cfg.Enabled {
			continue
		}
		st, err := drv.Status(ctx, userSeg, cfg)
		if err != nil {
			st = connector.StatusReport{
				Meta:    meta,
				Enabled: true,
				Message: err.Error(),
			}
		}
		st.OAuthAppID = ""
		st.OAuthRedirectURI = ""
		out = append(out, st)
	}
	return out, nil
}

func (s *Service) BeginAuth(ctx context.Context, actor iam.SubjectContext, code string, in connector.AuthBeginInput) (connector.AuthBeginResult, error) {
	if err := requireAuthenticated(actor); err != nil {
		return connector.AuthBeginResult{}, err
	}
	drv, cfg, err := s.resolveEnabledDriver(code)
	if err != nil {
		return connector.AuthBeginResult{}, err
	}
	return drv.BeginAuth(ctx, connector.SanitizeUserSegment(actor.UserID), cfg, in)
}

func (s *Service) CompleteAuth(ctx context.Context, actor iam.SubjectContext, code string) (connector.AuthCompleteResult, error) {
	if err := requireAuthenticated(actor); err != nil {
		return connector.AuthCompleteResult{}, err
	}
	drv, cfg, err := s.resolveEnabledDriver(code)
	if err != nil {
		return connector.AuthCompleteResult{}, err
	}
	return drv.CompleteAuth(ctx, connector.SanitizeUserSegment(actor.UserID), cfg)
}

func (s *Service) Logout(ctx context.Context, actor iam.SubjectContext, code string) error {
	if err := requireAuthenticated(actor); err != nil {
		return err
	}
	drv, cfg, err := s.resolveEnabledDriver(code)
	if err != nil {
		return err
	}
	return drv.Logout(ctx, connector.SanitizeUserSegment(actor.UserID), cfg)
}

func (s *Service) ListResources(ctx context.Context, actor iam.SubjectContext, code string, q connector.ResourceQuery) (connector.ResourceListResult, error) {
	if err := requireAuthenticated(actor); err != nil {
		return connector.ResourceListResult{}, err
	}
	drv, cfg, err := s.resolveEnabledDriver(code)
	if err != nil {
		return connector.ResourceListResult{}, err
	}
	q.Count = connector.NormalizeCount(q.Count)
	return drv.ListResources(ctx, connector.SanitizeUserSegment(actor.UserID), cfg, q)
}

func (s *Service) ReadResource(ctx context.Context, actor iam.SubjectContext, code, id, kind string) (connector.ResourceContent, error) {
	if err := requireAuthenticated(actor); err != nil {
		return connector.ResourceContent{}, err
	}
	drv, cfg, err := s.resolveEnabledDriver(code)
	if err != nil {
		return connector.ResourceContent{}, err
	}
	trimmed := strings.TrimSpace(id)
	if trimmed == "" || len(trimmed) > 256 {
		return connector.ResourceContent{}, connector.NewFieldError(400, "invalid_input", "请提供有效的资源 ID", "id")
	}
	return drv.ReadResource(ctx, connector.SanitizeUserSegment(actor.UserID), cfg, trimmed, strings.TrimSpace(kind))
}

func (s *Service) PreparePublish(ctx context.Context, actor iam.SubjectContext, code string, in connector.PublishPrepInput) (connector.PublishPrepPlan, error) {
	if err := requireAuthenticated(actor); err != nil {
		return connector.PublishPrepPlan{}, err
	}
	drv, cfg, err := s.resolveEnabledDriver(code)
	if err != nil {
		return connector.PublishPrepPlan{}, err
	}
	return drv.PreparePublish(ctx, cfg, in)
}

func (s *Service) HandleOAuthCallback(ctx context.Context, code, authCode, state string) (connector.OAuthCallbackResult, error) {
	drv, cfg, err := s.resolveEnabledDriver(code)
	if err != nil {
		return connector.OAuthCallbackResult{}, err
	}
	cbDrv, ok := drv.(OAuthCallbackDriver)
	if !ok {
		return connector.OAuthCallbackResult{}, connector.NewError(400, "connector_unsupported_action", "该连接器不支持 OAuth 回调授权")
	}
	return cbDrv.HandleOAuthCallback(ctx, cfg, strings.TrimSpace(authCode), strings.TrimSpace(state))
}
