package einort

import (
	"context"
	"encoding/gob"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/agentapp"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/agentic"
	einoTool "github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
)

func init() {
	gob.Register(interruptSavedState{})
	gob.Register(&interruptInfoPayload{})
	gob.Register(map[string]any{})
	gob.Register([]any{})
	gob.Register([]string{})
}

type interruptInfoPayload struct {
	ToolName     string
	Title        string
	Summary      string
	ProposalJSON string
}

type interruptSavedState struct {
	ArgsJSON string
}

type readOnlyDomainTool struct {
	name string
	desc string
}

func (t *readOnlyDomainTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return &schema.ToolInfo{Name: t.name, Desc: t.desc}, nil
}

func (t *readOnlyDomainTool) InvokableRun(_ context.Context, argumentsInJSON string, _ ...einoTool.Option) (string, error) {
	out, _ := json.Marshal(map[string]any{
		"tool":      t.name,
		"status":    "ok",
		"args_echo": argumentsInJSON,
		"note":      "已只读检索当前工作区上下文约束，未修改任何数据",
	})
	return string(out), nil
}

// writeGuardTool enforces Eino ADK human-in-the-loop StatefulInterrupt before executing mutating or GPU-batch actions.
type writeGuardTool struct {
	name     string
	desc     string
	title    string
	summary  string
	generate func(context.Context, agentapp.RunExecutionSpec, string) (string, error)
	spec     agentapp.RunExecutionSpec
}

func (t *writeGuardTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	info := &schema.ToolInfo{Name: t.name, Desc: t.desc}
	if t.generate != nil {
		info.ParamsOneOf = schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
			"prompt":       {Type: schema.String, Required: true, Desc: "基于用户已确认的视觉需求写成可直接执行的生图提示词"},
			"aspect_ratio": {Type: schema.String, Desc: "用户要求的画幅，例如 1:1、16:9、9:16"},
			"count":        {Type: schema.Integer, Desc: "需要生成的数量，1 到 4，默认 1"},
		})
	}
	return info, nil
}

func (t *writeGuardTool) InvokableRun(ctx context.Context, argumentsInJSON string, _ ...einoTool.Option) (string, error) {
	wasInterrupted, hasState, saved := einoTool.GetInterruptState[interruptSavedState](ctx)
	if wasInterrupted && hasState {
		if t.generate != nil {
			return t.generate(ctx, t.spec, saved.ArgsJSON)
		}
		out, _ := json.Marshal(map[string]any{
			"tool":      t.name,
			"status":    "executed_after_approval",
			"args_json": saved.ArgsJSON,
		})
		return string(out), nil
	}
	summary := t.summary
	if t.generate != nil {
		var request struct {
			Prompt string `json:"prompt"`
		}
		if err := json.Unmarshal([]byte(argumentsInJSON), &request); err != nil || strings.TrimSpace(request.Prompt) == "" {
			return "请补充可执行的生图提示词，再发起用户确认。", nil
		}
		summary += " · " + request.Prompt
	}
	info := &interruptInfoPayload{
		ToolName:     t.name,
		Title:        t.title,
		Summary:      fmt.Sprintf("%s（参数已就绪，请人工确认后继续）", summary),
		ProposalJSON: argumentsInJSON,
	}
	return "", einoTool.StatefulInterrupt(ctx, info, interruptSavedState{ArgsJSON: argumentsInJSON})
}

func buildBuiltinTools(spec agentapp.RunExecutionSpec, generate func(context.Context, agentapp.RunExecutionSpec, string) (string, error)) []einoTool.BaseTool {
	return []einoTool.BaseTool{
		&readOnlyDomainTool{
			name: "read_story_bible",
			desc: "只读读取剧集设定库中的角色设定、三视图版本与连续性规则",
		},
		&readOnlyDomainTool{
			name: "inspect_canvas_layers",
			desc: "只读检查当前无限设计画布中的节点、比例与品牌 Logo 图层状态",
		},
		&readOnlyDomainTool{
			name: "query_compute_nodes",
			desc: "只读查询算力池中在线 ComfyUI / 语音 GPU 节点状态与可用槽位",
		},
		&writeGuardTool{
			name:    "batch_update_storyboard",
			desc:    "批量改写当前剧集的分镜描述与导演十要素字段（写操作，需人工确认）",
			title:   "确认批量更新分镜卡",
			summary: "AI 导演拟批量修改当前工作区分镜卡片内容",
		},
		&writeGuardTool{
			name:     "batch_generate_assets",
			generate: generate,
			spec:     spec,
			desc:     "向模型或 ComfyUI 算力池批量发起多张资产生成任务（消耗算力，需人工确认）",
			title:    "确认提交批量生成任务",
			summary:  "AI 导演拟向后台任务队列批量投递生图/合成作业",
		},
	}
}

func extractInterruptProposal(action *agentic.InterruptProposal, info any, checkpointID string) *agentic.InterruptProposal {
	if p, ok := info.(*interruptInfoPayload); ok && p != nil {
		propMap := map[string]any{}
		if p.ProposalJSON != "" {
			_ = json.Unmarshal([]byte(p.ProposalJSON), &propMap)
		}
		return &agentic.InterruptProposal{
			CheckpointID: checkpointID,
			ToolName:     p.ToolName,
			Title:        p.Title,
			Summary:      p.Summary,
			Proposal:     propMap,
			Status:       agentic.InterruptPending,
		}
	}
	return action
}
