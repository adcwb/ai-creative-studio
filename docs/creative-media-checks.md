# 创作任务与成片验收

## 启动准备

从 `backend` 目录执行 `go run ./cmd/studio-admin migrate` 前，先确认 `DATABASE_URL` 指向预期数据库。此命令会写入数据库。迁移脚本 [0016_task_outputs.sql](../backend/internal/infra/postgres/migrations/0016_task_outputs.sql) 为转写增加任务关联和错误信息，并在任务状态变化时回填转写、配音与渲染结果。运行 API 和 Worker 时应使用同一个数据库与素材存储。

渲染节点需要能调用 `ffmpeg`、`ffprobe`，并支持 H.264、AAC、ASS 字幕和中文字体。应用会在渲染临时目录生成字幕与滤镜文件。文件缺失、解码错误、音视频编码或分辨率不符、时长误差超过 100 毫秒时，任务会失败。成片中的黑屏和静音可能来自有意留白，任务详情的 `probe` 字段只记录检测次数。无音源的工程会生成静音轨。

Worker 启动时列出没有异步执行器的槽位。槽位管理页的「异步任务不可用」只说明无法向队列提交该任务，同步调用不受影响。缺少执行器、执行失败或产物无效时不写入模型用量记录。

背景音乐与音效使用本地波形合成，输入的风格和时长决定合成参数，文字只改变旋律或音调。输出为 24 kHz 双声道 WAV，支持 2 至 30 秒，不计入模型用量。

## 语音节点

Go Worker 优先请求任务选中的算力节点。未指定节点时，使用绑定的服务地址。服务应支持 `POST /v1/tasks/dispatch`，接收 `engine` 和 `payload`。音视频源由 Worker 读取并编码为数据 URI，单个源文件上限为 64 MiB。

若使用仓库内的 Python 网关，需要安装项目的语音依赖、FFmpeg 和对应的本地模型运行环境。CosyVoice 需能导入 `cosyvoice.cli.cosyvoice.AutoModel`。模型从本机目录加载。

| 环境变量 | 用途 |
| --- | --- |
| `STUDIO_FUNASR_DIR` | 支持时间戳的语音识别模型目录 |
| `STUDIO_VAD_DIR` | 语音活动检测模型目录 |
| `STUDIO_PUNC_DIR` | 标点模型目录 |
| `STUDIO_SPEAKER_DIR` | 说话人模型目录，区分说话人时需搭配语音活动检测和兼容的识别模型 |
| `STUDIO_COSYVOICE_DIR` | 支持零样本合成的音色模型目录 |

从 `ai-workers` 目录执行 `python -m uvicorn worker_gateway.server:app --host 127.0.0.1 --port 9100` 可进行同机测试。在 `/healthz` 的 `supported_engines` 中核对实际加载的 `funasr` 或 `cosyvoice_2`。为对应能力配置匹配的 `requiredEngine`。选择自定义音色时，提供 5 至 15 秒的清晰干声与参考台词。省略台词时需要同一节点已加载语音识别模型。

`/healthz` 反映模型加载状态。启用前还应使用真实录音验证转写文字、时间戳、说话人和合成音色。无可用模型时，统一网关返回服务不可用。模拟引擎只用于契约测试。

## 功能验收

1. 创建转写，观察排队、处理、完成状态。提交失败时应保留输入并显示原因。执行失败后在转写页或任务中心重试。使用静音录音时检查无语音提示。
2. 从声音实验室选择自定义音色进行合成。删除参考音频后重试应明确失败，不能偷偷替换音色。已有音效可放入音效轨，音效不触发背景音乐闪避。
3. 将两段视频错开半秒，叠加两段配音、背景音乐和字幕。预监空隙、重叠、静音、转场与关键帧。交叉溶解需要前后片段在时间轴上重叠。向右擦除在中点应只露出左半边画面。背景音乐按配音片段的裁剪时长和闪避起止时间自动降低音量。对本地素材，支持 Web Audio 的浏览器可预览最高 200% 的增益。无法使用 Web Audio 的浏览器或不支持跨域音频处理的外部素材，预览音量上限为 100%。
   - 有有效字幕时，导出 MP4 可以选择烧录字幕、可开关字幕或不含字幕。可开关字幕会写入独立的 `mov_text` 流，需要播放器支持。单独导出 SRT 会跳过静音的字幕轨。
   - 调用渲染接口时，可选查询参数 `subtitles` 支持 `burn`、`embedded`、`off`。默认烧录字幕。
4. 提交渲染后移动片段，再次提交。检查各任务输出使用提交时的时间轴，较早任务晚完成时不会改写当前成片地址。重新打开工程，编辑应保留。
5. 在任务中心检查失败原因、重试、自动刷新和媒体预览。任务中心重试沿用原任务的输入与目标。需要使用修改过的时间轴时，应从剪辑台重新提交渲染。

## 自动验证

- 从 `backend` 执行 `go test -count=1 -v ./cmd/worker ./internal/infra/mediaengine/ffmpeg ./internal/infra/postgres`。真实渲染用例需要 FFmpeg 和 FFprobe。数据库集成用例仅应设置专用测试库的 `STUDIO_POSTGRES_TEST_DSN`。
- 从 `frontend` 执行 `npm run typecheck`、`npm run lint` 和 `npm test`。
- 从仓库根目录执行 `python -m pytest ai-workers/tests`。
