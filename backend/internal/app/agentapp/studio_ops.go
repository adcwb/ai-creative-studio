package agentapp

import (
	"context"
	"strings"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/agentic"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

// StudioOpsStore persists copywriting drafts, creative templates, durable workflow runs, and agent profiles.
type StudioOpsStore interface {
	ListCopywritingDrafts(ctx context.Context, workspaceID string) ([]agentic.CopywritingDraft, error)
	GetCopywritingDraft(ctx context.Context, id string) (*agentic.CopywritingDraft, error)
	CreateCopywritingDraft(ctx context.Context, d agentic.CopywritingDraft) (*agentic.CopywritingDraft, error)
	UpdateCopywritingDraft(ctx context.Context, d agentic.CopywritingDraft) (*agentic.CopywritingDraft, error)
	DeleteCopywritingDraft(ctx context.Context, id string) error

	ListCreativeTemplates(ctx context.Context, workspaceID string) ([]agentic.CreativeTemplate, error)
	CreateCreativeTemplate(ctx context.Context, tpl agentic.CreativeTemplate) (*agentic.CreativeTemplate, error)
	DeleteCreativeTemplate(ctx context.Context, id string) error

	ListWorkflowRuns(ctx context.Context, workspaceID string, limit int) ([]agentic.WorkflowRun, error)
	GetWorkflowRun(ctx context.Context, id string) (*agentic.WorkflowRun, error)
	CreateWorkflowRun(ctx context.Context, run agentic.WorkflowRun) (*agentic.WorkflowRun, error)
	UpdateWorkflowRun(ctx context.Context, run agentic.WorkflowRun) error

	ListAgentProfiles(ctx context.Context) ([]agentic.AgentProfile, error)
	GetAgentProfile(ctx context.Context, id string) (*agentic.AgentProfile, error)
	CreateAgentProfile(ctx context.Context, p agentic.AgentProfile) (*agentic.AgentProfile, error)
	UpdateAgentProfile(ctx context.Context, p agentic.AgentProfile) (*agentic.AgentProfile, error)
	DeleteAgentProfile(ctx context.Context, id string) error
}

// WorkflowTaskDispatcher submits durable workflow.execute tasks to the worker queue.
type WorkflowTaskDispatcher interface {
	DispatchWorkflowTask(ctx context.Context, actor iam.SubjectContext, workspaceID, workflowRunID, title, brief, aspectRatio string, enabledSteps []string) (string, error)
}

func (s *Service) SetStudioOpsStore(store StudioOpsStore) {
	s.studioOps = store
}

func (s *Service) SetWorkflowDispatcher(d WorkflowTaskDispatcher) {
	s.wfDispatch = d
}

func (s *Service) requireStudioOps() (StudioOpsStore, error) {
	if s.studioOps == nil {
		return nil, agentic.NewError(503, "storage_unavailable", "服务端文案、工作流与 Agent 配置存储尚未就绪")
	}
	return s.studioOps, nil
}

func requireStudioUser(actor iam.SubjectContext) error {
	if actor.UserID == "" {
		return iam.NewError(401, "authentication_required", "需要登录")
	}
	return nil
}

func normalizeWorkspaceID(raw string) string {
	ws := strings.TrimSpace(raw)
	if ws == "" {
		return "ws_default"
	}
	return ws
}

// --- Copywriting Drafts & Compliance ---

type UpsertCopywritingDraftInput struct {
	WorkspaceID   string `json:"workspace_id"`
	Template      string `json:"template"`
	Topic         string `json:"topic"`
	Audience      string `json:"audience"`
	TargetLength  int    `json:"target_length"`
	ReferenceText string `json:"reference_text"`
	OutputText    string `json:"output_text"`
}

func (s *Service) ListCopywritingDrafts(ctx context.Context, actor iam.SubjectContext, workspaceID string) ([]agentic.CopywritingDraft, error) {
	if err := requireStudioUser(actor); err != nil {
		return nil, err
	}
	store, err := s.requireStudioOps()
	if err != nil {
		return nil, err
	}
	items, err := store.ListCopywritingDrafts(ctx, normalizeWorkspaceID(workspaceID))
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []agentic.CopywritingDraft{}
	}
	return items, nil
}

