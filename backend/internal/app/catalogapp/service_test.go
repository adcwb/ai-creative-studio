package catalogapp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

type fakeCipher struct{}

func (fakeCipher) Encrypt(aad, pt string) (string, error) { return "enc:" + aad + ":" + pt, nil }
func (fakeCipher) Decrypt(aad, ct string) (string, error) {
	prefix := "enc:" + aad + ":"
	if len(ct) < len(prefix) || ct[:len(prefix)] != prefix {
		return "", errors.New("bad aad")
	}
	return ct[len(prefix):], nil
}

type seqIDGen struct {
	mu sync.Mutex
	n  int
}

func (g *seqIDGen) NewToken() (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.n++
	return fmt.Sprintf("%016d", g.n), nil
}

type fakeStore struct {
	mu        sync.Mutex
	providers map[string]ProviderRecord
	nodes     map[string]catalog.ComputeNode
	models    map[string]catalog.Model
	caps      map[string]catalog.ModelCapability
	slots     map[string]catalog.SlotBinding
	tasks     map[string]catalog.Task
	usage     []catalog.UsageRecord
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		providers: map[string]ProviderRecord{},
		nodes:     map[string]catalog.ComputeNode{},
		models:    map[string]catalog.Model{},
		caps:      map[string]catalog.ModelCapability{},
		slots: map[string]catalog.SlotBinding{
			"canvas.image_hq": {
				SlotCode:    "canvas.image_hq",
				DisplayName: "高清生图",
				Modality:    catalog.ModalityImageGeneration,
			},
			"avatar.lipsync_hd": {
				SlotCode:    "avatar.lipsync_hd",
				DisplayName: "数字人",
				Modality:    catalog.ModalityAvatarLipsync,
			},
		},
		tasks: map[string]catalog.Task{},
	}
}

