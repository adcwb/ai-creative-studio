# 映创 · Enterprise AI Creative Studio v2

**简体中文** · [English](README.en.md)

面向企业创意设计、短剧编导、有声剪辑与管理员专属科普数字人的全栈私有化 AI 创作中台。采用 **Go 1.25（Clean Architecture + CloudWeGo Eino ADK + PostgreSQL + S3/MinIO）**、**React 19 + Ant Design 6 + `@xyflow/react`** 与 **Python 3.12（100% Apache-2.0 / MIT 商业合规推理节点）** 构建。

---

## 核心架构特性

- **双壳 PC 桌面工作台（`1280px ~ 4K`）**：
  - 创作端 **`StudioShell`（`/studio/*`）**：固定 **56px 极简图标导航轨**、黑曜石暗房（Obsidian Darkroom）/ 标准日光看样台（D65 Daylight）光学无偏色双主题、`⌘K` 全局指令与 Skill 面板、非模态可拖拽 **企业资产抽屉（`AssetDrawer`）** 与 340px 可收折 **AI 副驾 / 动态能力检查器**。
  - 企业后台 **`AdminShell`（`/admin/*`）**：2000 人层级部门树、跨部门虚拟项目组、五级数据范围 RBAC 矩阵、四层模型与 GPU 算力网关、在线 `SKILL.md` 仓库与 MCP Server 管理、用量与安全审计日志。
- **纯 Web 自主注册制**：员工通过 `/auth` 自主注册（Argon2id + 可选企业邮箱后缀白名单），初始超级管理员由 `cmd/studio-admin` 离线引导；**无本地账号批量导入或后台代建账号入口**。
- **全栈私有化创作与自动化域**：
  1. `/studio/image` **图像创作**：多供应商协议适配（OpenAI / Ark / Gemini / 百炼）、主备槽位故障转移、提示词增强与五级资产入库。
  2. `/studio/canvas` **无限设计画布**：多模型 1–4 并发出图对比、参考连线、撤销/重做、抠图羽化去绿边、超分 2x / 智能扩图、可执行 ComfyUI 工作流节点，以及真分层 ZIP（真实资产 + 可编辑 SVG）导出。
  3. `/studio/drama` **故事圣经漫剧工坊**：世界观与版本锁定角色/场景/道具/专属音色、剧本在线编辑、镜头顺序重排、服务端全集批处理（图/音/视）、首尾帧视频协议（Kling / MiniMax / Ark / 百炼）及推送剪辑台。
  4. `/studio/editor` **有声实时多轨剪辑台**：视频/画中画贴纸（`overlay`）/配音/BGM/字幕多轨、片段倍速（`0.25x–4x`）、自定义字幕样式、人声自动闪避（Ducking）、FFmpeg MP4 渲染与兼容剪映专业版 5.x/6.x 协议（`jianying-pro-v6`）流式 `.zip` 导出。
  5. `/studio/audio` **声音实验室**：多供应商 TTS/ASR（OpenAI / DashScope）、`CosyVoice 2/3`（Apache-2.0）零样本克隆、配音工程删除、干声与对齐字幕 ZIP 打包导出，以及 AI / 程序合成来源清晰的音效工坊。
  6. `/studio/copywriting` **文案工坊**：服务端 PostgreSQL 云端草稿持久化（迁移 `0017`）、广告法风险词实时合规检测与一键送入配音/漫剧。
  7. `/studio/workflows` **模板与工作流**：服务端共享模板、后台队列持久化流水线（`workflow.execute`）、批量 CSV 矩阵任务与 `/admin/agent/orchestration` 专职 Agent 配置 CRUD。
  8. `/studio/avatar` **自研数字人演播厅（`super_admin` / `avatar:*` 独占）**：基于 `MediaPipe` + `MuseTalk 1.5` + `EchoMimicV2` + `SoulX-FlashHead` & `Silero VAD`（零 `InsightFace`、零 AGPL/GPL），交付 1080p 科普成片、WebRTC 全双工可打断实时对话与防风控直播导播台（OBS 纯净源/RTMP）。

---

## 本地开发与容器启动

### 1. 拉起本地基础设施（PostgreSQL 17 + MinIO）

```bash
docker compose -f compose.dev.yaml up -d
```

### 2. 运行 Go 后端（API / Worker / Admin CLI）

```bash
cd backend
AUTH_ALLOW_REGISTRATION=true AUTH_COOKIE_SECURE=false go run ./cmd/server
# 另开终端启动后台租约任务 Worker：
# DATABASE_URL=postgres://studio:studio@127.0.0.1:5432/studio?sslmode=disable go run ./cmd/worker
```

### 3. 运行 React 桌面端与 Python GPU Worker 网关

```bash
cd frontend
npm ci
npm run dev
# Python 商业合规推理节点契约测试：
cd ../ai-workers
pytest tests -v
```

### 4. 全栈容器化部署

```bash
docker compose build
docker compose up -d
```

---

## 工程门禁命令

```bash
# Go 架构边界与单测
cd backend
gofmt -l cmd internal
go vet ./cmd/... ./internal/...
go test -count=1 ./cmd/... ./internal/architecture/... ./internal/domain/... ./internal/app/... ./internal/infra/... ./internal/transport/... ./internal/platform/...

# 前端构建、Lint、Typecheck、i18n 与 Vitest
cd ../frontend
npm run typecheck && npm run lint && npm test && node ../scripts/i18n_check.cjs && npm run build

# Python AI Workers 许可纯度与回环契约
cd ..
pytest ai-workers/tests -v
```
