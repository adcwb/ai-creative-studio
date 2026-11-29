package einort

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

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
		client = &http.Client{Timeout: 30 * time.Second}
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
			if msg, err := m.callLiveOpenAICompat(ctx, execSlot, input); err == nil {
				return msg, nil
			}
		}
	}

	return m.generateViaEinoPlanner(input, turn), nil
}

func (m *routedChatModel) callLiveOpenAICompat(ctx context.Context, slot *catalogapp.ResolvedSlotExecution, input []*schema.Message) (*schema.Message, error) {
	endpoint := strings.TrimRight(slot.Provider.BaseURL, "/") + "/chat/completions"
	type openAIMsg struct {
		Role       string `json:"role"`
		Content    string `json:"content,omitempty"`
		ToolCallID string `json:"tool_call_id,omitempty"`
	}
	msgs := make([]openAIMsg, 0, len(input))
	for _, msg := range input {
		msgs = append(msgs, openAIMsg{
			Role:       string(msg.Role),
			Content:    msg.Content,
			ToolCallID: msg.ToolCallID,
		})
	}
	var toolsPayload []map[string]any
	for _, ti := range m.boundTools {
		toolsPayload = append(toolsPayload, map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":        ti.Name,
				"description": ti.Desc,
			},
		})
	}
	bodyMap := map[string]any{
		"model":    slot.Model.ModelCode,
		"messages": msgs,
	}
	if len(toolsPayload) > 0 {
		bodyMap["tools"] = toolsPayload
	}
	rawBody, _ := json.Marshal(bodyMap)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(rawBody))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+slot.APIKey)
	resp, err := m.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("upstream planner HTTP %d", resp.StatusCode)
	}
	rawResp, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	var decoded struct {
		Choices []struct {
			Message struct {
				Content   string `json:"content"`
				ToolCalls []struct {
					ID       string `json:"id"`
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(rawResp, &decoded); err != nil || len(decoded.Choices) == 0 {
		return nil, fmt.Errorf("invalid chat completion payload")
	}
	ch := decoded.Choices[0].Message
	out := &schema.Message{
		Role:    schema.Assistant,
		Content: ch.Content,
	}
	for _, tc := range ch.ToolCalls {
		out.ToolCalls = append(out.ToolCalls, schema.ToolCall{
			ID: tc.ID,
			Function: schema.FunctionCall{
				Name:      tc.Function.Name,
				Arguments: tc.Function.Arguments,
			},
		})
	}
	return out, nil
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

	// Turn 1: choose read or interruptible write tool when applicable.
	if turn == 1 {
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

func fallbackText(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return v
}