func (s *Service) CreateCopywritingDraft(ctx context.Context, actor iam.SubjectContext, in UpsertCopywritingDraftInput) (*agentic.CopywritingDraft, error) {
	if err := requireStudioUser(actor); err != nil {
		return nil, err
	}
	store, err := s.requireStudioOps()
	if err != nil {
		return nil, err
	}
	topic := strings.TrimSpace(in.Topic)
	if topic == "" {
		return nil, agentic.NewError(400, "validation_error", "文案主题不能为空")
	}
	tpl := strings.TrimSpace(in.Template)
	if tpl == "" {
		tpl = "short_video"
	}
	targetLen := in.TargetLength
	if targetLen <= 0 {
		targetLen = 300
	}
	id, err := s.newID("cyd_")
	if err != nil {
		return nil, err
	}
	now := s.now()
	return store.CreateCopywritingDraft(ctx, agentic.CopywritingDraft{
		ID:            id,
		WorkspaceID:   normalizeWorkspaceID(in.WorkspaceID),
		OwnerUserID:   actor.UserID,
		Template:      tpl,
		Topic:         topic,
		Audience:      strings.TrimSpace(in.Audience),
		TargetLength:  targetLen,
		ReferenceText: in.ReferenceText,
		OutputText:    in.OutputText,
		CreatedAt:     now,
		UpdatedAt:     now,
	})
}

func (s *Service) UpdateCopywritingDraft(ctx context.Context, actor iam.SubjectContext, id string, in UpsertCopywritingDraftInput) (*agentic.CopywritingDraft, error) {
	if err := requireStudioUser(actor); err != nil {
		return nil, err
	}
	store, err := s.requireStudioOps()
	if err != nil {
		return nil, err
	}
	existing, err := store.GetCopywritingDraft(ctx, strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}
	if !actor.Access.IsSuperAdmin && existing.OwnerUserID != actor.UserID {
		return nil, iam.NewError(403, "permission_denied", "只能修改自己创建的文案草稿")
	}
	if topic := strings.TrimSpace(in.Topic); topic != "" {
		existing.Topic = topic
	}
	if tpl := strings.TrimSpace(in.Template); tpl != "" {
		existing.Template = tpl
	}
	if in.Audience != "" {
		existing.Audience = strings.TrimSpace(in.Audience)
	}
	if in.TargetLength > 0 {
		existing.TargetLength = in.TargetLength
	}
	if in.ReferenceText != "" {
		existing.ReferenceText = in.ReferenceText
	}
	existing.OutputText = in.OutputText
	existing.UpdatedAt = s.now()
	return store.UpdateCopywritingDraft(ctx, *existing)
}

func (s *Service) DeleteCopywritingDraft(ctx context.Context, actor iam.SubjectContext, id string) error {
	if err := requireStudioUser(actor); err != nil {
		return err
	}
	store, err := s.requireStudioOps()
	if err != nil {
		return err
	}
	existing, err := store.GetCopywritingDraft(ctx, strings.TrimSpace(id))
	if err != nil {
		return err
	}
	if !actor.Access.IsSuperAdmin && existing.OwnerUserID != actor.UserID {
		return iam.NewError(403, "permission_denied", "只能删除自己创建的文案草稿")
	}
	return store.DeleteCopywritingDraft(ctx, existing.ID)
}

func (s *Service) CheckCopywritingCompliance(_ context.Context, actor iam.SubjectContext, text string) ([]agentic.ComplianceIssue, error) {
	if err := requireStudioUser(actor); err != nil {
		return nil, err
	}
	return agentic.CheckCopywritingCompliance(text), nil
}

// --- Creative Templates ---

type CreateCreativeTemplateInput struct {
	WorkspaceID    string `json:"workspace_id"`
	Category       string `json:"category"`
	Title          string `json:"title"`
	Prompt         string `json:"prompt"`
	AspectRatio    string `json:"aspect_ratio"`
	NegativePrompt string `json:"negative_prompt"`
}

func (s *Service) ListCreativeTemplates(ctx context.Context, actor iam.SubjectContext, workspaceID string) ([]agentic.CreativeTemplate, error) {
	if err := requireStudioUser(actor); err != nil {
		return nil, err
	}
	store, err := s.requireStudioOps()
	if err != nil {
		return nil, err
	}
	items, err := store.ListCreativeTemplates(ctx, normalizeWorkspaceID(workspaceID))
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []agentic.CreativeTemplate{}
	}
	return items, nil
}

