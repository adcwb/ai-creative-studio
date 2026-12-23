package agentapp

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/agentic"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

type fakeAgentCipher struct{}

func (fakeAgentCipher) Encrypt(aad, pt string) (string, error) { return "enc:" + aad + ":" + pt, nil }
func (fakeAgentCipher) Decrypt(aad, ct string) (string, error) {
	prefix := "enc:" + aad + ":"
	if len(ct) < len(prefix) {
		return "", fmt.Errorf("bad ciphertext")
	}
	return ct[len(prefix):], nil
}

type seqAgentID struct {
	mu sync.Mutex
	n  int
}

func (g *seqAgentID) NewToken() (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.n++
	return fmt.Sprintf("%016d", g.n), nil
}

type fakeAgentStore struct {
	mu         sync.Mutex
	skills     map[string]agentic.Skill
	versions   map[string][]agentic.SkillVersion
	mcps       map[string]MCPServerRecord
	threads    map[string]agentic.CopilotThread
	runs       map[string]agentic.CopilotRun
	interrupts map[string]agentic.InterruptProposal
}

func newFakeAgentStore() *fakeAgentStore {
	return &fakeAgentStore{
		skills:     map[string]agentic.Skill{},
		versions:   map[string][]agentic.SkillVersion{},
		mcps:       map[string]MCPServerRecord{},
		threads:    map[string]agentic.CopilotThread{},
		runs:       map[string]agentic.CopilotRun{},
		interrupts: map[string]agentic.InterruptProposal{},
	}
}

