package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/agentapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/assetapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/catalogapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/healthapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/iamapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/agentic"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/asset"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/crypto"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/providers"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/deployconfig"
)

type testSecretCipher struct{}

func (testSecretCipher) Encrypt(aad, pt string) (string, error) { return aad + ":" + pt, nil }
func (testSecretCipher) Decrypt(aad, ct string) (string, error) {
	return strings.TrimPrefix(ct, aad+":"), nil
}

type mockCatalogStore struct {
	mu        sync.Mutex
	providers map[string]catalogapp.ProviderRecord
	nodes     map[string]catalog.ComputeNode
	models    map[string]catalog.Model
	caps      map[string]catalog.ModelCapability
	slots     map[string]catalog.SlotBinding
	tasks     map[string]catalog.Task
}

func newMockCatalogStore() *mockCatalogStore {
	return &mockCatalogStore{
		providers: map[string]catalogapp.ProviderRecord{},
		nodes:     map[string]catalog.ComputeNode{},
		models:    map[string]catalog.Model{},
		caps:      map[string]catalog.ModelCapability{},
		slots: map[string]catalog.SlotBinding{
			"canvas.image_hq": {SlotCode: "canvas.image_hq", DisplayName: "高清生图", Modality: catalog.ModalityImageGeneration},
		},
		tasks: map[string]catalog.Task{},
	}
}

func (s *mockCatalogStore) ListProviders(context.Context) ([]catalogapp.ProviderRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []catalogapp.ProviderRecord
	for _, p := range s.providers {
		out = append(out, p)
	}
	return out, nil
}
func (s *mockCatalogStore) GetProvider(_ context.Context, id string) (*catalogapp.ProviderRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.providers[id]
	if !ok {
		return nil, catalog.ErrNotFound("not found")
	}
	return &p, nil
}
func (s *mockCatalogStore) CreateProvider(_ context.Context, r catalogapp.ProviderRecord) (*catalogapp.ProviderRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.providers[r.ID] = r
	return &r, nil
}
func (s *mockCatalogStore) UpdateProvider(_ context.Context, r catalogapp.ProviderRecord) (*catalogapp.ProviderRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.providers[r.ID] = r
	return &r, nil
}
func (s *mockCatalogStore) DeleteProvider(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.providers, id)
	return nil
}
func (s *mockCatalogStore) UpdateProviderProbe(_ context.Context, _ string, _ time.Time, _ string) error {
	return nil
}
func (s *mockCatalogStore) ListComputeNodes(context.Context) ([]catalog.ComputeNode, error) {
	return nil, nil
}
func (s *mockCatalogStore) GetComputeNode(_ context.Context, id string) (*catalog.ComputeNode, error) {
	return nil, catalog.ErrNotFound(id)
}
func (s *mockCatalogStore) CreateComputeNode(_ context.Context, n catalog.ComputeNode) (*catalog.ComputeNode, error) {
	return &n, nil
}
func (s *mockCatalogStore) UpdateComputeNode(_ context.Context, n catalog.ComputeNode) (*catalog.ComputeNode, error) {
	return &n, nil
}
func (s *mockCatalogStore) RecordNodeHeartbeat(_ context.Context, _ string, _ map[string]any, _ *int, _ catalog.NodeStatus, _ time.Time) (*catalog.ComputeNode, error) {
	return nil, nil
}
func (s *mockCatalogStore) ListModels(context.Context) ([]catalog.Model, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []catalog.Model
	for _, m := range s.models {
		m.Capabilities = nil
		for _, c := range s.caps {
			if c.ModelID == m.ID {
				m.Capabilities = append(m.Capabilities, c)
			}
		}
		out = append(out, m)
	}
	return out, nil
}
func (s *mockCatalogStore) GetModel(_ context.Context, id string) (*catalog.Model, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.models[id]
	if !ok {
		return nil, catalog.ErrNotFound("not found")
	}
	return &m, nil
}
func (s *mockCatalogStore) CreateModel(_ context.Context, m catalog.Model) (*catalog.Model, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.models[m.ID] = m
	return &m, nil
}
func (s *mockCatalogStore) UpdateModel(_ context.Context, m catalog.Model) (*catalog.Model, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.models[m.ID] = m
	return &m, nil
}
func (s *mockCatalogStore) UpsertCapability(_ context.Context, c catalog.ModelCapability) (*catalog.ModelCapability, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.caps[c.ID] = c
	return &c, nil
}
func (s *mockCatalogStore) GetCapability(_ context.Context, id string) (*catalog.ModelCapability, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.caps[id]
	if !ok {
		return nil, catalog.ErrNotFound("not found")
	}
	return &c, nil
}
func (s *mockCatalogStore) ListSlotBindings(context.Context) ([]catalog.SlotBinding, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []catalog.SlotBinding
	for _, b := range s.slots {
		out = append(out, b)
	}
	return out, nil
}
func (s *mockCatalogStore) GetSlotBinding(_ context.Context, code string) (*catalog.SlotBinding, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.slots[code]
	if !ok {
		return nil, catalog.ErrNotFound("not found")
	}
	return &b, nil
}
func (s *mockCatalogStore) UpdateSlotBinding(_ context.Context, b catalog.SlotBinding) (*catalog.SlotBinding, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.slots[b.SlotCode] = b
	return &b, nil
}
func (s *mockCatalogStore) EnqueueTask(_ context.Context, rec catalogapp.EnqueueTaskRecord) (*catalog.Task, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sumRaw, _ := json.Marshal(rec.Payload)
	sum := sha256.Sum256(sumRaw)
	digest := hex.EncodeToString(sum[:])
	for _, existing := range s.tasks {
		if existing.UserID == rec.UserID && existing.IdempotencyKey == rec.IdempotencyKey {
			exRaw, _ := json.Marshal(existing.Payload)
			exSum := sha256.Sum256(exRaw)
			if hex.EncodeToString(exSum[:]) != digest {
				return nil, false, catalog.ErrConflict("idempotency_conflict", "conflict")
			}
			cp := existing
			return &cp, false, nil
		}
	}
	capID := rec.CapabilityID
	now := time.Now().UTC()
	t := catalog.Task{
		ID: rec.ID, IdempotencyKey: rec.IdempotencyKey, UserID: rec.UserID, DeptID: rec.DeptID,
		WorkspaceID: rec.WorkspaceID, SlotCode: rec.SlotCode, CapabilityID: &capID, Status: catalog.TaskQueued,
		Payload: rec.Payload, MaxAttempts: 3, CreatedAt: now, UpdatedAt: now,
	}
	s.tasks[t.ID] = t
	return &t, true, nil
}
func (s *mockCatalogStore) GetTask(_ context.Context, id string) (*catalog.Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.tasks[id]
	if !ok {
		return nil, catalog.ErrNotFound("not found")
	}
	return &t, nil
}
func (s *mockCatalogStore) ListTasks(_ context.Context, userIDFilter, workspaceFilter, statusFilter string, _ int) ([]catalog.Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []catalog.Task
	for _, t := range s.tasks {
		if userIDFilter != "" && t.UserID != userIDFilter {
			continue
		}
		if workspaceFilter != "" && t.WorkspaceID != workspaceFilter {
			continue
		}
		if statusFilter != "" && string(t.Status) != statusFilter {
			continue
		}
		out = append(out, t)
	}
	return out, nil
}
func (s *mockCatalogStore) CancelTask(_ context.Context, id, _ string, _ bool) (*catalog.Task, error) {
	t := s.tasks[id]
	t.Status = catalog.TaskCancelled
	s.tasks[id] = t
	return &t, nil
}

