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
	name    string
	desc    string
	params  map[string]*schema.ParameterInfo
	spec    agentapp.RunExecutionSpec
	invoker func(context.Context, agentapp.RunExecutionSpec, string, string) (string, error)
}

func (t *readOnlyDomainTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	info := &schema.ToolInfo{Name: t.name, Desc: t.desc}
	if len(t.params) > 0 {
		info.ParamsOneOf = schema.NewParamsOneOfByParams(t.params)
	}
	return info, nil
}

func (t *readOnlyDomainTool) InvokableRun(ctx context.Context, argumentsInJSON string, _ ...einoTool.Option) (string, error) {
	if t.invoker != nil {
		return t.invoker(ctx, t.spec, t.name, argumentsInJSON)
	}
	return "", fmt.Errorf("%s 尚未接入业务数据，未读取任何内容", t.name)
}

// writeGuardTool enforces Eino ADK human-in-the-loop StatefulInterrupt before executing mutating or GPU-batch actions.
type writeGuardTool struct {
	name     string
	desc     string
	title    string
	summary  string
	params   map[string]*schema.ParameterInfo
	generate func(context.Context, agentapp.RunExecutionSpec, string) (string, error)
	invoker  func(context.Context, agentapp.RunExecutionSpec, string, string) (string, error)
	spec     agentapp.RunExecutionSpec
}

func (t *writeGuardTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	info := &schema.ToolInfo{Name: t.name, Desc: t.desc}
	if t.generate != nil {
		info.ParamsOneOf = schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
			"prompt":         {Type: schema.String, Required: true, Desc: "基于用户已确认的视觉需求写成可直接执行的生图提示词"},
			"aspect_ratio":   {Type: schema.String, Desc: "用户要求的画幅，例如 1:1、16:9、9:16"},
			"count":          {Type: schema.Integer, Desc: "需要生成的数量，1 到 4，默认 1"},
			"reference_urls": {Type: schema.Array, ElemInfo: &schema.ParameterInfo{Type: schema.String}, Desc: "可选参考图 URL 列表，用于图生图/风格参考"},
		})
	} else if len(t.params) > 0 {
		info.ParamsOneOf = schema.NewParamsOneOfByParams(t.params)
	}
	return info, nil
}

