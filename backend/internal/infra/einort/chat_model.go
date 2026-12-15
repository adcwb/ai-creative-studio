package einort

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/agentapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/catalogapp"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

// SlotResolver resolves the live model provider bound to a semantic slot such as "copilot.planner".
type SlotResolver interface {
	ResolveSlotExecution(ctx context.Context, slotCode string) (*catalogapp.ResolvedSlotExecution, error)
}

type routedChatModel struct {
	mu           sync.Mutex
	resolver     SlotResolver
	httpClient   *http.Client
	spec         agentapp.RunExecutionSpec
	boundTools   []*schema.ToolInfo
	turnCount    int
	resumedStage bool
}

var _ model.ToolCallingChatModel = (*routedChatModel)(nil)

func newRoutedChatModel(resolver SlotResolver, client *http.Client, spec agentapp.RunExecutionSpec, resumed bool) *routedChatModel {
	if client == nil {
		client = &http.Client{Timeout: 0}
	}
	return &routedChatModel{
		resolver:     resolver,
		httpClient:   client,
		spec:         spec,
		resumedStage: resumed,
	}
}

func (m *routedChatModel) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return &routedChatModel{
		resolver:     m.resolver,
		httpClient:   m.httpClient,
		spec:         m.spec,
		boundTools:   append([]*schema.ToolInfo(nil), tools...),
		resumedStage: m.resumedStage,
	}, nil
}

func (m *routedChatModel) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	msg, err := m.Generate(ctx, input, opts...)
	if err != nil {
		return nil, err
	}
	sr, sw := schema.Pipe[*schema.Message](1)
	go func() {
		defer sw.Close()
		sw.Send(msg, nil)
	}()
	return sr, nil
}

func (m *routedChatModel) Generate(ctx context.Context, input []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	m.mu.Lock()
	m.turnCount++
	turn := m.turnCount
	m.mu.Unlock()

	if m.resolver != nil {
		if execSlot, err := m.resolver.ResolveSlotExecution(ctx, "copilot.planner"); err == nil && execSlot != nil && execSlot.Provider.BaseURL != "" && execSlot.APIKey != "" {
			msg, err := m.callLiveModel(ctx, execSlot, input)
			if err == nil {
				if sanitizeToolCalls(msg, m.boundTools) {
					return msg, nil
				}
				slog.Warn("live copilot returned empty/invalid tool calls; falling back to builtin planner", "slot_code", "copilot.planner")
			} else {
				slog.Warn(
					"live copilot LLM call failed; falling back to builtin Eino planner",
					"slot_code", "copilot.planner",
					"provider_code", execSlot.Provider.ProviderCode,
					"protocol", execSlot.Provider.Protocol,
					"model_code", execSlot.Model.ModelCode,
					"error", err,
				)
			}
		}
	}

	return m.generateViaEinoPlanner(input, turn), nil
}

func (m *routedChatModel) callLiveModel(ctx context.Context, slot *catalogapp.ResolvedSlotExecution, input []*schema.Message) (*schema.Message, error) {
	return invokeChatCompletion(ctx, m.httpClient, slot, input, m.boundTools, defaultCopilotLLMTimeout, 4096)
}

