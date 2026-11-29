package einort

import (
	"context"
	"strings"
	"testing"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/agentapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/agentic"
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
