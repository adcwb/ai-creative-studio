# 实施计划 · 映创 Studio v2 企业级私有 AI 创作平台整体重构

- **规格入口**：[README.md](../specs/2026-11-28-enterprise-studio-v2/README.md) · [调研证据](../specs/2026-11-28-enterprise-studio-v2/research.md) · [需求规格](../specs/2026-11-28-enterprise-studio-v2/requirements.md) · [详细设计](../specs/2026-11-28-enterprise-studio-v2/design.md) · [验收标准](../specs/2026-11-28-enterprise-studio-v2/acceptance.md)
- **基线 SHA**：`701dcd8`（`2026-11-28`）
- **状态**：`Implemented`（Phase 1 ~ Phase 5 `T-101` ~ `T-502` 全部功能与代码净室收口已完成本地编译、架构边界、Python 许可与契约、以及前后端单测/组件验收；实时 PostgreSQL 容器集成、真实 GPU 模型权重推理、FFmpeg/FFprobe 实片流校验与 Playwright E2E 待 Docker/GPU/Linux CI 环境复验）

---

## 核心已锁定约束（不可回退）

1. **接口契约**：统一沿用 `/api/v1/*` 前缀原位净室重写，以 `api/openapi.yaml` 为前后端唯一契约真源，不启用 `/api/v2`。
2. **账号与组织**：**严禁本地批量导入账号或后台代建普通账号**，所有普通员工统一通过前端注册页自主注册（空库仅保留初始 `super_admin` 引导），注册后由管理员在 `/admin` 分配部门树、跨部门项目组及 RBAC 角色与五级数据范围。
3. **纯 PC 桌面大屏体验**：100% 面向企业设计师桌面浏览器（`1280px ~ 4K`），彻底移除 `antd-mobile` 依赖及手机 390px 窄屏适配包袱；全面采用“黑曜石暗房（Obsidian Darkroom）”与“D65 标准日光看样台”光学无偏色主题 + **56px 极简图标轨 `StudioShell`** + **独立企业后台 `AdminShell`**。
4. **存储与模块瘦身**：全面废弃单机 JSON `FileStore` 双写兼容，收敛至 `PostgreSQL + S3/MinIO 对象存储`；彻底移除抖音/TikTok/小红书外网 OAuth 直发模块。
5. **数字人研发期管控**：自研数字人（照片/底板科普合成、WebRTC 实时双工对话、社媒防风控直播导播台）现阶段严格按 **仅管理员完全控制（`super_admin` 独占）** 实现，且底层推理严禁使用 AGPL/GPL 源码或 `InsightFace` 等非商用权重。

---

## 阶段依赖关系图（Execution DAG）

```mermaid
flowchart LR
  P1["Phase 1: 净室底座 · 自主注册与部门/组 RBAC · 双壳光学 UI 框架"] --> P2["Phase 2: 四层模型目录 · GPU算力池 · Eino Agent/Skills/MCP"]
  P2 --> P3["Phase 3: 无限设计画布 (生图/修图/海报) & 声音实验室 (CosyVoice/FunASR)"]
  P2 --> P4["Phase 4: 故事圣经漫剧工坊升级 & WebCodecs有声剪辑 + 剪映草稿导出"]
  P3 --> P4
  P2 --> P5["Phase 5: 自研数字人演播厅 (Admin-Only · MuseTalk/FlashHead/直播导播)"]
  P3 --> P5
```

- **并行度说明**：`Phase 1` 与 `Phase 2` 为全平台地基，顺序推进；`Phase 2` 完成后，`Phase 3`（画布 + 声音）、`Phase 4`（漫剧 + 剪辑）与 `Phase 5`（Python `ai-workers` 数字人）可按模块并行或依序交付。

---

## Phase 1：净室底座重构、企业 IAM/RBAC 与双壳 PC 大屏框架