// generateViaEinoPlanner drives real CloudWeGo Eino tool invocation and Interrupt/Resume
// loops cleanly when no live LLM key is configured on the host.
func (m *routedChatModel) generateViaEinoPlanner(input []*schema.Message, turn int) *schema.Message {
	var lastToolOutput string
	var sawToolResult bool
	for _, msg := range input {
		if msg.Role == schema.Tool {
			sawToolResult = true
			lastToolOutput = msg.Content
		}
	}

	if sawToolResult {
		return &schema.Message{
			Role: schema.Assistant,
			Content: fmt.Sprintf(
				"已通过 CloudWeGo Eino ADK 完成处理（技能：`%s`，工作台：`%s`）。工具执行结果：%s",
				fallbackText(m.spec.Run.SkillSlug, "通用导演辅助"),
				fallbackText(m.spec.Run.StudioDomain, "home"),
				lastToolOutput,
			),
		}
	}

	// Turn 1: choose autopilot UI action, write tool, or read tool when applicable.
	if turn == 1 {
		if m.spec.Skill != nil && m.spec.Skill.Slug == "studio-autopilot" {
			if toolName, argsJSON := m.pickAutopilotTool(); toolName != "" {
				return &schema.Message{
					Role: schema.Assistant,
					ToolCalls: []schema.ToolCall{
						{
							ID: "call_" + toolName,
							Function: schema.FunctionCall{
								Name:      toolName,
								Arguments: argsJSON,
							},
						},
					},
				}
			}
		}
		if writeTool := m.pickWriteTool(); writeTool != "" {
			args, _ := json.Marshal(map[string]any{
				"studio_domain": m.spec.Run.StudioDomain,
				"skill_slug":    m.spec.Run.SkillSlug,
				"prompt":        m.spec.Run.Prompt,
				"inputs":        m.spec.Run.Inputs,
			})
			return &schema.Message{
				Role: schema.Assistant,
				ToolCalls: []schema.ToolCall{
					{
						ID: "call_" + writeTool,
						Function: schema.FunctionCall{
							Name:      writeTool,
							Arguments: string(args),
						},
					},
				},
			}
		}
		if readTool := m.pickReadTool(); readTool != "" {
			args, _ := json.Marshal(map[string]any{
				"studio_domain": m.spec.Run.StudioDomain,
				"query":         m.spec.Run.Prompt,
			})
			return &schema.Message{
				Role: schema.Assistant,
				ToolCalls: []schema.ToolCall{
					{
						ID: "call_" + readTool,
						Function: schema.FunctionCall{
							Name:      readTool,
							Arguments: string(args),
						},
					},
				},
			}
		}
	}

	return &schema.Message{
		Role: schema.Assistant,
		Content: fmt.Sprintf(
			"已完成分析（提示词：%s）。当前使用平台内建规划引擎运行；如需对接外部大模型推理，请在管理台配置 `copilot.planner` 槽位。",
			m.spec.Run.Prompt,
		),
	}
}

func (m *routedChatModel) pickWriteTool() string {
	writeTools := []string{"batch_update_storyboard", "batch_generate_assets"}
	if m.spec.Skill != nil && m.spec.Skill.ActiveVersion != nil {
		for _, bt := range m.spec.Skill.ActiveVersion.BoundToolNames {
			if slices.Contains(writeTools, bt) {
				return bt
			}
		}
	}
	lowerPrompt := strings.ToLower(m.spec.Run.Prompt)
	if strings.Contains(lowerPrompt, "批量") || strings.Contains(lowerPrompt, "写入") || strings.Contains(lowerPrompt, "替换") || strings.Contains(lowerPrompt, "batch") {
		for _, ti := range m.boundTools {
			if slices.Contains(writeTools, ti.Name) {
				return ti.Name
			}
		}
	}
	return ""
}

func (m *routedChatModel) pickReadTool() string {
	for _, ti := range m.boundTools {
		if ti.Name == "read_story_bible" || ti.Name == "inspect_canvas_layers" || ti.Name == "query_compute_nodes" {
			if m.spec.Skill != nil && m.spec.Skill.ActiveVersion != nil && slices.Contains(m.spec.Skill.ActiveVersion.BoundToolNames, ti.Name) {
				return ti.Name
			}
		}
	}
	for _, ti := range m.boundTools {
		if strings.Contains(ti.Name, "__") {
			return ti.Name
		}
	}
	return ""
}

