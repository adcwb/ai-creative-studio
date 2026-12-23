// Package einort wires CloudWeGo Eino ADK Runner, skill.New middleware, MCP Eino tools,
// and human-in-the-loop Interrupt/Resume checkpointing.
package einort

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"
	"sync"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/agentapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/agentic"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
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

// ImageResolver resolves workspace media URLs (e.g. /api/v1/media/...) into data URIs for Vision LLMs.
type ImageResolver func(ctx context.Context, actor iam.SubjectContext, workspaceID, rawURL string) (dataURI string, mimeType string, err error)

// Runtime implements agentapp.CopilotRuntime using CloudWeGo Eino ADK.
type Runtime struct {
	slotResolver     SlotResolver
	mcpClient        *mcpgw.Client
	checkpoints      adk.CheckPointStore
	imageResolver    ImageResolver
	generateImages   func(context.Context, agentapp.RunExecutionSpec, string) (string, error)
	domainInvoker    func(context.Context, agentapp.RunExecutionSpec, string, string) (string, error)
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

func (r *Runtime) SetImageResolver(resolver ImageResolver) {
	r.imageResolver = resolver
}

func (r *Runtime) SetImageGenerator(generate func(context.Context, agentapp.RunExecutionSpec, string) (string, error)) {
	r.generateImages = generate
}

func (r *Runtime) SetDomainTools(invoker func(context.Context, agentapp.RunExecutionSpec, string, string) (string, error)) {
	r.domainInvoker = invoker
}

func (r *Runtime) SetDouyinTools(invoker func(context.Context, agentapp.RunExecutionSpec, string, string) (string, error)) {
	r.douyinInvoker = invoker
}

func (r *Runtime) SetConnectorTools(invoker func(context.Context, agentapp.RunExecutionSpec, string, string) (string, error)) {
	r.connectorInvoker = invoker
}

func (r *Runtime) buildRunner(ctx context.Context, spec agentapp.RunExecutionSpec, resumed bool) (*adk.Runner, error) {
	var allTools []einoTool.BaseTool
	allTools = append(allTools, buildBuiltinTools(spec, r.generateImages, r.domainInvoker, r.douyinInvoker, r.connectorInvoker)...)
	for _, mcp := range spec.AllowedMCPs {
		allTools = append(allTools, mcpgw.WrapServerTools(r.mcpClient, mcp.Server, mcp.AuthHeaders, spec.RoleCodes, spec.IsSuperAdmin)...)
	}

	instruction := "你是映创 Studio v2 的企业级 AI 导演。请始终使用自然、直白、简洁的对话口吻回答（少用过宽的 Markdown 表格，多用清晰的短句和分点说明）。\n" +
		"核心执行准则：\n" +
		"1. 续写漫剧/短剧续集时，必须先调用 `read_story_bible` 读取已有剧集的 `series_id`、世界观风格、锁定角色及前几集剧情，再直接调用 `studio_create_drama(series_id=..., episode_number=..., episode_title=..., scene_idea=..., auto_generate_kinds=[\"image\",\"audio\"])` 在原剧集下创建新分集并直接提交分镜图与对白配音任务——严禁重复新建同名剧集。\n" +
		"2. 为漫剧分镜批量生成画面/配音/视频时，必须调用 `studio_drama_batch_generate(episode_id=..., kinds=[...])`，这样任务才会真实挂接到分镜候选列表和进度表中；严禁改用 `batch_generate_assets` 产生孤立任务。分镜图就绪后，应主动建议或执行 `studio_drama_batch_generate(..., kinds=[\"video\"])` 将分镜图转化为动态镜头视频。\n" +
		"3. 当用户说分镜已生成完毕、要剪辑/推送剪辑台/合成成片时，先核对 `read_story_bible` 中各镜头的 `video_status` 和 `audio_status`；如果仍缺少视频或配音且用户未明确只要静帧粗剪，应先说明缺失项并按需调用 `studio_drama_batch_generate` 补齐，或者调用 `studio_drama_push_editor(episode_id=..., auto_render=...)` 后如实告知 `ready_video_count`/`ready_audio_count` 缺失状态（如用户明确要求渲染成片则传 `auto_render: true`），严禁默默渲染出无声定格片或编造不存在的工程名称/任务编号。\n" +
		"4. 当用户附带图片发起对话时，直接结合画面分析；如需图生图，将消息中附带的 `/api/v1/media/...` 原图地址传入 `studio_create_image` 的 `reference_urls`。\n" +
		"5. 能通过工具一次串联达成的目标请在当前轮主动执行完成，不要每一步都停下来反复向用户确认；只有工具真实返回 `task_id` / `episode_id` / `editor_project_id` 后才能向用户报告已完成或已提交。"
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
		MaxIterations: 15,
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

func (r *Runtime) buildUserMessage(
	ctx context.Context,
	spec agentapp.RunExecutionSpec,
	prompt string,
	inputs map[string]any,
	includeImages bool,
	strictImages bool,
) (*schema.Message, error) {
	textContent := prompt
	images := agentic.ExtractCopilotImages(inputs)
	if len(inputs) > 0 {
		nonImageInputs := maps.Clone(inputs)
		delete(nonImageInputs, "images")
		if len(nonImageInputs) > 0 {
			rawIn, _ := json.Marshal(nonImageInputs)
			textContent += "\n\n结构化参数：\n" + string(rawIn)
		}
	}
	if len(images) > 0 {
		refURLs := make([]string, 0, len(images))
		for _, img := range images {
			if strings.HasPrefix(img.URL, "/api/v1/media/") || strings.HasPrefix(img.URL, "http://") || strings.HasPrefix(img.URL, "https://") {
				refURLs = append(refURLs, img.URL)
			}
		}
		if len(refURLs) > 0 {
			textContent += "\n\n[用户附带图片数量: " + fmt.Sprintf("%d", len(images)) + "；如需以图生图，可将以下地址传入 reference_urls: " + strings.Join(refURLs, ", ") + "]"
		}
	}
	if !includeImages || len(images) == 0 {
		return schema.UserMessage(textContent), nil
	}

	parts := []schema.MessageInputPart{{
		Type: schema.ChatMessagePartTypeText,
		Text: textContent,
	}}
	for _, img := range images {
		resolvedURL := img.URL
		mimeType := img.MimeType
		if r.imageResolver != nil {
			u, mt, err := r.imageResolver(ctx, spec.Actor, spec.Run.WorkspaceID, img.URL)
			if err != nil {
				if strictImages {
					return nil, err
				}
				continue
			}
			resolvedURL = u
			if mt != "" {
				mimeType = mt
			}
		}
		urlCopy := resolvedURL
		parts = append(parts, schema.MessageInputPart{
			Type: schema.ChatMessagePartTypeImageURL,
			Image: &schema.MessageInputImage{
				MessagePartCommon: schema.MessagePartCommon{
					URL:      &urlCopy,
					MIMEType: mimeType,
				},
				Detail: schema.ImageURLDetailAuto,
			},
		})
	}
	return &schema.Message{
		Role:                  schema.User,
		Content:               textContent,
		UserInputMultiContent: parts,
	}, nil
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
	messages := make([]adk.Message, 0, len(spec.History)*2+1)
	for i, prior := range spec.History {
		includeHistImages := i >= len(spec.History)-2
		priorMsg, msgErr := r.buildUserMessage(ctx, spec, prior.Prompt, prior.Inputs, includeHistImages, false)
		if msgErr != nil {
			priorMsg = schema.UserMessage(prior.Prompt)
		}
		messages = append(messages, priorMsg)
		reply := prior.OutputText
		if prior.Status == agentic.RunRejected {
			reply += "\n用户已拒绝执行该轮提出的操作。"
		}
		messages = append(messages, schema.AssistantMessage(reply, nil))
	}
	currentMsg, err := r.buildUserMessage(ctx, spec, spec.Run.Prompt, spec.Run.Inputs, true, true)
	if err != nil {
		return agentapp.RunOutcome{}, err
	}
	messages = append(messages, currentMsg)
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
	var totalIn, totalOut, totalSum int
	accumulateUsage := func(msg *schema.Message) {
		if msg == nil || msg.ResponseMeta == nil || msg.ResponseMeta.Usage == nil {
			return
		}
		u := msg.ResponseMeta.Usage
		totalIn += max(0, u.PromptTokens)
		totalOut += max(0, u.CompletionTokens)
		if u.TotalTokens > 0 {
			totalSum += u.TotalTokens
		} else {
			totalSum += max(0, u.PromptTokens) + max(0, u.CompletionTokens)
		}
	}
	buildUsage := func() *agentic.TokenUsage {
		if totalIn <= 0 && totalOut <= 0 && totalSum <= 0 {
			return nil
		}
		if totalSum <= 0 {
			totalSum = totalIn + totalOut
		}
		return &agentic.TokenUsage{
			InputTokens:  totalIn,
			OutputTokens: totalOut,
			TotalTokens:  totalSum,
		}
	}
	for {
		ev, ok := iter.Next()
		if !ok {
			break
		}
		if ev.Err != nil {
			return agentapp.RunOutcome{OutputText: finalText.String(), Status: agentic.RunFailed, Usage: buildUsage()}, ev.Err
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
				Usage:      buildUsage(),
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
			if msg.Role == schema.Assistant {
				accumulateUsage(msg)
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
		Usage:      buildUsage(),
	}, nil
}
