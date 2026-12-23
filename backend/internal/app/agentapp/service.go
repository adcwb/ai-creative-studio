package agentapp

import (
	"context"
	"encoding/json"
	"log/slog"
	"maps"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/agentic"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

const (
	PermissionSkillPublish = "agent:skill:publish"
	PermissionSkillExecute = "agent:skill:execute"
	PermissionMCPManage    = "agent:mcp:manage"
)

// Service implements T-202 enterprise SKILL.md lifecycle, MCP gateway security, and Eino Copilot runs.
type Service struct {
	store      Store
	cipher     SecretCipher
	mcpProber  MCPProber
	runtime    CopilotRuntime
	idGen      IDGenerator
	audit      AuditWriter
	studioOps  StudioOpsStore
	wfDispatch WorkflowTaskDispatcher
	now        func() time.Time
}

func NewService(store Store, cipher SecretCipher, mcpProber MCPProber, runtime CopilotRuntime, idGen IDGenerator) *Service {
	return &Service{
		store:     store,
		cipher:    cipher,
		mcpProber: mcpProber,
		runtime:   runtime,
		idGen:     idGen,
		now:       func() time.Time { return time.Now().UTC() },
	}
}

// SetAuditWriter attaches an optional audit log sink for governance operations.
func (s *Service) SetAuditWriter(audit AuditWriter) {
	s.audit = audit
}

func (s *Service) recordAudit(ctx context.Context, actor iam.SubjectContext, action, targetType, targetID string, meta map[string]any) {
	if s.audit == nil {
		return
	}
	id, err := s.newID("aud_")
	if err != nil {
		return
	}
	_ = s.audit.WriteAuditLog(ctx, iam.AuditLogEntry{
		ID:          id,
		ActorUserID: actor.UserID,
		Action:      action,
		TargetType:  targetType,
		TargetID:    targetID,
		Metadata:    meta,
		CreatedAt:   s.now(),
	})
}

func (s *Service) newID(prefix string) (string, error) {
	if s.idGen == nil {
		return "", agentic.NewError(500, "internal_error", "ID 生成器未初始化")
	}
	tok, err := s.idGen.NewToken()
	if err != nil {
		return "", agentic.NewError(500, "internal_error", "生成唯一标识失败")
	}
	if len(tok) > 16 {
		tok = tok[:16]
	}
	return prefix + tok, nil
}

func requireSkillPublish(actor iam.SubjectContext) error {
	if actor.UserID == "" {
		return iam.NewError(401, "authentication_required", "需要登录")
	}
	if !iam.HasPermission(actor.Access, PermissionSkillPublish) {
		return iam.NewError(403, "permission_denied", "缺少 Skill 发布管理权限")
	}
	return nil
}

func requireMCPManage(actor iam.SubjectContext) error {
	if actor.UserID == "" {
		return iam.NewError(401, "authentication_required", "需要登录")
	}
	if !iam.HasPermission(actor.Access, PermissionMCPManage) {
		return iam.NewError(403, "permission_denied", "缺少 MCP 网关管理权限")
	}
	return nil
}

func requireCopilotExecute(actor iam.SubjectContext) error {
	if actor.UserID == "" {
		return iam.NewError(401, "authentication_required", "需要登录")
	}
	if !iam.HasPermission(actor.Access, PermissionSkillExecute) && !iam.HasPermission(actor.Access, PermissionSkillPublish) {
		return iam.NewError(403, "permission_denied", "当前角色未授权使用 AI 导演或 Skills")
	}
	return nil
}

// --- Skills ---

func (s *Service) ListSkills(ctx context.Context, actor iam.SubjectContext, adminView bool) ([]agentic.Skill, error) {
	if adminView {
		if err := requireSkillPublish(actor); err != nil {
			return nil, err
		}
	} else {
		if err := requireCopilotExecute(actor); err != nil {
			return nil, err
		}
	}
	all, err := s.store.ListSkills(ctx)
	if err != nil {
		return nil, err
	}
	if adminView || actor.Access.IsSuperAdmin {
		return all, nil
	}
	out := make([]agentic.Skill, 0, len(all))
	for _, sk := range all {
		if sk.Status != "active" || sk.ActiveVersion == nil {
			continue
		}
		if !isSkillVisible(actor, sk) {
			continue
		}
		out = append(out, sk)
	}
	return out, nil
}

func isSkillVisible(actor iam.SubjectContext, sk agentic.Skill) bool {
	if sk.StudioDomain == "avatar" && !iam.CanAccessAvatar(actor.Access) {
		return false
	}
	// Enforce explicit skill grants if configured
	hasSkillGrants := false
	for _, g := range actor.Access.ResourceGrants {
		if g.ResourceType == iam.ResourceSkill {
			hasSkillGrants = true
			break
		}
	}
	if hasSkillGrants && !iam.CanAccessResource(actor.Access, iam.ResourceSkill, sk.Slug) {
		return false
	}
	switch sk.VisibilityScope {
	case agentic.VisibilityDept:
		return actor.PrimaryDeptID != "" && slices.Contains(sk.AllowedDeptIDs, actor.PrimaryDeptID)
	case agentic.VisibilityGroup:
		for _, gid := range actor.GroupIDs {
			if slices.Contains(sk.AllowedGroupIDs, gid) {
				return true
			}
		}
		return false
	default:
		return true
	}
}

func (s *Service) CreateSkill(ctx context.Context, actor iam.SubjectContext, in CreateSkillInput) (*agentic.Skill, error) {
	if err := requireSkillPublish(actor); err != nil {
		return nil, err
	}
	slug, err := agentic.ValidateSlug(in.Slug)
	if err != nil {
		return nil, err
	}
	parsed, err := agentic.ParseSkillMarkdown(in.SkillMarkdown)
	if err != nil {
		return nil, err
	}
	semver := strings.TrimSpace(in.Semver)
	if semver == "" {
		semver = "1.0.0"
	}
	if _, err := agentic.ValidateSemver(semver); err != nil {
		return nil, err
	}

	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = parsed.Name
	}
	desc := strings.TrimSpace(in.Description)
	if desc == "" {
		desc = parsed.Description
	}
	cat := strings.TrimSpace(in.Category)
	if cat == "" {
		cat = parsed.Category
	}
	dom := strings.TrimSpace(in.StudioDomain)
	if dom == "" {
		dom = parsed.StudioDomain
	}
	vis := in.VisibilityScope
	if vis == "" {
		vis = agentic.VisibilityCompany
	}

	skillID, err := s.newID("skl_")
	if err != nil {
		return nil, err
	}
	verID, err := s.newID("skv_")
	if err != nil {
		return nil, err
	}
	now := s.now()
	inputSchema := in.InputSchema
	if inputSchema == nil {
		inputSchema = map[string]any{"type": "object", "properties": map[string]any{}}
	}
	tools := parsed.Tools
	if tools == nil {
		tools = []string{}
	}

	sk := agentic.Skill{
		ID:              skillID,
		Slug:            slug,
		Name:            name,
		Category:        cat,
		StudioDomain:    dom,
		Description:     desc,
		VisibilityScope: vis,
		AllowedDeptIDs:  nonNilSlice(in.AllowedDeptIDs),
		AllowedGroupIDs: nonNilSlice(in.AllowedGroupIDs),
		ActiveVersionID: &verID,
		Status:          "active",
		CreatedBy:       actor.UserID,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	ver := agentic.SkillVersion{
		ID:             verID,
		SkillID:        skillID,
		Semver:         semver,
		SkillMarkdown:  in.SkillMarkdown,
		InputSchema:    inputSchema,
		BoundToolNames: tools,
		ExampleIO:      in.ExampleIO,
		PublishedBy:    actor.UserID,
		CreatedAt:      now,
	}
	created, err := s.store.CreateSkillWithVersion(ctx, sk, ver)
	if err != nil {
		return nil, err
	}
	s.recordAudit(ctx, actor, "agent.skill.create", "agent_skill", created.ID, map[string]any{"slug": created.Slug, "semver": ver.Semver})
	return created, nil
}

func (s *Service) PublishSkillVersion(ctx context.Context, actor iam.SubjectContext, skillID string, in PublishSkillVersionInput) (*agentic.Skill, error) {
	if err := requireSkillPublish(actor); err != nil {
		return nil, err
	}
	if _, err := s.store.GetSkill(ctx, skillID); err != nil {
		return nil, err
	}
	semver, err := agentic.ValidateSemver(in.Semver)
	if err != nil {
		return nil, err
	}
	parsed, err := agentic.ParseSkillMarkdown(in.SkillMarkdown)
	if err != nil {
		return nil, err
	}
	verID, err := s.newID("skv_")
	if err != nil {
		return nil, err
	}
	tools := in.BoundToolNames
	if len(tools) == 0 {
		tools = parsed.Tools
	}
	if tools == nil {
		tools = []string{}
	}
	inputSchema := in.InputSchema
	if inputSchema == nil {
		inputSchema = map[string]any{"type": "object", "properties": map[string]any{}}
	}
	updated, err := s.store.PublishSkillVersion(ctx, agentic.SkillVersion{
		ID:             verID,
		SkillID:        skillID,
		Semver:         semver,
		SkillMarkdown:  in.SkillMarkdown,
		InputSchema:    inputSchema,
		BoundToolNames: tools,
		ExampleIO:      in.ExampleIO,
		PublishedBy:    actor.UserID,
		CreatedAt:      s.now(),
	})
	if err != nil {
		return nil, err
	}
	s.recordAudit(ctx, actor, "agent.skill.publish", "agent_skill", skillID, map[string]any{"semver": semver})
	return updated, nil
}

func (s *Service) ListSkillVersions(ctx context.Context, actor iam.SubjectContext, skillID string) ([]agentic.SkillVersion, error) {
	if err := requireSkillPublish(actor); err != nil {
		return nil, err
	}
	return s.store.ListSkillVersions(ctx, skillID)
}

func (s *Service) DryRunSkill(ctx context.Context, actor iam.SubjectContext, skillID string, prompt string, inputs map[string]any) (*agentic.CopilotRun, error) {
	if err := requireSkillPublish(actor); err != nil {
		return nil, err
	}
	sk, err := s.store.GetSkill(ctx, skillID)
	if err != nil {
		return nil, err
	}
	return s.StartCopilotRun(ctx, actor, StartCopilotRunInput{
		WorkspaceID:  "admin_dry_run",
		StudioDomain: sk.StudioDomain,
		SkillSlug:    sk.Slug,
		Prompt:       prompt,
		Inputs:       inputs,
	}, nil)
}

// --- MCP Gateway ---

func (s *Service) ListMCPServers(ctx context.Context, actor iam.SubjectContext, adminView bool, roleCodes []string) ([]agentic.MCPServer, error) {
	if adminView {
		if err := requireMCPManage(actor); err != nil {
			return nil, err
		}
	} else {
		if err := requireCopilotExecute(actor); err != nil {
			return nil, err
		}
	}
	recs, err := s.store.ListMCPServers(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]agentic.MCPServer, 0, len(recs))
	for _, r := range recs {
		srv := r.MCPServer
		srv.HasAuthHeaders = r.EncryptedAuthHeaders != ""
		if !adminView {
			if srv.Status != "active" {
				continue
			}
			if !isMCPServerGranted(actor, srv.ServerCode) {
				continue
			}
			// Filter tools allowed for caller's role
			var visibleTools []agentic.MCPToolDescriptor
			for _, td := range srv.DiscoveredTools {
				if agentic.IsToolAllowed(srv, td.Name, roleCodes, actor.Access.IsSuperAdmin) {
					visibleTools = append(visibleTools, td)
				}
			}
			if !actor.Access.IsSuperAdmin && len(srv.AllowedRoles) > 0 && !hasRoleIntersection(roleCodes, srv.AllowedRoles) {
				continue
			}
			srv.DiscoveredTools = visibleTools
		}
		out = append(out, srv)
	}
	return out, nil
}