- [x] **T-101 开发基础设施与清洁架构骨架建立**
  - **前置依赖**：无
  - **目标路径**：`compose.dev.yaml`、`api/openapi.yaml`、`backend/cmd/{server,worker,studio-admin}`、`backend/internal/{architecture,domain,app,infra,transport}`
  - **交付内容**：提供一键拉起 `PostgreSQL 17 + MinIO` 的本地开发编排；建立 AST 架构依赖测试（强制 `domain` 零外部 SDK、`app` 按模块拆分杜绝大泥球）；搭建统一错误码、请求追踪、KEK 信封加密与严格 Origin/CSRF/HttpOnly 会话中间件。
  - **对应验收**：`NFR-01`、`NFR-02`、`NFR-03`
  - **退出条件**：`go vet ./...` 与 `go test -race ./internal/architecture/...` 全绿，空服务健康检查 `/api/v1/healthz` 正常响应。

- [x] **T-102 企业级自主注册、2000人部门树、跨部门项目组与五级数据范围 RBAC**
  - **前置依赖**：`T-101`
  - **目标路径**：`backend/internal/domain/iam/`、`backend/internal/app/iamapp/`、`backend/internal/infra/postgres/migrations/0001_iam.sql`、`backend/internal/transport/httpapi/iam_handlers.go`
  - **交付内容**：实现 `iam_departments`（物化路径树）、`iam_users`（仅限前端注册页自主注册 + Argon2id 哈希 + 可选企业邮箱后缀白名单 + 初始 `super_admin` CLI 引导，无批量导入接口）、`iam_groups`（跨部门虚拟设计组）、`iam_roles`（菜单/动作/资源白名单 + `SELF/GROUP/DEPT/DEPT_AND_CHILDREN/ALL_PUBLIC` 五级数据范围）及个人/团队工作空间映射。
  - **对应验收**：`AC-02`、`AC-03`（权限拦截部分）、`FR-IAM-01~04`
  - **退出条件**：覆盖自主注册、越权拒绝、跨部门项目组可见性、子部门继承与 `avatar:*` 非管理员 `403` 的全套 PostgreSQL 集成测试通过。

- [x] **T-103 移除 `antd-mobile` 与落地“黑曜石暗房 / D65 日光”光学主题单源**
  - **前置依赖**：无（可与 `T-101` 并行）
  - **目标路径**：`frontend/package.json`、`frontend/src/design-system/`、`frontend/src/i18n/`
  - **交付内容**：卸载 `antd-mobile` 及窄屏兼容代码，引入 `zustand`、`react-resizable-panels`、`@lobehub/icons`；实现光学零偏色双主题 Token 注入器（同步 CSS 变量与 AntD 6 `ConfigProvider`）、等宽数字排版规范及中英双语字典门禁。
  - **对应验收**：`AC-01`、`FR-UI-03`、`AG2`
  - **退出条件**：`npm run typecheck`、`npm run lint`、主题对比度单测与 `i18n_check` 全部零警告通过。

- [x] **T-104 双壳前端框架（56px `StudioShell` + 独立 `/admin` `AdminShell`）与组织管理页**
  - **前置依赖**：`T-102`、`T-103`
  - **目标路径**：`frontend/src/shells/{StudioShell,AdminShell}.tsx`、`frontend/src/asset-drawer/`、`frontend/src/admin/iam/`、`frontend/src/pages/AuthPage.tsx`
  - **交付内容**：落地全新自主注册/登录页、左侧 **56px 极简图标轨**（按角色动态控制“数字人演播厅 `ADM`”与“管理控制台”显隐）、顶部工作空间切换器、`⌘K` 全局唤起面板、非模态可拖拽企业资产抽屉，以及 `/admin` 下的部门树、待分配注册员工归属调整、跨部门项目组与角色权限矩阵管理界面；清退旧 `StudioShell` 树形菜单与外网社媒路由。
  - **对应验收**：`AC-01`、`AC-02`、`AC-03`
  - **退出条件**：桌面大屏（`1920×1080`）Playwright 端到端验证普通设计师与系统管理员双视角导航隔离、自主注册至部门归属全链路通过。

---

## Phase 2：四层模型网关、GPU 算力池与 Eino Agent / Skills / MCP 引擎

