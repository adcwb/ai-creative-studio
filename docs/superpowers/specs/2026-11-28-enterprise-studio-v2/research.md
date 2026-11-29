# 现状代码证据与外部开源标杆调研（Research）

- **核对基线**：`701dcd8`（`2026-11-28`）
- **外部参考目录**：`D:\Projects\AI\AI漫剧`（含用户预置 8 个项目 + 本轮规划新增克隆 4 个互补标杆项目）

---

## 1. 当前项目（`ai-creative-studio`）代码走查证据与差距诊断

### 1.1 前端导航与视觉结构症结
- **代码证据**：
  - `frontend/src/components/StudioShell.tsx`（L61–L68）：左侧栏包含 `创作空间`（图像创作、短剧创作、创作流程、发布中心）、`数字人`（视频型、交互型、3D）、`资源中心`（素材文件、创作资产）、`空间与协作`（团队空间、成员与权限、模型管理、使用统计）、`系统管理`（偏好设置、后端配置）共 5 个折叠分组、15 个子项，底部另挂偏好快捷链接与账号区。
  - `frontend/src/App.tsx`（L21–L33）：`<ImageWorkspace>` 包裹了全部业务路由（包括 `/projects`、`/workflows` 乃至 `/settings/:section`），上下文耦合严重。
  - `README.md`（L32）：明确记录当前浏览器视频时间轴为“低分辨率无声预览”，最终声音与字幕只能在点击导出后查看。
- **核心问题**：
  1. **角色视角混杂**：100~200 名设计师每天高频使用的是画布、分镜、配音、剪辑和资产拖拽，却不得不面对大量组织管理与网关配置菜单；而高频的“音频合成/转录”和“独立视频剪辑”却没有独立一级入口。
  2. **色彩环境干扰**：现有“森林工作室”等带色相倾向的背景在视觉设计场景下会产生色适应偏差，影响海报与分镜校色。
  3. **缺少专业工具链出口**：成片只能走慢速后端 FFmpeg 整片重编码导出 MP4，不支持导出剪映专业版草稿供后期精修。

### 1.2 企业组织、用户组与 RBAC 差距
- **代码证据**：
  - `backend/internal/modules/identity/model.go`（L3–L28）：`AuthUser` 仅含 `ID` 和 `Email` 两个字段；`AuthOrganization` 仅用 `Members map[string]string` 记录扁平角色。
  - `backend/internal/modules/identity/permissions.go`（L6–L11）：全系统仅硬编码 9 个权限字符串（`workspace.read/write/manage`、`members.read/manage/manage_admin`、`models.manage/execute`、`usage.read`）。
- **核心问题**：
  - 无法支撑 2000 人企业的**多级部门树（如：品牌中心 → 视觉设计部 → 包装组）**与**跨部门虚拟项目组（如：双十一战役组、A 短剧专项组）**。
  - 无法控制菜单可见性（如“数字人演播厅仅管理员可见可控”）、模型/Skill 级调用授权（如昂贵视频生成模型仅向影视组开放）以及资产库的数据可见范围。

### 1.3 模型管理、Eino、Skills 与 MCP 差距
- **代码证据**：
  - 全仓检索 `cloudwego/eino` 仅命中 4 处：`backend/internal/application/{pipeline,project_pipeline,storyboard_pipeline,digital_human_pipeline}.go`，均仅使用 `eino/compose.NewChain` 包装两个本地 Go 函数，**未使用 Eino `ChatModel`、`adk`（Agent）、`Skill` 中间件或 `MCP` 工具组件**。
  - `backend/internal/modules/governance/models.go`：模型配置条目扁平混合了 `Provider`、`Model`、`Capability`、`Endpoint` 与密钥引用，缺少结构化参数白名单（支持的宽高比、分辨率档位、最大参考图数、时长枚举、是否支持 Tool Calling），且无法纳管内网自建 GPU 推理节点（ComfyUI / 本地 TTS / 数字人 Worker）。
  - `backend/internal/application/`：堆积 **399 个 Go 源文件**，同时维护单写者 JSON `FileStore`（全局 `stateMutex`）与 PostgreSQL 两套持久化，研发迭代阻力极大。

