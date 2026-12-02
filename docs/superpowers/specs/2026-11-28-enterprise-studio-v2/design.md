# 企业级私有 AI 创作平台详细架构设计（Design）

- **状态**：`Ready`
- **日期**：`2026-11-28`
- **基线 SHA**：`701dcd8`

---

## 1. 视觉与交互设计系统（UI/UX & Navigation Design）

### 1.1 为什么旧版 UI 改了多轮仍不讨设计师喜欢？
1. **导航树像 ERP 后台**：把低频系统管理与高频创作画布并列成 5 组 15 项文字折叠树，挤压画布横向空间，且视觉重心碎裂。
2. **背景存在色偏干扰**：视觉设计师在审视人像肤色、电商产品图与电影分镜色调时，周围界面如果带有森林绿或暖黄底色，人眼会产生互补色错觉（Simultaneous Contrast）。专业影像软件（DaVinci Resolve、Capture One、Figma Dark、Runway）无一例外采用**光学中性无彩度灰黑底色**。

### 1.2 光学暗房色板与排版 Token 系统（Design Tokens）

保留 `antd@6.7` 组件底座（移除旧版 `antd-mobile` 依赖），重做 `StudioTheme` Token 映射，收敛为两套专业校色级主题：

| 语义 Token | 黑曜石暗房（Obsidian Darkroom，默认） | 标准日光看样台（Daylight D65，可选） | 设计意图 |
| --- | --- | --- | --- |
| `--studio-canvas` | `#0D0E11` | `#EBEEF2` | 画布/监视器底层，近零彩度，不干扰作品色彩判断 |
| `--studio-surface-1` | `#14161B` | `#F7F8FA` | 56px 左侧图标轨、右侧副驾底板、底部时间轴框架 |
| `--studio-surface-2` | `#1C1F26` | `#FFFFFF` | 悬浮工具条、节点卡片、轨道片段容器 |
| `--studio-hairline` | `#282C36` | `#DDE1E8` | `1px` 精密机械倒角分割线，替代廉价大面积模糊阴影 |
| `--studio-ink` | `#F3F5F8` | `#121418` | 主文案与高对比参数读数 |
| `--studio-muted` | `#8A92A3` | `#5E6675` | 次要说明、快捷键角标 |
| `--studio-accent` | `#5E6AD2` | `#4F5BD5` | 光学靛蓝——AI 激活态、节点连线、主操作聚焦 |
| `--studio-tally` | `#F59E0B` | `#D97706` | 摄影机 Tally 琥珀色——时间轴播放头、算力运行中、直播推流态 |

- **字体与数字排版规范**：
  - 界面与中文正文：`Inter Variable` + `"HarmonyOS Sans SC", "PingFang SC", "Microsoft YaHei UI", sans-serif`。
  - 时间码、分辨率、帧数、随机种子与 Token 计数强制启用等宽数字特性 `font-variant-numeric: tabular-nums` + `JetBrains Mono Variable`，拖动滑块或播放时间轴时数字绝不左右抖动。

### 1.3 双壳信息架构与彻底重做的左侧导航（StudioShell vs AdminShell）