func (f *fakeAgentStore) CreateCopilotThread(_ context.Context, th agentic.CopilotThread) (*agentic.CopilotThread, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.threads[th.ID] = th
	cp := th
	return &cp, nil
}
func (f *fakeAgentStore) GetCopilotThread(_ context.Context, id string) (*agentic.CopilotThread, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	th, ok := f.threads[id]
	if !ok {
		return nil, agentic.NewError(404, "not_found", "thread not found")
	}
	cp := th
	for _, r := range f.runs {
		if r.ThreadID == id {
			cp.RunCount++
			cp.LastPrompt = r.Prompt
		}
	}
	return &cp, nil
}
func (f *fakeAgentStore) ListCopilotThreads(_ context.Context, userID, wsID string, limit int) ([]agentic.CopilotThread, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]agentic.CopilotThread, 0)
	for _, th := range f.threads {
		if th.UserID != userID || (wsID != "" && th.WorkspaceID != wsID) {
			continue
		}
		cp := th
		for _, r := range f.runs {
			if r.ThreadID == th.ID {
				cp.RunCount++
				cp.LastPrompt = r.Prompt
			}
		}
		out = append(out, cp)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out, nil
}
func (f *fakeAgentStore) UpdateCopilotThread(_ context.Context, id, title, skillSlug string, updatedAt time.Time) (*agentic.CopilotThread, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	th, ok := f.threads[id]
	if !ok {
		return nil, agentic.NewError(404, "not_found", "thread not found")
	}
	th.Title = title
	th.SkillSlug = skillSlug
	th.UpdatedAt = updatedAt
	f.threads[id] = th
	cp := th
	return &cp, nil
}
func (f *fakeAgentStore) DeleteCopilotThread(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.threads[id]; !ok {
		return agentic.NewError(404, "not_found", "thread not found")
	}
	delete(f.threads, id)
	for rid, r := range f.runs {
		if r.ThreadID == id {
			delete(f.runs, rid)
		}
	}
	return nil
}
func (f *fakeAgentStore) ListCopilotRunsByThread(_ context.Context, threadID string, limit int) ([]agentic.CopilotRun, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]agentic.CopilotRun, 0)
	for _, r := range f.runs {
		if r.ThreadID == threadID {
			out = append(out, r)
		}
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (f *fakeAgentStore) ListSkills(context.Context) ([]agentic.Skill, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []agentic.Skill
	for _, sk := range f.skills {
		out = append(out, sk)
	}
	return out, nil
}
func (f *fakeAgentStore) GetSkill(_ context.Context, id string) (*agentic.Skill, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	sk, ok := f.skills[id]
	if !ok {
		return nil, agentic.NewError(404, "not_found", "skill not found")
	}
	return &sk, nil
}
func (f *fakeAgentStore) GetSkillBySlug(_ context.Context, slug string) (*agentic.Skill, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, sk := range f.skills {
		if sk.Slug == slug {
			cp := sk
			return &cp, nil
		}
	}
	return nil, agentic.NewError(404, "not_found", "skill not found")
}
func (f *fakeAgentStore) CreateSkillWithVersion(_ context.Context, sk agentic.Skill, v agentic.SkillVersion) (*agentic.Skill, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	sk.ActiveVersion = &v
	f.skills[sk.ID] = sk
	f.versions[sk.ID] = append(f.versions[sk.ID], v)
	return &sk, nil
}
func (f *fakeAgentStore) PublishSkillVersion(_ context.Context, v agentic.SkillVersion) (*agentic.Skill, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	sk := f.skills[v.SkillID]
	sk.ActiveVersionID = &v.ID
	sk.ActiveVersion = &v
	f.skills[sk.ID] = sk
	f.versions[sk.ID] = append(f.versions[sk.ID], v)
	return &sk, nil
}
func (f *fakeAgentStore) ListSkillVersions(_ context.Context, skillID string) ([]agentic.SkillVersion, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.versions[skillID], nil
}
func (f *fakeAgentStore) ListMCPServers(context.Context) ([]MCPServerRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []MCPServerRecord
	for _, m := range f.mcps {
		out = append(out, m)
	}
	return out, nil
}
func (f *fakeAgentStore) GetMCPServer(_ context.Context, id string) (*MCPServerRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	m, ok := f.mcps[id]
	if !ok {
		return nil, agentic.NewError(404, "not_found", "mcp not found")
	}
	return &m, nil
}
func (f *fakeAgentStore) CreateMCPServer(_ context.Context, rec MCPServerRecord) (*MCPServerRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.mcps[rec.ID] = rec
	return &rec, nil
}
func (f *fakeAgentStore) UpdateMCPServer(_ context.Context, rec MCPServerRecord) (*MCPServerRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.mcps[rec.ID] = rec
	return &rec, nil
}
func (f *fakeAgentStore) DeleteMCPServer(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.mcps, id)
	return nil
}
func (f *fakeAgentStore) UpdateMCPProbe(_ context.Context, id string, at time.Time, st string, tools []agentic.MCPToolDescriptor) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	m := f.mcps[id]
	m.LastProbeAt = &at
	m.LastProbeState = st
	m.DiscoveredTools = tools
	f.mcps[id] = m
	return nil
}
func (f *fakeAgentStore) CreateCopilotRun(_ context.Context, run agentic.CopilotRun) (*agentic.CopilotRun, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.runs[run.ID] = run
	return &run, nil
}
func (f *fakeAgentStore) GetCopilotRun(_ context.Context, id string) (*agentic.CopilotRun, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.runs[id]
	if !ok {
		return nil, agentic.NewError(404, "not_found", "run not found")
	}
	return &r, nil
}
func (f *fakeAgentStore) ListCopilotRuns(_ context.Context, userID string, _ int) ([]agentic.CopilotRun, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []agentic.CopilotRun
	for _, r := range f.runs {
		if r.UserID == userID {
			out = append(out, r)
		}
	}
	return out, nil
}
func (f *fakeAgentStore) UpdateCopilotRunState(_ context.Context, runID string, st agentic.RunStatus, ev []agentic.CopilotEvent, out, errCode string, updated time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	r := f.runs[runID]
	r.Status = st
	r.Events = ev
	r.OutputText = out
	r.ErrorCode = errCode
	r.UpdatedAt = updated
	f.runs[runID] = r
	return nil
}
func (f *fakeAgentStore) CreateInterrupt(_ context.Context, prop agentic.InterruptProposal) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.interrupts[prop.RunID+":"+prop.CheckpointID] = prop
	return nil
}
func (f *fakeAgentStore) GetInterruptByCheckpoint(_ context.Context, runID, chk string) (*agentic.InterruptProposal, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.interrupts[runID+":"+chk]
	if !ok {
		return nil, agentic.NewError(404, "not_found", "interrupt not found")
	}
	return &p, nil
}
func (f *fakeAgentStore) DecideInterrupt(_ context.Context, intID string, st agentic.InterruptStatus, actor, note string, at time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for k, p := range f.interrupts {
		if p.ID == intID {
			p.Status = st
			p.DecidedBy = actor
			p.DecisionNote = note
			p.DecidedAt = &at
			f.interrupts[k] = p
			return nil
		}
	}
	return agentic.NewError(404, "not_found", "interrupt not found")
}

type fakeRuntime struct{}