---

## 2. `D:\Projects\AI\AI漫剧` 12 个参考项目拆解与授权合规评估

> **合规铁律**：本项目为 2000 人企业级内部专有平台。对于 `AGPL-3.0` / `GPL-3.0` 协议项目，**仅参考产品工作流、信息架构与交互思路，严禁复制一行代码或直接内嵌源码**；即使对于 `MIT` / `Apache-2.0` 项目，也统一采用本项目的 Go + React 技术栈进行净室重实现（Clean-room Implementation）。

| 参考项目（本地路径） | 开源协议 | 核心亮点与借鉴点 | 规避的短板或合规注意点 |
| --- | --- | --- | --- |
| **aid-studio**<br>`AI漫剧/aid-studio` | **MIT** | 1. **前后端体验分离**：`frontend/web`（纯创作台）与 `frontend/admin`（企业后台）彻底分治；<br>2. **企业级 RBAC 表设计**：`sys_dept` 部门树、`sys_role_menu`、`sys_role_dept` 数据范围、`aid_business_group`；<br>3. **四层模型目录**：`provider → model → capability (capability_json) → business_model_binding`；<br>4. **WebCodecs 预览与智能抠图**：使用 `@webav/av-canvas` 与 `@imgly/background-removal`；<br>5. **Runtime Agent & Skill 生命周期管理**（草稿、版本、输入契约、运行步骤追踪）。 | 后端为 Java Spring Boot + RuoYi 体系，表数量过多（150+ 张表，含大量商业充值/分销/SEO 冗余），我们仅取其精髓模型并用 Go + PG 精炼实现。 |
| **ArcReel**<br>`AI漫剧/ArcReel` | **AGPL-3.0** ⚠️ | 1. **分镜与镜头单元（Video Units）生产深度极高**；<br>2. **`agent_runtime_profile` 技能化拆解**：将编剧、资产提取、分镜拆解、审片定义为独立 `SKILL.md` 与子 Agent；<br>3. **导出剪映草稿包**：打通 AI 粗剪到专业剪辑师精修的最后一公里；<br>4. `@lobehub/icons` 模型品牌图标、`cmdk` 全局命令面板、`react-resizable-panels` 可拖拽工作区。 | **AGPL-3.0 强传染协议**——严禁拷贝任何前后端源码或 Prompt 原文，全部独立设计实现。 |
| **OpenMontage**<br>`AI漫剧/OpenMontage` | **AGPL-3.0** ⚠️ | 1. **声明式流水线（`pipeline_defs`）+ 阶段导演技能（`skills/pipelines`）**；<br>2. 参考视频节奏/钩子逆向拆解思路；<br>3. 成片交付前的自动化多点质检（FFprobe 帧率/黑帧/响度电平校验）。 | **AGPL-3.0 强传染协议**——严禁引用源码。 |
| **Jellyfish**<br>`AI漫剧/Jellyfish` | **Apache-2.0** | 1. **剧本段落 → 场次划分 → 参考资产绑定 → 分镜画布（Storyboard Canvas）** 的端到端可追溯连线；<br>2. 生成前输入预检（Precheck）与候选帧并排比选交互。 | 缺少深度多轨后期剪辑与企业级组织治理。 |
| **LingGuo-Drama**<br>`AI漫剧/LingGuo-Drama` | 开源学习仓 | Go 生态下的短剧实体提取（角色/场景/道具三库联动）与异步任务编排参考。 | 仅支持简单 FFmpeg Concat 粗剪，队列深度不及当前项目已有的 PG 租约事务队列。 |
| **ComfyUI**<br>`AI漫剧/ComfyUI` | **GPL-3.0** ⚠️ | 1. 行业标准扩散模型节点引擎与 App Mode（把复杂节点流封装为简洁表单供普通设计师使用）；<br>2. **Comfy MCP**：可直接作为外部独立推理服务，通过 HTTP API / MCP 协议接入我们的 Go 中台，进程隔离无 GPL 传染风险。 | **GPL-3.0**——作为独立外部 GPU 算力服务通过网络 API / MCP 调用，不修改不静态链接其代码。 |
| **elvinclip**<br>`AI漫剧/elvinclip` | 内部参考包 | 1. 本地语音微服务隔离部署思路（TTS 与 FunASR 独立进程 + `/health` 自愈守护）；<br>2. 字幕热词、说话人分离、按字幕时段智能配音变速拟合、配音人声自动闪避压低 BGM（Audio Ducking）。 | 桌面单机 PySide6 架构；且需核查 `IndexTTS` 具体子模块许可，企业主推 Apache-2.0 的 `CosyVoice`。 |
| **jaaz** *(新增克隆)*<br>`AI漫剧/jaaz` | 开源参考 | **设计师最爱的“无限画布 + 多模态 Agent 对话”范式**：在无边画布上涂鸦标注、箭头指向引用多图、右侧 Agent 自动理解上下文并调用生图/生视频工具。 | 需结合企业级资产权限与固定版本参考配方。 |
| **OpenCut / opencut-classic** *(新增克隆)*<br>`AI漫剧/OpenCut`<br>`AI漫剧/opencut-classic` | **MIT** | **现代化 Web 非线性剪辑（NLE）界面标杆**：上左素材/特效面板、上中实时画布监视器、上右属性关键帧检查器、下半屏磁吸多轨时间轴 + 快捷键体系，以及面向 AI Agent 的 Editor MCP 理念。 | 纯前端剪辑需与服务端高码率流式合成互补。 |
| **OpenAvatarChat** *(新增克隆)*<br>`AI漫剧/OpenAvatarChat` | **Apache-2.0** | **模块化实时数字人流水线标杆**：`WebRTC ⇄ Silero VAD ⇄ SenseVoice ASR ⇄ Agent/LLM ⇄ CosyVoice TTS ⇄ MuseTalk / LiteAvatar / SoulX-FlashHead`，支持全双工语音打断，延迟约 2s。 | 需补充与 Go 后端的管理员鉴权信令桥接及直播导播台能力。 |