```text
┌─── 创作端 StudioShell (/studio/*) ──────────────────────────────────────────────────────────┐
│ [Logo] │ 顶部 44px 极简上下文栏：项目/空间切换 ▾ │ 当前工作台状态 │ ⌘K 指令与Skill │ [切至管理台] │
├────────┼─────────────────────────────────────────────────────────┬──────────────────────────┤
│  56px  │                                                         │   340px 可收折双模右栏     │
│ 图标轨  │                                                         │  ┌──────────┬──────────┐ │
│        │                                                         │  │ 参数检查器│ AI 副驾  │ │
│ [1]灵感│                                                         │  └──────────┴──────────┘ │
│ [2]画布│               全出血沉浸式主舞台（Main Stage）             │  • 动态渲染当前模型       │
│ [3]漫剧│     （无限节点画布 / 故事圣经分镜板 / 有声监视器+多轨轴）    │    capability_json 控件  │
│ [4]剪辑│                                                         │  • 输入 / 唤起 @Skill     │
│ [5]声音│                                                         │  • 显示已挂载 MCP 工具    │
│ [6]数字│  <-- 仅管理员会话渲染 [6] 数字人演播厅 (带 ADM 角标)        │  • 修改画布前弹出         │
│   人ADM│                                                         │    Diff 预览确认卡        │
│ ────── │                                                         │                          │
│ [抽屉] │  <-- 点击弹出非模态“企业资产库抽屉”，直接拖素材进画布/轨道    │                          │
│ [任务] │  <-- 悬浮队列气泡（不打断当前创作）                        │                          │
│ [头像] │                                                         │                          │
└────────┴─────────────────────────────────────────────────────────┴──────────────────────────┘

┌─── 企业管理控制台 AdminShell (/admin/*，标准高密度 AntD 6 中台布局) ─────────────────────────┐
│ 左侧 220px 管理导航           │ 右侧企业治理视图                                              │
│ ├─ 组织与权限                 │ • 2000人多级部门树 + 成员表 + 跨部门项目组 + 数据范围矩阵      │
│ │   ├─ 部门与成员管理          │ • 供应商网关 & 自建 GPU 算力节点（心跳/显存/并发槽位）          │
│ │   ├─ 跨部门项目组            │ • 模型目录 & capability_json 可视化编辑器 & 业务槽位热绑定    │
│ │   └─ 角色权限与数据范围      │ • SKILL.md 包管理、版本发布、表单契约与在线沙箱试跑            │
│ ├─ 模型与算力中心              │ • MCP Server 注册表（ComfyUI / Figma / 内部工具连通性探测）   │
│ │   ├─ 供应商与 GPU 算力节点   │ • 部门/项目组调用统计、异常任务重查补偿与安全审计日志          │
│ │   ├─ 模型能力目录            │                                                             │
│ │   └─ 业务槽位路由绑定        │                                                             │
│ ├─ Agent · Skills · MCP       │                                                             │
│ │   ├─ Skills 技能仓库         │                                                             │
│ │   ├─ MCP 服务网关            │                                                             │
│ │   └─ 专职 Agent 编排配置     │                                                             │
│ └─ 运营监控与审计              │                                                             │
│     ├─ 异步任务与异常补偿      │                                                             │
│     └─ 用量台账与安全审计      │                                                             │
└───────────────────────────────┴─────────────────────────────────────────────────────────────┘
```

---

## 2. 仓库工程目录与清洁分层架构

全面清理 `backend/internal/application/`（原 399 个文件泥球）及旧 `FileStore`，形成清晰的仓内三端协同结构：