func (s *Service) CreateCreativeTemplate(ctx context.Context, actor iam.SubjectContext, in CreateCreativeTemplateInput) (*agentic.CreativeTemplate, error) {
	if err := requireStudioUser(actor); err != nil {
		return nil, err
	}
	store, err := s.requireStudioOps()
	if err != nil {
		return nil, err
	}
	title := strings.TrimSpace(in.Title)
	prompt := strings.TrimSpace(in.Prompt)
	if title == "" || prompt == "" {
		return nil, agentic.NewError(400, "validation_error", "模板标题与提示词不能为空")
	}
	cat := strings.TrimSpace(in.Category)
	if cat == "" {
		cat = "image"
	}
	ar := strings.TrimSpace(in.AspectRatio)
	if ar == "" {
		ar = "16:9"
	}
	id, err := s.newID("tpl_")
	if err != nil {
		return nil, err
	}
	now := s.now()
	return store.CreateCreativeTemplate(ctx, agentic.CreativeTemplate{
		ID:             id,
		WorkspaceID:    normalizeWorkspaceID(in.WorkspaceID),
		OwnerUserID:    actor.UserID,
		Category:       cat,
		Title:          title,
		Prompt:         prompt,
		AspectRatio:    ar,
		NegativePrompt: strings.TrimSpace(in.NegativePrompt),
		CreatedAt:      now,
		UpdatedAt:      now,
	})
}

func (s *Service) DeleteCreativeTemplate(ctx context.Context, actor iam.SubjectContext, id string) error {
	if err := requireStudioUser(actor); err != nil {
		return err
	}
	store, err := s.requireStudioOps()
	if err != nil {
		return err
	}
	return store.DeleteCreativeTemplate(ctx, strings.TrimSpace(id))
}

// --- Durable Workflow Runs ---

type StartWorkflowRunInput struct {
	WorkspaceID string   `json:"workspace_id"`
	Title       string   `json:"title"`
	Brief       string   `json:"brief"`
	AspectRatio string   `json:"aspect_ratio"`
	Steps       []string `json:"steps"` // subset of copy, image, audio, editor
}

type StartBatchWorkflowRunsInput struct {
	WorkspaceID string   `json:"workspace_id"`
	AspectRatio string   `json:"aspect_ratio"`
	Steps       []string `json:"steps"`
	Items       []struct {
		Title string `json:"title"`
		Brief string `json:"brief"`
	} `json:"items"`
}

var defaultWorkflowStepOrder = []struct {
	key   string
	label string
}{
	{key: "copy", label: "脚本与文案生成"},
	{key: "image", label: "主视觉画面生成"},
	{key: "audio", label: "旁白配音合成"},
	{key: "editor", label: "合成剪辑工程"},
}

func buildInitialWorkflowSteps(selected []string) ([]agentic.WorkflowStepState, []string) {
	enabled := make(map[string]bool)
	for _, s := range selected {
		k := strings.ToLower(strings.TrimSpace(s))
		if k != "" {
			enabled[k] = true
		}
	}
	if len(enabled) == 0 {
		for _, def := range defaultWorkflowStepOrder {
			enabled[def.key] = true
		}
	}
	steps := make([]agentic.WorkflowStepState, 0, len(defaultWorkflowStepOrder))
	enabledList := make([]string, 0, len(defaultWorkflowStepOrder))
	for _, def := range defaultWorkflowStepOrder {
		on := enabled[def.key]
		st := "skipped"
		if on {
			st = "pending"
			enabledList = append(enabledList, def.key)
		}
		steps = append(steps, agentic.WorkflowStepState{
			Key:     def.key,
			Label:   def.label,
			Enabled: on,
			Status:  st,
		})
	}
	return steps, enabledList
}

func (s *Service) ListWorkflowRuns(ctx context.Context, actor iam.SubjectContext, workspaceID string, limit int) ([]agentic.WorkflowRun, error) {
	if err := requireStudioUser(actor); err != nil {
		return nil, err
	}
	store, err := s.requireStudioOps()
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	items, err := store.ListWorkflowRuns(ctx, normalizeWorkspaceID(workspaceID), limit)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []agentic.WorkflowRun{}
	}
	return items, nil
}

func (s *Service) GetWorkflowRun(ctx context.Context, actor iam.SubjectContext, id string) (*agentic.WorkflowRun, error) {
	if err := requireStudioUser(actor); err != nil {
		return nil, err
	}
	store, err := s.requireStudioOps()
	if err != nil {
		return nil, err
	}
	return store.GetWorkflowRun(ctx, strings.TrimSpace(id))
}