func (t *writeGuardTool) InvokableRun(ctx context.Context, argumentsInJSON string, _ ...einoTool.Option) (string, error) {
	wasInterrupted, hasState, saved := einoTool.GetInterruptState[interruptSavedState](ctx)
	if wasInterrupted && hasState {
		if t.generate != nil {
			return t.generate(ctx, t.spec, saved.ArgsJSON)
		}
		if t.invoker != nil {
			return t.invoker(ctx, t.spec, t.name, saved.ArgsJSON)
		}
		return "", fmt.Errorf("%s 尚未接入执行器，未修改任何数据", t.name)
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

type studioUIActionTool struct {
	name    string
	kind    string
	route   string
	label   string
	desc    string
	params  map[string]*schema.ParameterInfo
	spec    agentapp.RunExecutionSpec
	invoker func(context.Context, agentapp.RunExecutionSpec, string, string) (string, error)
}

func (t *studioUIActionTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	info := &schema.ToolInfo{Name: t.name, Desc: t.desc}
	if len(t.params) > 0 {
		info.ParamsOneOf = schema.NewParamsOneOfByParams(t.params)
	}
	return info, nil
}

func allowedStudioRoute(raw string) string {
	trimmed := strings.TrimSpace(raw)
	switch trimmed {
	case "/studio", "/studio/image", "/studio/canvas", "/studio/drama", "/studio/editor", "/studio/audio", "/studio/connectors", "/studio/copywriting", "/studio/workflows", "/studio/delivery":
		return trimmed
	default:
		return "/studio"
	}
}

func (t *studioUIActionTool) InvokableRun(ctx context.Context, argumentsInJSON string, _ ...einoTool.Option) (string, error) {
	if t.invoker != nil {
		return t.invoker(ctx, t.spec, t.name, argumentsInJSON)
	}
	args := map[string]any{}
	if strings.TrimSpace(argumentsInJSON) != "" {
		_ = json.Unmarshal([]byte(argumentsInJSON), &args)
	}
	route := t.route
	if t.kind == "navigate" {
		if r, ok := args["route"].(string); ok {
			route = allowedStudioRoute(r)
		}
	}
	label := t.label
	if reason, ok := args["reason"].(string); ok && strings.TrimSpace(reason) != "" {
		label = strings.TrimSpace(reason)
	}
	out, _ := json.Marshal(map[string]any{
		"status": "ui_action_dispatched",
		"ui_action": map[string]any{
			"kind":   t.kind,
			"route":  route,
			"label":  label,
			"params": args,
		},
	})
	return string(out), nil
}

func buildBuiltinTools(
	spec agentapp.RunExecutionSpec,
	generate func(context.Context, agentapp.RunExecutionSpec, string) (string, error),
	domainInvoker func(context.Context, agentapp.RunExecutionSpec, string, string) (string, error),
	douyinInvoker func(context.Context, agentapp.RunExecutionSpec, string, string) (string, error),
	connectorInvoker func(context.Context, agentapp.RunExecutionSpec, string, string) (string, error),
) []einoTool.BaseTool {
	tools := []einoTool.BaseTool{
		&studioUIActionTool{
			name:  "studio_navigate",
			kind:  "navigate",
			route: "/studio",
			label: "AI 导演已切换当前工作台页面",
			desc:  "自动跳转到左侧工作台指定页面（/studio、/studio/image、/studio/canvas、/studio/drama、/studio/editor、/studio/audio、/studio/connectors），右侧 AI 导演对话窗保持不断开。",
			params: map[string]*schema.ParameterInfo{
				"route":  {Type: schema.String, Required: true, Desc: "目标路由，例如 /studio/image、/studio/canvas、/studio/drama、/studio/editor、/studio/audio"},
				"reason": {Type: schema.String, Desc: "本次页面跳转简短说明"},
			},
		},
		&studioUIActionTool{
			name:  "studio_create_image",
			kind:  "create_image",
			route: "/studio/image",
			label: "AI 导演已跳转「图像创作」并开始生图",
			desc:  "自动跳转到「图像创作」(/studio/image)，填入生图提示词、画幅比例和清晰度并自动触发图像生成任务。",
			params: map[string]*schema.ParameterInfo{
				"prompt":          {Type: schema.String, Required: true, Desc: "优化后的完整生图视觉提示词"},
				"aspect_ratio":    {Type: schema.String, Desc: "画幅比例，例如 1:1、16:9、9:16、2:3、3:4"},
				"resolution":      {Type: schema.String, Desc: "清晰度档位，例如 1K 或 2K"},
				"negative_prompt": {Type: schema.String, Desc: "反向提示词（可选）"},
				"reference_urls":  {Type: schema.Array, ElemInfo: &schema.ParameterInfo{Type: schema.String}, Desc: "可选参考图地址列表（如用户上传的 /api/v1/media/... 原图地址），用于以图生图"},
				"count":           {Type: schema.Integer, Desc: "生成张数 1 到 4，默认 1"},
				"auto_submit":     {Type: schema.Boolean, Desc: "是否立即提交生成，默认 true"},
			},
		},
		&studioUIActionTool{
			name:  "studio_canvas_generate",
			kind:  "canvas_generate",
			route: "/studio/canvas",
			label: "AI 导演已跳转「无限画布」并开始多模型对比",
			desc:  "自动跳转到「无限画布」(/studio/canvas)，填入提示词与比例并触发多模型并行对比生成。",
			params: map[string]*schema.ParameterInfo{
				"prompt":       {Type: schema.String, Required: true, Desc: "多模型并行生成提示词"},
				"aspect_ratio": {Type: schema.String, Desc: "画幅比例，例如 1:1、16:9、9:16"},
				"auto_submit":  {Type: schema.Boolean, Desc: "是否立即开始生成，默认 true"},
			},
		},
		&studioUIActionTool{
			name:    "studio_create_drama",
			kind:    "create_drama",
			route:   "/studio/drama",
			label:   "AI 导演已跳转「漫剧工坊」并生成剧本分镜",
			spec:    spec,
			invoker: domainInvoker,
			desc:    "在服务端直接创建或续写漫剧分集并拆解十要素分镜（续写现有剧集请传 series_id 或 series_title，严禁重复建剧），默认自动提交本集分镜图批量生成任务并联动左侧「漫剧工坊」。",
			params: map[string]*schema.ParameterInfo{
				"series_id":           {Type: schema.String, Desc: "已有漫剧系列 ID（续集必填，先用 read_story_bible 获取）"},
				"series_title":        {Type: schema.String, Desc: "剧集名称（若匹配现有剧集将自动续写；不匹配才新建）"},
				"episode_number":      {Type: schema.Integer, Desc: "目标集数编号（例如第 3 集传 3）"},
				"episode_title":       {Type: schema.String, Desc: "本集标题（可选，例如《昼夜均分·星图归位》）"},
				"scene_idea":          {Type: schema.String, Required: true, Desc: "故事创意或单集剧情大纲"},
				"genre":               {Type: schema.String, Desc: "题材风格（如 都市、国风奇幻、赛博科幻）"},
				"target_shots":        {Type: schema.Integer, Desc: "目标分镜数量，默认 4"},
				"auto_submit":         {Type: schema.Boolean, Desc: "是否自动提交素材批量生成任务，默认 true"},
				"auto_generate_kinds": {Type: schema.Array, ElemInfo: &schema.ParameterInfo{Type: schema.String}, Desc: "自动批量生成的素材类型数组，可选 image、audio、video，默认 [\"image\"]"},
			},
		},
		&studioUIActionTool{
			name:    "studio_drama_batch_generate",
			kind:    "create_drama",
			route:   "/studio/drama",
			label:   "AI 导演已批量提交分镜素材任务",
			spec:    spec,
			invoker: domainInvoker,
			desc:    "对指定漫剧分集执行服务端全集批量素材生成（自动挂载到每个分镜的 candidates 并返回真实任务 ID），会自动跳过已有成功产物的镜头。生成分镜图/配音/视频时必须调用此工具，不要调用 batch_generate_assets。",
			params: map[string]*schema.ParameterInfo{
				"series_id":    {Type: schema.String, Desc: "漫剧系列 ID（可选，不传 episode_id 时取最新一集）"},
				"series_title": {Type: schema.String, Desc: "漫剧系列名称（可选）"},
				"episode_id":   {Type: schema.String, Desc: "目标分集 ID（推荐传入）"},
				"kinds":        {Type: schema.Array, ElemInfo: &schema.ParameterInfo{Type: schema.String}, Desc: "要批量生成的类型数组：image、audio、video"},
			},
		},
		&studioUIActionTool{
			name:    "studio_drama_push_editor",
			kind:    "editor_action",
			route:   "/studio/editor",
			label:   "AI 导演已装配剪辑工程并打开剪辑台",
			spec:    spec,
			invoker: domainInvoker,
			desc:    "把指定漫剧分集已生成的分镜视频/画面/配音/字幕自动选中并装配到真实剪辑工程（创建新工程或更新原工程），可选直接提交 MP4 渲染，并自动跳转到剪辑台打开该工程。",
			params: map[string]*schema.ParameterInfo{
				"series_id":         {Type: schema.String, Desc: "漫剧系列 ID（可选）"},
				"series_title":      {Type: schema.String, Desc: "漫剧系列名称（可选）"},
				"episode_id":        {Type: schema.String, Desc: "目标分集 ID（推荐传入）"},
				"editor_project_id": {Type: schema.String, Desc: "若需更新已有剪辑工程则传入；留空则新建"},
				"auto_render":       {Type: schema.Boolean, Desc: "装配完成后是否立即提交 MP4 渲染，默认 false"},
				"subtitles":         {Type: schema.String, Desc: "字幕模式：burn、embedded 或 off"},
			},
		},
		&studioUIActionTool{
			name:  "studio_editor_action",
			kind:  "editor_action",
			route: "/studio/editor",
			label: "AI 导演已跳转「剪辑合成」执行操作",
			desc:  "自动跳转到「剪辑合成」(/studio/editor)，可切换指定工程、播放预览、AI 粗剪、切换 BGM 闪避或提交 MP4 渲染。",
			params: map[string]*schema.ParameterInfo{
				"action":     {Type: schema.String, Required: true, Desc: "操作类型：open、play、rough_cut、render_mp4 或 toggle_ducking"},
				"project_id": {Type: schema.String, Desc: "目标剪辑工程 ID（可选）"},
			},
		},
		&studioUIActionTool{
			name:  "studio_audio_generate",
			kind:  "audio_generate",
			route: "/studio/audio",
			label: "AI 导演已跳转「声音实验室」执行音频操作",
			desc:  "自动跳转到「声音实验室」(/studio/audio)，切换指定页签并填入提示词发起 BGM/音效生成或引导操作。",
			params: map[string]*schema.ParameterInfo{
				"mode":         {Type: schema.String, Required: true, Desc: "页签或模式：bgm、sfx、dubbing、voices、realtime 或 asr"},
				"prompt":       {Type: schema.String, Desc: "BGM 或音效描述提示词"},
				"style":        {Type: schema.String, Desc: "风格标签，例如 guofeng、cyber、cinematic"},
				"duration_sec": {Type: schema.Integer, Desc: "音频时长（2 到 30 秒，默认 5）"},
				"auto_submit":  {Type: schema.Boolean, Desc: "是否立即生成 BGM/音效，默认 true"},
			},
		},
		&readOnlyDomainTool{
			name:    "read_story_bible",
			desc:    "只读读取当前工作区剧集设定库中的角色设定、三视图版本与分镜摘要",
			spec:    spec,
			invoker: domainInvoker,
		},
		&readOnlyDomainTool{
			name:    "inspect_canvas_layers",
			desc:    "只读检查当前工作区无限设计画布中的节点、比例与海报图层状态",
			spec:    spec,
			invoker: domainInvoker,
		},
		&readOnlyDomainTool{
			name:    "query_compute_nodes",
			desc:    "只读查询算力池中在线 ComfyUI / 语音 GPU 节点状态与可用槽位",
			spec:    spec,
			invoker: domainInvoker,
		},
		&readOnlyDomainTool{
			name:    "list_failed_tasks",
			desc:    "只读列出当前工作区近期失败或已取消的异步任务及其错误原因",
			spec:    spec,
			invoker: domainInvoker,
		},
		&readOnlyDomainTool{
			name: "get_editor_project",
			desc: "只读读取当前工作区剪辑工程摘要（轨道、片段数、缺失素材、字幕与最新渲染地址）",
			params: map[string]*schema.ParameterInfo{
				"project_id": {Type: schema.String, Desc: "可选指定剪辑工程 ID"},
			},
			spec:    spec,
			invoker: domainInvoker,
		},
		&writeGuardTool{
			name:    "retry_failed_task",
			desc:    "重新投递失败或已取消的异步任务（写操作，需人工确认）",
			title:   "确认重试失败任务",
			summary: "AI 导演拟重新执行指定的失败异步任务",
			params: map[string]*schema.ParameterInfo{
				"task_id": {Type: schema.String, Required: true, Desc: "需要重试的任务 ID"},
			},
			invoker: domainInvoker,
			spec:    spec,
		},
		&writeGuardTool{
			name:    "batch_update_storyboard",
			desc:    "批量改写当前剧集的分镜描述与导演十要素字段（写操作，需人工确认）",
			title:   "确认批量更新分镜卡",
			summary: "AI 导演拟批量修改当前工作区分镜卡片内容",
			params: map[string]*schema.ParameterInfo{
				"episode_id":  {Type: schema.String, Required: true, Desc: "目标分集 ID"},
				"shot_id":     {Type: schema.String, Desc: "要更新的分镜 ID（留空则新建）"},
				"sequence_no": {Type: schema.Integer, Desc: "镜头序号"},
				"title":       {Type: schema.String, Required: true, Desc: "分镜标题"},
			},
			invoker: domainInvoker,
			spec:    spec,
		},
		&writeGuardTool{
			name:    "trigger_editor_render",
			desc:    "提交剪辑工程的 MP4 渲染任务（写操作，需人工确认）",
			title:   "确认提交 MP4 渲染",
			summary: "AI 导演拟向渲染队列提交成片合成任务",
			params: map[string]*schema.ParameterInfo{
				"project_id": {Type: schema.String, Required: true, Desc: "目标剪辑工程 ID"},
				"subtitles":  {Type: schema.String, Desc: "字幕模式：burn、embedded 或 off"},
			},
			invoker: domainInvoker,
			spec:    spec,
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