```text
ai-creative-studio/
├── api/
│   └── openapi.yaml                 # 统一 /api/v1 OpenAPI 3.1 契约（原位净室重写 v1，前后端唯一真源）
├── backend/                         # Go 1.25 + Eino 核心企业中台
│   ├── cmd/
│   │   ├── server/                  # HTTP/SSE/WebRTC 信令服务入口（支持 Linux & Windows Service）
│   │   ├── worker/                  # 异步生成、Eino 长任务、FFmpeg 渲染与剪映打包 Worker
│   │   └── studio-admin/            # 初始管理员引导、密钥轮换与数据库迁移 CLI
│   └── internal/
│       ├── architecture/            # AST 依赖边界守护测试（强制零跨层污染）
│       ├── domain/                  # 纯业务领域层（仅依赖 Go 标准库）
│       │   ├── iam/                 # 用户、部门树、跨部门组、角色、RBAC + DataScope 判定
│       │   ├── catalog/             # 四层模型定义、capability_json 校验器、算力节点状态机
│       │   ├── agentic/             # Agent、SKILL.md 元模型、MCP 工具声明、人机确认状态机
│       │   ├── asset/               # 企业资产库、提示词配方、固定版本血缘与可见性规则
│       │   ├── canvas/              # 无限画布图结构、图像生成与分层海报模型
│       │   ├── drama/               # 故事圣经、系列/季/集、原文映射、十要素分镜单元
│       │   ├── audio/               # 音色档案、克隆请求、字级字幕时间轴与闪避规则
│       │   ├── editor/              # 多轨非线性时间轴、关键帧、转场、剪映草稿映射规则
│       │   └── avatar/              # 管理员受控数字人档案、科普任务、实时会话与直播导播状态机
│       ├── app/                     # 用例编排层（按模块独立子包，每包 5~15 个高内聚文件）
│       │   ├── iamapp/
│       │   ├── catalogapp/
│       │   ├── agentapp/
│       │   ├── canvasapp/
│       │   ├── dramaapp/
│       │   ├── audioapp/
│       │   ├── editorapp/
│       │   └── avatarapp/
│       ├── infra/                   # 基础设施实现层
│       │   ├── postgres/            # SQL 迁移、pgx 仓库实现、单事务接单+租约队列
│       │   ├── blob/                # S3 / MinIO / 本地开发目录统一流式对象存储
│       │   ├── einort/              # Eino ChatModel 工厂、ADK Runner、Skill 中间件、Interrupt 存储
│       │   ├── mcpgw/               # Eino MCP 客户端池（STDIO 受控容器 / SSE / StreamableHTTP）
│       │   ├── providers/           # 云端厂商适配器（OpenAI/Claude/Gemini/Ark/MiniMax/Kling 等）
│       │   ├── compute/             # 内网 GPU 算力节点客户端（ComfyUI API/MCP、ai-workers 调度）
│       │   └── mediaengine/         # FFmpeg/FFprobe 流式合成器、质检器、剪映草稿 ZIP 构建器
│       └── transport/
│           └── httpapi/             # 路由、CSRF/OIDC/Session 中间件、SSE 流、WebRTC 信令代理
├── frontend/                        # React 19 + TS + Vite + AntD 6 双壳前端
│   └── src/
│       ├── shells/                  # StudioShell (56px Icon Rail) & AdminShell
│       ├── design-system/           # Obsidian / Daylight 主题 Token、共用控件、⌘K 面板
│       ├── studios/                 # home / canvas / drama / editor / audio / avatar 六大创作域
│       ├── copilot/                 # 右侧 Eino Agent 流式对话、@Skill 选择器、Interrupt 确认卡
│       ├── asset-drawer/            # 全局可拖拽企业资产抽屉
│       └── admin/                   # 部门与组、RBAC、模型与算力、Skills & MCP、任务与审计页
└── ai-workers/                      # Python 3.12 + PyTorch 自研 GPU 推理节点（独立容器部署）
    ├── worker_gateway/              # FastAPI 节点注册、心跳上报、任务拉取/回调与 WebRTC 媒体端点
    ├── engines/
    │   ├── voice_cosyvoice/         # CosyVoice 2/3 零样本克隆与流式 TTS
    │   ├── asr_funasr/              # FunASR / SenseVoice 字级时间戳与说话人分离
    │   ├── avatar_musetalk/         # MuseTalk 1.5 + MediaPipe 实拍底板高清口型合成
    │   ├── avatar_echomimic/        # EchoMimicV2 单图半身手势科普合成
    │   └── avatar_flashhead_rtc/    # SoulX-FlashHead + Silero VAD 实时双工对话与直播帧生成
    └── pyproject.toml
```

---

## 3. 核心领域与 PostgreSQL 数据架构设计

### 3.1 企业级用户、部门树、跨部门组与 RBAC（`iam_*`）

针对 2000 人企业（100~200 名设计师跨部门协作频繁）的场景，采用 **「行政部门树（管编制与基础归属）+ 虚拟项目组（管跨部门战役协作）+ 角色权限矩阵（管菜单/动作/模型/数据范围）」**：

```mermaid
erDiagram
    iam_departments ||--o{ iam_departments : "parent_id (ltree/materialized_path)"
    iam_departments ||--o{ iam_users : "primary_dept_id"
    iam_users ||--o{ iam_group_members : "belongs_to"
    iam_groups ||--o{ iam_group_members : "contains"
    iam_users ||--o{ iam_user_roles : "assigned"
    iam_groups ||--o{ iam_group_roles : "inherits"
    iam_roles ||--o{ iam_role_permissions : "grants"
    iam_roles ||--o{ iam_role_resource_grants : "model/skill/mcp whitelist"
```