func (s *Service) CreateMCPServer(ctx context.Context, actor iam.SubjectContext, in CreateMCPServerInput) (*agentic.MCPServer, error) {
	if err := requireMCPManage(actor); err != nil {
		return nil, err
	}
	timeoutMS := in.TimeoutMS
	if timeoutMS == 0 {
		timeoutMS = 15000
	}
	if err := agentic.ValidateMCPServerInput(in.ServerCode, in.DisplayName, in.Transport, in.EndpointURL, in.StdioCommand, timeoutMS); err != nil {
		return nil, err
	}
	id, err := s.newID("mcp_")
	if err != nil {
		return nil, err
	}
	encHeaders := ""
	if len(in.AuthHeaders) > 0 {
		if s.cipher == nil {
			return nil, agentic.NewError(503, "envelope_error", "服务端 KEK 尚未配置，无法安全加密 MCP 认证头")
		}
		raw, _ := json.Marshal(in.AuthHeaders)
		encHeaders, err = s.cipher.Encrypt("agent_mcp_server:"+id, string(raw))
		if err != nil {
			return nil, agentic.NewError(500, "envelope_error", "加密 MCP 认证头失败")
		}
	}
	now := s.now()
	rec := MCPServerRecord{
		MCPServer: agentic.MCPServer{
			ID:              id,
			ServerCode:      strings.TrimSpace(in.ServerCode),
			DisplayName:     strings.TrimSpace(in.DisplayName),
			Transport:       in.Transport,
			EndpointURL:     strings.TrimSpace(in.EndpointURL),
			StdioCommand:    strings.TrimSpace(in.StdioCommand),
			StdioArgs:       nonNilSlice(in.StdioArgs),
			HasAuthHeaders:  encHeaders != "",
			TimeoutMS:       timeoutMS,
			ToolAllowlist:   nonNilSlice(in.ToolAllowlist),
			AllowedRoles:    nonNilSlice(in.AllowedRoles),
			DiscoveredTools: []agentic.MCPToolDescriptor{},
			Status:          "active",
			LastProbeState:  "unknown",
			CreatedAt:       now,
			UpdatedAt:       now,
		},
		EncryptedAuthHeaders: encHeaders,
	}
	created, err := s.store.CreateMCPServer(ctx, rec)
	if err != nil {
		return nil, err
	}
	s.recordAudit(ctx, actor, "agent.mcp.create", "agent_mcp_server", created.ID, map[string]any{"server_code": created.ServerCode, "transport": string(created.Transport)})
	out := created.MCPServer
	out.HasAuthHeaders = created.EncryptedAuthHeaders != ""
	return &out, nil
}

