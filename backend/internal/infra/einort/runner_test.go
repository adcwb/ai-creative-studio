package einort

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/agentapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/catalogapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/agentic"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
	"github.com/cloudwego/eino/schema"
)

func TestEinoRuntime_SkillInterruptAndResume(t *testing.T) {
	ctx := context.Background()
	rt := NewRuntime(nil, nil)

	ver := &agentic.SkillVersion{
		ID:             "skv_1",
		Semver:         "1.0.0",
		BoundToolNames: []string{"batch_update_storyboard"},
		SkillMarkdown:  "---\nname: 分镜拆解\ndescription: 拆解分镜\ntools: [batch_update_storyboard]\n---\n\n# 规范\n先确认再写入",
	}
	spec := agentapp.RunExecutionSpec{
		Run: agentic.CopilotRun{
			ID:           "run_test_1",
			StudioDomain: "drama",
			SkillSlug:    "storyboard-breakdown",
			Prompt:       "批量更新第一集分镜",
			Inputs:       map[string]any{"episode_no": "1"},
		},
		Skill: &agentic.Skill{
			ID:            "sk_1",
			Slug:          "storyboard-breakdown",
			Name:          "分镜拆解",
			Description:   "拆解分镜",
			ActiveVersion: ver,
		},
		SkillMarkdown: ver.SkillMarkdown,
	}

	var events []agentic.CopilotEvent
	outcome, err := rt.Execute(ctx, spec, func(ev agentic.CopilotEvent) error {
		events = append(events, ev)
		return nil
	})
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if outcome.Status != agentic.RunInterrupted || outcome.Interrupt == nil {
		t.Fatalf("expected RunInterrupted with InterruptProposal, got %#v", outcome)
	}
	if outcome.Interrupt.ToolName != "batch_update_storyboard" {
		t.Fatalf("unexpected interrupted tool: %s", outcome.Interrupt.ToolName)
	}

	// Resume via real Eino ADK Runner.Resume
	resumed, err := rt.Resume(ctx, spec, *outcome.Interrupt, "approved", func(ev agentic.CopilotEvent) error {
		events = append(events, ev)
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "未修改任何数据") {
		t.Fatalf("unsupported write reported success: %+v err=%v", resumed, err)
	}
}

func TestDomainToolsInvokeConfiguredHandlers(t *testing.T) {
	ctx := context.Background()
	var called string
	invoker := func(_ context.Context, _ agentapp.RunExecutionSpec, name, args string) (string, error) {
		called = name + ":" + args
		return `{"ok":true}`, nil
	}
	spec := agentapp.RunExecutionSpec{
		Run: agentic.CopilotRun{ID: "run_dom", WorkspaceID: "ws_1"},
	}
	tools := buildBuiltinTools(spec, nil, invoker, nil, nil)
	var listFailed *readOnlyDomainTool
	for _, tl := range tools {
		if r, ok := tl.(*readOnlyDomainTool); ok && r.name == "list_failed_tasks" {
			listFailed = r
		}
	}
	if listFailed == nil {
		t.Fatal("missing list_failed_tasks tool")
	}
	out, err := listFailed.InvokableRun(ctx, `{}`)
	if err != nil || out != `{"ok":true}` || called != "list_failed_tasks:{}" {
		t.Fatalf("unexpected read tool result: out=%s err=%v called=%s", out, err, called)
	}
	var renderTool *writeGuardTool
	for _, tl := range tools {
		if w, ok := tl.(*writeGuardTool); ok && w.name == "trigger_editor_render" {
			renderTool = w
		}
	}
	if renderTool == nil {
		t.Fatal("missing trigger_editor_render tool")
	}
}

func TestDramaOrchestrationToolsDelegateToDomainInvoker(t *testing.T) {
	ctx := context.Background()
	var called []string
	invoker := func(_ context.Context, _ agentapp.RunExecutionSpec, name, _ string) (string, error) {
		called = append(called, name)
		return `{"status":"ok"}`, nil
	}
	spec := agentapp.RunExecutionSpec{
		Run: agentic.CopilotRun{ID: "run_drama_orch", WorkspaceID: "ws_1"},
	}
	tools := buildBuiltinTools(spec, nil, invoker, nil, nil)
	targets := []string{"studio_create_drama", "studio_drama_batch_generate", "studio_drama_push_editor"}
	for _, target := range targets {
		found := false
		for _, tl := range tools {
			if st, ok := tl.(*studioUIActionTool); ok && st.name == target {
				found = true
				out, err := st.InvokableRun(ctx, `{}`)
				if err != nil || out != `{"status":"ok"}` {
					t.Fatalf("tool %s unexpected result: out=%s err=%v", target, out, err)
				}
			}
		}
		if !found {
			t.Fatalf("missing tool %s", target)
		}
	}
	if len(called) != len(targets) {
		t.Fatalf("expected %d delegated calls, got %v", len(targets), called)
	}
}

func TestEinoRuntime_StudioAutopilotDispatchesUIAction(t *testing.T) {
	ctx := context.Background()
	rt := NewRuntime(nil, nil)

	ver := &agentic.SkillVersion{
		ID:             "skv_studio_autopilot_100",
		Semver:         "1.0.0",
		BoundToolNames: []string{"studio_navigate", "studio_create_image", "studio_canvas_generate", "studio_create_drama", "studio_editor_action", "studio_audio_generate"},
		SkillMarkdown:  "---\nname: 全站自动创作导演\ndescription: 自动联动页面创作\n---\n按指令调用 studio_* 工具",
	}
	spec := agentapp.RunExecutionSpec{
		Run: agentic.CopilotRun{
			ID:           "run_autopilot_1",
			StudioDomain: "home",
			SkillSlug:    "studio-autopilot",
			Prompt:       "帮我画一张赛博茶馆竖版海报",
		},
		Skill: &agentic.Skill{
			ID:            "skill_studio_autopilot",
			Slug:          "studio-autopilot",
			Name:          "全站自动创作导演",
			Description:   "默认全站自动操作技能",
			ActiveVersion: ver,
		},
		SkillMarkdown: ver.SkillMarkdown,
	}

	var events []agentic.CopilotEvent
	outcome, err := rt.Execute(ctx, spec, func(ev agentic.CopilotEvent) error {
		events = append(events, ev)
		return nil
	})
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if outcome.Status != agentic.RunCompleted {
		t.Fatalf("expected RunCompleted, got %#v", outcome)
	}
	var foundAction bool
	for _, ev := range events {
		if ev.Type == "tool_result" && ev.ToolName == "studio_create_image" {
			if act, ok := ev.ToolResult["ui_action"].(map[string]any); ok && act["kind"] == "create_image" && act["route"] == "/studio/image" {
				foundAction = true
			}
		}
	}
	if !foundAction {
		t.Fatalf("expected studio_create_image tool_result with ui_action=/studio/image, got events=%#v", events)
	}
}

func TestSanitizeToolCalls(t *testing.T) {
	bound := []*schema.ToolInfo{{Name: "studio_create_image"}}
	msg := &schema.Message{
		Role: schema.Assistant,
		ToolCalls: []schema.ToolCall{
			{ID: "", Function: schema.FunctionCall{Name: "hallucinated_tool", Arguments: "{}"}},
			{ID: "", Function: schema.FunctionCall{Name: "studio_create_image", Arguments: "not-json"}},
		},
	}
	if !sanitizeToolCalls(msg, bound) {
		t.Fatal("expected sanitized message with valid tool call to remain usable")
	}
	if len(msg.ToolCalls) != 1 || msg.ToolCalls[0].Function.Name != "studio_create_image" ||
		msg.ToolCalls[0].ID == "" || msg.ToolCalls[0].Function.Arguments != "{}" {
		t.Fatalf("unexpected sanitized tool calls: %+v", msg.ToolCalls)
	}

	emptyOnlyUnknown := &schema.Message{
		Role:      schema.Assistant,
		ToolCalls: []schema.ToolCall{{ID: "c1", Function: schema.FunctionCall{Name: "unknown"}}},
	}
	if sanitizeToolCalls(emptyOnlyUnknown, bound) {
		t.Fatal("expected message with only unknown tool call and empty text to return false")
	}
}

func TestEinoRuntime_MultimodalImagesAndResolver(t *testing.T) {
	var capturedImageURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct {
				Role    string          `json:"role"`
				Content json.RawMessage `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		for _, m := range body.Messages {
			if m.Role != "user" {
				continue
			}
			var parts []struct {
				Type     string `json:"type"`
				ImageURL struct {
					URL string `json:"url"`
				} `json:"image_url"`
			}
			if json.Unmarshal(m.Content, &parts) == nil {
				for _, p := range parts {
					if p.Type == "image_url" && p.ImageURL.URL != "" {
						capturedImageURL = p.ImageURL.URL
					}
				}
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{
					"message": map[string]any{
						"role":    "assistant",
						"content": "画面主体清晰，建议微调高光并采用 9:16 竖版构图。",
					},
				},
			},
		})
	}))
	defer srv.Close()

	rt := NewRuntime(stubSlotResolver{
		slot: &catalogapp.ResolvedSlotExecution{
			SlotCode: "copilot.planner",
			Provider: catalog.Provider{
				ProviderCode: "test-vision",
				Protocol:     catalog.ProtocolOpenAIChat,
				BaseURL:      srv.URL + "/v1/chat/completions",
			},
			APIKey: "sk-test",
			Model:  catalog.Model{ModelCode: "qwen3.8-max"},
		},
	}, nil)

	resolvedDataURI := "data:image/png;base64,iVBORw0KGgo="
	rt.SetImageResolver(func(_ context.Context, _ iam.SubjectContext, wsID, rawURL string) (string, string, error) {
		if wsID != "ws_1" || rawURL != "/api/v1/media/assets/ws_1/img_1.png" {
			t.Fatalf("unexpected resolver args wsID=%q rawURL=%q", wsID, rawURL)
		}
		return resolvedDataURI, "image/png", nil
	})

	spec := agentapp.RunExecutionSpec{
		Run: agentic.CopilotRun{
			ID:           "run_mm_1",
			WorkspaceID:  "ws_1",
			StudioDomain: "image",
			Prompt:       "分析这张图片",
			Inputs: map[string]any{
				"images": []any{
					map[string]any{"url": "/api/v1/media/assets/ws_1/img_1.png", "name": "ref.png"},
				},
			},
		},
		Actor: iam.SubjectContext{UserID: "usr_1"},
	}

	outcome, err := rt.Execute(context.Background(), spec, func(agentic.CopilotEvent) error { return nil })
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if outcome.Status != agentic.RunCompleted || !strings.Contains(outcome.OutputText, "竖版构图") {
		t.Fatalf("unexpected outcome: %+v", outcome)
	}
	if capturedImageURL != resolvedDataURI {
		t.Fatalf("expected resolved data URI %q, got %q", resolvedDataURI, capturedImageURL)
	}
}