- **核心表结构要点**：
  - `iam_departments`：`id`, `parent_id`, `ancestors_path`（如 `/root/brand/visual_1/`，支持单条索引查询含子部门数据范围）, `name`, `leader_user_id`, `sort_order`, `status`。
  - `iam_users`：`id`, `employee_no`（工号唯一）, `username`, `display_name`, `email`, `avatar_url`, `primary_dept_id`, `auth_provider`（`local` | `oidc`）, `external_subject`, `password_hash`, `status`, `last_login_at`。
  - `iam_groups`（跨部门设计组/专项组）：`id`, `name`, `code`, `description`, `owner_user_id`, `archived_at`；`iam_group_members`(`group_id`, `user_id`, `member_role`)。
  - `iam_roles`：`id`, `code`（内置：`super_admin`、`dept_manager`、`senior_designer`、`designer`、`reviewer`；支持自定义角色）, `name`, `data_scope`（`1:SELF`, `2:GROUP`, `3:DEPT`, `4:DEPT_AND_CHILDREN`, `5:ALL_PUBLIC`）。
  - `iam_role_permissions`：绑定细粒度权限码，统一采用 `<domain>:<resource>:<action>` 命名：
    - 菜单与壳层：`menu:studio:canvas`、`menu:studio:drama`、`menu:studio:editor`、`menu:studio:audio`、**`menu:studio:avatar`（仅 `super_admin` 拥有）**、`menu:admin:console`
    - 业务与治理：`asset:library:publish_dept`、`asset:library:publish_company`、`iam:user:manage`、`catalog:model:manage`、`agent:skill:publish`、`agent:mcp:manage`、**`avatar:studio:full_control`（仅 `super_admin` 拥有）**
  - `iam_role_resource_grants`：控制特定角色或用户组允许调用的模型槽位/高优模型、专用 Skill 或 MCP Server（支持“默认全员可用基础模型 + 视频大模型/专用算力按组白名单开放”）。

### 3.2 四层解耦模型目录与 GPU 算力池（`ai_*` & `compute_*`）

借鉴 `aid-studio` 的模型能力契约思想并针对内网自建算力升级：

1. **第一层：连接与算力节点（`ai_providers` & `compute_nodes`）**
   - `ai_providers`：云端或内网兼容网关（`provider_code`、`protocol` 如 `openai_chat` / `anthropic_messages` / `gemini_native` / `ark_visual` / `minimax_video` / `kling_video`、`base_url`、KEK 加密的 `encrypted_credential`、并发上限 `max_concurrency`）。
   - `compute_nodes`：内网自建 GPU 节点（`node_type`: `comfyui` | `voice_worker` | `avatar_worker`，`endpoint_url`，`webrtc_url`，`gpu_info_json`，`supported_engines` 如 `["musetalk_1_5", "flashhead_1_3b", "cosyvoice_2", "funasr"]`，`max_slots`，`active_leases`，`last_heartbeat_at`，`status`）。
2. **第二层：模型与官方能力契约（`ai_models` & `ai_model_capabilities`）**
   - 同一个底层模型可声明多项能力（如文生图、图生图、局部重绘），每项能力附带严格 JSON Schema 校验的 `capability_spec`：
     ```json
     {
       "modality": "image_generation",
       "aspectRatios": ["1:1", "3:4", "4:3", "16:9", "9:16"],
       "resolutions": ["1K", "2K", "4K"],
       "maxReferenceImages": 4,
       "supportsInpaintMask": true,
       "maxPromptChars": 4000,
       "brandIcon": "flux"
     }
     ```
3. **第三层：业务槽位路由绑定（`ai_slot_bindings`）**
   - 平台预置固定语义槽位（如 `copilot.planner`、`canvas.image_fast`、`canvas.image_hq`、`drama.script_writer`、`drama.storyboard_director`、`drama.shot_video`、`audio.tts_clone`、`audio.asr_transcribe`、`avatar.lipsync_hd`、`avatar.realtime_rtc`）。
   - 每个槽位可绑定 1 个主模型能力 + N 个候选模型（供设计师在前端下拉切换）+ 可选降级备选。更换底层供应商对上层业务代码零侵入。
4. **第四层：执行准入、异步租约与用量台账（`ai_tasks` & `ai_usage_ledger`）**
   - 延续现有项目最优秀的 **PostgreSQL 单事务“接单 + 幂等键登记 + 队列任务入库”** 设计，Worker 使用租约 Token 续期并在终态同一事务回写产物资产与 `ai_usage_ledger`（记录 `dept_id`、`group_id`、`user_id`、`model_id`、`latency_ms`、`input_tokens`、`output_tokens`、`media_seconds`）。

---

## 4. Eino Agent · Skills (`SKILL.md`) · MCP 引擎架构