---

## 3. 自研数字人与语音模型商用合规核验台账

针对企业自研数字人与语音实验室，已完成上游代码协议与模型权重商用条款初筛：

| 能力领域 | 推荐开源引擎 | 代码协议 | 模型权重商用许可 | 合规接入要求 |
| --- | --- | --- | --- | --- |
| **零样本语音克隆 & 流式 TTS** | **CosyVoice 2 / 3**（阿里 FunAudioLLM） | Apache-2.0 | 允许商用 | 保留开源声明，不使用仓库自带学术演示音频作为内置音色 |
| **高精度语音转录 & 字级时间戳** | **FunASR / SenseVoiceSmall / Paraformer** | MIT / Apache-2.0 | 允许商用（FunASR 模型协议） | 保留模型署名声明，支持中文说话人分离与热词定制 |
| **高清实拍底板视频口型合成** | **MuseTalk 1.5**（腾讯音乐天琴实验室） | MIT | 允许商用 | 适合 30 秒坐姿底板合成 4K 科普视频；校核附属 VAE/Whisper 依赖协议 |
| **单图 + 音频半身手势科普视频** | **EchoMimicV2**（蚂蚁集团） | Apache-2.0 | 允许商用 | 适合单张半身照生成带手势的科普讲解片段 |
| **单图实时流式说话头（交互/直播）** | **SoulX-FlashHead 1.3B**（Soul AI Lab） | Apache-2.0 | Apache-2.0 允许商用 | 扩散模型实时流式生成，作为 WebRTC 实时对话与直播主力引擎 |
| **表情重定向增强（可选）** | **LivePortrait** | MIT（代码） | ⚠️ **默认依赖 `InsightFace` 限非商用** | **若引入，必须剔除 `InsightFace`，强制替换为 Apache-2.0 的 Google `MediaPipe` 人脸检测** |