func (s *Service) UpdateMCPServer(ctx context.Context, actor iam.SubjectContext, id string, in UpdateMCPServerInput) (*agentic.MCPServer, error) {
	if err := requireMCPManage(actor); err != nil {
		return nil, err
	}
	existing, err := s.store.GetMCPServer(ctx, id)
	if err != nil {
		return nil, err
	}
	if in.DisplayName != nil {
		existing.DisplayName = strings.TrimSpace(*in.DisplayName)
	}
	if in.Transport != nil {
		existing.Transport = *in.Transport
	}
	if in.EndpointURL != nil {
		existing.EndpointURL = strings.TrimSpace(*in.EndpointURL)
	}
	if in.StdioCommand != nil {
		existing.StdioCommand = strings.TrimSpace(*in.StdioCommand)
	}
	if in.StdioArgs != nil {
		existing.StdioArgs = *in.StdioArgs
	}
	if in.TimeoutMS != nil {
		existing.TimeoutMS = *in.TimeoutMS
	}
	if in.ToolAllowlist != nil {
		existing.ToolAllowlist = *in.ToolAllowlist
	}
	if in.AllowedRoles != nil {
		existing.AllowedRoles = *in.AllowedRoles
	}
	if in.Status != nil {
		st := strings.TrimSpace(*in.Status)
		if st != "active" && st != "disabled" {
			return nil, agentic.NewFieldError(400, "invalid_input", "MCP 状态仅支持 active 或 disabled", "status")
		}
		existing.Status = st
	}
	if err := agentic.ValidateMCPServerInput(existing.ServerCode, existing.DisplayName, existing.Transport, existing.EndpointURL, existing.StdioCommand, existing.TimeoutMS); err != nil {
		return nil, err
	}
	if in.AuthHeaders != nil {
		if len(in.AuthHeaders) == 0 {
			existing.EncryptedAuthHeaders = ""
		} else {
			if s.cipher == nil {
				return nil, agentic.NewError(503, "envelope_error", "服务端 KEK 尚未配置")
			}
			raw, _ := json.Marshal(in.AuthHeaders)
			enc, err := s.cipher.Encrypt("agent_mcp_server:"+existing.ID, string(raw))
			if err != nil {
				return nil, agentic.NewError(500, "envelope_error", "加密 MCP 认证头失败")
			}
			existing.EncryptedAuthHeaders = enc
		}
	}
	existing.UpdatedAt = s.now()
	updated, err := s.store.UpdateMCPServer(ctx, *existing)
	if err != nil {
		return nil, err
	}
	s.recordAudit(ctx, actor, "agent.mcp.update", "agent_mcp_server", updated.ID, map[string]any{"server_code": updated.ServerCode, "status": updated.Status})
	out := updated.MCPServer
	out.HasAuthHeaders = updated.EncryptedAuthHeaders != ""
	return &out, nil
}

