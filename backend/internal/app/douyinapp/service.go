package douyinapp

import (
	"context"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/douyin"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

const PermissionMCPManage = "agent:mcp:manage"

var defaultCapabilities = []string{
	"auth.qr_login",
	"video.list",
	"video.text",
	"user.favorites",
	"editor.jianying_publish_prep",
}

// Service orchestrates built-in douyin-open-cli installation, per-user QR OAuth,
// benchmark transcript extraction, and Editor Studio Douyin publish preparation.
type Service struct {
	runner    Runner
	installer Installer
	audit     AuditWriter
	idGen     IDGenerator
	now       func() time.Time
}

func NewService(runner Runner, installer Installer, idGen IDGenerator) *Service {
	return &Service{
		runner:    runner,
		installer: installer,
		idGen:     idGen,
		now:       func() time.Time { return time.Now().UTC() },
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
		return iam.NewError(403, "permission_denied", "缺少抖音 CLI 安装与系统集成管理权限")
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
		TargetType:  "douyin_cli",
		TargetID:    targetID,
		Metadata:    meta,
		CreatedAt:   s.now(),
	})
}

func (s *Service) GetAdminStatus(ctx context.Context, actor iam.SubjectContext) (douyin.StatusReport, error) {
	if err := requireAdminManage(actor); err != nil {
		return douyin.StatusReport{}, err
	}
	report := douyin.StatusReport{
		AuthIsolationMode: "per_user_auth_dir",
		Capabilities:      append([]string(nil), defaultCapabilities...),
	}
	if s.runner != nil {
		installed, binPath, ver, skillOK, skillPath, writeReady := s.runner.BinaryStatus(ctx)
		report.Installed = installed
		report.BinaryPath = binPath
		report.Version = ver
		report.SkillInstalled = skillOK
		report.SkillPath = skillPath
		report.WritePublishReady = writeReady
		if installed {
			userSeg := douyin.SanitizeUserSegment(actor.UserID)
			if authSt, err := s.runner.AuthStatus(ctx, userSeg); err == nil {
				report.LoggedIn = authSt.LoggedIn
				report.CredentialStatus = authSt.CredentialStatus
				report.OpenID = authSt.OpenID
				report.ExpiresAt = authSt.ExpiresAt
			}
		}
	}
	if s.installer != nil {
		if latest, err := s.installer.CheckLatestVersion(ctx); err == nil && latest != "" {
			report.LatestVersion = latest
			if report.Installed && report.Version != "" && report.Version != latest {
				report.UpdateAvailable = true
			}
		}
	}
	if !report.Installed {
		report.Message = "尚未在服务端检测到 douyin-open-cli 二进制文件，可点击「一键官方安装」自动校验 SHA-256 并部署。"
	}
	return report, nil
}

func (s *Service) InstallCLI(ctx context.Context, actor iam.SubjectContext) (douyin.StatusReport, error) {
	if err := requireAdminManage(actor); err != nil {
		return douyin.StatusReport{}, err
	}
	if s.installer == nil {
		return douyin.StatusReport{}, douyin.NewError(503, "installer_unavailable", "抖音 CLI 安装器未启用")
	}
	ver, binPath, skillPath, err := s.installer.InstallOrUpdate(ctx)
	if err != nil {
		return douyin.StatusReport{}, err
	}
	s.recordAudit(ctx, actor, "agent.douyin_cli.install", ver, map[string]any{
		"version":    ver,
		"bin_path":   binPath,
		"skill_path": skillPath,
	})
	report := douyin.StatusReport{
		Installed:         true,
		BinaryPath:        binPath,
		Version:           ver,
		LatestVersion:     ver,
		SkillInstalled:    skillPath != "",
		SkillPath:         skillPath,
		AuthIsolationMode: "per_user_auth_dir",
		Capabilities:      append([]string(nil), defaultCapabilities...),
		Message:           "已通过官方发行包 SHA-256 校验并完成内置部署",
	}
	if s.runner != nil {
		_, _, _, _, _, writeReady := s.runner.BinaryStatus(ctx)
		report.WritePublishReady = writeReady
	}
	return report, nil
}

func (s *Service) GetUserStatus(ctx context.Context, actor iam.SubjectContext) (douyin.StatusReport, error) {
	if err := requireAuthenticated(actor); err != nil {
		return douyin.StatusReport{}, err
	}
	if s.runner == nil {
		return douyin.StatusReport{
			Installed:         false,
			AuthIsolationMode: "per_user_auth_dir",
			Capabilities:      append([]string(nil), defaultCapabilities...),
			Message:           "抖音 CLI 运行时尚未初始化",
		}, nil
	}
	installed, _, ver, skillOK, _, writeReady := s.runner.BinaryStatus(ctx)
	if !installed {
		return douyin.StatusReport{
			Installed:         false,
			AuthIsolationMode: "per_user_auth_dir",
			Capabilities:      append([]string(nil), defaultCapabilities...),
			Message:           "管理员尚未安装内置 douyin-open-cli 工具，请联系超级管理员在「Agent · Skills · MCP -> 抖音 CLI 集成」中一键安装。",
		}, nil
	}
	st, err := s.runner.AuthStatus(ctx, douyin.SanitizeUserSegment(actor.UserID))
	if err != nil {
		return douyin.StatusReport{
			Installed:         true,
			Version:           ver,
			SkillInstalled:    skillOK,
			AuthIsolationMode: "per_user_auth_dir",
			WritePublishReady: writeReady,
			Capabilities:      append([]string(nil), defaultCapabilities...),
			CredentialStatus:  "unknown",
			Message:           err.Error(),
		}, nil
	}
	st.Installed = true
	st.Version = ver
	st.SkillInstalled = skillOK
	st.AuthIsolationMode = "per_user_auth_dir"
	st.WritePublishReady = writeReady
	st.Capabilities = append([]string(nil), defaultCapabilities...)
	return st, nil
}