func (m *routedChatModel) pickAutopilotTool() (string, string) {
	prompt := strings.TrimSpace(m.spec.Run.Prompt)
	lower := strings.ToLower(prompt)
	hasTool := func(name string) bool {
		for _, ti := range m.boundTools {
			if ti.Name == name {
				return true
			}
		}
		return false
	}
	if strings.Contains(lower, "漫剧") || strings.Contains(lower, "短剧") || strings.Contains(lower, "分镜") || strings.Contains(lower, "剧本") {
		if hasTool("studio_create_drama") {
			b, _ := json.Marshal(map[string]any{"scene_idea": prompt, "target_shots": 3, "auto_submit": true})
			return "studio_create_drama", string(b)
		}
	}
	if strings.Contains(lower, "无限画布") || strings.Contains(lower, "画布") || strings.Contains(lower, "多模型对比") {
		if hasTool("studio_canvas_generate") {
			b, _ := json.Marshal(map[string]any{"prompt": prompt, "aspect_ratio": "16:9", "auto_submit": true})
			return "studio_canvas_generate", string(b)
		}
	}
	if strings.Contains(lower, "剪辑") || strings.Contains(lower, "渲染") || strings.Contains(lower, "mp4") {
		if hasTool("studio_editor_action") {
			act := "open"
			if strings.Contains(lower, "渲染") || strings.Contains(lower, "mp4") {
				act = "render_mp4"
			} else if strings.Contains(lower, "播放") {
				act = "play"
			}
			b, _ := json.Marshal(map[string]any{"action": act})
			return "studio_editor_action", string(b)
		}
	}
	if strings.Contains(lower, "声音") || strings.Contains(lower, "bgm") || strings.Contains(lower, "音效") || strings.Contains(lower, "配音") || strings.Contains(lower, "音频") {
		if hasTool("studio_audio_generate") {
			mode := "bgm"
			if strings.Contains(lower, "音效") {
				mode = "sfx"
			} else if strings.Contains(lower, "配音") {
				mode = "dubbing"
			}
			b, _ := json.Marshal(map[string]any{"mode": mode, "prompt": prompt, "duration_sec": 5, "auto_submit": true})
			return "studio_audio_generate", string(b)
		}
	}
	if strings.Contains(lower, "连接器") || strings.Contains(lower, "抖音") {
		if hasTool("studio_navigate") {
			b, _ := json.Marshal(map[string]any{"route": "/studio/connectors", "reason": "正在打开连接器中心"})
			return "studio_navigate", string(b)
		}
	}
	if hasTool("studio_create_image") {
		ratio := "16:9"
		if strings.Contains(lower, "竖") || strings.Contains(lower, "海报") || strings.Contains(lower, "9:16") {
			ratio = "9:16"
		} else if strings.Contains(lower, "1:1") || strings.Contains(lower, "方") {
			ratio = "1:1"
		}
		b, _ := json.Marshal(map[string]any{"prompt": prompt, "aspect_ratio": ratio, "resolution": "1K", "count": 1, "auto_submit": true})
		return "studio_create_image", string(b)
	}
	return "", ""
}

func sanitizeToolCalls(msg *schema.Message, boundTools []*schema.ToolInfo) bool {
	if msg == nil {
		return false
	}
	if len(msg.ToolCalls) > 0 {
		allowed := make(map[string]struct{}, len(boundTools))
		for _, ti := range boundTools {
			if ti != nil && ti.Name != "" {
				allowed[ti.Name] = struct{}{}
			}
		}
		valid := make([]schema.ToolCall, 0, len(msg.ToolCalls))
		for i, tc := range msg.ToolCalls {
			name := strings.TrimSpace(tc.Function.Name)
			if _, ok := allowed[name]; !ok {
				continue
			}
			tc.Function.Name = name
			if strings.TrimSpace(tc.ID) == "" {
				tc.ID = fmt.Sprintf("call_%d", i+1)
			}
			args := strings.TrimSpace(tc.Function.Arguments)
			if args == "" || !json.Valid([]byte(args)) {
				tc.Function.Arguments = "{}"
			} else {
				tc.Function.Arguments = args
			}
			valid = append(valid, tc)
		}
		msg.ToolCalls = valid
	}
	return strings.TrimSpace(msg.Content) != "" || len(msg.ToolCalls) > 0
}

func fallbackText(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return v
}
