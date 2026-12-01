# 补齐计划 · 映创 Studio v2 生产链路与图像创作工作台

- **状态** `Draft`。已吸收方案评审核对结果，各任务等待实现及验证。
- **日期** `2026-12-01`
- **代码基线** 原 v1 `701dcd8`，当前 v2 `b2e2262`。
- **原规格** [范围](../specs/2026-11-28-enterprise-studio-v2/README.md) · [需求](../specs/2026-11-28-enterprise-studio-v2/requirements.md) · [设计](../specs/2026-11-28-enterprise-studio-v2/design.md) · [验收](../specs/2026-11-28-enterprise-studio-v2/acceptance.md) · [原实施计划](2026-11-28-enterprise-studio-v2-plan.md)

---

## 1. 目标、范围与架构决策

### 1.1 用户故事

- **US-601（快速出图与继续精修）** 作为设计师，我从一级「图像创作」选择模型、描述画面、添加参考图。任务完成后可以查看和下载真实结果，复用历史参数，把已选图片保存到企业素材库或送入当前工作空间的画布。
- **US-602（分季制作与人工定稿）** 作为漫剧主创，我按系列、季、集组织作品，批量生成镜头候选，核对角色、场景、道具和音色版本，选定可用片段后送入剪辑。创作助手提议修改分镜时，我可以检查影响范围，再决定是否应用。
- **US-603（声音、剪辑与交付）** 作为编导或剪辑师，我可以上传素材、校对词级字幕、有声预览多轨剪辑，下载经过校验的 MP4 或能在剪映专业版打开的草稿包。渲染中断后，我能继续原导出。
- **US-604（企业运行与数字人）** 作为管理员，我能检查真实调用结果、租约恢复和部门用量，控制部门并发，以及从管理员演播厅完成科普合成、实时对话与直播接管。

### 1.2 选型与边界

| 方案 | 影响 | 决策 |
| --- | --- | --- |
| 延续 v2 分层，通过领域端口复用 v1 的执行逻辑和回归夹具 | 保留现有工作台和治理模型，按产物链路验证迁移 | 采用 |
| 在 v2 旁保留整套 v1 运行时作为长期依赖 | 两套身份、权限、任务状态和对象归属长期同步，增加数据一致性和运维成本 | 仅保留 v1 作为迁移演练及切换回退来源 |
| 从头实现所有执行器和恢复语义 | 重新验证 v1 已覆盖的崩溃、未知结果、分块上传和 FFmpeg 边界 | 仅对新增能力或与 v2 端口不兼容的部分独立实现 |