将 `github.com/cloudwego/eino` 从当前的简单函数链全面升级为企业级多模态智能体中枢：

```mermaid
flowchart LR
    UI["右侧 AI 副驾 / ⌘K / 画布批注"] -->|SSE + Interrupt/Resume| Runner["Eino ADK Runner"]
    Runner --> RouterAgent["Studio 主控路由 Agent"]
    RouterAgent --> SkillMW["Skill 中间件 (SKILL.md 动态装载)"]
    SkillMW --> BuiltinSkills["内置与企业自定义 Skills\n(分镜拆解/海报套版/脚本精修/Comfy工作流)"]
    RouterAgent --> ToolsNode["Eino ToolsNode (统一工具沙箱)"]
    ToolsNode --> InternalTools["平台领域 Tools\n(读故事圣经/建画布节点/排时间轴/审片检查)"]
    ToolsNode --> MCPHost["MCP 客户端网关 (eino-ext/mcp)"]
    MCPHost --> ComfyMCP["内网 ComfyUI MCP"]
    MCPHost --> FigmaMCP["Figma 设计稿 MCP"]
    MCPHost --> BrandMCP["企业品牌规范/知识库 MCP"]
```

### 4.1 企业级 `SKILL.md` 规范与生命周期
- 每个 Skill 在数据库中对应 `agent_skills`（唯一 `slug`、分类、适用工作台、可见部门/组）与不可变的 `agent_skill_versions`（`semver`、`skill_markdown`、`input_schema_json`、`bound_tool_names`、`example_io`）。
- 兼容业界通用 `SKILL.md` 格式（YAML Frontmatter + Markdown 指令），管理员可直接把外部优秀 `SKILL.md` 目录打包上传导入，也可在后台可视化编辑输入表单（例如让 `@电商节日海报` Skill 在设计师点选时自动弹出“产品卖点、主色调、尺寸规格”三个简洁填空项，填完直接驱动画布出图）。

### 4.2 MCP 服务网关治理
- `agent_mcp_servers` 表管理连接配置：传输类型（`streamable_http` | `sse` | `stdio`）、端点 URL、认证头（KEK 加密存储）、超时毫秒数、允许暴露给哪些角色的 `tool_allowlist`。
- 安全硬边界：`stdio` 类型仅允许平台部署白名单内的受控容器内二进制，禁止管理员通过 Web 界面注入任意宿主机 Shell 命令。

### 4.3 人机协同审片（Human-in-the-Loop Interrupt）
- 凡涉及**写操作或批量消耗 GPU 算力**的 Tool（如“一键替换第 3 集全部 24 个分镜描述”、“批量发起 12 张角色设定图生成”），Tool 执行前触发 Eino ADK `Interrupt`，向前端推送结构化 `ActionProposalCard`（列出受影响镜头、预计调用模型与参数对比），设计师点击“确认执行”后携带 `checkpoint_id` 调用 `/api/v1/copilot/runs/{id}/resume` 继续执行。

---

## 5. 五大专业创作工作台关键工程设计

1. **无限设计画布（`/studio/canvas`）**
   - 基于 `@xyflow/react` 定制五类专业节点：`PromptGeneratorNode`（支持勾选 1~4 个模型并发出图对比）、`ImageArtboardNode`（支持原图查看、局部涂抹蒙版 Inpaint、引用连线锚点）、`PosterComposerNode`（集成独立 Canvas 文字排版、字距行距、品牌 Logo 图层锁与对齐辅助线）、`ComfyAppNode`（将后台绑定的复杂 ComfyUI 工作流渲染为极简参数卡）、`StickyNoteNode`（团队审片批注）。
   - 集成浏览器端轻量去背景能力（WASM/WebGPU 模型按需懒加载）与服务端高精度抠图双通道。
2. **漫剧与短剧工坊（`/studio/drama`）**
   - 继承并提纯现有代码库最具壁垒的 **故事圣经（Story Bible）** 领域模型（世界观设定、固定版本角色卡+三视图+专属音色绑定、固定场景资产、道具库、连续性冲突检查）。
   - 采用三栏联动视图：**左栏「剧本章节与原文锚点」 ⇄ 中栏「场次与十要素导演分镜卡片流（景别/运镜/角度/光影/情绪/对白/音效/首尾帧）」 ⇄ 右栏「资产参考绑定与候选抽卡历史」**，点击任意分镜高亮对应剧本原文，选定最佳视频片段后一键组装成当前集粗剪时间轴。
