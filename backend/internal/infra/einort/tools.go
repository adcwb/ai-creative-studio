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

type douyinReadTool struct {
	name    string
	desc    string
	params  map[string]*schema.ParameterInfo
	spec    agentapp.RunExecutionSpec
	invoker func(context.Context, agentapp.RunExecutionSpec, string, string) (string, error)
}

func (t *douyinReadTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	info := &schema.ToolInfo{Name: t.name, Desc: t.desc}
	if len(t.params) > 0 {
		info.ParamsOneOf = schema.NewParamsOneOfByParams(t.params)
	}
	return info, nil
}

func (t *douyinReadTool) InvokableRun(ctx context.Context, argumentsInJSON string, _ ...einoTool.Option) (string, error) {
	if t.invoker == nil {
		return `{"error":"抖音 CLI 运行时尚未启用"}`, nil
	}
	return t.invoker(ctx, t.spec, t.name, argumentsInJSON)
}

func buildBuiltinTools(
	spec agentapp.RunExecutionSpec,
	generate func(context.Context, agentapp.RunExecutionSpec, string) (string, error),
	douyinInvoker func(context.Context, agentapp.RunExecutionSpec, string, string) (string, error),
	connectorInvoker func(context.Context, agentapp.RunExecutionSpec, string, string) (string, error),
) []einoTool.BaseTool {
	tools := []einoTool.BaseTool{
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
	if douyinInvoker != nil {
		tools = append(tools,
			&douyinReadTool{
				name:    "douyin_auth_status",
				desc:    "只读检查当前用户在内置 douyin-open-cli 中的抖音扫码授权状态与 OpenID",
				spec:    spec,
				invoker: douyinInvoker,
			},
			&douyinReadTool{
				name: "douyin_list_videos",
				desc: "只读拉取当前已授权抖音账号的近期作品列表及播放/点赞数据",
				params: map[string]*schema.ParameterInfo{
					"count": {Type: schema.Integer, Desc: "拉取条数，范围 1 到 30，默认 10"},
				},
				spec:    spec,
				invoker: douyinInvoker,
			},
			&douyinReadTool{
				name: "douyin_list_favorites",
				desc: "只读拉取当前已授权抖音账号收藏的对标视频列表",
				params: map[string]*schema.ParameterInfo{
					"count": {Type: schema.Integer, Desc: "拉取条数，范围 1 到 30，默认 10"},
				},
				spec:    spec,
				invoker: douyinInvoker,
			},
			&douyinReadTool{
				name: "douyin_extract_video_text",
				desc: "只读提取指定抖音作品 ID 的官方干净逐字稿文案（high_quality_text）用于剧本改写或选题拆解",
				params: map[string]*schema.ParameterInfo{
					"item_id": {Type: schema.String, Required: true, Desc: "抖音作品 item_id"},
				},
				spec:    spec,
				invoker: douyinInvoker,
			},
		)
	}
	if connectorInvoker != nil {
		tools = append(tools,
			&douyinReadTool{
				name:    "connector_list_available",
				desc:    "只读列出当前已启用且用户可访问的外部生态连接器（如 douyin、feishu、xiaohongshu）及其登录与能力状态",
				spec:    spec,
				invoker: connectorInvoker,
			},
			&douyinReadTool{
				name: "connector_search_resources",
				desc: "只读检索指定连接器（feishu 飞书文档/云盘、xiaohongshu 小红书笔记、douyin 抖音作品/收藏）的资料列表",
				params: map[string]*schema.ParameterInfo{
					"code":  {Type: schema.String, Required: true, Desc: "连接器编码：douyin、feishu 或 xiaohongshu"},
					"kind":  {Type: schema.String, Desc: "资源类型（可选）：如 docs / drive / notes / topics / videos / favorites"},
					"query": {Type: schema.String, Desc: "搜索关键词"},
					"count": {Type: schema.Integer, Desc: "返回数量，1 到 30，默认 10"},
				},
				spec:    spec,
				invoker: connectorInvoker,
			},
			&douyinReadTool{
				name: "connector_read_resource",
				desc: "只读读取指定连接器中的单条文档、笔记正文或视频逐字稿文本，用于创作灵感与分镜改写",
				params: map[string]*schema.ParameterInfo{
					"code": {Type: schema.String, Required: true, Desc: "连接器编码：douyin、feishu 或 xiaohongshu"},
					"id":   {Type: schema.String, Required: true, Desc: "目标资源 ID（如飞书 doc token、小红书 note_id 或抖音 item_id）"},
					"kind": {Type: schema.String, Desc: "可选资源子类型"},
				},
				spec:    spec,
				invoker: connectorInvoker,
			},
		)
	}
	return tools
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