func (s *mockCatalogStore) RetryTask(_ context.Context, id, _ string, _ bool) (*catalog.Task, error) {
	t := s.tasks[id]
	t.Status = catalog.TaskQueued
	s.tasks[id] = t
	return &t, nil
}
func (s *mockCatalogStore) DeleteTask(_ context.Context, id, userID string, isAdmin bool) (*catalog.Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.tasks[id]
	if !ok {
		return nil, catalog.ErrNotFound("任务不存在")
	}
	if !isAdmin && t.UserID != userID {
		return nil, iam.NewError(403, "permission_denied", "无权删除其他成员的异步任务")
	}
	delete(s.tasks, id)
	return &t, nil
}
func (s *mockCatalogStore) ClaimNextTask(context.Context, string, time.Duration, time.Time) (*catalog.Task, error) {
	return nil, nil
}
func (s *mockCatalogStore) RenewTaskLease(context.Context, string, string, time.Duration, time.Time) error {
	return nil
}
func (s *mockCatalogStore) CompleteTask(context.Context, catalogapp.CompleteTaskInput, time.Time) error {
	return nil
}
func (s *mockCatalogStore) ReclaimExpiredLeases(context.Context, time.Time) (int, error) {
	return 0, nil
}
func (s *mockCatalogStore) ListUsageSummaries(context.Context, string) ([]catalog.UsageSummary, error) {
	return nil, nil
}

type mockAgentStore struct {
	mu         sync.Mutex
	skills     map[string]agentic.Skill
	runs       map[string]agentic.CopilotRun
	interrupts map[string]agentic.InterruptProposal
}

func newMockAgentStore() *mockAgentStore {
	return &mockAgentStore{
		skills:     map[string]agentic.Skill{},
		runs:       map[string]agentic.CopilotRun{},
		interrupts: map[string]agentic.InterruptProposal{},
	}
}
func (s *mockAgentStore) ListSkills(context.Context) ([]agentic.Skill, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []agentic.Skill
	for _, sk := range s.skills {
		out = append(out, sk)
	}
	return out, nil
}
func (s *mockAgentStore) GetSkill(_ context.Context, id string) (*agentic.Skill, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sk, ok := s.skills[id]
	if !ok {
		return nil, agentic.NewError(404, "not_found", "not found")
	}
	return &sk, nil
}
func (s *mockAgentStore) GetSkillBySlug(_ context.Context, slug string) (*agentic.Skill, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sk := range s.skills {
		if sk.Slug == slug {
			cp := sk
			return &cp, nil
		}
	}
	return nil, agentic.NewError(404, "not_found", "not found")
}
func (s *mockAgentStore) CreateSkillWithVersion(_ context.Context, sk agentic.Skill, v agentic.SkillVersion) (*agentic.Skill, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sk.ActiveVersion = &v
	s.skills[sk.ID] = sk
	return &sk, nil
}
func (s *mockAgentStore) PublishSkillVersion(_ context.Context, v agentic.SkillVersion) (*agentic.Skill, error) {
	sk := s.skills[v.SkillID]
	sk.ActiveVersion = &v
	s.skills[sk.ID] = sk
	return &sk, nil
}
func (s *mockAgentStore) ListSkillVersions(context.Context, string) ([]agentic.SkillVersion, error) {
	return nil, nil
}
func (s *mockAgentStore) ListMCPServers(context.Context) ([]agentapp.MCPServerRecord, error) {
	return nil, nil
}
func (s *mockAgentStore) GetMCPServer(_ context.Context, id string) (*agentapp.MCPServerRecord, error) {
	return nil, agentic.NewError(404, "not_found", id)
}
func (s *mockAgentStore) CreateMCPServer(_ context.Context, r agentapp.MCPServerRecord) (*agentapp.MCPServerRecord, error) {
	return &r, nil
}
func (s *mockAgentStore) UpdateMCPServer(_ context.Context, r agentapp.MCPServerRecord) (*agentapp.MCPServerRecord, error) {
	return &r, nil
}
func (s *mockAgentStore) DeleteMCPServer(context.Context, string) error { return nil }
func (s *mockAgentStore) UpdateMCPProbe(context.Context, string, time.Time, string, []agentic.MCPToolDescriptor) error {
	return nil
}
func (s *mockAgentStore) CreateCopilotRun(_ context.Context, run agentic.CopilotRun) (*agentic.CopilotRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runs[run.ID] = run
	return &run, nil
}
func (s *mockAgentStore) GetCopilotRun(_ context.Context, id string) (*agentic.CopilotRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.runs[id]
	if !ok {
		return nil, agentic.NewError(404, "not_found", "not found")
	}
	return &r, nil
}
func (s *mockAgentStore) ListCopilotRuns(_ context.Context, uid string, _ int) ([]agentic.CopilotRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []agentic.CopilotRun
	for _, r := range s.runs {
		if r.UserID == uid {
			out = append(out, r)
		}
	}
	return out, nil
}
func (s *mockAgentStore) UpdateCopilotRunState(_ context.Context, id string, st agentic.RunStatus, ev []agentic.CopilotEvent, out, code string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.runs[id]
	r.Status = st
	r.Events = ev
	r.OutputText = out
	r.ErrorCode = code
	r.UpdatedAt = at
	s.runs[id] = r
	return nil
}
func (s *mockAgentStore) CreateInterrupt(_ context.Context, prop agentic.InterruptProposal) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.interrupts[prop.RunID+":"+prop.CheckpointID] = prop
	return nil
}
func (s *mockAgentStore) GetInterruptByCheckpoint(_ context.Context, runID, chk string) (*agentic.InterruptProposal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.interrupts[runID+":"+chk]
	if !ok {
		return nil, agentic.NewError(404, "not_found", "not found")
	}
	return &p, nil
}
func (s *mockAgentStore) DecideInterrupt(_ context.Context, id string, st agentic.InterruptStatus, actor, note string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, p := range s.interrupts {
		if p.ID == id {
			p.Status = st
			p.DecidedBy = actor
			p.DecisionNote = note
			p.DecidedAt = &at
			s.interrupts[k] = p
			return nil
		}
	}
	return agentic.NewError(404, "not_found", "not found")
}

type mockCopilotRuntime struct{}

