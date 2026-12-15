// Package einort wires CloudWeGo Eino ADK Runner, skill.New middleware, MCP Eino tools,
// and human-in-the-loop Interrupt/Resume checkpointing.
package einort

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/agentapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/agentic"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/mcpgw"
	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/adk/middlewares/skill"
	einoTool "github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"
)

type memoryCheckPointStore struct {
	mu   sync.RWMutex
	data map[string][]byte
}

func newMemoryCheckPointStore() *memoryCheckPointStore {
	return &memoryCheckPointStore{data: map[string][]byte{}}
}

func (s *memoryCheckPointStore) Get(_ context.Context, id string) ([]byte, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.data[id]
	return v, ok, nil
}

func (s *memoryCheckPointStore) Set(_ context.Context, id string, val []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := make([]byte, len(val))
	copy(cp, val)
	s.data[id] = cp
	return nil
}

// memorySkillBackend adapts active DB-stored SKILL.md records to Eino ADK's skill.Backend.
type memorySkillBackend struct {
	skill *agentic.Skill
	md    string
}

func (b *memorySkillBackend) List(_ context.Context) ([]skill.FrontMatter, error) {
	if b.skill == nil {
		return nil, nil
	}
	return []skill.FrontMatter{{
		Name:        b.skill.Slug,
		Description: b.skill.Description,
	}}, nil
}

func (b *memorySkillBackend) Get(_ context.Context, name string) (skill.Skill, error) {
	if b.skill != nil && b.skill.Slug == name {
		return skill.Skill{
			FrontMatter: skill.FrontMatter{Name: b.skill.Slug, Description: b.skill.Description},
			Content:     b.md,
		}, nil
	}
	return skill.Skill{}, fmt.Errorf("skill %s not found", name)
}

// Runtime implements agentapp.CopilotRuntime using CloudWeGo Eino ADK.
type Runtime struct {
	slotResolver     SlotResolver
	mcpClient        *mcpgw.Client
	checkpoints      adk.CheckPointStore
	generateImages   func(context.Context, agentapp.RunExecutionSpec, string) (string, error)
	douyinInvoker    func(context.Context, agentapp.RunExecutionSpec, string, string) (string, error)
	connectorInvoker func(context.Context, agentapp.RunExecutionSpec, string, string) (string, error)
}

func NewRuntime(resolver SlotResolver, mcpClient *mcpgw.Client, cpStore ...adk.CheckPointStore) *Runtime {
	if mcpClient == nil {
		mcpClient = mcpgw.NewClient(nil)
	}
	var store adk.CheckPointStore = newMemoryCheckPointStore()
	if len(cpStore) > 0 && cpStore[0] != nil {
		store = cpStore[0]
	}
	return &Runtime{
		slotResolver: resolver,
		mcpClient:    mcpClient,
		checkpoints:  store,
	}
}

func (r *Runtime) SetImageGenerator(generate func(context.Context, agentapp.RunExecutionSpec, string) (string, error)) {
	r.generateImages = generate
}

func (r *Runtime) SetDouyinTools(invoker func(context.Context, agentapp.RunExecutionSpec, string, string) (string, error)) {
	r.douyinInvoker = invoker
}

func (r *Runtime) SetConnectorTools(invoker func(context.Context, agentapp.RunExecutionSpec, string, string) (string, error)) {
	r.connectorInvoker = invoker
}

func (r *Runtime) buildRunner(ctx context.Context, spec agentapp.RunExecutionSpec, resumed bool) (*adk.Runner, error) {
	var allTools []einoTool.BaseTool
	allTools = append(allTools, buildBuiltinTools(spec, r.generateImages, r.douyinInvoker, r.connectorInvoker)...)
	for _, mcp := range spec.AllowedMCPs {
		allTools = append(allTools, mcpgw.WrapServerTools(r.mcpClient, mcp.Server, mcp.AuthHeaders, spec.RoleCodes, spec.IsSuperAdmin)...)
	}

	instruction := "你是映创 Studio v2 的企业级 AI 导演。请始终使用自然、直白、简洁的对话口吻回答（尽量少用过宽的 Markdown 表格，多用清晰的短句和分点说明）。当用户希望跳转工作台或直接生成图片、画布对比、漫剧分镜、剪辑渲染或 BGM 音效时，优先调用 studio_navigate / studio_create_image / studio_canvas_generate / studio_create_drama / studio_editor_action / studio_audio_generate 工具联动页面自动操作，对话窗口会持续保留。只有工具返回任务编号后才能报告已提交。"
	if spec.Skill != nil && spec.SkillMarkdown != "" {
		instruction += "\n\n当前激活技能规范（" + spec.Skill.Slug + "）：\n" + spec.SkillMarkdown
	}

	var middlewares []adk.AgentMiddleware
	if spec.Skill != nil {
		mw, err := skill.New(ctx, &skill.Config{
			Backend:    &memorySkillBackend{skill: spec.Skill, md: spec.SkillMarkdown},
			UseChinese: true,
		})
		if err == nil {
			middlewares = append(middlewares, mw)
		}
	}

	chatModel := newRoutedChatModel(r.slotResolver, nil, spec, resumed)
	agent, err := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
		Name:        "StudioCopilot",
		Description: "Enterprise AI creative copilot using CloudWeGo Eino ADK",
		Instruction: instruction,
		Model:       chatModel,
		ToolsConfig: adk.ToolsConfig{
			ToolsNodeConfig: compose.ToolsNodeConfig{
				Tools: allTools,
			},
		},
		MaxIterations: 10,
		Middlewares:   middlewares,
	})
	if err != nil {
		return nil, err
	}
	return adk.NewRunner(ctx, adk.RunnerConfig{
		Agent:           agent,
		EnableStreaming: true,
		CheckPointStore: r.checkpoints,
	}), nil
}