3. **有声实时剪辑台与剪映草稿导出（`/studio/editor`）**
   - **实时有声预览架构**：弃用旧版无声低清预览，前端引入基于 **WebCodecs + WebAudio API**（选用 MIT 许可的 `@webav/av-canvas` 或自研轻量合成管线）的实时帧解码器与混音图（GainNode 实现配音轨出现时自动平滑压低 BGM 轨增益）。
   - **剪映专业版草稿导出器（`JianYingDraftBuilder`）**：
     - 在 Go 后端 `infra/mediaengine/jianying/` 净室实现剪映本地草稿协议生成：将时间轴的分辨率、帧率、视频主轨/画中画轨（含裁剪入出点 `source_timerange` 与目标时间轴 `target_timerange`，单位微秒 `μs`）、多条音频轨（原声/TTS 配音/BGM 音量增益）、SRT/文本字幕轨编译为 `draft_content.json` 与 `draft_meta_info.json`，连同引用的原始高清视频/音频切片通过流式 ZIP 打包输出，附带清晰的一页解压导入指引。
4. **声音实验室（`/studio/audio`）**
   - 分为 **「音色工坊（企业标准音色 + 零样本克隆）」**、**「多角色台词合成台（剧本台词导入 → 自动匹配角色绑定音色 → 逐句语速/停顿/重音试听微调）」** 与 **「智能听写转录台（音视频上传 → FunASR 说话人分离 + 字级时间戳 → 波形轴可视化校对 → 导出 SRT/VTT 或送入剪辑台）」**。
5. **自研数字人演播厅（`/studio/avatar`，现阶段 Admin-Only）**
   - 见第 6 节专项架构。

---

## 6. 自研数字人系统架构（Admin-Only Phase）

```mermaid
sequenceDiagram
    participant Admin as 系统管理员浏览器 (/studio/avatar)
    participant GoAPI as Go 核心中台 (鉴权/信令/队列/Eino Agent)
    participant PyWorker as Python GPU 数字人节点 (ai-workers)
    participant LiveDest as OBS 虚拟源窗口 / RTMP 直播推流目标

    Note over Admin,GoAPI: 所有请求先经 FR-IAM-04 校验 avatar:studio:full_control 管理员权限
    rect rgb(28, 31, 38)
        Note right of Admin: 模式 A：照片/实拍底板科普成片合成
        Admin->>GoAPI: 提交形象档案 + 科普文案/音频 (选择 MuseTalk 1.5 或 EchoMimicV2)
        GoAPI->>PyWorker: 派发租约任务 (先调 CosyVoice 合成语音 + FunASR 字级字幕，再驱动口型渲染)
        PyWorker-->>GoAPI: 流式上传 1080p MP4 (带合规 AI 合成角标) 至 S3/MinIO 并回调完成
    end
    rect rgb(22, 36, 46)
        Note right of Admin: 模式 B & C：WebRTC 实时双工对话 & 直播导播台
        Admin->>GoAPI: 请求创建实时演播会话 (绑定知识库 / MCP / 巡航脚本)
        GoAPI->>PyWorker: 分配独占 GPU 实时槽位并交换 WebRTC SDP/ICE
        Admin<<->>PyWorker: WebRTC 低延迟音视频双向流 (Silero VAD + SoulX-FlashHead)
        PyWorker->>GoAPI: ASR 文本 / 直播弹幕提问 -> 调用 Eino Agent 流式生成回答文本
        GoAPI-->>PyWorker: 流式返回回答句段 -> CosyVoice 流式音频 -> FlashHead 实时口型帧
        Admin->>PyWorker: 导播台点击「真人麦克风接管」-> 直接以管理员实时语音驱动数字人口型
        PyWorker-->>LiveDest: 输出纯净绿幕/成品画面至浏览器采集窗口 (OBS/直播伴侣) 或 FFmpeg RTMP 推流
    end
```

- **合规与工程保障**：
  1. 人脸检测与关键点裁剪统一采用 Apache-2.0 的 `MediaPipe`，彻底排除 `InsightFace` 非商用依赖。
  2. 直播导播台内置 **「巡航态 → 弹幕插播态（当前句说完平滑切入问答，答完回到巡航断点） → 真人接管态（最高优先级立即静音 TTS 改由麦克风音频驱动口型）」** 三态无闪烁切换机，配合 OBS 浏览器源本地走官方直播伴侣推流，最大限度规避社媒平台风控封禁。