func (mockCopilotRuntime) Execute(_ context.Context, spec agentapp.RunExecutionSpec, emit func(agentic.CopilotEvent) error) (agentapp.RunOutcome, error) {
	_ = emit(agentic.CopilotEvent{Type: "status", Step: "skill_loaded", Text: spec.Run.SkillSlug})
	return agentapp.RunOutcome{
		Status: agentic.RunInterrupted,
		Interrupt: &agentic.InterruptProposal{
			ToolName: "batch_update_storyboard",
			Title:    "确认批量更新分镜",
			Summary:  "将更新第 1 集 8 个分镜卡",
			Proposal: map[string]any{"count": 8},
		},
	}, nil
}

func (mockCopilotRuntime) Resume(_ context.Context, _ agentapp.RunExecutionSpec, _ agentic.InterruptProposal, _ string, emit func(agentic.CopilotEvent) error) (agentapp.RunOutcome, error) {
	_ = emit(agentic.CopilotEvent{Type: "token", Text: "已确认并更新全部 8 个分镜"})
	return agentapp.RunOutcome{Status: agentic.RunCompleted, OutputText: "已确认并更新全部 8 个分镜"}, nil
}

func TestPhase2HTTPEndpoints_CatalogTasksAndSSECopilot(t *testing.T) {
	repo := newHTTPMockRepo()
	desRole := repo.roles[iam.RoleDesignerID]
	desRole.Permissions = append(desRole.Permissions, "catalog:model:execute", "agent:skill:execute")
	repo.roles[iam.RoleDesignerID] = desRole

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
	catSvc := catalogapp.NewService(newMockCatalogStore(), testSecretCipher{}, nil, nil, httpTestTokens{})
	agSvc := agentapp.NewService(newMockAgentStore(), testSecretCipher{}, nil, mockCopilotRuntime{}, httpTestTokens{})

	router := NewRouter(RouterConfig{
		HealthService:  healthapp.NewService("v2-test", nil),
		IAMService:     iamSvc,
		CatalogService: catSvc,
		AgentService:   agSvc,
		TrustedOrigins: testTrustedOrigins(t),
		SecureCookie:   false,
	})

	doJSON := func(method, path, body string, cookie *http.Cookie, csrf string, headers ...[2]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Origin", "http://localhost:5173")
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		if csrf != "" {
			req.Header.Set("X-CSRF-Token", csrf)
		}
		for _, h := range headers {
			req.Header.Set(h[0], h[1])
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	// Login super_admin
	loginAdmin := doJSON(http.MethodPost, "/api/v1/auth/login", `{"identifier":"admin@corp.test","password":"super-admin-password-2026"}`, nil, "")
	if loginAdmin.Code != 200 {
		t.Fatalf("admin login failed: %d %s", loginAdmin.Code, loginAdmin.Body.String())
	}
	var adminSess iamapp.SessionPayload
	_ = json.Unmarshal(loginAdmin.Body.Bytes(), &adminSess)
	adminCookie := loginAdmin.Result().Cookies()[0]

	// Self-register designer
	regDes := doJSON(http.MethodPost, "/api/v1/auth/register", `{"email":"maya@corp.test","password":"designer-secret-2026","display_name":"Maya"}`, nil, "")
	if regDes.Code != 201 {
		t.Fatalf("register failed: %d %s", regDes.Code, regDes.Body.String())
	}
	var desSess iamapp.SessionPayload
	_ = json.Unmarshal(regDes.Body.Bytes(), &desSess)
	desCookie := regDes.Result().Cookies()[0]

	// Designer blocked on admin catalog create (403)
	recForb := doJSON(http.MethodPost, "/api/v1/admin/catalog/providers", `{"provider_code":"p1","display_name":"P1","protocol":"openai_chat","base_url":"https://api.corp.test/v1"}`, desCookie, desSess.CSRFToken)
	if recForb.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for designer on admin catalog, got %d", recForb.Code)
	}

	// Admin creates provider -> model -> capability -> binds slot
	recProv := doJSON(http.MethodPost, "/api/v1/admin/catalog/providers", `{"provider_code":"p1","display_name":"P1","protocol":"openai_chat","base_url":"https://api.corp.test/v1","api_key":"sk-123"}`, adminCookie, adminSess.CSRFToken)
	if recProv.Code != 201 {
		t.Fatalf("create provider failed: %d %s", recProv.Code, recProv.Body.String())
	}
	var prov catalog.Provider
	_ = json.Unmarshal(recProv.Body.Bytes(), &prov)

	recMod := doJSON(http.MethodPost, "/api/v1/admin/catalog/models", fmt.Sprintf(`{"provider_id":%q,"model_code":"flux-pro","display_name":"Flux Pro"}`, prov.ID), adminCookie, adminSess.CSRFToken)
	if recMod.Code != 201 {
		t.Fatalf("create model failed: %d %s", recMod.Code, recMod.Body.String())
	}
	var mod catalog.Model
	_ = json.Unmarshal(recMod.Body.Bytes(), &mod)

	recCap := doJSON(http.MethodPost, "/api/v1/admin/catalog/models/"+mod.ID+"/capabilities", `{"modality":"image_generation","capability_spec":{"aspectRatios":["1:1","16:9"],"maxReferenceImages":2,"maxPromptChars":80}}`, adminCookie, adminSess.CSRFToken)
	if recCap.Code != 200 {
		t.Fatalf("upsert cap failed: %d %s", recCap.Code, recCap.Body.String())
	}
	var capObj catalog.ModelCapability
	_ = json.Unmarshal(recCap.Body.Bytes(), &capObj)

	recBind := doJSON(http.MethodPut, "/api/v1/admin/catalog/slots/canvas.image_hq", fmt.Sprintf(`{"primary_capability_id":%q,"candidate_capability_ids":[]}`, capObj.ID), adminCookie, adminSess.CSRFToken)
	if recBind.Code != 200 {
		t.Fatalf("bind slot failed: %d %s", recBind.Code, recBind.Body.String())
	}

	// Designer submits task exceeding spec -> 400 capability_constraint_violation
	recViol := doJSON(http.MethodPost, "/api/v1/tasks", `{"idempotency_key":"k1","workspace_id":"ws_1","slot_code":"canvas.image_hq","params":{"prompt":"poster","aspect_ratio":"21:9"}}`, desCookie, desSess.CSRFToken)
	if recViol.Code != http.StatusBadRequest || !strings.Contains(recViol.Body.String(), "capability_constraint_violation") {
		t.Fatalf("expected 400 capability_constraint_violation, got %d %s", recViol.Code, recViol.Body.String())
	}

	// Admin publishes a Skill + designer runs SSE Copilot hitting Interrupt -> Resume
	recSkill := doJSON(http.MethodPost, "/api/v1/admin/agent/skills", `{"slug":"storyboard-test","skill_markdown":"---\nname: 测试分镜\ndescription: 拆解\ntools: [batch_update_storyboard]\n---\n\n# 规范\n拆解"}`, adminCookie, adminSess.CSRFToken)
	if recSkill.Code != 201 {
		t.Fatalf("create skill failed: %d %s", recSkill.Code, recSkill.Body.String())
	}

	recRun := doJSON(http.MethodPost, "/api/v1/copilot/runs", `{"workspace_id":"ws_1","studio_domain":"drama","skill_slug":"storyboard-test","prompt":"拆解第1集"}`, desCookie, desSess.CSRFToken, [2]string{"Accept", "text/event-stream"})
	if recRun.Code != 200 || !strings.Contains(recRun.Body.String(), "event: interrupt") {
		t.Fatalf("expected SSE interrupt event, got %d %s", recRun.Code, recRun.Body.String())
	}
	// Extract run ID & checkpoint ID from run_summary event
	var runSummary agentic.CopilotRun
	for _, line := range strings.Split(recRun.Body.String(), "\n") {
		if strings.HasPrefix(line, "data: ") && strings.Contains(line, `"pending_interrupt"`) && strings.Contains(line, `"events_json"`) {
			_ = json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &runSummary)
		}
	}
	if runSummary.ID == "" || runSummary.PendingInterrupt == nil {
		t.Fatalf("failed to parse run_summary from SSE: %s", recRun.Body.String())
	}

	recResume := doJSON(http.MethodPost, "/api/v1/copilot/runs/"+runSummary.ID+"/resume", fmt.Sprintf(`{"checkpoint_id":%q}`, runSummary.PendingInterrupt.CheckpointID), desCookie, desSess.CSRFToken, [2]string{"Accept", "text/event-stream"})
	if recResume.Code != 200 || !strings.Contains(recResume.Body.String(), "已确认并更新全部 8 个分镜") {
		t.Fatalf("expected resumed SSE output, got %d %s", recResume.Code, recResume.Body.String())
	}
}