- [x] **T-201 四层模型能力目录、GPU 算力节点池与单事务租约任务队列**
  - **前置依赖**：`T-102`
  - **目标路径**：`backend/internal/domain/catalog/`、`backend/internal/app/catalogapp/`、`backend/internal/infra/{providers,compute,postgres}`、`frontend/src/admin/catalog/`
  - **交付内容**：实现 `ai_providers`（云端多协议适配器）、`compute_nodes`（内网 ComfyUI / 语音 / 数字人 GPU 节点心跳与并发槽位）、`ai_models` & `ai_model_capabilities`（严格 `capability_spec` 前置校验）、`ai_slot_bindings`（业务槽位热绑定）与 `ai_tasks` / `ai_usage_ledger`（PG 单事务接单+租约派发+部门用量统计），并交付 `/admin` 可视化配置台。
  - **对应验收**：`AC-04`、`FR-MOD-01`、`NFR-01`
  - **退出条件**：超限比例/参考图数量在入队前精准返回 `400 capability_constraint_violation`，槽位热切换零停机生效，并发租约抢占与超时恢复测试通过。

- [x] **T-202 CloudWeGo Eino ADK 运行时、`SKILL.md` 技能仓库与 MCP 客户端网关**
  - **前置依赖**：`T-201`
  - **目标路径**：`backend/internal/domain/agentic/`、`backend/internal/infra/{einort,mcpgw}/`、`backend/internal/app/agentapp/`、`frontend/src/admin/{skills,mcp}/`、`frontend/src/copilot/`
  - **交付内容**：基于 Eino ADK 构建支持 SSE 流式输出与 `Interrupt / Resume` 人机确认的智能体运行时；实现标准 `SKILL.md` 包解析、版本发布、输入表单渲染与在线试跑（预置分镜拆解、海报套版、脚本润色、Comfy 工作流调用等核心技能）；实现基于 Eino MCP 的 `StreamableHTTP / SSE / 受控白名单 STDIO` 连接池与工具级权限网关；打通创作端右侧 340px **AI 导演副驾**。
  - **对应验收**：`AC-05`、`FR-AGT-01~03`
  - **退出条件**：右侧副驾调用 `@Skill` 与测试 MCP Server 流式执行、写操作触发 `Interrupt` 确认卡、`Resume / Reject` 状态一致性测试全部通过。

---

## Phase 3：无限设计画布（生图/修图/海报）与独立声音实验室

- [x] **T-301 无限设计画布与分层海报工作台（`/studio/canvas`）**
  - **前置依赖**：`T-104`、`T-202`
  - **目标路径**：`backend/internal/{domain/canvas,app/canvasapp}/`、`frontend/src/studios/canvas/`
  - **交付内容**：基于 `@xyflow/react` 构建多模型并发对比出图画板、参考图连线锚点（角色/构图/风格）、蒙版局部重绘（Inpaint）、智能去背景抠图、ComfyUI 封装应用节点及无损可编辑文字/Logo 海报图层合成器，支持导出高清 PNG 与分层工程包。
  - **对应验收**：`AC-06`、`FR-IMG-01`
  - **退出条件**：多模型并排对比生成、资产抽屉拖入连线、图层二次编辑不覆盖底图及高清导出回归通过。

- [x] **T-302 声音实验室：CosyVoice 零样本克隆与 FunASR 字级时间戳转录（`/studio/audio`）**
  - **前置依赖**：`T-104`、`T-201`
  - **目标路径**：`ai-workers/engines/{voice_cosyvoice,asr_funasr}/`、`backend/internal/{domain/audio,app/audioapp}/`、`frontend/src/studios/audio/`
  - **交付内容**：构建 Python 语音 GPU 算力节点（Apache-2.0 `CosyVoice 2/3` + MIT/Apache-2.0 `FunASR`）并注册进 Go 算力池；前端交付企业音色库、5~15s 干音克隆试听、多角色台词按句合成微调、音视频多语种转录（说话人分离+热词+字级波形轴校对）及 SRT/VTT 导出。
  - **对应验收**：`AC-07`、`FR-AUD-01`
  - **退出条件**：合成回环与本地推理契约测试通过，字级时间戳对齐波形拖拽与 SRT 导出格式校验通过。

---

## Phase 4：故事圣经漫剧工坊升级与有声实时剪辑台 + 剪映草稿导出