func (s *Service) DeleteMCPServer(ctx context.Context, actor iam.SubjectContext, id string) error {
	if err := requireMCPManage(actor); err != nil {
		return err
	}
	if err := s.store.DeleteMCPServer(ctx, id); err != nil {
		return err
	}
	s.recordAudit(ctx, actor, "agent.mcp.delete", "agent_mcp_server", id, nil)
	return nil
}

func (s *Service) ProbeMCPServer(ctx context.Context, actor iam.SubjectContext, id string) (*agentic.MCPServer, error) {
	if err := requireMCPManage(actor); err != nil {
		return nil, err
	}
	rec, err := s.store.GetMCPServer(ctx, id)
	if err != nil {
		return nil, err
	}
	if s.mcpProber == nil {
		return nil, agentic.NewError(503, "provider_unavailable", "MCP 网关探测器未启用")
	}
	headers, err := s.decryptHeaders(rec)
	if err != nil {
		return nil, err
	}
	tools, probeErr := s.mcpProber.ProbeAndDiscover(ctx, rec.MCPServer, headers)
	now := s.now()
	if probeErr != nil {
		_ = s.store.UpdateMCPProbe(ctx, rec.ID, now, "unreachable", nil)
		return nil, agentic.NewError(502, "provider_unavailable", "MCP 服务连接或工具发现失败")
	}
	_ = s.store.UpdateMCPProbe(ctx, rec.ID, now, "healthy", tools)
	rec.LastProbeAt = &now
	rec.LastProbeState = "healthy"
	rec.DiscoveredTools = tools
	rec.HasAuthHeaders = rec.EncryptedAuthHeaders != ""
	return &rec.MCPServer, nil
}

func (s *Service) decryptHeaders(rec *MCPServerRecord) (map[string]string, error) {
	if rec.EncryptedAuthHeaders == "" {
		return map[string]string{}, nil
	}
	if s.cipher == nil {
		return nil, agentic.NewError(503, "envelope_error", "服务端 KEK 尚未配置，无法解密 MCP 认证头")
	}
	raw, err := s.cipher.Decrypt("agent_mcp_server:"+rec.ID, rec.EncryptedAuthHeaders)
	if err != nil {
		return nil, agentic.NewError(500, "envelope_error", "解密 MCP 认证头失败")
	}
	out := map[string]string{}
	_ = json.Unmarshal([]byte(raw), &out)
	return out, nil
}

// --- Copilot Runs + Interrupt / Resume / Reject ---

func (s *Service) ListCopilotRuns(ctx context.Context, actor iam.SubjectContext, limit int) ([]agentic.CopilotRun, error) {
	if err := requireCopilotExecute(actor); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	return s.store.ListCopilotRuns(ctx, actor.UserID, limit)
}

func deriveThreadTitle(promptText string, chosenSkill *agentic.Skill) string {
	trimmed := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(promptText, "\r", " "), "\n", " "))
	trimmed = strings.Join(strings.Fields(trimmed), " ")
	if trimmed != "" {
		runes := []rune(trimmed)
		if len(runes) > 28 {
			return string(runes[:28]) + "…"
		}
		return trimmed
	}
	if chosenSkill != nil && strings.TrimSpace(chosenSkill.Name) != "" {
		return strings.TrimSpace(chosenSkill.Name)
	}
	return "新对话"
}