func (s *Service) StartWorkflowRun(ctx context.Context, actor iam.SubjectContext, in StartWorkflowRunInput) (*agentic.WorkflowRun, error) {
	if err := requireStudioUser(actor); err != nil {
		return nil, err
	}
	store, err := s.requireStudioOps()
	if err != nil {
		return nil, err
	}
	brief := strings.TrimSpace(in.Brief)
	if brief == "" {
		return nil, agentic.NewError(400, "validation_error", "工作流创意简报不能为空")
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		runes := []rune(brief)
		if len(runes) > 20 {
			title = string(runes[:20])
		} else {
			title = brief
		}
	}
	wsID := normalizeWorkspaceID(in.WorkspaceID)
	ar := strings.TrimSpace(in.AspectRatio)
	if ar == "" {
		ar = "9:16"
	}
	steps, enabledList := buildInitialWorkflowSteps(in.Steps)
	id, err := s.newID("wfr_")
	if err != nil {
		return nil, err
	}
	now := s.now()
	run := agentic.WorkflowRun{
		ID:          id,
		WorkspaceID: wsID,
		OwnerUserID: actor.UserID,
		Title:       title,
		Brief:       brief,
		AspectRatio: ar,
		Steps:       steps,
		Status:      "queued",
		Result:      map[string]any{},
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	created, err := store.CreateWorkflowRun(ctx, run)
	if err != nil {
		return nil, err
	}
	if s.wfDispatch != nil {
		taskID, dispatchErr := s.wfDispatch.DispatchWorkflowTask(ctx, actor, wsID, created.ID, title, brief, ar, enabledList)
		if dispatchErr != nil {
			created.Status = "failed"
			created.ErrorMessage = dispatchErr.Error()
			created.UpdatedAt = s.now()
			_ = store.UpdateWorkflowRun(ctx, *created)
			return created, dispatchErr
		}
		if created.Result == nil {
			created.Result = map[string]any{}
		}
		created.Result["task_id"] = taskID
		_ = store.UpdateWorkflowRun(ctx, *created)
	}
	return created, nil
}

func (s *Service) StartBatchWorkflowRuns(ctx context.Context, actor iam.SubjectContext, in StartBatchWorkflowRunsInput) ([]agentic.WorkflowRun, error) {
	if err := requireStudioUser(actor); err != nil {
		return nil, err
	}
	if len(in.Items) == 0 {
		return nil, agentic.NewError(400, "validation_error", "批量矩阵至少需要 1 条任务")
	}
	if len(in.Items) > 50 {
		return nil, agentic.NewError(400, "validation_error", "单次批量矩阵最多支持 50 条任务")
	}
	runs := make([]agentic.WorkflowRun, 0, len(in.Items))
	for _, item := range in.Items {
		if strings.TrimSpace(item.Brief) == "" {
			continue
		}
		run, err := s.StartWorkflowRun(ctx, actor, StartWorkflowRunInput{
			WorkspaceID: in.WorkspaceID,
			Title:       item.Title,
			Brief:       item.Brief,
			AspectRatio: in.AspectRatio,
			Steps:       in.Steps,
		})
		if err != nil {
			return runs, err
		}
		runs = append(runs, *run)
	}
	return runs, nil
}

// --- Editable Agent Profiles ---

type UpsertAgentProfileInput struct {
	Slug            string   `json:"slug"`
	Name            string   `json:"name"`
	Description     string   `json:"description"`
	StudioDomain    string   `json:"studio_domain"`
	SlotCode        string   `json:"slot_code"`
	SystemPrompt    string   `json:"system_prompt"`
	Temperature     *float64 `json:"temperature"`
	MaxIterations   *int     `json:"max_iterations"`
	BoundSkillSlugs []string `json:"bound_skill_slugs"`
	BoundMCPCodes   []string `json:"bound_mcp_codes"`
	Status          string   `json:"status"`
}

func (s *Service) ListAgentProfiles(ctx context.Context, actor iam.SubjectContext) ([]agentic.AgentProfile, error) {
	if err := requireStudioUser(actor); err != nil {
		return nil, err
	}
	store, err := s.requireStudioOps()
	if err != nil {
		return nil, err
	}
	items, err := store.ListAgentProfiles(ctx)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []agentic.AgentProfile{}
	}
	return items, nil
}