- **架构约束** 沿用 `StudioShell` / `AdminShell`、Go 的 `domain / app / infra / transport`、四层模型目录、PostgreSQL、S3/MinIO、Eino ADK 与 Python 算力节点。`/api/v1` 继续使用当前 v2 OpenAPI 合同，由服务端校验会话、组织范围与当前授权。
- **包组织与架构门禁** 保留现有架构测试和每包 15 个非测试 Go 文件的上限。`b2e2262` 上 `transport/httpapi` 已有 15 个文件，`infra/postgres` 已有 12 个文件。新路由与仓储优先按领域拆包，组合根继续负责装配和注册。同时遵守 `TestAppLayerCleanUseCases` 约束：`internal/app/*` 仅允许依赖 `internal/domain/*` 与允许的标准库，严禁 `app` 子包互引（如 `agentapp` 不得直接 `import` `dramaapp`）或直接引入 `internal/platform/*`（如 `avatarapp` 不得直接 `import` `platform/netguard`）；跨应用调用与出站校验须经 `ports.go` 接口由 `cmd/{server,worker}` 或 `infra` 注入。 [包文件数门禁](../../../backend/internal/architecture/boundaries_test.go#L164)
- **数据库演进** 已有 `0001` 至 `0009` 迁移保持原字节内容。权限和槽位种子、表结构及数据补齐通过追加的迁移交付，从 `0010` 起使用下一个可用编号。CI 比对空库初始化与现有 v2 数据库升级。 [迁移校验](../../../backend/internal/infra/postgres/migrate.go#L106)
- **范围增补与已确认界面基线** 本篇补充原 `FR-UI-02`、`AC-01` 和 Phase 3，正式纳入 `/studio/image` 一级入口及 `menu:studio:image` 权限，并要求在 `T-603` 同步回写原 v2 规格文档（`requirements.md`、`design.md`、`acceptance.md`）。确认以下产品界面决定：右侧助手统一称「创作助手」，创作台与后台复用映创品牌 Logo，画布支持拖拽连线，后台支持树形分组与整栏折叠为图标栏。其余工作台沿用原需求和验收编号，由 `FR-601` 至 `FR-608` 细化当前缺口。
- **范围边界** 沿用原 `NG1` 至 `NG5`，包括退役 `FileStore`、旧社交发帖与移动端适配，普通员工数字人与多级审批暂缓。团队空间沿用 v2 的部门和项目组映射。完整的旧项目工作流编辑器、私人提示词库、独立图像作品页、GLB 数字人、历史费用页面及整季交付包仍走各自的立项范围。
- **真源优先级与原型同步规则** 原 v2 规格表达目标，当前代码与 `api/openapi.yaml` 记录已交付行为，HTML 原型（[studio-v2-workbench-prototype.html](../../demo/studio-v2-workbench-prototype.html)）仅展示已确认交互。原型中的模拟生图、GPU、MCP 与媒体输出不能作为生产验收证据。`T-601` 至 `T-608`（含 `T-602` 后台治理视图）在代码验收后须同步回写原型，修正会误导实现的后台字段与表单；`NG5` 仅约束正式交付与测试范围为桌面端（`1280px~4K`），不强求删除原型中无害的窄屏响应式 CSS。
- **工程验收原则** 成功状态须对应可验证的业务写入或可读取产物。草稿包结构、协议回环和模拟上游用于确定性测试，真实模型效果、实时音视频质量和目标部署容量分别记录。

## 2. 当前代码证据与 v1 复用依据

| 领域 | `b2e2262` 已确认的缺口或状态 | 可复用的 v1 做法 | 任务 |
| --- | --- | --- | --- |
| 文件、资产与权限 | S3/MinIO 未接入业务。画布和音频有资源归属校验缺口。漫剧和剪辑的范围判定缺组和部门路径数据 | 对象不可变、分块续传、摘要校验、授权后 Range 读取、固定版本来源 | `T-601` |
| 执行与用量 | 槽位种子与部分调用方名称不一致。Worker 初始化旧 `execution_jobs`，实际消费 `ai_tasks`，目前写入占位 URL 和固定用量 | 派发凭证、上游任务 ID、未知结果续查、供应商适配、真实结果回写 | `T-602` |
| 图像与画布 | `/studio/image` 已注册，缺对应菜单权限。「增强描述词」追加固定短语，入库硬编码 `dept` 并可能拼接结果地址。画布海报 PNG 只绘制色块和文字 | 复用模型执行适配、真实结果历史、固定参考图、海报底图与 Logo 合成规则 | `T-603` |
| 声音 | 声音实验室有音色、合成与转录界面。真实音视频上传、节点执行、结果回填与波形联动待接通 | 受控媒体上传、转写来源、人工校对与派生素材入库 | `T-604` |
| 漫剧 | 已有系列与分集。领域缺季层级，连续性检查仅本集，候选地址在任务刚入队时即构造 | 分季目录、固定上下文、真实候选与人工采纳、版本冲突保护 | `T-605` |
| 剪辑 | 预监用标签和振荡器。FFmpeg 计划仍直接使用媒体 URL、按序拼接，未接入真实执行。剪映 ZIP 的媒体条目为占位字节 | 帧与采样时间语义、FFmpeg 分段检查点、产物验证和下载 | `T-606` |
| AI 创作助手 | 当前先记录批准再调用运行时，重放会报错。内置工具只返回执行标记和原参数 | 固定生成输入、候选采纳、权限与版本复核、事务写入修订和回执 | `T-607` |
| 数字人 | Go 信令返回拼装 SDP，OBS 页面绘制占位画面，媒体执行未接通 GPU 路径 | 授权材料校验、产物来源与审阅、保留固定任务输入及退出时回收 | `T-608` |
| 运维 | `studio-admin migrate` 只迁移数据库结构，定时备份服务仍指向旧命令，生产 Compose 和环境变量样例有 v1 配置残留 | 停写演练、数据库与媒体一致性清单、加密备份与真实恢复校验 | `T-609` |

当前实现见 [Worker](../../../backend/cmd/worker/main.go#L53)、[对象存储端口](../../../backend/internal/infra/blob/store.go)、[图像创作](../../../frontend/src/studios/image/ImageStudioPage.tsx)、[画布](../../../frontend/src/studios/canvas/CanvasStudioPage.tsx)、[声音实验室](../../../frontend/src/studios/audio/AudioStudioPage.tsx)、[漫剧服务](../../../backend/internal/app/dramaapp/service.go)、[剪辑预监](../../../frontend/src/studios/editor/EditorStudioPage.tsx)、[剪映打包](../../../backend/internal/infra/mediaengine/jianying/builder.go#L161)、[副驾写工具](../../../backend/internal/infra/einort/tools.go#L64)、[数字人信令](../../../backend/internal/app/avatarapp/service.go#L181)、[OBS 页面](../../../frontend/src/studios/avatar/ObsCleanStagePage.tsx)及[备份服务](../../../deploy/backup/studio-backup.service#L9)。

v1 复用以 `701dcd8` 为源核对，可用 `git show 701dcd8:<path>` 读取旧源码。详细证据见 [队列与恢复](../../postgres-workers.md)、[模型执行](../../runtime-model-selection.md)、[对象存储](../../iteration-8-object-storage.md)、[上传续传](../specs/2026-11-04-creative-series/uploads-implementation.md)、[S3 multipart](../specs/2026-11-04-creative-series/s3-implementation.md)、[分段渲染](../specs/2026-11-04-creative-series/render-implementation.md)、[写作上下文与采纳](../specs/2026-11-04-creative-series/writer-context-implementation.md)、[素材来源](../specs/2026-11-04-creative-series/asset-lineage-implementation.md)及[备份恢复](../../postgres-backup.md)。

评审后的实现依据见 [槽位种子](../../../backend/internal/infra/postgres/migrations/0002_catalog.sql#L139)、[Worker 队列初始化](../../../backend/cmd/worker/main.go#L135)、[五级数据范围](../../../backend/internal/domain/iam/rbac.go#L157)、[SSE 写截止时间](../../../backend/internal/transport/httpapi/copilot_handlers.go#L67)、[副驾批准流程](../../../backend/internal/app/agentapp/service.go#L728)及[生产部署模板](../../../deploy/compose.production.yaml)。

## 3. 功能需求与前后端设计

### FR-601 MUST（工作空间授权、对象存储与资产版本）

- 由服务端解析当前用户、工作空间归属和资源范围。各应用经端口复用 IAM 的成员关系与五级数据范围规则，读取权威的所有者、组和部门路径；通过追加迁移补齐 `audio_*`、`drama_*`、`editor_*` 缺失的 `group_id` 与 `dept_ancestors_path`，并扩展 `enterprise_assets.kind` 支持 `image` 与 `video`（避免图像入库借用 `prop`）。创建检查工作空间及目标范围，列表按授权过滤，详情、写入、导出和任务提交按落库资源重新核对。企业共享资产的跨空间引用须符合明确的共享与用途授权。
- 覆盖资产、画布、声音、漫剧、剪辑与任务。授权检查从应用入口延续到 Worker 派发及产物读取。菜单和工作空间切换器使用同一会话授权，接口独立校验资源权限。验收包含同组、同部门、子部门、企业公开及撤权场景。
- 大文件通过 S3/MinIO 分块流式上传下载，浏览器上传会话和服务端对象分段各有持久状态。按原会话恢复已确认分段，校验整文件摘要与真实媒体格式后再登记素材。下载与预览遵守当前工作空间权限和 `Range` 语义。
- 上传块上限随部署配置，结合 Nginx 请求体限制验证。普通 API 保持有界超时。上传、Range 下载、MP4／剪映 ZIP 与 SSE 按路由设置读写或空闲期限，并在实际代理下验证长传输、断开和恢复。SSE 沿用现有去缓冲和写截止时间设置，另验代理空闲超时与事件可达性。
- 固定文件及资产版本的标识、摘要和来源关系。`AssetDrawer` 拖拽载荷须携带权威资产 ID、不可变版本与真实媒体引用，移除图像、画布、漫剧、剪辑 4 个接收端自行拼接 `s3://studio/assets/<id>` 的逻辑，并在服务端落库引用时校验版本与归属。引用、下载和送入模型均检查当前授权。旧历史引用可追溯到已知版本。来源无法核对时保留其未知状态，按现有授权策略分别处理历史读取和新模型派发。
- 在 `infra/blob` 和 PostgreSQL 仓储接入 v1 的协议和恢复算法。复用 v1 适配实现或选择符合原许可门禁的 S3 客户端，两种方案使用同一组不可变写入、分块续传、摘要与 Range 合同。沿用 `FR-UI-04`、`AC-02` 与 `NFR-01`。

### FR-602 MUST（真实任务执行、恢复与用量）

- 保留 v2 的目录、槽位绑定和租约队列，由 Worker 根据业务槽位与已选能力调度 Go 供应商适配器、内部 GPU 节点或本地 FFmpeg。复用 v1 的请求参数转换、上游异步查询、输出读取及错误呈现。具体适配器覆盖以已启用的能力和合同测试为准。
- 补齐 `FR-MOD-01` 要求的 `CapabilitySpec` 字段：`supportsFirstLastFrame`、`supportsStreaming` 与 `supportsToolCalling`（同步至 `domain/catalog`、参数前置校验及前端参数检查器），并同步 `canvas.image_cutout` 对应的模态约束；`catalog.IsAvatarSlot` 兼容拦截下划线前缀 `avatar_*` 历史名称。
- `ai_tasks` 为 v2 唯一活动任务队列。沿用现有租约与完成事务，持久化派发阶段、派发凭证、上游任务 ID 和不可确认的 `unknown` 状态语义（物理上可扩展 `ai_tasks.status` 约束或采用独立 `dispatch_state` 字段配合 `unknown` 终态）。提供本地系统任务（如 `editor.render_mp4`）入队分支，跳过 `ai_slot_bindings` / `capability_id` 强制查表，保留 `idempotency_key`、租约、取消与回收语义，且记账时不因 `model_id` 为空阻断或污染模型台账。移除 Worker 对旧 `execution_jobs` 的启动初始化。切换前核对旧表存量和历史保留方式，存量记录的处理纳入 `T-609`，未知外部任务不得自动重发。
- 接单绑定幂等键、请求摘要和配置版本。派发前复核权限、工作空间、素材和模型配置，剧本和创作助手等直接调用文本能力的路径遵守同一准入策略。在调用上游前持久化派发开始阶段和派发凭证，收到任务 ID 后持久化。未派发任务可重新领取，已派发任务优先按原 ID 续查，无法核实则保留 `unknown`。本地渲染可按已验证的检查点恢复。租约丢失的执行器不能登记结果。
- 验证对象写入后，在同一数据库事务接受任务终态、关联业务产物并记录真实用量。记录部门、项目组、用户、模型、时间和上游实际提供的计量；缺测计量按未知语义处理（物理上可采用可空计量列或显式计量有效标记，避免将缺失记为 `0`）。单进程 Worker 按 `WORKER_CONCURRENCY` 启动并发领取协程，并与多 Worker 实例共同通过数据库事务保证部门并发上限；后台（`TasksPage` / `DepartmentsPage`）提供部门并发配额配置、部门及项目组汇总、异常熔断及告警管理入口。沿用 `FR-MOD-01`、`AC-04` 和 `NFR-01`。
- 生产环境遇到未绑定能力、上游失败或无效结果时返回明确状态，并保留用户输入。只有已绑定、获授权且满足同一能力契约的备选模型可参与降级。内建漫剧模板和副驾演示结果仅用于明确标识的隔离演示或测试，正式工作空间的写入与完成状态以真实执行结果为准。

#### 业务槽位与执行类型

以下清单作为本次规范化的目标。既有槽位保持原 ID，新槽位通过追加种子迁移交付。服务端以目录和能力合同为准，前端按当前授权读取槽位和模型，测试夹具使用同一套 ID。

| 业务 | 规范名称 | 归属与迁移规则 |
| --- | --- | --- |
| 文生图、图生图及多模型画布 | `canvas.image_fast`、`canvas.image_hq` | 沿用既有 `image_generation` 槽位。将 `canvas_text_to_image`、`image_generate`、`canvas_ref_generate` 的调用按用途改为规范槽位，参考图数量以能力声明校验。 |
| 提示词增强 | `image.prompt_enhance` | 新增 `text_chat` 槽位，图像页与副驾各自绑定文本能力。 |
| 蒙版重绘、服务端去背景 | `canvas.image_inpaint`、`canvas.image_cutout` | 新增独立槽位，分别对应现有 `image_inpaint` 及新增的去背景能力。将 `canvas_cutout` 按实际操作拆分，浏览器本地抠图走受控素材登记。 |
| 剧本、分镜规划、创作助手 | `drama.script_writer`、`drama.storyboard_director`、`copilot.planner` | 沿用既有 `text_chat` 槽位。旧 `drama.script` 改为剧本专用槽位，分镜使用导演槽位。 |
| 镜头首尾帧与视频 | `drama.shot_image`、`drama.shot_video` | 新增镜头图片槽位，沿用视频槽位。将 `drama_shot_generate` 按产物类型拆成两条请求合同。 |
| 配音与转录 | `audio.tts_clone`、`audio.asr_transcribe` | 沿用既有槽位。 |
| 数字人口播与实时对话 | `avatar.lipsync_hd`、`avatar.realtime_rtc` | 沿用管理员槽位。旧 `avatar_lipsync_musetalk` 和 `avatar_portrait_echomimic` 的区别由明确的模式和引擎能力表达。 |
| MP4 渲染 | `editor.render_mp4` | 本地执行类型，替换 `video_render_mp4` 的模型槽位提交。由剪辑服务做权限和项目快照校验，进入同一 `ai_tasks` 队列。 |

新增能力同步 Go 类型、数据库约束及 OpenAPI。历史回执保留原标识，新请求使用规范名称。前后端按能力选择局部重绘、去背景、首尾帧等操作，并对未绑定或能力不匹配的项给出明确反馈。

首轮覆盖按业务能力划分。供应商和模型绑定依据部署配置及可验证能力选定。

| 能力 | 最低验证范围 | 验收阶段 |
| --- | --- | --- |
| 图像与文本 | 文生图、带参考图生图、经过真实执行器的提示词增强 | `T-602` 打通生图样例，`T-603` 覆盖图像及画布合同 |
| 镜头媒体 | 带固定参考的首尾帧生成、异步镜头视频提交和续查 | `T-605` |
| 配音与转写 | 执行器接收实际素材，返回可播放音频与结构化转录 | `T-604` |
| 剪辑与数字人 | FFmpeg、口播推理与实时媒体各有执行结果、失败和恢复验证 | `T-606`、`T-608` |

确定性合同至少用一个已配置或合成上游覆盖每条链路的真实请求、持久回执与可读取输出。面向实际运行环境，对启用的云端协议或 GPU 节点单独完成实服务验收。

### FR-603 MUST（图像创作一级入口与画布交接）

项目约定沿用已注册的导航项和路由。默认左轨顺序为 **灵感首页 → 图像创作 → 无限画布 → 漫剧工坊 → 剪辑合成 → 声音实验室 → 数字人演播厅（仅授权管理员）**。图像创作进入全局命令面板，中英文名称沿用现有国际化方式。创作台与管理台顶栏复用映创品牌 Logo，管理台支持树形分组与整栏折叠为图标栏。

后端在 `domain/iam/types.go` 的 `permissionCatalog` 与追加迁移同步注册 `menu:studio:image` 并授予适用的预置创作者角色。前端左轨（`navigation.ts`）、全局命令面板（`CommandPalette.tsx`）与直接路由（`App.tsx`）统一按 `menu:studio:*` 校验全部创作域入口；服务端对提示词增强、入库、画布交接与生图任务提交独立检查角色、工作空间及资源。保存默认范围为 `self`。按当前组成员身份及发布规则展示 `group`、`dept` 和 `company`，由服务端再次校验。

| 入口 | 工作范围 |
| --- | --- |
| **图像创作** `/studio/image` | 通过能力契约选择生图模型与参数，发起任务，预览和下载真实结果，复用历史参数，入库及送入画布。面板当前的提示词增强接入已配置的文本能力。能力未配置时显示不可用状态。 |
| **无限画布** `/studio/canvas` | 使用现有节点与参考拖拽连线对比多模型结果：`ImageArtboardNode` 渲染真实缩略图与种子/耗时角标，`MaskInpaintModal` 加载节点原图作为涂抹底图，`CapabilityInspector` 与当前选中节点/槽位联动，补齐 `StickyNoteNode` 文本编辑与 `ComfyAppNode` 封装参数触发；支持去背景、海报图层（含底图与 Logo）编辑及高清 PNG/WebP 与分层工程包导出。 |

图像送入画布时，用户选择当前工作空间内的画板或创建画板。服务端检查源图和画板权限，节点引用不可变的产物版本，并保留来源和已提交参数。重复提交复用同一交接结果。前后端共用 `FR-601`、`FR-602` 的素材和结果合同，沿用原 `FR-IMG-01`、`AC-06`。提示词增强属于当前图像页按钮的执行补齐，模板库另走原有产品范围。

提示词增强由受控 HTTP 入口经模型目录解析 `image.prompt_enhance`，调用文本执行适配并返回候选。前端保留原描述，用户可选择应用增强结果。槽位未绑定时展示不可用状态，执行失败时显示明确错误。入库与画布交接使用服务端确认的产物版本。

### FR-604 MUST（声音实验室与字幕）

- 通过受控上传选择参考干音和转录源，接通 CosyVoice/FunASR 或已配置的兼容节点。前后端、OpenAPI 与数据库统一采用 `cosyvoice_2` 引擎标识（消除 `cosyvoice` 与 `cosyvoice_2` 枚举冲突）。合成音频入库后支持逐句情绪和 `speed` 语速调整、试听与重录。转写回填词级时间戳、句区间和说话人，保留多语种及热词参数合同。
- 波形来自真实音频，支持波形轴边界拖拽对应时间轴区间并重新试听。在保留已有 `/export?format=srt|vtt` 接口与页内 `<pre>` 预览基础上，补齐前端真实 `.srt/.vtt` 文件下载。支持将多角色配音与 ASR 对齐字幕双路推入有写权限的剪辑工程（ASR 字幕入轨复用已有剪辑工程更新接口，由服务端按剪辑工程写权限校验；如需服务端组装再增专用接口），持久保存轨道记录、真实媒体引用和来源。播放效果在 `T-606` 验收。沿用 `FR-AUD-01`、`AC-07`。

### FR-605 MUST（季集结构、批量候选与跨集一致性）

- 在 v2 漫剧领域与 PostgreSQL 仓储补齐 `系列 → 季 → 集`。现有 v2 分集通过可重跑的数据结构迁移归入所在系列的默认季，保留分集 ID、镜头及引用。具体表名与迁移脚本按仓库现有迁移机制确定。
- 剧本原文、场次、分镜和固定资产版本可双向定位。补齐分镜十要素全部 10 项字段的新建与原地编辑能力（修复当前新建仅输入 3 项十要素及独立标题、其余 7 项写死默认值的问题），以及漫剧系列 `world_setting` / `style_guide` 的更新接口与编辑入口。批量生成首尾帧和镜头视频，逐镜展示真实候选及失败原因。通过固定角色、场景、道具和音色版本做跨集预检，采纳时比较源版本和当前工作稿。推送后持久保存选中片段的轨道记录与真实素材引用，播放效果在 `T-606` 验收。
- 为剧本和分镜写入建立版本前置条件，可使用覆盖完整修改集的分镜修订号。用户编辑、候选采纳和创作助手应用在提交时原子核对预期版本，并生成下一版本。沿用 `US-05`、`FR-DRM-01`、`T-401`。

### FR-606 MUST（有声剪辑与可恢复交付）

- **浏览器解码与混音** 用 WebCodecs / WebAudio 装载实际媒体，在 `audioEngine.ts` 接通真实轨道解码、定位和混音。预览画中画、转场、关键帧、字幕、原声、配音与 BGM，并验证人声出现时的背景声压低。轨道时间和裁剪语义贯穿浏览器、渲染和导出。
- **受控媒体暂存** Worker 按快照中的资产版本从 BlobStore 取得媒体，校验文件身份后物化到任务隔离的暂存目录。FFmpeg 仅使用已验证的本地输入。配置暂存容量与并发控制，覆盖取消、失败、重启后清理及检查点保留。
- **服务端合成与恢复** Worker 使用 FFmpeg 渲染 1080p 至 4K H.264/AAC MP4。合成按时间轴处理轨道偏移、重叠转场、叠层、关键帧、字幕烧录、多段配音、原声及 BGM，闪避覆盖实际人声。复用 v1 的固定时间轴与源摘要，按原导出检查点恢复。FFprobe 等工具校验媒体流、分辨率、时长及响度，完成后提供受控下载。
- 剪映草稿 ZIP 包含真实视频／音频、字幕与相对路径草稿 JSON。时间值以微秒表达。自动验证结构与媒体可解码，并用原规格要求的剪映专业版实开验证轨道、裁剪和素材可用性。沿用 `FR-VID-01`、`AC-08`。

### FR-607 MUST（创作助手运行时补齐与确认写入）

- 界面统一使用「创作助手」。先补齐原 `T-202` 未完成的运行时基线：让 5 个内置工具（`read_story_bible`、`inspect_canvas_layers`、`query_compute_nodes`、`batch_update_storyboard`、`batch_generate_assets`）接入真实业务仓储与任务队列；向模型透传工具入参 JSON Schema（`ParamsOneOf` / `"parameters"`）；实现真实增量流式输出；修复 MCP `SSE`（先建立事件流会话再发请求）与 `STDIO`（单长会话按序完成 `initialize → notifications/initialized → tools/list|call`）生命周期；按 `FR-AGT-02` 补齐缺失预置 Skill 种子（`script-polish` 仅负责台词润色，不可等同于「剧本结构化」，须补齐「剧本结构化」「角色一致性提取」「科普口播稿改写」及草稿态支持）。
- Eino ADK 确认卡在漫剧（分镜更新）与画布（批量生成）返回真实受影响对象及字段、预期修订和拟用模型。确认绑定工作空间、检查点及待执行参数。应用时将当前用户身份与权限传入领域服务，重新核对授权和版本。
- 分开记录用户的批准决定与执行结果。正式业务写入、修订和应用回执在同一数据库事务提交，只有成功提交后才标记「已应用」。运行时或外部模型调用在事务之外，与外部媒体任务的交接使用 `FR-602` 的幂等提交与结果回执。
- 重复或并发批准按检查点和同一操作身份复用原回执。若业务已提交但响应中断，恢复时能查回已应用结果。拒绝、过期、版本冲突和撤权路径反馈明确原因，保护正式内容。适用原 `FR-AGT-01~03`、`AC-05`。

### FR-608 MUST（管理员数字人的真实执行）

- 通过受控上传录入授权人物照、底板视频和音色，按原规格执行人脸和姿态预处理；补齐 `avatar_profiles` 的人设 Prompt 与知识库/MCP 挂载。管理员提交后分配 GPU 节点，使用照片或底板视频推理链路产出真实 1080p 口播、对齐字幕与 AI 标识，产物支持一键推入剪辑台。
- WebRTC 使用真实 SDP/ICE 与双工媒体会话，串联语音活动检测、转写、Eino Agent（挂载知识库与 MCP）、流式合成和实时口型，验证语音打断。直播覆盖脚本巡航、弹幕（含标准 Webhook 接入）由 Eino Agent 生成回答后在当前句自然收尾插播、麦克风接管和实际 OBS 纯净源、RTMP／SRT 推流输出（扩展 `avatar_live_sessions.output_mode` 支持 `srt`）。在 `/obs/live/:sessionId`（`ObsCleanStagePage`）现有登录守卫基础上补齐前端管理员路由守卫，接入真实直播流后同步做媒体读取与信令管理员鉴权，沿用原 `FR-AVT-01~04`、`AC-03`、`AC-09` 的权限和质量边界。
- RTMP/SRT 目标由管理员授权，并在保存和实际连接前按协议核验。复用统一的出站安全策略，为直播协议提供专用校验。推流密钥使用受控凭据和脱敏审计。 [现有 HTTP 出站校验](../../../backend/internal/platform/netguard/urlguard.go#L40)

### NFR-601 MUST（切换与恢复证据）

- 延续原架构边界、OpenAPI、鉴权、跨空间及 CI 门禁。复用 v1 真实 PostgreSQL、独立 Worker、合成上游、对象读回和 FFmpeg/FFprobe 的验证方式。端到端测试须从页面或受支持的 API 提交，核对项目或资产记录及实际下载内容。
- `T-601` 至 `T-608` 涉及 HTTP 接口的改动同步 `api/openapi.yaml`、调用端和契约测试；涉及页面与交互的改动同步回写 [studio-v2-workbench-prototype.html](../../demo/studio-v2-workbench-prototype.html)。槽位、任务状态、错误码、权限和流式响应以同一合同验收。新增 SQL 同时通过空库和现有 v2 数据库升级验证。
- 统一 `compose.yaml`、`compose.dev.yaml`、`deploy/compose.production.yaml`、`deploy/.env.example` 与启动配置中的数据库、对象存储、v2 KEK 和执行器参数。真实对象存储接入阶段提供能启动的配置。Worker 使用适配自身的健康信号，处理镜像继承的 API 探针。生产模板验收包含迁移状态、Worker 领取和回写、对象读写、暂存配置及运行版本；仓库内未包含外部 MCP `STDIO` 辅助二进制（`studio-mcp-*`）时，部署可用性须在真实部署环境单独验证。
- 生产部署交付可执行的 v2 数据库与对象备份、恢复、清单核对和回退流程。若替换含 v1 数据的部署，另做存量业务导入演练，显式映射项目、季集、对象、版本和归属，提交前核对数量、摘要、权限与完整性。活跃或未知的外部任务保留审计证据并单独核对。**严禁迁移或导入工具向 `iam_users` 批量插入或代建普通员工账号**；因 `iam_workspaces` 对 `personal` 空间强约束 `owner_user_id NOT NULL REFERENCES iam_users(id)`，未完成 v2 自主注册的 v1 私有资产不得挂入 `ws_dept_root` 等部门共享空间，也不得仅凭未核验邮箱自动认领，须落入隔离的未认领归档域（仅管理员可审计），待员工自助注册并经身份核验或管理员审核认领（写入审计日志）后再迁入其 `personal` 空间并维持 `SELF` 范围。
- v2 原规格未规定 v1 到 v2 的业务导入合同。本篇把存量数据可靠切换列为**替换现有 v1 部署时的验收条件**。空库部署只验证 v2 自身备份恢复。旧版页面与客户端如需兼容，切换前逐项核对契约并记录迁移路径。

## 4. 分期实施与前置依赖

```mermaid
flowchart TD
    A["T-601 工作空间授权与对象存储"] --> B["T-602 规范槽位与真实执行"]
    B --> C["T-603 图像创作与无限画布"]
    B --> D["T-604 声音与字幕"]
    C --> E["T-605 漫剧与分集制作"]
    D --> E
    E --> F["T-606 剪辑与交付"]
    E --> G["T-607 创作助手确认写入"]
    F --> H["T-608 管理员数字人"]
    F --> I["T-609 上线与恢复复验"]
    G --> I
    H --> I
```

依赖图表示任务的最终验收前置。声音可与图像并行。数字人的 RTC、推理节点与导播合同可在真实调度接通后并行开发，推入剪辑与产物验收在 `T-606` 完成后进行。迁移样本盘点和恢复工具开发可随阶段推进。

### 首批实施切片（Batch 1）

Batch 1 先行落地不依赖真实 MinIO、商业大模型、GPU 算力节点或剪映桌面客户端的正确性与契约修复；以下条目**不替代**对应任务的完整退出条件，全部改动完成后统一执行一次前后端与架构门禁校验。

| 切片 | 内容 | 所属任务 | 依赖外部环境 |
| --- | --- | --- | --- |
| **B1** | 补齐 `menu:studio:image` 权限、左轨/`⌘K`/路由全创作域守卫及默认角色授权 | `T-603` | 否 |
| **B2** | 规范各端业务槽位名、`image_cutout` 模态约束与 `drama.shot_image`/`drama.shot_video` 拆分 | `T-602` | 否 |
| **B3** | 为 `editor.render_mp4` 增加 `ai_tasks` 本地任务入队分支并停止伪造渲染 URL | `T-602` / `T-606` | 否 |
| **B4** | 补齐 `CapabilitySpec` 首尾帧、流式与工具调用字段及前端检查器展示 | `T-602` | 否 |
| **B5** | 按 `WORKER_CONCURRENCY` 启用 Worker 多协程并发领取循环 | `T-602` | 否 |
| **B6** | 补齐 `AssetDrawer` 真实媒体 URL 与不可变版本号载荷，清除 4 端假地址拼接并扩展资产类型 | `T-601` | 否 |
| **B7** | 修正图像页默认 `self` / `image` 入库、结果图预览下载与未绑定增强提示 | `T-603` | 否 |
| **B8** | 统一 `cosyvoice_2` 标识、SRT/VTT 真实文件下载、语速输入与 ASR 字幕推入剪辑台 | `T-604` | 否 |
| **B9** | 补齐漫剧十要素全量新建/编辑及系列 `world_setting` / `style_guide` 更新接口与界面 | `T-605` | 否 |
| **B10** | 补齐画布缩略图与种子角标、便签文本编辑与蒙版原图底图 | `T-603` | 否 |
| **B11** | 为 `/obs/live/:sessionId` 增加前端管理员路由守卫 | `T-608` | 否 |

> S3/MinIO 分块上传与 `Range`、真实供应商与 GPU 执行器、提示词增强与图像→画布交接接口、FFmpeg/剪映真实媒体、创作助手运行时补齐、数字人真实媒体、以及原 v2 Spec 与 HTML 原型回写均归入后续批次。

### 阶段一 · 工作空间授权、对象存储与真实执行（承接原 Phase 1、2）

- [ ] **T-601 统一工作空间授权并接通对象存储**
  - **前置依赖** 原 `T-101` 基础设施与 `T-102` IAM 数据范围。
  - **目标路径** `backend/internal/{domain/iam,app,infra/blob,infra/postgres,transport/httpapi}`、`backend/cmd/server`、`frontend/{nginx.conf,src/asset-drawer,src/studios/image,src/studios/canvas,src/studios/drama,src/studios/editor}`、`compose.yaml`、`api/openapi.yaml`、`docs/demo/studio-v2-workbench-prototype.html`。
  - **对应合同** `FR-601 → AC-601`、`AC-601A`、`FR-UI-04`、`NFR-01`。
  - **退出条件** 跨工作台授权矩阵通过。真实 MinIO 的断点上传、摘要、Range 和代理长传输通过。文件可读取后才生成可用资产版本。资产抽屉拖拽携带真实不可变版本，移除 4 个接收端拼接 `s3://studio/assets/` 的逻辑，并同步原型资产抽屉交互。驱动与路由拆分通过现行架构门禁。
- [ ] **T-602 规范业务槽位并接通唯一任务队列的执行器**
  - **前置依赖** `T-601`、原 `T-201` 模型目录与租约队列。
  - **目标路径** `backend/cmd/{server,worker}`、`backend/internal/{domain/catalog,app/catalogapp,infra/providers,infra/compute,infra/einort,infra/postgres}`、`frontend/src/admin/{TasksPage.tsx,DepartmentsPage.tsx}`、各创作前端的槽位调用与测试夹具、`docs/demo/studio-v2-workbench-prototype.html`。
  - **对应合同** `FR-602 → AC-602`、`AC-602A`、`FR-MOD-01`。
  - **退出条件** 空库和升级库的槽位定义一致，补齐 3 项能力字段校验与 `editor.render_mp4` 本地任务分支。生图样例从规范槽位走到真实下载和用量登记，Worker 只初始化与消费 v2 活动队列且单进程按 `WORKER_CONCURRENCY` 并发领取。验证租约过期、续查、单/多 Worker 部门并发配额、未绑定能力和上游失败，交付后台配额/汇总/熔断界面并同步原型管理后台视图。

### 阶段二 · 图像创作与声音实验室（承接原 Phase 3）

- [ ] **T-603 纳入图像一级入口并完成画布交接**
  - **前置依赖** `T-601`、`T-602`。
  - **目标路径** `frontend/src/{App.tsx,shells/navigation.ts,shells/CommandPalette.tsx,shells/CapabilityInspector.tsx,shells/AdminShell.tsx,shells/StudioShell.tsx,studios/image,studios/canvas,locales}`、`backend/internal/{domain/iam,app/canvasapp,app/assetapp,app/catalogapp,infra/postgres,transport/httpapi}`、`docs/superpowers/specs/2026-11-28-enterprise-studio-v2/{requirements.md,design.md,acceptance.md}`、`docs/demo/studio-v2-workbench-prototype.html`。
  - **对应合同** `FR-603 → AC-603`、增补原 `FR-UI-02` 与 `AC-01`。
  - **退出条件** 左轨、命令面板与路由均受 `menu:studio:*` 守卫（覆盖有权设计师、无图像权限账号、管理员三种角色）。设计师完成生图、下载、默认私有入库和送入画布。增强走已配置能力，画布实现缩略图与角标、原图蒙版底图、检查器联动、便签编辑、Comfy 参数触发及含底图/Logo 的 PNG/WebP 导出。同步创作台与管理台映创 Logo、后台整栏折叠、原 v2 规格文档及原型。
- [ ] **T-604 接通音色、配音、转录及字幕入轨**
  - **前置依赖** `T-601`、`T-602`。
  - **目标路径** `ai-workers/engines/{voice_cosyvoice,asr_funasr}`、`backend/internal/app/{audioapp,editorapp}`、`backend/internal/transport/httpapi`、`frontend/src/studios/audio`、`api/openapi.yaml`、`docs/demo/studio-v2-workbench-prototype.html`。
  - **对应合同** `FR-604 → AC-604`、原 `AC-07`。
  - **退出条件** `cosyvoice_2` 标识在前端/OpenAPI/后端/Worker 全链路一致；样例上传、逐句语速与试听、词级校对、波形拖拽、SRT/VTT 真实文件下载及配音/ASR 字幕双路入轨数据可验证，实引擎能力留存独立证据，并同步原型声音实验室视图。

### 阶段三 · 漫剧、剪辑与创作助手（承接原 Phase 2、4）

- [ ] **T-605 补齐季集、跨集预检与真实候选**
  - **前置依赖** `T-603`、`T-604`。
  - **目标路径** `backend/internal/{domain/drama,app/dramaapp,infra/postgres,transport/httpapi}`、`frontend/src/studios/drama`、`docs/demo/studio-v2-workbench-prototype.html`。
  - **对应合同** `FR-605 → AC-605`、原 `T-401`。
  - **退出条件** 已有分集迁移与新建季集均可复验，十要素全量新建/编辑及世界观/风格指南编辑可用，跨集失配可定位，批量媒体结果可人工采纳与推送。分镜修订成对验证成功写入和旧版本冲突，并同步原型漫剧视图。
- [ ] **T-606 交付有声预监、可恢复 MP4 和剪映草稿**
  - **前置依赖** `T-601`、`T-602`、`T-605`。
  - **目标路径** `backend/internal/{app/editorapp,infra/blob,infra/mediaengine}`、`backend/cmd/worker`、`frontend/src/studios/editor`、Worker 暂存部署配置、`docs/demo/studio-v2-workbench-prototype.html`。
  - **对应合同** `FR-606 → AC-606`、原 `AC-08`。
  - **实施拆分** 受控暂存与清理、FFmpeg 时间轴及多轨滤镜、WebCodecs／WebAudio 真实解码、草稿包真实媒体读写分别交付。
  - **退出条件** 真实媒体有声预览、恢复导出、暂存清理、FFprobe 校验、ZIP 解码和剪映实开均可复验，并同步原型剪辑交付交互。
- [ ] **T-607 让创作助手补齐运行时并确认写入正式业务数据**
  - **前置依赖** 原 `T-202` 的副驾运行时、`T-605` 的分镜版本合同。
  - **目标路径** `backend/internal/{app/agentapp,app/dramaapp,infra/einort,infra/mcpgw,infra/postgres}`、`frontend/src/copilot`、`docs/demo/studio-v2-workbench-prototype.html`。
  - **对应合同** `FR-607 → AC-607`、原 `FR-AGT-01~03`、`AC-05`。
  - **退出条件** 补齐原 `T-202` 遗留的 5 个内置工具真实读写、入参 Schema 透传、真实增量流式、MCP `SSE/STDIO` 会话修复与 6 类预置 Skill 种子；区分批准、应用及失败，漫剧与画布确认写入成功后可读到新修订，提交后断线及并发重放均只应用一次，拒绝、撤权及版本冲突保留原正式数据；原型界面统一使用「创作助手」，补齐漫剧入口并避免图像页显示无关画布建议。

### 阶段四 · 数字人、上线与证据收口（承接原 Phase 5）

- [ ] **T-608 接通管理员数字人推理与直播媒体**
  - **前置依赖** `T-602`、`T-604`、`T-606`。
  - **目标路径** `ai-workers/{worker_gateway,engines}`、`backend/internal/{app/avatarapp,app/editorapp,infra/compute,infra/postgres,platform/netguard,transport/httpapi}`、`frontend/src/studios/avatar`、`api/openapi.yaml`、`docs/demo/studio-v2-workbench-prototype.html`。
  - **对应合同** `FR-608 → AC-608`、原 `AC-03`、`AC-09`。
  - **退出条件** 完成管理员全链路功能（含人设/知识库、弹幕经 Agent 生成回答后插播、成片推入剪辑）、`/obs/live` 登录后非管理员前端拦截、媒体读取/信令服务端 `403` 权限守卫和推流出站策略验证，按引擎分别记录独立 GPU 质量验收，并同步原型数字人视图。
- [ ] **T-609 验证备份恢复、部署切换与全栈门禁**
  - **前置依赖** `T-606`、`T-607`、`T-608`。
  - **目标路径** `backend/cmd/studio-admin`、`backend/internal/platform/{securebackup,deployconfig}`、`compose*.yaml`、`deploy/{compose.production.yaml,.env.example,backup}`、`frontend/e2e`、`.github/workflows`、`docs/demo/studio-v2-workbench-prototype.html`。
  - **对应合同** `NFR-601 → AC-609`、原 `T-502`。
  - **退出条件** 本地和生产配置按 v2 运行，迁移、API、Worker、对象存储和媒体暂存通过隔离环境冒烟。备份命令与部署一致。替换已有 v1 时额外提交存量迁移（严禁写入 `iam_users` 普通账号，未认领私有资产隔离并审核认领）和回退演练记录。完成 HTML 原型与已确认交互的最终一致性核验，附实现提交、环境、命令、结果和仍待外部验证的项目。

## 5. 可执行验收合同（Acceptance）

| ID | Given | When | Then |
| --- | --- | --- | --- |
| **AC-601** | 真实 PostgreSQL、MinIO 和前端代理，授权用户及未授权成员 | 执行跨原 10 秒边界的上传和下载，断开后恢复会话，请求 `Range`，并从资产抽屉拖拽至图像、画布、漫剧和剪辑 | 已确认分块复用，摘要与格式通过后仅登记一个版本。拖拽携带真实不可变版本与媒体引用，无接收端自行拼接地址。授权请求可读，未授权请求拒绝，超时与断开符合路由配置。 |
| **AC-601A** | 本人、项目组、本部门、子部门及企业公开测试资源，以及具有通用创作权限但无目标空间权限的账号 | 测试画布、声音、漫剧、剪辑、资产和任务的列表、读取、创建、修改及导出。补测排队后撤权和共享引用 | 五级范围允许预期操作。无权创建、直访和跨空间操作拒绝或按原合同隐藏。实际执行及下载遵守最新授权。 |
| **AC-602** | 已配置生图能力、对象存储与部门并发上限，单进程设 `WORKER_CONCURRENCY` 且多 Worker 并行 | 并行提交任务（含 `editor.render_mp4` 本地任务与超限能力请求），模拟未派发时退出、上游接单后断线和旧租约回写；在后台配置配额与检查汇总/熔断 | 单进程并发循环与多 Worker 共同执行部门并发上限；`editor.render_mp4` 无需模型槽位即可入队并记录；`supportsFirstLastFrame` 等能力前置拦截生效。未派发任务可安全重领，已派发任务续查原 ID，无法确认者保留 `unknown`。有效租约提交可读取产物和实际计量，旧租约无权发布。 |
| **AC-602A** | 一套空库、一套原 v2 数据库，以及追加种子迁移和规范槽位表 | 运行迁移、读取目录，验证现有调用入口和各业务执行器的槽位、能力与权限解析。模拟未绑定与上游故障 | 两套库的规范槽位定义一致。尚未完成的工作台先通过服务层合同。仅 `ai_tasks` 活动，新库无需初始化旧队列表。生产错误可观察，演示回退未写入正式结果。 |
| **AC-603** | 使用真实数据库的有权设计师、无图像权限的评审账号、系统管理员及已配置的生图与文本能力 | 三类角色分别检查左轨、命令面板、直接访问 `/studio/image`、提示词增强、生图、下载、默认入库、送入画布、原图蒙版重绘、检查器联动、叠加底图与 Logo 导出及后台折叠 | 有权设计师可完整执行且无需部门权限即可保存 `self` 资产；无图像权限账号在左轨/命令面板隐藏入口，直访路由与调用接口均受守卫；管理员具备完整授权视图。画布引用原版本，合成文件含底图与 Logo。 |
| **AC-604** | 受控样例音视频、可用合成及转录节点、可编辑剪辑工程 | 以 `cosyvoice_2` 克隆音色并按句调语速合成，转录并拖拽波形边界校对，下载 `.srt/.vtt` 并将配音与 ASR 字幕双路推入时间轴 | 试听来自实际音频，下载文件与编辑后时间戳对应，时间轴同时收到有效配音音频和 ASR 对齐字幕。 |
| **AC-605** | 某系列包含两集旧数据与固定角色及音色版本 | 归入一季，编辑世界观/风格指南与全部十要素字段，修改引用版本并执行跨集检查，批量生成和采纳片段。用旧分镜修订再次尝试写入 | 原分集 ID 和引用保留，十要素全字段与世界观持久保存，失配可定位到镜头。仅被采纳的真实候选进入时间轴，过期修订收到冲突结果。 |
| **AC-606** | 真实视频、交叉溶解、画中画、原声、多段配音、BGM 和字幕 | 播放预监，渲染时重启 Worker，恢复 MP4 导出并经代理下载剪映草稿。复测取消与失败清理 | 音画同步且音轨齐全，已验证片段复用，暂存和检查点符合生命周期规则。MP4 通过媒体流、分辨率、时长及响度质检，剪映可打开各轨。 |
| **AC-607** | 创作助手通过前端代理、真实工具 Schema、SSE 增量流与 MCP 网关返回漫剧分镜或画布批量生成的确认卡 | 验证 6 类预置 Skill 与 MCP 工具调用，并发批准同一检查点，提交后中断响应并重连读取；另测拒绝、撤权与版本冲突 | 工具 Schema 透传、增量流式与 MCP 会话按合同工作；仅有一份正式修订/入队回执，重放可查回。批准与实际应用结果独立呈现。拒绝、撤权或版本冲突保持原正式数据。 |
| **AC-608** | 在线 GPU 节点、授权形象（含人设与知识库）、管理员、普通账号、授权及未授权推流目标 | 管理员合成口播并推入剪辑、双工对话与打断、弹幕经 Agent 生成回答后插播并接管直播；已登录普通账号直访 `/obs/live/:sessionId`、读取直播媒体流并请求信令/任务接口 | 管理员得到实际媒体输出、AI 标识与剪辑工程；普通账号在前端路由、媒体读取与后端接口均被拦截。推流策略在实际连接前生效。GPU 指标按原 `AC-09` 独立记录。 |
| **AC-609** | 一套新部署配置、一套已应用旧迁移的 v2 库、一份带对象摘要的备份与更新后的 HTML 原型 | 启动及升级应用，验证 API、Worker 探针、对象存储及暂存，再恢复备份并重跑链路；替换 v1 时执行导入并验证未认领私有资产隔离与自助注册后认领；核对原型交互 | 原迁移校验和保持有效，运行配置一致，真实产物可读取。替换 v1 时 `iam_users` 零新增代建普通账号，未认领私有资产不落入 `ws_dept_root` 且普通成员不可见，审核认领后归入个人空间 `SELF`。HTML 原型与已确认交互一致且不作为生产证据。 |

## 6. 仍需确认的交付边界

- **存量迁移** 目标环境若需要保留 v1 数据，须在投产计划确定迁入域、历史访问方式、账号和组织映射、停写窗口和回退责任；另需明确未认领 V1 私有资产归档域的物理形态（独立表或只读档案库）与认领审批人。将原数据留为只读档案也是可评估的切换方案，需明确用户如何访问。
- **STDIO MCP 辅助二进制** 须在部署交付前确认 `studio-mcp-comfy`、`studio-mcp-figma`、`studio-mcp-brand`、`studio-mcp-asset` 等白名单 `STDIO` 辅助二进制的源码/发行物来源、镜像打包方式与部署归属。
- **OIDC** 原详细设计提到 OIDC 中间件，`NFR-03` 要求保护 SSO 密钥。原首期验收主要覆盖自主注册与本地会话。企业 SSO 入口、账号匹配和登录验收范围待单独确认。
- **验收环境** 各阶段分别记录合成上游、真实 PostgreSQL/MinIO、剪映实开和真实 GPU 的结果。实施前确认首个支持的中国大陆剪映专业版桌面系统与客户端版本。GPU 逐引擎记录设备及 vGPU 配置、权重、精度、分辨率、并发、峰值显存、帧率和端到端延迟，按 `AC-09` 判定。A10-8Q 可作为候选实测环境。显存数字用于安排验证环境，最终门槛以目标模式的实测结果为准。真实商业模型验收记录授权环境、能力、条件和结果。