- [x] **T-401 故事圣经漫剧工坊：原文溯源与十要素分镜板（`/studio/drama`）**
  - **前置依赖**：`T-202`、`T-301`、`T-302`
  - **目标路径**：`backend/internal/{domain/drama,app/dramaapp}/`、`frontend/src/studios/drama/`
  - **交付内容**：迁移提纯现有“故事圣经”核心规则（世界观、系列/季/集、角色固定三视图与专属音色绑定、连续性冲突检查），实现左中右三栏联动（剧本原文锚点 ⇄ 场次与十要素导演分镜卡 ⇄ 固定资产参考与首尾帧/视频候选抽卡），一键推送选中镜头与配音至剪辑台。
  - **对应验收**：`US-05`、`FR-DRM-01`
  - **退出条件**：跨集角色/场景/音色固定版本引用校验、原文段落双向高亮与单集镜头批量推送时间轴测试通过。

- [x] **T-402 WebCodecs 有声实时多轨剪辑台与一键导出剪映专业版草稿包（`/studio/editor`）**
  - **前置依赖**：`T-302`、`T-401`
  - **目标路径**：`backend/internal/{domain/editor,app/editorapp,infra/mediaengine/jianying}/`、`frontend/src/studios/editor/`
  - **交付内容**：前端基于 WebCodecs + WebAudio 实现多轨视频、转场、关键帧、字幕与多音轨（含人声自动闪避压低 BGM）**实时有声同步预监**；后端保留分段可恢复 FFmpeg 1080p~4K MP4 渲染与 FFprobe 质检，并净室实现 `JianYingDraftBuilder` 流式生成剪映专业版草稿 `.zip`（`draft_content.json` + `draft_meta_info.json` + 媒体切片）。
  - **对应验收**：`AC-08`、`FR-VID-01`
  - **退出条件**：浏览器有声预监、FFmpeg 导出帧/音频流质检及剪映草稿包微秒级时间轴 Schema 校验全部通过。

---

## Phase 5：自研数字人演播厅（Admin-Only）与旧代码彻底清退收口

- [x] **T-501 自研数字人 GPU 推理节点与管理员专属演播厅（`/studio/avatar`）**
  - **前置依赖**：`T-202`、`T-302`
  - **目标路径**：`ai-workers/engines/{avatar_musetalk,avatar_echomimic,avatar_flashhead_rtc}/`、`backend/internal/{domain/avatar,app/avatarapp}/`、`frontend/src/studios/avatar/`
  - **交付内容**：基于 100% 商用合规组件（`MediaPipe` 人脸检测 + `MuseTalk 1.5` 实拍底板高清口型 + `EchoMimicV2` 单图半身科普 + `SoulX-FlashHead` & `Silero VAD` WebRTC 实时对话）构建数字人节点；交付管理员独占的形象声纹建档、1080p 科普成片合成、WebRTC 全双工可打断实时对话，以及支持“脚本巡航 + 弹幕 Agent 插播 + **真人麦克风一键接管** + OBS 纯净源/RTMP 双输出”的社媒防风控直播导播台。
  - **对应验收**：`AC-03`、`AC-09`、`FR-AVT-01~04`、`NFR-04`
  - **退出条件**：非管理员全接口 `403` 门禁通过，回环算力节点状态机与信令测试全绿，依赖许可证扫描确认零 AGPL/GPL 与零 `InsightFace` 依赖。

- [x] **T-502 历史遗留代码全量删除、OpenAPI 契约与全栈回归门禁收口**
  - **前置依赖**：`T-301`、`T-402`、`T-501`
  - **目标路径**：移除旧 `backend/internal/application/`、`backend/internal/modules/`、`frontend/src/{pages,features}` 遗留未引用代码，更新根 `README.md`、`CLAUDE.md` 与 `.github/workflows/ci.yml`
  - **交付内容**：彻底删除旧单机 `FileStore`、旧模型兼容层与社媒直发残余文件；同步 CI 门禁为纯 PostgreSQL + MinIO + PC Desktop Playwright + 许可证合规扫描。
  - **对应验收**：`AC-01` ~ `AC-09` 全量回归
  - **退出条件**：Go 竞态测试、OpenAPI 契约校验、前端构建/Lint/Typecheck/i18n 与桌面端 E2E 全绿，规格状态升为 `Verified`。