func (s *Service) ListCopilotThreads(ctx context.Context, actor iam.SubjectContext, workspaceID string, limit int) ([]agentic.CopilotThread, error) {
	if err := requireCopilotExecute(actor); err != nil {
		return nil, err
	}
	ts, ok := s.store.(ThreadStore)
	if !ok {
		return []agentic.CopilotThread{}, nil
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	items, err := ts.ListCopilotThreads(ctx, actor.UserID, strings.TrimSpace(workspaceID), limit)
	if err != nil {
		return nil, err
	}
	if items == nil {
		return []agentic.CopilotThread{}, nil
	}
	return items, nil
}

func (s *Service) GetCopilotThread(ctx context.Context, actor iam.SubjectContext, threadID string) (*agentic.CopilotThread, []agentic.CopilotRun, error) {
	if err := requireCopilotExecute(actor); err != nil {
		return nil, nil, err
	}
	ts, ok := s.store.(ThreadStore)
	if !ok {
		return nil, nil, agentic.NewError(503, "storage_unavailable", "会话历史存储尚未就绪")
	}
	thread, err := ts.GetCopilotThread(ctx, strings.TrimSpace(threadID))
	if err != nil {
		return nil, nil, err
	}
	if thread.UserID != actor.UserID && !actor.Access.IsSuperAdmin {
		return nil, nil, iam.NewError(403, "permission_denied", "无权查看该对话历史")
	}
	runs, err := ts.ListCopilotRunsByThread(ctx, thread.ID, 100)
	if err != nil {
		return nil, nil, err
	}
	if runs == nil {
		runs = []agentic.CopilotRun{}
	}
	return thread, runs, nil
}

func (s *Service) RenameCopilotThread(ctx context.Context, actor iam.SubjectContext, threadID, title string) (*agentic.CopilotThread, error) {
	if err := requireCopilotExecute(actor); err != nil {
		return nil, err
	}
	ts, ok := s.store.(ThreadStore)
	if !ok {
		return nil, agentic.NewError(503, "storage_unavailable", "会话历史存储尚未就绪")
	}
	cleanTitle := strings.TrimSpace(title)
	if cleanTitle == "" {
		return nil, agentic.NewFieldError(400, "invalid_input", "对话标题不能为空", "title")
	}
	if runes := []rune(cleanTitle); len(runes) > 80 {
		cleanTitle = string(runes[:80])
	}
	thread, err := ts.GetCopilotThread(ctx, strings.TrimSpace(threadID))
	if err != nil {
		return nil, err
	}
	if thread.UserID != actor.UserID && !actor.Access.IsSuperAdmin {
		return nil, iam.NewError(403, "permission_denied", "无权修改该对话历史")
	}
	return ts.UpdateCopilotThread(ctx, thread.ID, cleanTitle, thread.SkillSlug, s.now())
}

func (s *Service) DeleteCopilotThread(ctx context.Context, actor iam.SubjectContext, threadID string) error {
	if err := requireCopilotExecute(actor); err != nil {
		return err
	}
	ts, ok := s.store.(ThreadStore)
	if !ok {
		return agentic.NewError(503, "storage_unavailable", "会话历史存储尚未就绪")
	}
	thread, err := ts.GetCopilotThread(ctx, strings.TrimSpace(threadID))
	if err != nil {
		return err
	}
	if thread.UserID != actor.UserID && !actor.Access.IsSuperAdmin {
		return iam.NewError(403, "permission_denied", "无权删除该对话历史")
	}
	return ts.DeleteCopilotThread(ctx, thread.ID)
}

func sanitizeCopilotImages(raw []agentic.CopilotImageAttachment) ([]agentic.CopilotImageAttachment, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	if len(raw) > 4 {
		return nil, agentic.NewFieldError(400, "invalid_input", "单次对话最多附带 4 张图片", "images")
	}
	const maxDataURILen = 16 << 20
	out := make([]agentic.CopilotImageAttachment, 0, len(raw))
	for _, img := range raw {
		u := strings.TrimSpace(img.URL)
		if u == "" {
			continue
		}
		switch {
		case strings.HasPrefix(u, "/api/v1/media/"):
			key := strings.TrimPrefix(u, "/api/v1/media/")
			if key != path.Clean(key) || strings.ContainsAny(key, "\\?#") ||
				(!strings.HasPrefix(key, "assets/") && !strings.HasPrefix(key, "outputs/")) {
				return nil, agentic.NewFieldError(400, "invalid_input", "图片地址无效", "images")
			}
		case strings.HasPrefix(strings.ToLower(u), "data:image/"):
			if len(u) > maxDataURILen {
				return nil, agentic.NewFieldError(400, "invalid_input", "内联图片数据过大，请改用图片上传", "images")
			}
		case strings.HasPrefix(strings.ToLower(u), "https://") || strings.HasPrefix(strings.ToLower(u), "http://"):
		default:
			return nil, agentic.NewFieldError(400, "invalid_input", "仅支持上传图片文件或 HTTP(S) 图片链接", "images")
		}
		out = append(out, agentic.CopilotImageAttachment{
			URL:      u,
			Name:     strings.TrimSpace(img.Name),
			MimeType: strings.TrimSpace(img.MimeType),
		})
	}
	return out, nil
}

func (s *Service) StartCopilotRun(
	ctx context.Context,
	actor iam.SubjectContext,
	in StartCopilotRunInput,
	streamEmit func(agentic.CopilotEvent) error,
) (*agentic.CopilotRun, error) {
	if err := requireCopilotExecute(actor); err != nil {
		return nil, err
	}
	rawImages := in.Images
	if len(rawImages) == 0 {
		rawImages = agentic.ExtractCopilotImages(in.Inputs)
	}
	images, err := sanitizeCopilotImages(rawImages)
	if err != nil {
		return nil, err
	}
	promptText := strings.TrimSpace(in.Prompt)
	if promptText == "" && strings.TrimSpace(in.SkillSlug) == "" && len(images) == 0 {
		return nil, agentic.NewFieldError(400, "invalid_input", "请输入指令、上传图片或选择一个 @Skill", "prompt")
	}
	if promptText == "" && len(images) > 0 {
		promptText = "请分析这些图片并给出创作建议"
	}
	if strings.TrimSpace(in.StudioDomain) == "avatar" && !iam.CanAccessAvatar(actor.Access) {
		return nil, iam.NewError(403, "avatar_admin_required", "数字人演播厅 AI 导演操作仅限超级管理员")
	}

	var chosenSkill *agentic.Skill
	skillMarkdown := ""
	if slug := strings.TrimSpace(in.SkillSlug); slug != "" {
		sk, err := s.store.GetSkillBySlug(ctx, slug)
		if err != nil {
			return nil, err
		}
		if !actor.Access.IsSuperAdmin && !isSkillVisible(actor, *sk) {
			return nil, iam.NewError(403, "permission_denied", "当前角色未授权调用该 Skill")
		}
		chosenSkill = sk
		if sk.ActiveVersion != nil {
			skillMarkdown = sk.ActiveVersion.SkillMarkdown
		}
	}

	allowedMCPs, err := s.resolveAllowedMCPs(ctx, actor, in.RoleCodes)
	if err != nil {
		return nil, err
	}

	runID, err := s.newID("run_")
	if err != nil {
		return nil, err
	}
	now := s.now()
	wsID := strings.TrimSpace(in.WorkspaceID)
	if wsID == "" {
		wsID = "ws_default"
	}
	dom := strings.TrimSpace(in.StudioDomain)
	if dom == "" {
		dom = "home"
	}
	if len(in.HistoryRunIDs) > 8 {
		return nil, agentic.NewFieldError(400, "invalid_input", "最多续接八轮会话", "history_run_ids")
	}
	history := make([]agentic.CopilotRun, 0, len(in.HistoryRunIDs))
	seen := make(map[string]bool, len(in.HistoryRunIDs))
	for _, id := range in.HistoryRunIDs {
		prior, err := s.store.GetCopilotRun(ctx, id)
		if err != nil || prior == nil || seen[id] || prior.UserID != actor.UserID ||
			prior.WorkspaceID != wsID ||
			(prior.StudioDomain == "avatar" && !iam.CanAccessAvatar(actor.Access)) ||
			(prior.Status != agentic.RunCompleted && prior.Status != agentic.RunRejected) {
			return nil, agentic.NewFieldError(400, "invalid_input", "该会话记录无法在当前工作空间续接", "history_run_ids")
		}
		seen[id] = true
		history = append(history, *prior)
	}
	deptID := actor.PrimaryDeptID
	if deptID == "" {
		deptID = iam.PendingDepartmentID
	}
	threadID := strings.TrimSpace(in.ThreadID)
	var activeThread *agentic.CopilotThread
	threadStore, hasThreads := s.store.(ThreadStore)
	if hasThreads {
		if threadID != "" {
			th, thErr := threadStore.GetCopilotThread(ctx, threadID)
			if thErr != nil {
				return nil, thErr
			}
			if th.UserID != actor.UserID || th.WorkspaceID != wsID {
				return nil, agentic.NewFieldError(403, "permission_denied", "该对话不属于当前用户或工作空间", "thread_id")
			}
			activeThread = th
			if len(in.HistoryRunIDs) == 0 {
				if threadRuns, lrErr := threadStore.ListCopilotRunsByThread(ctx, th.ID, 30); lrErr == nil {
					var eligible []agentic.CopilotRun
					for _, prior := range threadRuns {
						if (prior.StudioDomain == "avatar" && !iam.CanAccessAvatar(actor.Access)) ||
							(prior.Status != agentic.RunCompleted && prior.Status != agentic.RunRejected) {
							continue
						}
						eligible = append(eligible, prior)
					}
					if len(eligible) > 8 {
						eligible = eligible[len(eligible)-8:]
					}
					history = eligible
				}
			}
		} else {
			newThreadID, idErr := s.newID("thr_")
			if idErr != nil {
				return nil, idErr
			}
			createdThread, thErr := threadStore.CreateCopilotThread(ctx, agentic.CopilotThread{
				ID:          newThreadID,
				UserID:      actor.UserID,
				DeptID:      deptID,
				WorkspaceID: wsID,
				Title:       deriveThreadTitle(promptText, chosenSkill),
				SkillSlug:   strings.TrimSpace(in.SkillSlug),
				CreatedAt:   now,
				UpdatedAt:   now,
			})
			if thErr != nil {
				return nil, thErr
			}
			activeThread = createdThread
			threadID = createdThread.ID
		}
	}
	inputs := make(map[string]any, len(in.Inputs)+1)
	if in.Inputs != nil {
		maps.Copy(inputs, in.Inputs)
	}
	if len(images) > 0 {
		inputs["images"] = images
	}

	run := agentic.CopilotRun{
		ID:           runID,
		ThreadID:     threadID,
		UserID:       actor.UserID,
		DeptID:       deptID,
		WorkspaceID:  wsID,
		StudioDomain: dom,
		SkillSlug:    strings.TrimSpace(in.SkillSlug),
		Prompt:       promptText,
		Inputs:       inputs,
		Status:       agentic.RunRunning,
		Events:       []agentic.CopilotEvent{},
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if _, err := s.store.CreateCopilotRun(ctx, run); err != nil {
		return nil, err
	}

	var events []agentic.CopilotEvent
	emit := func(ev agentic.CopilotEvent) error {
		if ev.Timestamp.IsZero() {
			ev.Timestamp = s.now()
		}
		events = append(events, ev)
		if streamEmit != nil {
			return streamEmit(ev)
		}
		return nil
	}

	if s.runtime == nil {
		return nil, agentic.NewError(503, "provider_not_ready", "Eino 智能体运行时尚未初始化")
	}

	spec := RunExecutionSpec{
		Run:           run,
		History:       history,
		Actor:         actor,
		Skill:         chosenSkill,
		SkillMarkdown: skillMarkdown,
		AllowedMCPs:   allowedMCPs,
		RoleCodes:     in.RoleCodes,
		IsSuperAdmin:  actor.Access.IsSuperAdmin,
	}
	outcome, execErr := s.runtime.Execute(ctx, spec, emit)
	if execErr != nil {
		slog.Error("copilot run execution failed", "run_id", run.ID, "skill_slug", run.SkillSlug, "studio_domain", run.StudioDomain, "error", execErr)
		_ = s.store.UpdateCopilotRunState(ctx, run.ID, agentic.RunFailed, events, outcome.OutputText, "provider_error", s.now())
		return nil, execErr
	}

	if outcome.Interrupt != nil {
		prop := *outcome.Interrupt
		if prop.ID == "" {
			prop.ID, _ = s.newID("int_")
		}
		if prop.CheckpointID == "" {
			prop.CheckpointID, _ = s.newID("chk_")
		}
		prop.RunID = run.ID
		prop.Status = agentic.InterruptPending
		prop.CreatedAt = s.now()
		if err := s.store.CreateInterrupt(ctx, prop); err != nil {
			return nil, err
		}
		ev := agentic.CopilotEvent{
			Type:      "interrupt",
			Timestamp: s.now(),
			ToolName:  prop.ToolName,
			Interrupt: &prop,
		}
		_ = emit(ev)
		run.Status = agentic.RunInterrupted
		run.PendingInterrupt = &prop
	} else {
		run.Status = outcome.Status
		if run.Status == "" {
			run.Status = agentic.RunCompleted
		}
		_ = emit(agentic.CopilotEvent{
			Type:      "done",
			Timestamp: s.now(),
			Text:      outcome.OutputText,
			Usage:     outcome.Usage,
		})
	}
	run.Events = events
	run.OutputText = outcome.OutputText
	run.ErrorCode = outcome.ErrorCode
	run.UpdatedAt = s.now()

	if err := s.store.UpdateCopilotRunState(ctx, run.ID, run.Status, run.Events, run.OutputText, run.ErrorCode, run.UpdatedAt); err != nil {
		return nil, err
	}
	if hasThreads && activeThread != nil {
		nextSkill := activeThread.SkillSlug
		if s := strings.TrimSpace(run.SkillSlug); s != "" {
			nextSkill = s
		}
		_, _ = threadStore.UpdateCopilotThread(ctx, activeThread.ID, activeThread.Title, nextSkill, run.UpdatedAt)
	}
	return &run, nil
}

func (s *Service) ResumeCopilotRun(
	ctx context.Context,
	actor iam.SubjectContext,
	runID string,
	in ResumeCopilotRunInput,
	roleCodes []string,
	streamEmit func(agentic.CopilotEvent) error,
) (*agentic.CopilotRun, error) {
	if err := requireCopilotExecute(actor); err != nil {
		return nil, err
	}
	run, err := s.store.GetCopilotRun(ctx, runID)
	if err != nil {
		return nil, err
	}
	if run.UserID != actor.UserID && !actor.Access.IsSuperAdmin {
		return nil, iam.NewError(403, "permission_denied", "无权恢复他人发起的 AI 导演会话")
	}
	prop, err := s.store.GetInterruptByCheckpoint(ctx, runID, strings.TrimSpace(in.CheckpointID))
	if err != nil {
		return nil, err
	}
	if prop.Status != agentic.InterruptPending {
		return nil, agentic.ErrInterruptNotPending("该确认检查点已处理，无法重复恢复执行")
	}

	now := s.now()
	if err := s.store.DecideInterrupt(ctx, prop.ID, agentic.InterruptApproved, actor.UserID, strings.TrimSpace(in.Note), now); err != nil {
		return nil, err
	}

	allowedMCPs, err := s.resolveAllowedMCPs(ctx, actor, roleCodes)
	if err != nil {
		return nil, err
	}
	var chosenSkill *agentic.Skill
	skillMarkdown := ""
	if run.SkillSlug != "" {
		if sk, err := s.store.GetSkillBySlug(ctx, run.SkillSlug); err == nil {
			chosenSkill = sk
			if sk.ActiveVersion != nil {
				skillMarkdown = sk.ActiveVersion.SkillMarkdown
			}
		}
	}

	events := append([]agentic.CopilotEvent{}, run.Events...)
	emit := func(ev agentic.CopilotEvent) error {
		if ev.Timestamp.IsZero() {
			ev.Timestamp = s.now()
		}
		events = append(events, ev)
		if streamEmit != nil {
			return streamEmit(ev)
		}
		return nil
	}

	outcome, execErr := s.runtime.Resume(ctx, RunExecutionSpec{
		Run:           *run,
		Actor:         actor,
		Skill:         chosenSkill,
		SkillMarkdown: skillMarkdown,
		AllowedMCPs:   allowedMCPs,
		RoleCodes:     roleCodes,
		IsSuperAdmin:  actor.Access.IsSuperAdmin,
	}, *prop, strings.TrimSpace(in.Note), emit)
	if execErr != nil {
		slog.Error("copilot resume execution failed", "run_id", run.ID, "skill_slug", run.SkillSlug, "checkpoint_id", prop.CheckpointID, "error", execErr)
		_ = s.store.UpdateCopilotRunState(ctx, run.ID, agentic.RunFailed, events, outcome.OutputText, "provider_error", s.now())
		return nil, execErr
	}

	finalOutput := strings.TrimSpace(run.OutputText + "\n" + outcome.OutputText)
	_ = emit(agentic.CopilotEvent{
		Type:      "done",
		Timestamp: s.now(),
		Text:      finalOutput,
		Usage:     outcome.Usage,
	})
	run.Status = agentic.RunCompleted
	run.Events = events
	run.OutputText = finalOutput
	run.PendingInterrupt = nil
	run.UpdatedAt = s.now()
	if err := s.store.UpdateCopilotRunState(ctx, run.ID, run.Status, run.Events, run.OutputText, "", run.UpdatedAt); err != nil {
		return nil, err
	}
	return run, nil
}

func (s *Service) RejectCopilotRun(ctx context.Context, actor iam.SubjectContext, runID string, in ResumeCopilotRunInput) (*agentic.CopilotRun, error) {
	if err := requireCopilotExecute(actor); err != nil {
		return nil, err
	}
	run, err := s.store.GetCopilotRun(ctx, runID)
	if err != nil {
		return nil, err
	}
	if run.UserID != actor.UserID && !actor.Access.IsSuperAdmin {
		return nil, iam.NewError(403, "permission_denied", "无权操作他人发起的 AI 导演会话")
	}
	prop, err := s.store.GetInterruptByCheckpoint(ctx, runID, strings.TrimSpace(in.CheckpointID))
	if err != nil {
		return nil, err
	}
	if prop.Status != agentic.InterruptPending {
		return nil, agentic.ErrInterruptNotPending("该确认检查点已处理，无法重复拒绝")
	}

	now := s.now()
	if err := s.store.DecideInterrupt(ctx, prop.ID, agentic.InterruptRejected, actor.UserID, strings.TrimSpace(in.Note), now); err != nil {
		return nil, err
	}

	events := append([]agentic.CopilotEvent{}, run.Events...)
	events = append(events, agentic.CopilotEvent{
		Type:      "status",
		Timestamp: now,
		Step:      "rejected",
		Text:      "已按用户指令取消该写入/批量操作，未改动任何工作区资产。",
	})
	run.Status = agentic.RunRejected
	run.Events = events
	run.PendingInterrupt = nil
	run.UpdatedAt = now
	if err := s.store.UpdateCopilotRunState(ctx, run.ID, run.Status, run.Events, run.OutputText, "", run.UpdatedAt); err != nil {
		return nil, err
	}
	return run, nil
}

func (s *Service) resolveAllowedMCPs(ctx context.Context, actor iam.SubjectContext, roleCodes []string) ([]ResolvedMCPServer, error) {
	recs, err := s.store.ListMCPServers(ctx)
	if err != nil {
		return nil, err
	}
	var out []ResolvedMCPServer
	for _, r := range recs {
		if r.Status != "active" {
			continue
		}
		if !isMCPServerGranted(actor, r.ServerCode) {
			continue
		}
		if !actor.Access.IsSuperAdmin && len(r.AllowedRoles) > 0 && !hasRoleIntersection(roleCodes, r.AllowedRoles) {
			continue
		}
		headers, err := s.decryptHeaders(&r)
		if err != nil {
			continue
		}
		out = append(out, ResolvedMCPServer{
			Server:      r.MCPServer,
			AuthHeaders: headers,
		})
	}
	return out, nil
}

func isMCPServerGranted(actor iam.SubjectContext, serverCode string) bool {
	if actor.Access.IsSuperAdmin {
		return true
	}
	hasMCPRules := false
	for _, g := range actor.Access.ResourceGrants {
		if g.ResourceType == iam.ResourceMCPServer {
			hasMCPRules = true
			break
		}
	}
	if !hasMCPRules {
		return true
	}
	return iam.CanAccessResource(actor.Access, iam.ResourceMCPServer, serverCode)
}

func hasRoleIntersection(a, b []string) bool {
	for _, x := range a {
		if slices.Contains(b, x) {
			return true
		}
	}
	return false
}

func nonNilSlice(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}