func (f *fakeStore) ListProviders(context.Context) ([]ProviderRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []ProviderRecord
	for _, p := range f.providers {
		out = append(out, p)
	}
	return out, nil
}
func (f *fakeStore) GetProvider(_ context.Context, id string) (*ProviderRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.providers[id]
	if !ok {
		return nil, catalog.ErrNotFound("provider not found")
	}
	return &p, nil
}
func (f *fakeStore) CreateProvider(_ context.Context, rec ProviderRecord) (*ProviderRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.providers[rec.ID] = rec
	return &rec, nil
}
func (f *fakeStore) UpdateProvider(_ context.Context, rec ProviderRecord) (*ProviderRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.providers[rec.ID] = rec
	return &rec, nil
}
func (f *fakeStore) DeleteProvider(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.providers, id)
	return nil
}
func (f *fakeStore) UpdateProviderProbe(_ context.Context, id string, at time.Time, status string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := f.providers[id]
	p.LastProbeAt = &at
	p.LastProbeState = status
	f.providers[id] = p
	return nil
}
func (f *fakeStore) ListComputeNodes(context.Context) ([]catalog.ComputeNode, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []catalog.ComputeNode
	for _, n := range f.nodes {
		out = append(out, n)
	}
	return out, nil
}
func (f *fakeStore) GetComputeNode(_ context.Context, id string) (*catalog.ComputeNode, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n, ok := f.nodes[id]
	if !ok {
		return nil, catalog.ErrNotFound("node not found")
	}
	return &n, nil
}
func (f *fakeStore) CreateComputeNode(_ context.Context, n catalog.ComputeNode) (*catalog.ComputeNode, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nodes[n.ID] = n
	return &n, nil
}
func (f *fakeStore) UpdateComputeNode(_ context.Context, n catalog.ComputeNode) (*catalog.ComputeNode, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nodes[n.ID] = n
	return &n, nil
}
func (f *fakeStore) RecordNodeHeartbeat(_ context.Context, id string, gpu map[string]any, leases *int, st catalog.NodeStatus, now time.Time) (*catalog.ComputeNode, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := f.nodes[id]
	if gpu != nil {
		n.GPUInfo = gpu
	}
	if leases != nil {
		n.ActiveLeases = *leases
	}
	n.Status = st
	n.LastHeartbeatAt = &now
	f.nodes[id] = n
	return &n, nil
}
func (f *fakeStore) ListModels(context.Context) ([]catalog.Model, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []catalog.Model
	for _, m := range f.models {
		m.Capabilities = nil
		for _, c := range f.caps {
			if c.ModelID == m.ID {
				m.Capabilities = append(m.Capabilities, c)
			}
		}
		out = append(out, m)
	}
	return out, nil
}
func (f *fakeStore) GetModel(_ context.Context, id string) (*catalog.Model, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	m, ok := f.models[id]
	if !ok {
		return nil, catalog.ErrNotFound("model not found")
	}
	return &m, nil
}
func (f *fakeStore) CreateModel(_ context.Context, m catalog.Model) (*catalog.Model, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.models[m.ID] = m
	return &m, nil
}
func (f *fakeStore) UpdateModel(_ context.Context, m catalog.Model) (*catalog.Model, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.models[m.ID] = m
	return &m, nil
}
func (f *fakeStore) UpsertCapability(_ context.Context, cap catalog.ModelCapability) (*catalog.ModelCapability, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.caps[cap.ID] = cap
	return &cap, nil
}
func (f *fakeStore) GetCapability(_ context.Context, id string) (*catalog.ModelCapability, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.caps[id]
	if !ok {
		return nil, catalog.ErrNotFound("capability not found")
	}
	return &c, nil
}
func (f *fakeStore) ListSlotBindings(context.Context) ([]catalog.SlotBinding, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []catalog.SlotBinding
	for _, b := range f.slots {
		out = append(out, b)
	}
	return out, nil
}
func (f *fakeStore) GetSlotBinding(_ context.Context, slotCode string) (*catalog.SlotBinding, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, ok := f.slots[slotCode]
	if !ok {
		return nil, catalog.ErrNotFound("slot not found")
	}
	return &b, nil
}
func (f *fakeStore) UpdateSlotBinding(_ context.Context, b catalog.SlotBinding) (*catalog.SlotBinding, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.slots[b.SlotCode] = b
	return &b, nil
}
func payloadDigest(v map[string]any) string {
	raw, _ := json.Marshal(v)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
func (f *fakeStore) EnqueueTask(_ context.Context, rec EnqueueTaskRecord) (*catalog.Task, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, existing := range f.tasks {
		if existing.UserID == rec.UserID && existing.IdempotencyKey == rec.IdempotencyKey {
			if payloadDigest(existing.Payload) != payloadDigest(rec.Payload) || existing.SlotCode != rec.SlotCode {
				return nil, false, catalog.ErrConflict("idempotency_conflict", "幂等键与已有任务参数不一致")
			}
			cp := existing
			return &cp, false, nil
		}
	}
	var capPtr *string
	if rec.CapabilityID != "" {
		capID := rec.CapabilityID
		capPtr = &capID
	}
	now := time.Now().UTC()
	t := catalog.Task{
		ID:             rec.ID,
		IdempotencyKey: rec.IdempotencyKey,
		UserID:         rec.UserID,
		DeptID:         rec.DeptID,
		GroupID:        rec.GroupID,
		WorkspaceID:    rec.WorkspaceID,
		SlotCode:       rec.SlotCode,
		CapabilityID:   capPtr,
		NodeID:         rec.NodeID,
		Status:         catalog.TaskQueued,
		Priority:       rec.Priority,
		Payload:        rec.Payload,
		MaxAttempts:    rec.MaxAttempts,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	f.tasks[t.ID] = t
	return &t, true, nil
}
func (f *fakeStore) GetTask(_ context.Context, id string) (*catalog.Task, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	t, ok := f.tasks[id]
	if !ok {
		return nil, catalog.ErrNotFound("task not found")
	}
	return &t, nil
}
func (f *fakeStore) ListTasks(_ context.Context, userFilter, workspaceFilter, statusFilter string, _ int) ([]catalog.Task, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []catalog.Task
	for _, t := range f.tasks {
		if userFilter != "" && t.UserID != userFilter {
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
func (f *fakeStore) CancelTask(_ context.Context, id, _ string, _ bool) (*catalog.Task, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	t := f.tasks[id]
	t.Status = catalog.TaskCancelled
	f.tasks[id] = t
	return &t, nil
}

func (f *fakeStore) RetryTask(_ context.Context, id, _ string, _ bool) (*catalog.Task, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	t := f.tasks[id]
	t.Status = catalog.TaskQueued
	f.tasks[id] = t
	return &t, nil
}
func (f *fakeStore) DeleteTask(_ context.Context, id, userID string, isAdmin bool) (*catalog.Task, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	t, ok := f.tasks[id]
	if !ok {
		return nil, catalog.ErrNotFound("任务不存在")
	}
	if !isAdmin && t.UserID != userID {
		return nil, iam.NewError(403, "permission_denied", "无权删除其他成员的异步任务")
	}
	delete(f.tasks, id)
	return &t, nil
}
func (f *fakeStore) ClaimNextTask(_ context.Context, leaseToken string, ttl time.Duration, now time.Time) (*catalog.Task, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for id, t := range f.tasks {
		if t.Status == catalog.TaskQueued {
			exp := now.Add(ttl)
			t.Status = catalog.TaskLeased
			t.LeaseToken = leaseToken
			t.LeaseExpiresAt = &exp
			t.Attempt++
			f.tasks[id] = t
			return &t, nil
		}
	}
	return nil, nil
}
func (f *fakeStore) RenewTaskLease(_ context.Context, taskID, leaseToken string, ttl time.Duration, now time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	t, ok := f.tasks[taskID]
	if !ok || t.LeaseToken != leaseToken {
		return catalog.ErrConflict("version_conflict", "租约已失效")
	}
	exp := now.Add(ttl)
	t.LeaseExpiresAt = &exp
	f.tasks[taskID] = t
	return nil
}
func (f *fakeStore) CompleteTask(_ context.Context, input CompleteTaskInput, now time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	t, ok := f.tasks[input.TaskID]
	if !ok || t.LeaseToken != input.LeaseToken || (t.Status != catalog.TaskLeased && t.Status != catalog.TaskRunning) {
		return catalog.ErrConflict("version_conflict", "租约 Token 校验失败，拒绝陈旧提交")
	}
	if input.Succeeded {
		t.Status = catalog.TaskSucceeded
		t.Result = input.Result
	} else {
		t.Status = catalog.TaskFailed
		t.ErrorCode = input.ErrorCode
		t.ErrorMessage = input.ErrorMessage
	}
	t.CompletedAt = &now
	f.tasks[input.TaskID] = t
	f.usage = append(f.usage, input.Usage)
	return nil
}
func (f *fakeStore) ReclaimExpiredLeases(_ context.Context, now time.Time) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	count := 0
	for id, t := range f.tasks {
		if (t.Status == catalog.TaskLeased || t.Status == catalog.TaskRunning) && t.LeaseExpiresAt != nil && t.LeaseExpiresAt.Before(now) {
			if t.Attempt >= t.MaxAttempts {
				t.Status = catalog.TaskFailed
				t.ErrorCode = "worker_failed"
			} else {
				t.Status = catalog.TaskQueued
			}
			t.LeaseToken = ""
			t.LeaseExpiresAt = nil
			f.tasks[id] = t
			count++
		}
	}
	return count, nil
}
func (f *fakeStore) ListUsageSummaries(context.Context, string) ([]catalog.UsageSummary, error) {
	return nil, nil
}

func TestCatalogService_PreflightHotSwapIdempotencyAndLeaseFencing(t *testing.T) {
	ctx := context.Background()
	store := newFakeStore()
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	svc := NewService(store, fakeCipher{}, nil, nil, &seqIDGen{})
	svc.now = func() time.Time { return now }

	admin := iam.SubjectContext{
		UserID: "usr_admin",
		Access: iam.EffectiveAccess{IsSuperAdmin: true, PermissionSet: map[string]bool{"avatar:studio:full_control": true}},
	}
	designer := iam.SubjectContext{
		UserID:        "usr_des",
		PrimaryDeptID: "dept_visual",
		Access: iam.EffectiveAccess{
			PermissionSet: map[string]bool{PermissionCatalogExecute: true},
		},
	}

	prov, err := svc.CreateProvider(ctx, admin, CreateProviderInput{
		ProviderCode: "openai-corp",
		DisplayName:  "Corp Gateway",
		Protocol:     catalog.ProtocolOpenAIChat,
		BaseURL:      "https://llm.internal/v1",
		APIKey:       "sk-secret-123",
	})
	if err != nil {
		t.Fatalf("CreateProvider failed: %v", err)
	}
	if !prov.HasCredential {
		t.Fatal("expected HasCredential=true")
	}

	m1, err := svc.CreateModel(ctx, admin, CreateModelInput{ProviderID: prov.ID, ModelCode: "flux-pro", DisplayName: "Flux Pro"})
	if err != nil {
		t.Fatalf("CreateModel failed: %v", err)
	}
	cap1, err := svc.UpsertCapability(ctx, admin, m1.ID, UpsertCapabilityInput{
		Modality: catalog.ModalityImageGeneration,
		Spec: catalog.CapabilitySpec{
			AspectRatios:       []string{"1:1", "16:9"},
			Resolutions:        []string{"1K", "2K"},
			MaxReferenceImages: 2,
			MaxPromptChars:     100,
		},
	})
	if err != nil {
		t.Fatalf("UpsertCapability failed: %v", err)
	}

	// Bind slot
	if _, err := svc.UpdateSlotBinding(ctx, admin, "canvas.image_hq", UpdateSlotBindingInput{
		PrimaryCapabilityID: &cap1.ID,
	}); err != nil {
		t.Fatalf("UpdateSlotBinding failed: %v", err)
	}

	// 1) Pre-flight violation blocked with 400 capability_constraint_violation
	_, _, err = svc.SubmitTask(ctx, designer, SubmitTaskInput{
		IdempotencyKey: "idem-bad",
		WorkspaceID:    "ws_1",
		SlotCode:       "canvas.image_hq",
		Params:         catalog.TaskRequestParams{Prompt: "a poster", AspectRatio: "21:9"},
	})
	var catErr *catalog.Error
	if !errors.As(err, &catErr) || catErr.Code != "capability_constraint_violation" {
		t.Fatalf("expected capability_constraint_violation, got %v", err)
	}

	// 2) Non-super_admin cannot submit avatar slot task
	_, _, err = svc.SubmitTask(ctx, designer, SubmitTaskInput{
		IdempotencyKey: "idem-avatar",
		WorkspaceID:    "ws_1",
		SlotCode:       "avatar.lipsync_hd",
	})
	var iamErr *iam.Error
	if !errors.As(err, &iamErr) || iamErr.HTTPStatus != 403 {
		t.Fatalf("expected 403 for non-admin avatar slot, got %v", err)
	}

	// 3) Valid task + idempotency replay + mismatch conflict
	t1, created, err := svc.SubmitTask(ctx, designer, SubmitTaskInput{
		IdempotencyKey: "idem-ok",
		WorkspaceID:    "ws_1",
		SlotCode:       "canvas.image_hq",
		Params:         catalog.TaskRequestParams{Prompt: "brand kv", AspectRatio: "16:9"},
	})
	if err != nil || !created {
		t.Fatalf("expected task created, got %v / %v", t1, err)
	}
	t1Replay, createdReplay, err := svc.SubmitTask(ctx, designer, SubmitTaskInput{
		IdempotencyKey: "idem-ok",
		WorkspaceID:    "ws_1",
		SlotCode:       "canvas.image_hq",
		Params:         catalog.TaskRequestParams{Prompt: "brand kv", AspectRatio: "16:9"},
	})
	if err != nil || createdReplay || t1Replay.ID != t1.ID {
		t.Fatalf("expected idempotent hit, got id=%v created=%v err=%v", t1Replay, createdReplay, err)
	}
	if _, _, err := svc.SubmitTask(ctx, designer, SubmitTaskInput{
		IdempotencyKey: "idem-ok",
		WorkspaceID:    "ws_1",
		SlotCode:       "canvas.image_hq",
		Params:         catalog.TaskRequestParams{Prompt: "changed", AspectRatio: "16:9"},
	}); err == nil {
		t.Fatal("expected idempotency conflict for changed payload")
	}

	// 4) Hot swap slot binding -> next task immediately routes to cap2
	m2, _ := svc.CreateModel(ctx, admin, CreateModelInput{ProviderID: prov.ID, ModelCode: "seedream-4", DisplayName: "SeeDream 4"})
	cap2, _ := svc.UpsertCapability(ctx, admin, m2.ID, UpsertCapabilityInput{
		Modality: catalog.ModalityImageGeneration,
		Spec:     catalog.CapabilitySpec{AspectRatios: []string{"16:9", "21:9"}, MaxPromptChars: 200},
	})
	if _, err := svc.UpdateSlotBinding(ctx, admin, "canvas.image_hq", UpdateSlotBindingInput{
		PrimaryCapabilityID: &cap2.ID,
	}); err != nil {
		t.Fatalf("hot swap failed: %v", err)
	}
	t2, _, err := svc.SubmitTask(ctx, designer, SubmitTaskInput{
		IdempotencyKey: "idem-hotswap",
		WorkspaceID:    "ws_1",
		SlotCode:       "canvas.image_hq",
		Params:         catalog.TaskRequestParams{Prompt: "wide shot", AspectRatio: "21:9"},
	})
	if err != nil || *t2.CapabilityID != cap2.ID {
		t.Fatalf("expected hot-swapped cap2, got %v err=%v", t2, err)
	}

	// 5) Lease claim + fenced commit + stale lease rejection + reclaim
	leased, err := svc.ClaimNextTask(ctx)
	if err != nil || leased == nil {
		t.Fatalf("expected claimed task, got %v", err)
	}
	if err := svc.CompleteTask(ctx, CompleteTaskInput{TaskID: leased.ID, LeaseToken: "wrong-token", Succeeded: true}); err == nil {
		t.Fatal("expected stale lease token to be rejected")
	}
	// Advance clock past lease expiry and reclaim
	svc.now = func() time.Time { return now.Add(6 * time.Minute) }
	reclaimed, err := svc.ReclaimExpiredLeases(ctx, admin)
	if err != nil || reclaimed != 1 {
		t.Fatalf("expected 1 reclaimed lease, got %d err=%v", reclaimed, err)
	}

	// 6) Explicit IAM ResourceModel deny blocks execution with 403 permission_denied
	restricted := iam.SubjectContext{
		UserID: "usr_restricted",
		Access: iam.EffectiveAccess{
			PermissionSet: map[string]bool{PermissionCatalogExecute: true},
			ResourceGrants: []iam.RoleResourceGrant{
				{ResourceType: iam.ResourceModel, ResourceKey: m2.ModelCode, Effect: iam.GrantDeny},
			},
		},
	}
	if _, _, err := svc.SubmitTask(ctx, restricted, SubmitTaskInput{
		IdempotencyKey: "idem-denied-model",
		WorkspaceID:    "ws_1",
		SlotCode:       "canvas.image_hq",
		Params:         catalog.TaskRequestParams{Prompt: "blocked", AspectRatio: "16:9"},
	}); !errors.As(err, &iamErr) || iamErr.HTTPStatus != 403 {
		t.Fatalf("expected 403 for denied ResourceModel, got %v", err)
	}

	// A binding can remain usable by synchronous tools without having a queue worker.
	chat := *cap1
	chat.ID, chat.Modality, chat.Spec = "chat", catalog.ModalityTextChat, catalog.CapabilitySpec{}
	store.caps[chat.ID] = chat
	store.slots["assistant.chat"] = catalog.SlotBinding{SlotCode: "assistant.chat", Modality: chat.Modality, PrimaryCapabilityID: &chat.ID}
	if _, _, err := svc.SubmitTask(ctx, designer, SubmitTaskInput{
		IdempotencyKey: "not-queued", WorkspaceID: "ws_1", SlotCode: "assistant.chat", Params: catalog.TaskRequestParams{Prompt: "hi"},
	}); err == nil || !strings.Contains(err.Error(), "异步任务执行器") {
		t.Fatalf("expected a missing executor error, got %v", err)
	}

	// 7) Local execution task (editor.render_mp4) enqueues without slot binding and completes with empty ModelID
	localWriter := iam.SubjectContext{
		UserID:        "usr_editor",
		PrimaryDeptID: "dept_video",
		Access:        iam.EffectiveAccess{PermissionSet: map[string]bool{"project:workspace:write": true}},
	}
	sfx, created, err := svc.SubmitLocalTask(ctx, localWriter, SubmitLocalTaskInput{
		IdempotencyKey: "idem-sfx-1", WorkspaceID: "ws_1", Kind: "audio.sfx_generate",
		Params: catalog.TaskRequestParams{Prompt: "test", Extra: map[string]any{"kind": "sfx", "duration_sec": 3}},
	})
	if err != nil || !created || sfx.SlotCode != "audio.sfx_generate" || sfx.CapabilityID != nil {
		t.Fatalf("local synthesis not queued: %+v %v", sfx, err)
	}
	renderTask, createdLocal, err := svc.SubmitLocalTask(ctx, localWriter, SubmitLocalTaskInput{
		IdempotencyKey: "idem-render-1",
		WorkspaceID:    "ws_1",
		Kind:           "editor.render_mp4",
		Params:         catalog.TaskRequestParams{Prompt: "Ep1 Cut"},
	})
	if err != nil || !createdLocal || renderTask.SlotCode != "editor.render_mp4" || renderTask.CapabilityID != nil {
		t.Fatalf("SubmitLocalTask failed: task=%+v created=%v err=%v", renderTask, createdLocal, err)
	}

	// 8) Video duration clamping against spec.Durations (14s -> 10s, 4s -> 5s)
	vidEnabled := true
	vidModel, _ := svc.CreateModel(ctx, admin, CreateModelInput{ProviderID: prov.ID, ModelCode: "wan3.0-video", DisplayName: "Wan 3.0 Video"})
	vidCap, _ := svc.UpsertCapability(ctx, admin, vidModel.ID, UpsertCapabilityInput{
		Modality: catalog.ModalityVideoGeneration,
		Spec:     catalog.CapabilitySpec{Modality: catalog.ModalityVideoGeneration, Durations: []int{5, 10}},
		Enabled:  &vidEnabled,
	})
	store.slots["drama.shot_video"] = catalog.SlotBinding{SlotCode: "drama.shot_video", Modality: catalog.ModalityVideoGeneration, PrimaryCapabilityID: &vidCap.ID}
	_, _, clampedUp, err := svc.ValidateTaskInput(ctx, designer, SubmitTaskInput{
		IdempotencyKey: "idem-vid-4",
		WorkspaceID:    "ws_1",
		SlotCode:       "drama.shot_video",
		Params:         catalog.TaskRequestParams{Prompt: "shot 4s", DurationSeconds: 4, Extra: map[string]any{"min_duration_seconds": 4}},
	})
	if err != nil || clampedUp.DurationSeconds != 5 {
		t.Fatalf("expected 4s to round up to 5s, got %d err=%v", clampedUp.DurationSeconds, err)
	}
	_, _, clampedDown, err := svc.ValidateTaskInput(ctx, designer, SubmitTaskInput{
		IdempotencyKey: "idem-vid-14",
		WorkspaceID:    "ws_1",
		SlotCode:       "drama.shot_video",
		Params:         catalog.TaskRequestParams{Prompt: "shot 14s", DurationSeconds: 14, Extra: map[string]any{"min_duration_seconds": 14}},
	})
	if err != nil || clampedDown.DurationSeconds != 10 {
		t.Fatalf("expected 14s to clamp to 10s, got %d err=%v", clampedDown.DurationSeconds, err)
	}
}

type fakeProviderProber struct {
	models  []catalog.UpstreamModel
	err     error
	lastKey string
}

func (f *fakeProviderProber) ProbeProvider(context.Context, catalog.Provider, string) error {
	return f.err
}

func (f *fakeProviderProber) DiscoverModels(_ context.Context, _ catalog.Provider, apiKey string) ([]catalog.UpstreamModel, error) {
	f.lastKey = apiKey
	if f.err != nil {
		return nil, f.err
	}
	return f.models, nil
}

func TestDiscoverProviderModels(t *testing.T) {
	ctx := context.Background()
	store := newFakeStore()
	prober := &fakeProviderProber{
		models: []catalog.UpstreamModel{{ID: "gpt-4o", DisplayName: "GPT-4o", OwnedBy: "openai"}},
	}
	svc := NewService(store, fakeCipher{}, prober, nil, &seqIDGen{})
	admin := iam.SubjectContext{
		UserID: "usr_admin",
		Access: iam.EffectiveAccess{IsSuperAdmin: true, PermissionSet: map[string]bool{PermissionCatalogManage: true}},
	}
	designer := iam.SubjectContext{
		UserID: "usr_designer",
		Access: iam.EffectiveAccess{PermissionSet: map[string]bool{PermissionCatalogExecute: true}},
	}

	prov, err := svc.CreateProvider(ctx, admin, CreateProviderInput{
		ProviderCode: "openai-main",
		DisplayName:  "OpenAI Main",
		Protocol:     catalog.ProtocolOpenAIChat,
		BaseURL:      "https://api.openai.com/v1",
		APIKey:       "sk-live-secret",
	})
	if err != nil {
		t.Fatalf("create provider failed: %v", err)
	}

	items, err := svc.DiscoverProviderModels(ctx, admin, prov.ID)
	if err != nil {
		t.Fatalf("discover failed: %v", err)
	}
	if prober.lastKey != "sk-live-secret" || len(items) != 1 || items[0].ID != "gpt-4o" {
		t.Fatalf("unexpected discovery result: key=%q items=%+v", prober.lastKey, items)
	}

	if _, err := svc.DiscoverProviderModels(ctx, designer, prov.ID); err == nil {
		t.Fatal("expected non-admin discovery to be denied")
	}

	prober.err = errors.New("upstream 500")
	var catErr *catalog.Error
	if _, err := svc.DiscoverProviderModels(ctx, admin, prov.ID); !errors.As(err, &catErr) || catErr.HTTPStatus != 502 || catErr.Code != "provider_unavailable" {
		t.Fatalf("expected 502 provider_unavailable, got %v", err)
	}
}

func TestSyncProviderModels(t *testing.T) {
	ctx := context.Background()
	store := newFakeStore()
	prober := &fakeProviderProber{
		models: []catalog.UpstreamModel{
			{ID: "qwen-max", DisplayName: "Qwen Max"},
			{ID: "wanx2.1-t2v-turbo", DisplayName: "Wanx Video"},
			{ID: "qwen-image-plus", DisplayName: "Qwen Image"},
		},
	}
	svc := NewService(store, fakeCipher{}, prober, nil, &seqIDGen{})
	admin := iam.SubjectContext{
		UserID: "usr_admin",
		Access: iam.EffectiveAccess{IsSuperAdmin: true, PermissionSet: map[string]bool{PermissionCatalogManage: true}},
	}
	designer := iam.SubjectContext{
		UserID: "usr_designer",
		Access: iam.EffectiveAccess{PermissionSet: map[string]bool{PermissionCatalogExecute: true}},
	}

	prov, err := svc.CreateProvider(ctx, admin, CreateProviderInput{
		ProviderCode: "bailian",
		DisplayName:  "百炼",
		Protocol:     catalog.ProtocolOpenAIChat,
		BaseURL:      "https://dashscope.aliyuncs.com/compatible-mode/v1",
		APIKey:       "sk-bailian",
	})
	if err != nil {
		t.Fatalf("create provider failed: %v", err)
	}

	if _, err := svc.SyncProviderModels(ctx, designer, prov.ID); err == nil {
		t.Fatal("expected non-admin sync to be denied")
	}

	first, err := svc.SyncProviderModels(ctx, admin, prov.ID)
	if err != nil {
		t.Fatalf("first sync failed: %v", err)
	}
	if first.Total != 3 || first.Created != 3 || first.Skipped != 0 || len(first.Models) != 3 {
		t.Fatalf("unexpected first sync result: %+v", first)
	}
	modalities := map[string]catalog.Modality{}
	for _, m := range first.Models {
		if len(m.Capabilities) != 1 {
			t.Fatalf("expected inferred capability on model %s", m.ModelCode)
		}
		modalities[m.ModelCode] = m.Capabilities[0].Modality
	}
	if modalities["qwen-max"] != catalog.ModalityTextChat ||
		modalities["wanx2.1-t2v-turbo"] != catalog.ModalityVideoGeneration ||
		modalities["qwen-image-plus"] != catalog.ModalityImageGeneration {
		t.Fatalf("unexpected inferred modalities: %+v", modalities)
	}

	// Second sync should be idempotent (skip existing models)
	second, err := svc.SyncProviderModels(ctx, admin, prov.ID)
	if err != nil {
		t.Fatalf("second sync failed: %v", err)
	}
	if second.Total != 3 || second.Created != 0 || second.Skipped != 3 || len(second.Models) != 0 {
		t.Fatalf("expected second sync to skip all existing models, got %+v", second)
	}
}

func TestInferDefaultCapability(t *testing.T) {
	cases := []struct {
		modelCode string
		want      catalog.Modality
	}{
		{modelCode: "wan2.7-image-pro", want: catalog.ModalityImageGeneration},
		{modelCode: "wan3.0-video", want: catalog.ModalityVideoGeneration},
		{modelCode: "wan2.1-t2v", want: catalog.ModalityVideoGeneration},
		{modelCode: "flux-fill-pro", want: catalog.ModalityImageInpaint},
		{modelCode: "rmbg-2.0", want: catalog.ModalityImageCutout},
		{modelCode: "musetalk-1.5", want: catalog.ModalityAvatarLipsync},
		{modelCode: "flashhead-rtc", want: catalog.ModalityAvatarRTC},
		{modelCode: "qwen-audio-3.0-tts-plus", want: catalog.ModalityAudioTTS},
		{modelCode: "qwen-audio-3.0-asr-flash", want: catalog.ModalityAudioASR},
		{modelCode: "qwen4-max", want: catalog.ModalityTextChat},
	}
	for _, tc := range cases {
		mod, spec := inferDefaultCapability(catalog.ProtocolOpenAIChat, tc.modelCode)
		if mod != tc.want || spec.Modality != tc.want {
			t.Fatalf("inferDefaultCapability(%q) = (%s, %s), want %s", tc.modelCode, mod, spec.Modality, tc.want)
		}
	}
}
