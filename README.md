# 映创 · Enterprise AI Creative Studio v2

**简体中文** · [English](README.en.md)

面向企业创意设计、短剧编导、有声剪辑与管理员专属科普数字人的全栈私有化 AI 创作中台。采用 **Go 1.25（Clean Architecture + CloudWeGo Eino ADK + PostgreSQL + S3/MinIO）**、**React 19 + Ant Design 6 + `@xyflow/react`** 与 **Python 3.12（100% Apache-2.0 / MIT 商业合规推理节点）** 构建。

---

## 核心架构特性

- **双壳 PC 桌面工作台（`1280px ~ 4K`）**：
  - 创作端 **`StudioShell`（`/studio/*`）**：固定 **56px 极简图标导航轨**、黑曜石暗房（Obsidian Darkroom）/ 标准日光看样台（D65 Daylight）光学无偏色双主题、`⌘K` 全局指令与 Skill 面板、非模态可拖拽 **企业资产抽屉（`AssetDrawer`）** 与 340px 可收折 **AI 副驾 / 动态能力检查器**。
  - 企业后台 **`AdminShell`（`/admin/*`）**：2000 人层级部门树、跨部门虚拟项目组、五级数据范围 RBAC 矩阵、四层模型与 GPU 算力网关、在线 `SKILL.md` 仓库与 MCP Server 管理、用量与安全审计日志。
- **纯 Web 自主注册制**：员工通过 `/auth` 自主注册（Argon2id + 可选企业邮箱后缀白名单），初始超级管理员由 `cmd/studio-admin` 离线引导；**无本地账号批量导入或后台代建账号入口**。
- **五大专业创作域**：
  1. `/studio/canvas` **无限设计画布**：多模型 1–4 并发出图对比、参考连线、局部重绘/抠图、ComfyUI 应用节点、非破坏性海报图层编辑与分层设计包导出。
  2. `/studio/drama` **故事圣经漫剧工坊**：世界观与版本锁定角色/场景/道具/专属音色、剧本段落锚点 ⇄ 十要素导演分镜联动、连续性冲突拦截、一键推送至剪辑台。
  3. `/studio/editor` **有声实时多轨剪辑台**：视频/配音/BGM/字幕四轨与人声自动闪避（Ducking）实时预监、H.264/AAC 分段 MP4 渲染计划 + FFprobe 质检，以及一键导出微秒级 **剪映专业版草稿 `.zip`**。
  4. `/studio/audio` **声音实验室**：`CosyVoice 2/3`（Apache-2.0）5–15s 零样本克隆与多角色台词按句合成、`FunASR`（MIT/Apache-2.0）说话人分离与字级时间戳校对及 SRT/VTT 导出。
  5. `/studio/avatar` **自研数字人演播厅（`super_admin` / `avatar:*` 独占）**：基于 `MediaPipe` + `MuseTalk 1.5` + `EchoMimicV2` + `SoulX-FlashHead` & `Silero VAD`（零 `InsightFace`、零 AGPL/GPL），交付 1080p 科普成片、WebRTC 全双工可打断实时对话与防风控直播导播台（脚本巡航 + 弹幕插播 + 真人麦克风一键接管 + OBS 纯净源/RTMP），默认强制 AI 生成水印。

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