func (fakeRuntime) Execute(_ context.Context, spec RunExecutionSpec, emit func(agentic.CopilotEvent) error) (RunOutcome, error) {
	_ = emit(agentic.CopilotEvent{Type: "status", Step: "skill_loaded", Text: spec.Run.SkillSlug})
	return RunOutcome{
		Status:     agentic.RunInterrupted,
		OutputText: "准备批量改写分镜",
		Interrupt: &agentic.InterruptProposal{
			ToolName: "batch_update_storyboard",
			Title:    "确认写入 6 条分镜建议",
			Summary:  "将更新第 1 集 6 个分镜卡的景别与情绪字段",
			Proposal: map[string]any{"count": 6},
		},
	}, nil
}

func (fakeRuntime) Resume(_ context.Context, _ RunExecutionSpec, prop agentic.InterruptProposal, _ string, emit func(agentic.CopilotEvent) error) (RunOutcome, error) {
	_ = emit(agentic.CopilotEvent{Type: "tool_result", ToolName: prop.ToolName, ToolResult: map[string]any{"updated": 6}})
	return RunOutcome{Status: agentic.RunCompleted, OutputText: "已完成 6 条分镜更新"}, nil
}

func TestAgentService_SkillInterruptResumeAndReject(t *testing.T) {
	ctx := context.Background()
	svc := NewService(newFakeAgentStore(), fakeAgentCipher{}, nil, fakeRuntime{}, &seqAgentID{})
	admin := iam.SubjectContext{UserID: "usr_admin", Access: iam.EffectiveAccess{IsSuperAdmin: true, PermissionSet: map[string]bool{"avatar:studio:full_control": true}}}
	designer := iam.SubjectContext{UserID: "usr_des", PrimaryDeptID: "dept_1", Access: iam.EffectiveAccess{PermissionSet: map[string]bool{PermissionSkillExecute: true}}}

	_, err := svc.CreateSkill(ctx, admin, CreateSkillInput{
		Slug:          "storyboard-pro",
		SkillMarkdown: "---\nname: 导演分镜助手\ndescription: 拆解十要素分镜\ntools: [batch_update_storyboard]\n---\n\n# 指令\n拆解分镜",
	})
	if err != nil {
		t.Fatalf("CreateSkill failed: %v", err)
	}

	// Start run -> hits Interrupt
	run, err := svc.StartCopilotRun(ctx, designer, StartCopilotRunInput{
		WorkspaceID:  "ws_1",
		StudioDomain: "drama",
		SkillSlug:    "storyboard-pro",
		Prompt:       "帮我拆解第一集",
	}, nil)
	if err != nil {
		t.Fatalf("StartCopilotRun failed: %v", err)
	}
	if run.Status != agentic.RunInterrupted || run.PendingInterrupt == nil {
		t.Fatalf("expected interrupted run, got %#v", run)
	}
	chk := run.PendingInterrupt.CheckpointID

	// Resume succeeds
	resumed, err := svc.ResumeCopilotRun(ctx, designer, run.ID, ResumeCopilotRunInput{CheckpointID: chk}, nil, nil)
	if err != nil || resumed.Status != agentic.RunCompleted {
		t.Fatalf("expected completed after resume, got status=%v err=%v", resumed, err)
	}

	// Second resume on same checkpoint rejected with 409 interrupt_not_pending
	if _, err := svc.ResumeCopilotRun(ctx, designer, run.ID, ResumeCopilotRunInput{CheckpointID: chk}, nil, nil); err == nil {
		t.Fatal("expected duplicate resume error")
	}

	// Second run -> Reject flow
	run2, err := svc.StartCopilotRun(ctx, designer, StartCopilotRunInput{
		WorkspaceID: "ws_1",
		SkillSlug:   "storyboard-pro",
		Prompt:      "再来一次",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	rejected, err := svc.RejectCopilotRun(ctx, designer, run2.ID, ResumeCopilotRunInput{CheckpointID: run2.PendingInterrupt.CheckpointID})
	if err != nil || rejected.Status != agentic.RunRejected {
		t.Fatalf("expected rejected run, got %v err=%v", rejected, err)
	}

	// Verify ResourceMCPServer grant enforcement filters denied MCP servers
	if _, err := svc.CreateMCPServer(ctx, admin, CreateMCPServerInput{
		ServerCode:  "restricted-mcp",
		DisplayName: "Restricted MCP",
		Transport:   agentic.MCPStreamableHTTP,
		EndpointURL: "https://mcp.internal/rpc",
	}); err != nil {
		t.Fatalf("CreateMCPServer failed: %v", err)
	}
	deniedActor := iam.SubjectContext{
		UserID: "usr_limited",
		Access: iam.EffectiveAccess{
			PermissionSet: map[string]bool{PermissionSkillExecute: true},
			ResourceGrants: []iam.RoleResourceGrant{
				{ResourceType: iam.ResourceMCPServer, ResourceKey: "restricted-mcp", Effect: iam.GrantDeny},
			},
		},
	}
	visibleMCPs, err := svc.ListMCPServers(ctx, deniedActor, false, []string{"designer"})
	if err != nil || len(visibleMCPs) != 0 {
		t.Fatalf("expected denied MCP server to be filtered out, got %#v err=%v", visibleMCPs, err)
	}
}

func TestCopilotImageAttachmentsValidationAndPersistence(t *testing.T) {
	ctx := context.Background()
	svc := NewService(newFakeAgentStore(), fakeAgentCipher{}, nil, fakeRuntime{}, &seqAgentID{})

	designer := iam.SubjectContext{
		UserID:        "usr_img_1",
		PrimaryDeptID: "dept_design",
		Access:        iam.EffectiveAccess{PermissionSet: map[string]bool{PermissionSkillExecute: true}},
	}

	// Image-only submission is accepted and persisted inside inputs_json.images
	run, err := svc.StartCopilotRun(ctx, designer, StartCopilotRunInput{
		WorkspaceID:  "ws_img",
		StudioDomain: "image",
		Images: []agentic.CopilotImageAttachment{
			{URL: "/api/v1/media/assets/ws_img/sample.png", Name: "sample.png", MimeType: "image/png"},
		},
	}, nil)
	if err != nil {
		t.Fatalf("image-only StartCopilotRun failed: %v", err)
	}
	if run.Prompt == "" {
		t.Fatal("expected default prompt when submitting images with empty prompt")
	}
	persisted := agentic.ExtractCopilotImages(run.Inputs)
	if len(persisted) != 1 || persisted[0].URL != "/api/v1/media/assets/ws_img/sample.png" {
		t.Fatalf("expected persisted images in run.Inputs, got %+v", persisted)
	}

	// Reject > 4 images
	_, err = svc.StartCopilotRun(ctx, designer, StartCopilotRunInput{
		WorkspaceID: "ws_img",
		Prompt:      "analyze",
		Images: []agentic.CopilotImageAttachment{
			{URL: "https://example.com/1.png"},
			{URL: "https://example.com/2.png"},
			{URL: "https://example.com/3.png"},
			{URL: "https://example.com/4.png"},
			{URL: "https://example.com/5.png"},
		},
	}, nil)
	var agErr *agentic.Error
	if !errors.As(err, &agErr) || agErr.HTTPStatus != 400 {
		t.Fatalf("expected 400 validation error for >4 images, got %v", err)
	}
}

type completingRuntime struct{}

func (completingRuntime) Execute(_ context.Context, _ RunExecutionSpec, _ func(agentic.CopilotEvent) error) (RunOutcome, error) {
	return RunOutcome{Status: agentic.RunCompleted, OutputText: "ok"}, nil
}

func (completingRuntime) Resume(_ context.Context, _ RunExecutionSpec, _ agentic.InterruptProposal, _ string, _ func(agentic.CopilotEvent) error) (RunOutcome, error) {
	return RunOutcome{Status: agentic.RunCompleted, OutputText: "ok"}, nil
}

func TestCopilotCrossDomainHistoryContinuation(t *testing.T) {
	ctx := context.Background()
	svc := NewService(newFakeAgentStore(), fakeAgentCipher{}, nil, completingRuntime{}, &seqAgentID{})

	designer := iam.SubjectContext{
		UserID:        "usr_cross_1",
		PrimaryDeptID: "dept_design",
		Access:        iam.EffectiveAccess{PermissionSet: map[string]bool{PermissionSkillExecute: true}},
	}
	otherUser := iam.SubjectContext{
		UserID:        "usr_cross_2",
		PrimaryDeptID: "dept_design",
		Access:        iam.EffectiveAccess{PermissionSet: map[string]bool{PermissionSkillExecute: true}},
	}

	first, err := svc.StartCopilotRun(ctx, designer, StartCopilotRunInput{
		WorkspaceID:  "ws_1",
		StudioDomain: "home",
		Prompt:       "先帮我规划海报风格",
	}, nil)
	if err != nil {
		t.Fatalf("first StartCopilotRun failed: %v", err)
	}

	// Continuing in another studio page (/studio/image) within the same workspace must succeed.
	second, err := svc.StartCopilotRun(ctx, designer, StartCopilotRunInput{
		WorkspaceID:   "ws_1",
		StudioDomain:  "image",
		Prompt:        "按这个风格生成日历版",
		HistoryRunIDs: []string{first.ID},
	}, nil)
	if err != nil || second.StudioDomain != "image" {
		t.Fatalf("expected cross-page continuation in same workspace to succeed, got %v err=%v", second, err)
	}

	// Cross-workspace continuation must still be rejected.
	_, err = svc.StartCopilotRun(ctx, designer, StartCopilotRunInput{
		WorkspaceID:   "ws_2",
		StudioDomain:  "image",
		Prompt:        "跨空间续接",
		HistoryRunIDs: []string{first.ID},
	}, nil)
	var agErr *agentic.Error
	if !errors.As(err, &agErr) || agErr.HTTPStatus != 400 {
		t.Fatalf("expected 400 invalid_input for cross-workspace history, got %v", err)
	}

	// Cross-user continuation must still be rejected.
	_, err = svc.StartCopilotRun(ctx, otherUser, StartCopilotRunInput{
		WorkspaceID:   "ws_1",
		StudioDomain:  "image",
		Prompt:        "跨用户续接",
		HistoryRunIDs: []string{first.ID},
	}, nil)
	if !errors.As(err, &agErr) || agErr.HTTPStatus != 400 {
		t.Fatalf("expected 400 invalid_input for cross-user history, got %v", err)
	}
}

type capturingHistoryRuntime struct {
	lastHistoryLen int
}

func (c *capturingHistoryRuntime) Execute(_ context.Context, spec RunExecutionSpec, _ func(agentic.CopilotEvent) error) (RunOutcome, error) {
	c.lastHistoryLen = len(spec.History)
	return RunOutcome{Status: agentic.RunCompleted, OutputText: "ok"}, nil
}

func (c *capturingHistoryRuntime) Resume(_ context.Context, _ RunExecutionSpec, _ agentic.InterruptProposal, _ string, _ func(agentic.CopilotEvent) error) (RunOutcome, error) {
	return RunOutcome{Status: agentic.RunCompleted, OutputText: "ok"}, nil
}

func TestCopilotThreadLifecycleAndAutoHistory(t *testing.T) {
	ctx := context.Background()
	rt := &capturingHistoryRuntime{}
	svc := NewService(newFakeAgentStore(), fakeAgentCipher{}, nil, rt, &seqAgentID{})
	userA := iam.SubjectContext{UserID: "usr_a", PrimaryDeptID: "d1", Access: iam.EffectiveAccess{PermissionSet: map[string]bool{PermissionSkillExecute: true}}}
	userB := iam.SubjectContext{UserID: "usr_b", PrimaryDeptID: "d1", Access: iam.EffectiveAccess{PermissionSet: map[string]bool{PermissionSkillExecute: true}}}

	r1, err := svc.StartCopilotRun(ctx, userA, StartCopilotRunInput{
		WorkspaceID: "ws_t",
		Prompt:      "创建二十四节气第1集",
	}, nil)
	if err != nil || r1.ThreadID == "" {
		t.Fatalf("expected auto-created thread_id, got r1=%+v err=%v", r1, err)
	}

	r2, err := svc.StartCopilotRun(ctx, userA, StartCopilotRunInput{
		WorkspaceID: "ws_t",
		ThreadID:    r1.ThreadID,
		Prompt:      "继续生成第2集",
	}, nil)
	if err != nil || r2.ThreadID != r1.ThreadID || rt.lastHistoryLen != 1 {
		t.Fatalf("expected second run to attach thread and auto-load 1 history turn, got r2=%+v histLen=%d err=%v", r2, rt.lastHistoryLen, err)
	}

	threads, err := svc.ListCopilotThreads(ctx, userA, "ws_t", 20)
	if err != nil || len(threads) != 1 || threads[0].RunCount != 2 {
		t.Fatalf("expected 1 thread with 2 runs, got %+v err=%v", threads, err)
	}
	renamed, err := svc.RenameCopilotThread(ctx, userA, r1.ThreadID, "春分奇遇导演对话")
	if err != nil || renamed.Title != "春分奇遇导演对话" {
		t.Fatalf("rename failed: %+v err=%v", renamed, err)
	}
	// Cross-user isolation
	if _, _, err := svc.GetCopilotThread(ctx, userB, r1.ThreadID); err == nil {
		t.Fatal("expected userB forbidden from reading userA thread")
	}
	if err := svc.DeleteCopilotThread(ctx, userB, r1.ThreadID); err == nil {
		t.Fatal("expected userB forbidden from deleting userA thread")
	}
	if err := svc.DeleteCopilotThread(ctx, userA, r1.ThreadID); err != nil {
		t.Fatalf("delete thread failed: %v", err)
	}
	after, _ := svc.ListCopilotThreads(ctx, userA, "ws_t", 20)
	if len(after) != 0 {
		t.Fatalf("expected 0 threads after delete, got %+v", after)
	}
}