func TestPhase2DiscoverProviderModelsHTTP(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer sk-upstream-123" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"gpt-4.1","owned_by":"openai"},{"id":"gpt-image-1","owned_by":"openai"}]}`))
	}))
	defer upstream.Close()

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
	catSvc := catalogapp.NewService(newMockCatalogStore(), testSecretCipher{}, providers.NewProber(upstream.Client()), nil, httpTestTokens{})
	router := NewRouter(RouterConfig{
		HealthService:  healthapp.NewService("v2-test", nil),
		IAMService:     iamSvc,
		CatalogService: catSvc,
		TrustedOrigins: testTrustedOrigins(t),
		SecureCookie:   false,
	})

	doReq := func(method, path, body string, cookie *http.Cookie, csrf string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		if csrf != "" {
			req.Header.Set("X-CSRF-Token", csrf)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	loginAdmin := doReq(http.MethodPost, "/api/v1/auth/login", `{"identifier":"admin@corp.test","password":"super-admin-password-2026"}`, nil, "")
	if loginAdmin.Code != 200 {
		t.Fatalf("admin login failed: %d", loginAdmin.Code)
	}
	var adminSess iamapp.SessionPayload
	_ = json.Unmarshal(loginAdmin.Body.Bytes(), &adminSess)
	adminCookie := loginAdmin.Result().Cookies()[0]

	regDes := doReq(http.MethodPost, "/api/v1/auth/register", `{"email":"maya@corp.test","password":"designer-secret-2026","display_name":"Maya"}`, nil, "")
	if regDes.Code != 201 {
		t.Fatalf("register failed: %d", regDes.Code)
	}
	var desSess iamapp.SessionPayload
	_ = json.Unmarshal(regDes.Body.Bytes(), &desSess)
	desCookie := regDes.Result().Cookies()[0]

	recProv := doReq(http.MethodPost, "/api/v1/admin/catalog/providers", fmt.Sprintf(`{"provider_code":"upstream","display_name":"Upstream","protocol":"openai_chat","base_url":%q,"api_key":"sk-upstream-123"}`, upstream.URL+"/v1"), adminCookie, adminSess.CSRFToken)
	if recProv.Code != 201 {
		t.Fatalf("create provider failed: %d %s", recProv.Code, recProv.Body.String())
	}
	var prov catalog.Provider
	_ = json.Unmarshal(recProv.Body.Bytes(), &prov)

	recDisc := doReq(http.MethodGet, "/api/v1/admin/catalog/providers/"+prov.ID+"/models", "", adminCookie, "")
	if recDisc.Code != 200 {
		t.Fatalf("discover models failed: %d %s", recDisc.Code, recDisc.Body.String())
	}
	var payload struct {
		Items []catalog.UpstreamModel `json:"items"`
	}
	if err := json.Unmarshal(recDisc.Body.Bytes(), &payload); err != nil || len(payload.Items) != 2 || payload.Items[0].ID != "gpt-4.1" {
		t.Fatalf("unexpected discover payload: %s err=%v", recDisc.Body.String(), err)
	}

	recForb := doReq(http.MethodGet, "/api/v1/admin/catalog/providers/"+prov.ID+"/models", "", desCookie, "")
	if recForb.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-admin model discovery, got %d", recForb.Code)
	}

	recSyncForb := doReq(http.MethodPost, "/api/v1/admin/catalog/providers/"+prov.ID+"/sync-models", "", desCookie, desSess.CSRFToken)
	if recSyncForb.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-admin model sync, got %d", recSyncForb.Code)
	}

	recSync := doReq(http.MethodPost, "/api/v1/admin/catalog/providers/"+prov.ID+"/sync-models", "", adminCookie, adminSess.CSRFToken)
	if recSync.Code != http.StatusOK {
		t.Fatalf("sync models failed: %d %s", recSync.Code, recSync.Body.String())
	}
	var syncRes catalogapp.SyncProviderModelsResult
	if err := json.Unmarshal(recSync.Body.Bytes(), &syncRes); err != nil || syncRes.Total != 2 || syncRes.Created != 2 || syncRes.Skipped != 0 {
		t.Fatalf("unexpected sync result: %s err=%v", recSync.Body.String(), err)
	}

	recSyncAgain := doReq(http.MethodPost, "/api/v1/admin/catalog/providers/"+prov.ID+"/sync-models", "", adminCookie, adminSess.CSRFToken)
	if recSyncAgain.Code != http.StatusOK {
		t.Fatalf("second sync failed: %d %s", recSyncAgain.Code, recSyncAgain.Body.String())
	}
	var syncRes2 catalogapp.SyncProviderModelsResult
	if err := json.Unmarshal(recSyncAgain.Body.Bytes(), &syncRes2); err != nil || syncRes2.Created != 0 || syncRes2.Skipped != 2 {
		t.Fatalf("expected second sync to skip 2 models: %s err=%v", recSyncAgain.Body.String(), err)
	}
}

