package einort

import (
	"context"
	"strings"
	"testing"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/agentapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/agentic"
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
	if err != nil {
		t.Fatalf("Resume failed: %v", err)
	}
	if resumed.Status != agentic.RunCompleted || !strings.Contains(resumed.OutputText, "CloudWeGo Eino ADK") {
		t.Fatalf("expected completed Eino output after resume, got %#v", resumed)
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