func (s *Service) BeginAuth(ctx context.Context, actor iam.SubjectContext, force bool) (douyin.AuthBeginResult, error) {
	if err := requireAuthenticated(actor); err != nil {
		return douyin.AuthBeginResult{}, err
	}
	if s.runner == nil {
		return douyin.AuthBeginResult{}, douyin.NewError(503, "provider_not_ready", "抖音 CLI 运行时尚未初始化")
	}
	installed, _, _, _, _, _ := s.runner.BinaryStatus(ctx)
	if !installed {
		return douyin.AuthBeginResult{}, douyin.NewError(503, "douyin_cli_not_installed", "服务端尚未安装 douyin-open-cli，请先由管理员在管理后台安装")
	}
	return s.runner.BeginAuth(ctx, douyin.SanitizeUserSegment(actor.UserID), force)
}

func (s *Service) CompleteAuth(ctx context.Context, actor iam.SubjectContext) (douyin.AuthCompleteResult, error) {
	if err := requireAuthenticated(actor); err != nil {
		return douyin.AuthCompleteResult{}, err
	}
	if s.runner == nil {
		return douyin.AuthCompleteResult{}, douyin.NewError(503, "provider_not_ready", "抖音 CLI 运行时尚未初始化")
	}
	return s.runner.CompleteAuth(ctx, douyin.SanitizeUserSegment(actor.UserID))
}

func (s *Service) Logout(ctx context.Context, actor iam.SubjectContext) error {
	if err := requireAuthenticated(actor); err != nil {
		return err
	}
	if s.runner == nil {
		return douyin.NewError(503, "provider_not_ready", "抖音 CLI 运行时尚未初始化")
	}
	return s.runner.Logout(ctx, douyin.SanitizeUserSegment(actor.UserID))
}

func (s *Service) ListVideos(ctx context.Context, actor iam.SubjectContext, count int, cursor int64) (douyin.VideoListResult, error) {
	if err := requireAuthenticated(actor); err != nil {
		return douyin.VideoListResult{}, err
	}
	if s.runner == nil {
		return douyin.VideoListResult{}, douyin.NewError(503, "provider_not_ready", "抖音 CLI 运行时尚未初始化")
	}
	return s.runner.ListVideos(ctx, douyin.SanitizeUserSegment(actor.UserID), douyin.NormalizeCount(count), cursor)
}

func (s *Service) ListFavorites(ctx context.Context, actor iam.SubjectContext, count int, cursor int64) (douyin.VideoListResult, error) {
	if err := requireAuthenticated(actor); err != nil {
		return douyin.VideoListResult{}, err
	}
	if s.runner == nil {
		return douyin.VideoListResult{}, douyin.NewError(503, "provider_not_ready", "抖音 CLI 运行时尚未初始化")
	}
	return s.runner.ListFavorites(ctx, douyin.SanitizeUserSegment(actor.UserID), douyin.NormalizeCount(count), cursor)
}

func (s *Service) ExtractVideoText(ctx context.Context, actor iam.SubjectContext, itemID string) (douyin.VideoTextResult, error) {
	if err := requireAuthenticated(actor); err != nil {
		return douyin.VideoTextResult{}, err
	}
	if s.runner == nil {
		return douyin.VideoTextResult{}, douyin.NewError(503, "provider_not_ready", "抖音 CLI 运行时尚未初始化")
	}
	cleanID, err := douyin.ValidateItemID(itemID)
	if err != nil {
		return douyin.VideoTextResult{}, err
	}
	return s.runner.ExtractVideoText(ctx, douyin.SanitizeUserSegment(actor.UserID), cleanID)
}

func (s *Service) PreparePublish(ctx context.Context, actor iam.SubjectContext, in douyin.PublishPrepInput) (douyin.PublishPrepPlan, error) {
	if err := requireAuthenticated(actor); err != nil {
		return douyin.PublishPrepPlan{}, err
	}
	var installed, writeReady bool
	if s.runner != nil {
		installed, _, _, _, _, writeReady = s.runner.BinaryStatus(ctx)
	}
	return douyin.BuildPublishPrepPlan(in, installed, writeReady)
}