func TestSuperAdminSystemConfigHTTP(t *testing.T) {
	t.Setenv("STUDIO_CONFIG_FILE", filepath.Join(t.TempDir(), "cfg", "backend-config.json"))
	t.Setenv("AUTH_ALLOW_REGISTRATION", "true")
	if err := deployconfig.Load(); err != nil {
		t.Fatalf("deployconfig.Load failed: %v", err)
	}
	store, err := deployconfig.Open()
	if err != nil {
		t.Fatalf("deployconfig.Open failed: %v", err)
	}

	repo := newHTTPMockRepo()
	desRole := repo.roles[iam.RoleDesignerID]
	desRole.Permissions = append(desRole.Permissions, "menu:admin:console")
	repo.roles[iam.RoleDesignerID] = desRole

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
	router := NewRouter(RouterConfig{
		HealthService:  healthapp.NewService("v2-test", nil),
		IAMService:     iamSvc,
		ConfigStore:    store,
		TrustedOrigins: testTrustedOrigins(t),
		SecureCookie:   false,
	})

	doReq := func(method, path, body string, cookie *http.Cookie, csrf string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		if csrf != "" {
			req.Header.Set("X-CSRF-Token", csrf)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	loginAdmin := doReq(http.MethodPost, "/api/v1/auth/login", `{"identifier":"admin@corp.test","password":"super-admin-password-2026"}`, nil, "")
	if loginAdmin.Code != 200 {
		t.Fatalf("admin login failed: %d", loginAdmin.Code)
	}
	var adminSess iamapp.SessionPayload
	_ = json.Unmarshal(loginAdmin.Body.Bytes(), &adminSess)
	adminCookie := loginAdmin.Result().Cookies()[0]

	regDes := doReq(http.MethodPost, "/api/v1/auth/register", `{"email":"maya@corp.test","password":"designer-secret-2026","display_name":"Maya"}`, nil, "")
	if regDes.Code != 201 {
		t.Fatalf("designer register failed: %d %s", regDes.Code, regDes.Body.String())
	}
	var desSess iamapp.SessionPayload
	_ = json.Unmarshal(regDes.Body.Bytes(), &desSess)
	desCookie := regDes.Result().Cookies()[0]

	// Non-super-admin (even with menu:admin:console) is denied with 403 deployment_admin_required
	forbGet := doReq(http.MethodGet, "/api/v1/admin/system/config", "", desCookie, "")
	if forbGet.Code != http.StatusForbidden || !strings.Contains(forbGet.Body.String(), "deployment_admin_required") {
		t.Fatalf("expected 403 deployment_admin_required on GET, got %d %s", forbGet.Code, forbGet.Body.String())
	}
	forbPatch := doReq(http.MethodPatch, "/api/v1/admin/system/config", `{"version":"v","changes":{}}`, desCookie, desSess.CSRFToken)
	if forbPatch.Code != http.StatusForbidden || !strings.Contains(forbPatch.Body.String(), "deployment_admin_required") {
		t.Fatalf("expected 403 deployment_admin_required on PATCH, got %d %s", forbPatch.Code, forbPatch.Body.String())
	}

	// Super admin reads initial report
	getRec := doReq(http.MethodGet, "/api/v1/admin/system/config", "", adminCookie, "")
	if getRec.Code != http.StatusOK {
		t.Fatalf("super_admin GET config failed: %d %s", getRec.Code, getRec.Body.String())
	}
	var initial deployconfig.Report
	_ = json.Unmarshal(getRec.Body.Bytes(), &initial)

	// Patch DATABASE_URL, BLOB_S3_BUCKET, AUTH_ALLOW_REGISTRATION=false
	patchBody := fmt.Sprintf(`{"version":%q,"changes":{"DATABASE_URL":"postgresql://u:p@db:5432/studio?sslmode=disable","BLOB_S3_BUCKET":"studio-assets","AUTH_ALLOW_REGISTRATION":"false"}}`, initial.Version)
	patchRec := doReq(http.MethodPatch, "/api/v1/admin/system/config", patchBody, adminCookie, adminSess.CSRFToken)
	if patchRec.Code != http.StatusOK {
		t.Fatalf("super_admin PATCH config failed: %d %s", patchRec.Code, patchRec.Body.String())
	}
	var saved deployconfig.Report
	_ = json.Unmarshal(patchRec.Body.Bytes(), &saved)
	if !saved.RestartRequired {
		t.Fatalf("expected restart_required=true after updating DATABASE_URL and BLOB_S3_BUCKET")
	}
	for _, f := range saved.Fields {
		if f.Key == "DATABASE_URL" && (!f.Configured || !f.Secret || f.Value != "") {
			t.Fatalf("expected DATABASE_URL configured=true and value redacted, got %+v", f)
		}
		if f.Key == "BLOB_S3_BUCKET" && f.Value != "studio-assets" {
			t.Fatalf("expected BLOB_S3_BUCKET=studio-assets, got %+v", f)
		}
	}

	// AUTH_ALLOW_REGISTRATION applies immediately to GET /api/v1/auth/session
	sessRec := doReq(http.MethodGet, "/api/v1/auth/session", "", nil, "")
	var anonSess iamapp.SessionPayload
	_ = json.Unmarshal(sessRec.Body.Bytes(), &anonSess)
	if anonSess.RegistrationEnabled {
		t.Fatalf("expected session registration_enabled=false immediately after PATCH")
	}

	// Stale version returns 409 config_conflict
	conflictRec := doReq(http.MethodPatch, "/api/v1/admin/system/config", fmt.Sprintf(`{"version":%q,"changes":{"BLOB_S3_BUCKET":"other"}}`, initial.Version), adminCookie, adminSess.CSRFToken)
	if conflictRec.Code != http.StatusConflict || !strings.Contains(conflictRec.Body.String(), "config_conflict") {
		t.Fatalf("expected 409 config_conflict for stale version, got %d %s", conflictRec.Code, conflictRec.Body.String())
	}
}

type memMediaStore struct {
	mu      sync.Mutex
	objects map[string][]byte
}

func (m *memMediaStore) GetStream(_ context.Context, key string) (io.ReadCloser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, ok := m.objects[key]
	if !ok {
		return nil, os.ErrNotExist
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

func (m *memMediaStore) Delete(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.objects, key)
	return nil
}

func TestMediaStreamingAndDeleteTaskEndpoints(t *testing.T) {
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

	catStore := newMockCatalogStore()
	catSvc := catalogapp.NewService(catStore, nil, nil, nil, httpTestTokens{})
	media := &memMediaStore{
		objects: map[string][]byte{
			"outputs/ws_demo/tsk_media_1.png": []byte("\x89PNG\r\n\x1a\npng-data"),
		},
	}

	router := NewRouter(RouterConfig{
		HealthService:  healthapp.NewService("v2-test", nil),
		IAMService:     iamSvc,
		CatalogService: catSvc,
		MediaStore:     media,
		TrustedOrigins: testTrustedOrigins(t),
		SecureCookie:   false,
	})

	doReq := func(method, path, body string, cookie *http.Cookie, csrf string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		if csrf != "" {
			req.Header.Set("X-CSRF-Token", csrf)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	// Unauthenticated media access must be 401
	unauthRec := doReq(http.MethodGet, "/api/v1/media/outputs/ws_demo/tsk_media_1.png", "", nil, "")
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated media access, got %d", unauthRec.Code)
	}

	loginRec := doReq(http.MethodPost, "/api/v1/auth/login", `{"identifier":"admin@corp.test","password":"super-admin-password-2026"}`, nil, "")
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login failed: %d %s", loginRec.Code, loginRec.Body.String())
	}
	var sessionCookie *http.Cookie
	for _, c := range loginRec.Result().Cookies() {
		if c.Name == SessionCookieName {
			sessionCookie = c
		}
	}
	var sess iamapp.SessionPayload
	_ = json.Unmarshal(loginRec.Body.Bytes(), &sess)

	catStore.tasks["tsk_media_1"] = catalog.Task{
		ID:          "tsk_media_1",
		UserID:      sess.User.ID,
		WorkspaceID: "ws_demo",
		SlotCode:    "canvas.image_fast",
		Status:      catalog.TaskSucceeded,
		Result: map[string]any{
			"media_url":       "/api/v1/media/outputs/ws_demo/tsk_media_1.png",
			"storage_backend": "s3",
			"storage_key":     "outputs/ws_demo/tsk_media_1.png",
		},
	}

	// Authenticated media access streams the image and advertises Accept-Ranges
	mediaRec := doReq(http.MethodGet, "/api/v1/media/outputs/ws_demo/tsk_media_1.png", "", sessionCookie, "")
	if mediaRec.Code != http.StatusOK || !strings.HasPrefix(mediaRec.Header().Get("Content-Type"), "image/png") {
		t.Fatalf("expected 200 image/png, got %d ct=%q", mediaRec.Code, mediaRec.Header().Get("Content-Type"))
	}
	if mediaRec.Header().Get("Accept-Ranges") != "bytes" {
		t.Fatalf("expected Accept-Ranges: bytes, got %q", mediaRec.Header().Get("Accept-Ranges"))
	}

	// HTTP Range request returns 206 Partial Content
	rangeReq := httptest.NewRequest(http.MethodGet, "/api/v1/media/outputs/ws_demo/tsk_media_1.png", nil)
	rangeReq.AddCookie(sessionCookie)
	rangeReq.Header.Set("Range", "bytes=0-3")
	rangeRec := httptest.NewRecorder()
	router.ServeHTTP(rangeRec, rangeReq)
	if rangeRec.Code != http.StatusPartialContent || rangeRec.Body.String() != "\x89PNG" {
		t.Fatalf("expected 206 Partial Content with PNG header, got %d %q", rangeRec.Code, rangeRec.Body.String())
	}

	// Workspace task filtering (BUG-04)
	catStore.tasks["tsk_other_ws"] = catalog.Task{
		ID:          "tsk_other_ws",
		UserID:      sess.User.ID,
		WorkspaceID: "ws_other",
		SlotCode:    "canvas.image_fast",
		Status:      catalog.TaskSucceeded,
	}
	wsRec := doReq(http.MethodGet, "/api/v1/tasks?workspace_id=ws_demo", "", sessionCookie, "")
	if wsRec.Code != http.StatusOK || strings.Contains(wsRec.Body.String(), "tsk_other_ws") || !strings.Contains(wsRec.Body.String(), "tsk_media_1") {
		t.Fatalf("expected workspace_id=ws_demo filtering, got %d %s", wsRec.Code, wsRec.Body.String())
	}

	catStore.tasks["tsk_retry"] = catalog.Task{
		ID: "tsk_retry", UserID: sess.User.ID, WorkspaceID: "ws_demo", SlotCode: "canvas.image_fast", Status: catalog.TaskFailed,
	}
	retryRec := doReq(http.MethodPost, "/api/v1/tasks/tsk_retry/retry", "{}", sessionCookie, sess.CSRFToken)
	var retried catalog.Task
	if retryRec.Code != http.StatusOK || json.Unmarshal(retryRec.Body.Bytes(), &retried) != nil || retried.ID != "tsk_retry" || retried.Status != catalog.TaskQueued {
		t.Fatalf("expected same task queued for retry, got %d %s", retryRec.Code, retryRec.Body.String())
	}

	// Delete task deletes DB record and removes S3/blob key
	delRec := doReq(http.MethodDelete, "/api/v1/tasks/tsk_media_1", "", sessionCookie, sess.CSRFToken)
	if delRec.Code != http.StatusOK {
		t.Fatalf("DELETE /api/v1/tasks/tsk_media_1 failed: %d %s", delRec.Code, delRec.Body.String())
	}
	if _, exists := catStore.tasks["tsk_media_1"]; exists {
		t.Fatal("expected task to be deleted from store")
	}
	afterDelMedia := doReq(http.MethodGet, "/api/v1/media/outputs/ws_demo/tsk_media_1.png", "", sessionCookie, "")
	if afterDelMedia.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after deleting task media, got %d", afterDelMedia.Code)
	}
}

type httpAssetUploadStore struct {
	mu       sync.Mutex
	items    []asset.Asset
	versions map[string][]asset.AssetVersion
	sessions map[string]asset.UploadSession
	parts    map[string]map[int]asset.UploadPart
}

func newHTTPAssetUploadStore() *httpAssetUploadStore {
	return &httpAssetUploadStore{
		versions: map[string][]asset.AssetVersion{},
		sessions: map[string]asset.UploadSession{},
		parts:    map[string]map[int]asset.UploadPart{},
	}
}

func (s *httpAssetUploadStore) ListAssets(_ context.Context, wsID string) ([]asset.Asset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []asset.Asset
	for _, a := range s.items {
		if wsID == "" || a.WorkspaceID == wsID || a.ScopeLevel >= 2 {
			out = append(out, a)
		}
	}
	return out, nil
}

func (s *httpAssetUploadStore) CreateAsset(_ context.Context, a asset.Asset) (*asset.Asset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items = append(s.items, a)
	return &a, nil
}

func (s *httpAssetUploadStore) GetAssetByID(_ context.Context, id string) (*asset.Asset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.items {
		if s.items[i].ID == id {
			c := s.items[i]
			return &c, nil
		}
	}
	return nil, nil
}

func (s *httpAssetUploadStore) GetAssetByMediaKey(_ context.Context, key string) (*asset.Asset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	clean := strings.TrimPrefix(strings.TrimSpace(key), "/")
	mediaURL := "/api/v1/media/" + clean
	for i := range s.items {
		if s.items[i].StorageKey == clean || s.items[i].MediaURL == mediaURL {
			c := s.items[i]
			return &c, nil
		}
	}
	return nil, nil
}

func (s *httpAssetUploadStore) DeleteAsset(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.items[:0]
	for _, it := range s.items {
		if it.ID != id {
			next = append(next, it)
		}
	}
	s.items = next
	return nil
}

func (s *httpAssetUploadStore) CreateUploadSession(_ context.Context, sess asset.UploadSession) (*asset.UploadSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[sess.ID] = sess
	return &sess, nil
}

func (s *httpAssetUploadStore) GetUploadSession(_ context.Context, id string) (*asset.UploadSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[id]
	if !ok {
		return nil, nil
	}
	return &sess, nil
}

func (s *httpAssetUploadStore) ListUploadParts(_ context.Context, id string) ([]asset.UploadPart, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []asset.UploadPart
	for _, p := range s.parts[id] {
		out = append(out, p)
	}
	return out, nil
}

func (s *httpAssetUploadStore) UpsertUploadPart(_ context.Context, part asset.UploadPart) (*asset.UploadPart, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.parts[part.UploadID] == nil {
		s.parts[part.UploadID] = map[int]asset.UploadPart{}
	}
	s.parts[part.UploadID][part.PartNumber] = part
	return &part, nil
}

func (s *httpAssetUploadStore) UpdateUploadSessionStatus(_ context.Context, id string, st asset.UploadStatus, updatedAt time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sess, ok := s.sessions[id]; ok {
		sess.Status = st
		sess.UpdatedAt = updatedAt
		s.sessions[id] = sess
	}
	return nil
}

func (s *httpAssetUploadStore) CompleteUploadSession(_ context.Context, id string, finalAsset asset.Asset, version asset.AssetVersion) (*asset.Asset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items = append(s.items, finalAsset)
	s.versions[finalAsset.ID] = append(s.versions[finalAsset.ID], version)
	if sess, ok := s.sessions[id]; ok {
		sess.Status = asset.UploadStatusCompleted
		sess.AssetID = finalAsset.ID
		sess.AssetVersion = version.Version
		s.sessions[id] = sess
	}
	return &finalAsset, nil
}

type httpBlobAdapter struct {
	store *memMediaStore
}

func (b httpBlobAdapter) PutStream(_ context.Context, key string, r io.Reader, _ string) (assetapp.BlobObjectInfo, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return assetapp.BlobObjectInfo{}, err
	}
	b.store.mu.Lock()
	b.store.objects[key] = data
	b.store.mu.Unlock()
	return assetapp.BlobObjectInfo{Key: key, ContentType: "application/octet-stream", SizeBytes: int64(len(data))}, nil
}

func (b httpBlobAdapter) GetStream(ctx context.Context, key string) (io.ReadCloser, error) {
	return b.store.GetStream(ctx, key)
}

func (b httpBlobAdapter) Stat(_ context.Context, key string) (assetapp.BlobObjectInfo, error) {
	b.store.mu.Lock()
	defer b.store.mu.Unlock()
	data, ok := b.store.objects[key]
	if !ok {
		return assetapp.BlobObjectInfo{}, os.ErrNotExist
	}
	return assetapp.BlobObjectInfo{Key: key, SizeBytes: int64(len(data))}, nil
}

func (b httpBlobAdapter) Delete(ctx context.Context, key string) error {
	return b.store.Delete(ctx, key)
}

func TestAssetChunkedUploadAndDeleteHTTP(t *testing.T) {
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

	media := &memMediaStore{objects: map[string][]byte{}}
	assetStore := newHTTPAssetUploadStore()
	assetSvc := assetapp.NewService(assetStore, httpTestTokens{})
	assetSvc.SetBlobTransfer(httpBlobAdapter{store: media})

	router := NewRouter(RouterConfig{
		HealthService:  healthapp.NewService("v2-test", nil),
		IAMService:     iamSvc,
		AssetService:   assetSvc,
		MediaStore:     media,
		TrustedOrigins: testTrustedOrigins(t),
		SecureCookie:   false,
	})

	loginReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"identifier":"admin@corp.test","password":"super-admin-password-2026"}`))
	loginReq.Header.Set("Content-Type", "application/json")
	loginRec := httptest.NewRecorder()
	router.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login failed: %d %s", loginRec.Code, loginRec.Body.String())
	}
	var sessionCookie *http.Cookie
	for _, c := range loginRec.Result().Cookies() {
		if c.Name == SessionCookieName {
			sessionCookie = c
		}
	}
	var sess iamapp.SessionPayload
	_ = json.Unmarshal(loginRec.Body.Bytes(), &sess)

	wavBytes := append([]byte("RIFF\x24\x00\x00\x00WAVEfmt "), []byte("1234567890")...)
	initReq := httptest.NewRequest(http.MethodPost, "/api/v1/assets/uploads", strings.NewReader(fmt.Sprintf(
		`{"workspace_id":"ws_demo","scope":"self","kind":"audio","name":"人声样本","filename":"voice.wav","total_size":%d,"chunk_size":14}`,
		len(wavBytes),
	)))
	initReq.Header.Set("Content-Type", "application/json")
	initReq.Header.Set("X-CSRF-Token", sess.CSRFToken)
	initReq.AddCookie(sessionCookie)
	initRec := httptest.NewRecorder()
	router.ServeHTTP(initRec, initReq)
	if initRec.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/assets/uploads failed: %d %s", initRec.Code, initRec.Body.String())
	}
	var detail asset.UploadSessionDetail
	_ = json.Unmarshal(initRec.Body.Bytes(), &detail)

	// Upload parts 1 and 2
	for idx, chunk := range [][]byte{wavBytes[:14], wavBytes[14:]} {
		partNum := idx + 1
		putReq := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/v1/assets/uploads/%s/parts/%d", detail.Session.ID, partNum), bytes.NewReader(chunk))
		putReq.Header.Set("X-CSRF-Token", sess.CSRFToken)
		putReq.AddCookie(sessionCookie)
		putRec := httptest.NewRecorder()
		router.ServeHTTP(putRec, putReq)
		if putRec.Code != http.StatusOK {
			t.Fatalf("PUT part %d failed: %d %s", partNum, putRec.Code, putRec.Body.String())
		}
	}

	// Complete upload
	compReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/assets/uploads/%s/complete", detail.Session.ID), strings.NewReader("{}"))
	compReq.Header.Set("Content-Type", "application/json")
	compReq.Header.Set("X-CSRF-Token", sess.CSRFToken)
	compReq.AddCookie(sessionCookie)
	compRec := httptest.NewRecorder()
	router.ServeHTTP(compRec, compReq)
	if compRec.Code != http.StatusCreated {
		t.Fatalf("POST complete failed: %d %s", compRec.Code, compRec.Body.String())
	}
	var created asset.Asset
	_ = json.Unmarshal(compRec.Body.Bytes(), &created)
	if created.ContentType != "audio/wav" || !strings.HasPrefix(created.MediaURL, "/api/v1/media/assets/ws_demo/") {
		t.Fatalf("unexpected completed asset: %+v", created)
	}

	// Fetch media
	getMediaReq := httptest.NewRequest(http.MethodGet, created.MediaURL, nil)
	getMediaReq.AddCookie(sessionCookie)
	getMediaRec := httptest.NewRecorder()
	router.ServeHTTP(getMediaRec, getMediaReq)
	if getMediaRec.Code != http.StatusOK || !bytes.Equal(getMediaRec.Body.Bytes(), wavBytes) {
		t.Fatalf("expected uploaded wav bytes, got %d len=%d", getMediaRec.Code, getMediaRec.Body.Len())
	}

	// Delete asset
	delReq := httptest.NewRequest(http.MethodDelete, "/api/v1/assets/"+created.ID, nil)
	delReq.Header.Set("X-CSRF-Token", sess.CSRFToken)
	delReq.AddCookie(sessionCookie)
	delRec := httptest.NewRecorder()
	router.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("DELETE asset failed: %d %s", delRec.Code, delRec.Body.String())
	}
}

func TestWithOriginSetsVaryOriginWithoutOriginHeader(t *testing.T) {
	router := NewRouter(RouterConfig{})

	// Non-CORS request (no Origin header) must still include Vary: Origin so browser caches never reuse '*' for CORS requests.
	reqNoOrigin := httptest.NewRequest(http.MethodGet, "/api/v1/healthz", nil)
	recNoOrigin := httptest.NewRecorder()
	router.ServeHTTP(recNoOrigin, reqNoOrigin)
	if recNoOrigin.Code != http.StatusOK {
		t.Fatalf("healthz status = %d", recNoOrigin.Code)
	}
	if !strings.Contains(strings.ToLower(strings.Join(recNoOrigin.Header().Values("Vary"), ",")), "origin") {
		t.Fatalf("expected Vary: Origin even without Origin header, got %v", recNoOrigin.Header().Values("Vary"))
	}
	if got := recNoOrigin.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Fatalf("expected wildcard ACAO without Origin, got %q", got)
	}

	// CORS credentialed request echoes Origin and exposes Range headers.
	reqOrigin := httptest.NewRequest(http.MethodGet, "/api/v1/healthz", nil)
	reqOrigin.Header.Set("Origin", "http://localhost:5173")
	recOrigin := httptest.NewRecorder()
	router.ServeHTTP(recOrigin, reqOrigin)
	if got := recOrigin.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Fatalf("expected echoed ACAO, got %q", got)
	}
	if got := recOrigin.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Fatalf("expected ACAC true, got %q", got)
	}
	if !strings.Contains(recOrigin.Header().Get("Access-Control-Expose-Headers"), "Content-Range") {
		t.Fatalf("expected Content-Range exposed, got %q", recOrigin.Header().Get("Access-Control-Expose-Headers"))
	}
}

type failingPutBlobAdapter struct{}

func (failingPutBlobAdapter) PutStream(context.Context, string, io.Reader, string) (assetapp.BlobObjectInfo, error) {
	return assetapp.BlobObjectInfo{}, fmt.Errorf("dial tcp: lookup mino: no such host")
}

func (failingPutBlobAdapter) GetStream(context.Context, string) (io.ReadCloser, error) {
	return nil, os.ErrNotExist
}

func (failingPutBlobAdapter) Stat(context.Context, string) (assetapp.BlobObjectInfo, error) {
	return assetapp.BlobObjectInfo{}, os.ErrNotExist
}

func (failingPutBlobAdapter) Delete(context.Context, string) error { return nil }

func TestUploadPartBlobFailureReturnsAssetStorageErrorHTTP(t *testing.T) {
	repo := newHTTPMockRepo()
	hasher, err := crypto.NewArgon2HasherWithParams(crypto.Argon2Params{
		Memory: 4096, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32,
	})
	if err != nil {
		t.Fatal(err)
	}
	repo.seedSuperAdmin(t, hasher)

	iamSvc := iamapp.NewService(repo, hasher, httpTestTokens{}, HashSessionToken, iamapp.Config{
		SessionTTL: SessionCookieTTL,
	})
	assetStore := newHTTPAssetUploadStore()
	assetSvc := assetapp.NewService(assetStore, httpTestTokens{})
	assetSvc.SetBlobTransfer(failingPutBlobAdapter{})

	router := NewRouter(RouterConfig{
		HealthService:  healthapp.NewService("v2-test", nil),
		IAMService:     iamSvc,
		AssetService:   assetSvc,
		TrustedOrigins: testTrustedOrigins(t),
		SecureCookie:   false,
	})

	loginReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"identifier":"admin@corp.test","password":"super-admin-password-2026"}`))
	loginReq.Header.Set("Content-Type", "application/json")
	loginRec := httptest.NewRecorder()
	router.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login failed: %d %s", loginRec.Code, loginRec.Body.String())
	}
	var sessionCookie *http.Cookie
	for _, c := range loginRec.Result().Cookies() {
		if c.Name == SessionCookieName {
			sessionCookie = c
		}
	}
	var sess iamapp.SessionPayload
	_ = json.Unmarshal(loginRec.Body.Bytes(), &sess)

	initReq := httptest.NewRequest(http.MethodPost, "/api/v1/assets/uploads", strings.NewReader(
		`{"workspace_id":"ws_demo","scope":"self","kind":"image","name":"broken.png","filename":"broken.png","total_size":4,"chunk_size":4}`,
	))
	initReq.Header.Set("Content-Type", "application/json")
	initReq.Header.Set("X-CSRF-Token", sess.CSRFToken)
	initReq.AddCookie(sessionCookie)
	initRec := httptest.NewRecorder()
	router.ServeHTTP(initRec, initReq)
	if initRec.Code != http.StatusCreated {
		t.Fatalf("init failed: %d %s", initRec.Code, initRec.Body.String())
	}
	var detail asset.UploadSessionDetail
	_ = json.Unmarshal(initRec.Body.Bytes(), &detail)

	putReq := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/v1/assets/uploads/%s/parts/1", detail.Session.ID), strings.NewReader("test"))
	putReq.Header.Set("X-CSRF-Token", sess.CSRFToken)
	putReq.AddCookie(sessionCookie)
	putRec := httptest.NewRecorder()
	router.ServeHTTP(putRec, putReq)
	if putRec.Code != http.StatusInternalServerError {
		t.Fatalf("expected HTTP 500, got %d %s", putRec.Code, putRec.Body.String())
	}
	var errResp struct {
		Error struct {
			Code     string `json:"code"`
			Message  string `json:"message"`
			Category string `json:"category"`
		} `json:"error"`
	}
	if err := json.Unmarshal(putRec.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("unmarshal error body failed: %v", err)
	}
	if errResp.Error.Code != "storage_error" || errResp.Error.Category != "storage" {
		t.Fatalf("unexpected error metadata: %+v", errResp.Error)
	}
	if !strings.Contains(errResp.Error.Message, "对象存储") || strings.Contains(errResp.Error.Message, "模型与算力目录") {
		t.Fatalf("expected asset storage message without catalog cross-domain wording, got %q", errResp.Error.Message)
	}
}