---

## 7. 架构师预设工程决策清单（Builder Calls）

以下技术细节无需业务方逐一费心决策，由架构设计统一拍板（若你有特殊偏好可随时覆盖）：

1. **数据库与本地开发环境**：废弃 JSON 文件存储后，提供开箱即用的 `compose.dev.yaml`（仅启动轻量 `PostgreSQL 17` + `MinIO/RustFS` 对象存储），Go 与前端依然支持宿主机原生热重载调试，兼顾架构纯洁度与本地开发便利性。
2. **API 版本与契约生成**：后端接口继续沿用 **`/api/v1/*`** 路径前缀（直接原位净室重写 v1 契约与实现，暂不启用 `/api/v2`），以 `api/openapi.yaml` 为源自动生成前端 TypeScript 请求客户端与结构类型，杜绝手写字段不一致。
3. **前端状态与面板布局**：引入轻量 `zustand` 管理跨组件高频画布/时间轴瞬态（避免大时间轴拖动引起整树 React Context 重渲染卡顿），并引入 `react-resizable-panels`（MIT）支持工作台左右检查器与底部时间轴丝滑拖拽缩放，引入 `@lobehub/icons`（MIT）展示各家大模型官方高清品牌图标。
4. **旧代码过渡方式**：在同一 Git 仓库内建立全新清洁包结构（`backend/internal/{domain,app,infra,transport}` 与 `frontend/src/{shells,studios,admin}`），复用经验证的底层宝贵资产（加密备份算法、PG 租约队列核心 SQL 思想、故事圣经核心字段规则、Windows Service 宿主适配），其余耦合代码在切换完成后一次性清理删除。
5. **个人草稿与部门/项目组空间映射**：每个用户默认拥有一个私密的“个人创作空间（Personal Workspace）”，每个行政部门或跨部门项目组可开启对应的“团队协作空间（Team Workspace）”；顶部栏保留一键切换器，确保私人灵感试验与正式战役项目严格隔离。
6. **页面自主注册制（无本地账号导入）**：禁止 CSV/Excel 批量导入本地账号；员工统一通过 Web 注册页自主填写信息完成注册（Argon2id 密码哈希，支持配置允许注册的企业邮箱域名后缀），注册后默认进入“待归属部门”并获得基础创作权限，再由管理员在后台调整其所属部门树节点、跨部门项目组与角色（空库仅保留初始超级管理员引导）。
7. **纯 PC 桌面大屏体验（移除 `antd-mobile` 与手机适配包袱）**：100% 面向企业设计师桌面显示器（`1280px` 至 `4K` 宽屏浏览器）设计面板比例、快捷键与画布/多轨时间轴交互，彻底移除 `antd-mobile` 依赖及手机 390px 窄屏双套弹窗与测试矩阵。
8. **Skill 安全执行边界**：平台内的 `SKILL.md` 技能包采用“声明式指令 + JSON Schema 输入契约 + 已授权 Eino 领域工具 / MCP 工具 / ComfyUI 工作流模板组合”执行，禁止通过上传 Skill 包在 Go 核心宿主机上直接执行任意 Shell/Python 脚本。
9. **2026-12 交付加固补充**：
   - `0011_studio_v2_audit_fixes.sql` 新增 `studio_upload_sessions`、`studio_upload_parts`、`enterprise_asset_versions`、`drama_generation_runs` 与 `idx_ai_tasks_user_workspace_created` 索引。
   - 漫剧异步生成与 240s 剧本/分镜生成：入队不写入占位 `s3://` 地址，轮询 `ai_tasks` 真实产物后支持人工 `select-candidate`；`generate-script`/`generate-storyboard` 使用 `WithoutCancel` + 240s 上下文并在 `drama_generation_runs` 持久化执行态与失败详情。
   - 剪映草稿包（T-606）：`jianying.Builder` 通过 `BlobReader` 从对象存储流式打包真实图片/音视频字节，拒绝 `s3://` 占位路径，按实际媒体格式区分 `"photo"`/`"video"`/`"sound"` 并确定性排序 ZIP 条目。