func (r *Runtime) Execute(ctx context.Context, spec agentapp.RunExecutionSpec, emit func(agentic.CopilotEvent) error) (agentapp.RunOutcome, error) {
	runner, err := r.buildRunner(ctx, spec, false)
	if err != nil {
		return agentapp.RunOutcome{}, err
	}
	_ = emit(agentic.CopilotEvent{
		Type: "status",
		Step: "eino_adk_init",
		Text: fmt.Sprintf("正在通过 CloudWeGo Eino ADK 启动 AI 导演（工作台：%s）", spec.Run.StudioDomain),
	})

	chkID := "chk_" + spec.Run.ID
	userContent := spec.Run.Prompt
	if len(spec.Run.Inputs) > 0 {
		rawIn, _ := json.Marshal(spec.Run.Inputs)
		userContent += "\n\n结构化参数：\n" + string(rawIn)
	}
	messages := make([]adk.Message, 0, len(spec.History)*2+1)
	for _, prior := range spec.History {
		messages = append(messages, schema.UserMessage(prior.Prompt))
		reply := prior.OutputText
		if prior.Status == agentic.RunRejected {
			reply += "\n用户已拒绝执行该轮提出的操作。"
		}
		messages = append(messages, schema.AssistantMessage(reply, nil))
	}
	messages = append(messages, schema.UserMessage(userContent))
	iter := runner.Run(ctx, messages, adk.WithCheckPointID(chkID))
	return r.drainIterator(iter, chkID, emit)
}

func (r *Runtime) Resume(ctx context.Context, spec agentapp.RunExecutionSpec, proposal agentic.InterruptProposal, _ string, emit func(agentic.CopilotEvent) error) (agentapp.RunOutcome, error) {
	runner, err := r.buildRunner(ctx, spec, true)
	if err != nil {
		return agentapp.RunOutcome{}, err
	}
	_ = emit(agentic.CopilotEvent{
		Type:     "status",
		Step:     "interrupt_approved",
		ToolName: proposal.ToolName,
		Text:     fmt.Sprintf("已收到人工批准，从检查点 %s 恢复执行 %s", proposal.CheckpointID, proposal.ToolName),
	})
	iter, err := runner.Resume(ctx, proposal.CheckpointID)
	if err != nil {
		return agentapp.RunOutcome{}, err
	}
	return r.drainIterator(iter, proposal.CheckpointID, emit)
}

func (r *Runtime) drainIterator(iter *adk.AsyncIterator[*adk.AgentEvent], chkID string, emit func(agentic.CopilotEvent) error) (agentapp.RunOutcome, error) {
	var finalText strings.Builder
	for {
		ev, ok := iter.Next()
		if !ok {
			break
		}
		if ev.Err != nil {
			return agentapp.RunOutcome{OutputText: finalText.String(), Status: agentic.RunFailed}, ev.Err
		}
		if ev.Action != nil && ev.Action.Interrupted != nil {
			var info any = ev.Action.Interrupted.Data
			if len(ev.Action.Interrupted.InterruptContexts) > 0 && ev.Action.Interrupted.InterruptContexts[0].Info != nil {
				info = ev.Action.Interrupted.InterruptContexts[0].Info
			}
			fallbackProp := &agentic.InterruptProposal{
				CheckpointID: chkID,
				ToolName:     "write_action",
				Title:        "需要人工确认执行",
				Summary:      "Agent 请求执行写入或批量算力操作",
				Proposal:     map[string]any{},
				Status:       agentic.InterruptPending,
			}
			prop := extractInterruptProposal(fallbackProp, info, chkID)
			return agentapp.RunOutcome{
				Status:     agentic.RunInterrupted,
				OutputText: finalText.String(),
				Interrupt:  prop,
			}, nil
		}
		if ev.Output != nil && ev.Output.MessageOutput != nil {
			mv := ev.Output.MessageOutput
			msg, err := mv.GetMessage()
			if err != nil && !errors.Is(err, context.Canceled) {
				continue
			}
			if msg == nil {
				continue
			}
			for _, tc := range msg.ToolCalls {
				argsMap := map[string]any{}
				if tc.Function.Arguments != "" {
					_ = json.Unmarshal([]byte(tc.Function.Arguments), &argsMap)
				}
				_ = emit(agentic.CopilotEvent{
					Type:     "tool_call",
					ToolName: tc.Function.Name,
					ToolArgs: argsMap,
				})
			}
			if mv.Role == schema.Tool && msg.Content != "" {
				resMap := map[string]any{"raw": msg.Content}
				_ = json.Unmarshal([]byte(msg.Content), &resMap)
				_ = emit(agentic.CopilotEvent{
					Type:       "tool_result",
					ToolName:   mv.ToolName,
					ToolResult: resMap,
				})
			} else if msg.Role == schema.Assistant && msg.Content != "" {
				finalText.WriteString(msg.Content)
				_ = emit(agentic.CopilotEvent{
					Type: "token",
					Text: msg.Content,
				})
			}
		}
	}
	return agentapp.RunOutcome{
		Status:     agentic.RunCompleted,
		OutputText: finalText.String(),
	}, nil
}