func (s *Service) CreateAgentProfile(ctx context.Context, actor iam.SubjectContext, in UpsertAgentProfileInput) (*agentic.AgentProfile, error) {
	if err := requireSkillPublish(actor); err != nil {
		return nil, err
	}
	store, err := s.requireStudioOps()
	if err != nil {
		return nil, err
	}
	slug := strings.ToLower(strings.TrimSpace(in.Slug))
	name := strings.TrimSpace(in.Name)
	if slug == "" || name == "" {
		return nil, agentic.NewError(400, "validation_error", "Agent 标识 (slug) 与名称不能为空")
	}
	temp := 0.7
	if in.Temperature != nil && *in.Temperature >= 0 && *in.Temperature <= 2 {
		temp = *in.Temperature
	}
	maxIter := 8
	if in.MaxIterations != nil && *in.MaxIterations >= 1 && *in.MaxIterations <= 40 {
		maxIter = *in.MaxIterations
	}
	domain := strings.TrimSpace(in.StudioDomain)
	if domain == "" {
		domain = "general"
	}
	slot := strings.TrimSpace(in.SlotCode)
	if slot == "" {
		slot = "copilot.planner"
	}
	status := strings.TrimSpace(in.Status)
	if status != "disabled" {
		status = "active"
	}
	skills := in.BoundSkillSlugs
	if skills == nil {
		skills = []string{}
	}
	mcps := in.BoundMCPCodes
	if mcps == nil {
		mcps = []string{}
	}
	id, err := s.newID("agp_")
	if err != nil {
		return nil, err
	}
	now := s.now()
	created, err := store.CreateAgentProfile(ctx, agentic.AgentProfile{
		ID:              id,
		Slug:            slug,
		Name:            name,
		Description:     strings.TrimSpace(in.Description),
		StudioDomain:    domain,
		SlotCode:        slot,
		SystemPrompt:    in.SystemPrompt,
		Temperature:     temp,
		MaxIterations:   maxIter,
		BoundSkillSlugs: skills,
		BoundMCPCodes:   mcps,
		Status:          status,
		CreatedBy:       actor.UserID,
		CreatedAt:       now,
		UpdatedAt:       now,
	})
	if err != nil {
		return nil, err
	}
	s.recordAudit(ctx, actor, "agent.profile.create", "agent_profile", created.ID, map[string]any{"slug": created.Slug})
	return created, nil
}

func (s *Service) UpdateAgentProfile(ctx context.Context, actor iam.SubjectContext, id string, in UpsertAgentProfileInput) (*agentic.AgentProfile, error) {
	if err := requireSkillPublish(actor); err != nil {
		return nil, err
	}
	store, err := s.requireStudioOps()
	if err != nil {
		return nil, err
	}
	existing, err := store.GetAgentProfile(ctx, strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}
	if name := strings.TrimSpace(in.Name); name != "" {
		existing.Name = name
	}
	if slug := strings.ToLower(strings.TrimSpace(in.Slug)); slug != "" {
		existing.Slug = slug
	}
	existing.Description = strings.TrimSpace(in.Description)
	if domain := strings.TrimSpace(in.StudioDomain); domain != "" {
		existing.StudioDomain = domain
	}
	if slot := strings.TrimSpace(in.SlotCode); slot != "" {
		existing.SlotCode = slot
	}
	existing.SystemPrompt = in.SystemPrompt
	if in.Temperature != nil && *in.Temperature >= 0 && *in.Temperature <= 2 {
		existing.Temperature = *in.Temperature
	}
	if in.MaxIterations != nil && *in.MaxIterations >= 1 && *in.MaxIterations <= 40 {
		existing.MaxIterations = *in.MaxIterations
	}
	if in.BoundSkillSlugs != nil {
		existing.BoundSkillSlugs = in.BoundSkillSlugs
	}
	if in.BoundMCPCodes != nil {
		existing.BoundMCPCodes = in.BoundMCPCodes
	}
	if in.Status == "active" || in.Status == "disabled" {
		existing.Status = in.Status
	}
	existing.UpdatedAt = s.now()
	updated, err := store.UpdateAgentProfile(ctx, *existing)
	if err != nil {
		return nil, err
	}
	s.recordAudit(ctx, actor, "agent.profile.update", "agent_profile", updated.ID, map[string]any{"slug": updated.Slug})
	return updated, nil
}

func (s *Service) DeleteAgentProfile(ctx context.Context, actor iam.SubjectContext, id string) error {
	if err := requireSkillPublish(actor); err != nil {
		return err
	}
	store, err := s.requireStudioOps()
	if err != nil {
		return err
	}
	if err := store.DeleteAgentProfile(ctx, strings.TrimSpace(id)); err != nil {
		return err
	}
	s.recordAudit(ctx, actor, "agent.profile.delete", "agent_profile", id, nil)
	return nil
}
