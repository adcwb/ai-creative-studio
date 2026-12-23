import type { IconName } from '../design-system/components/Icon'

export const GITHUB_REPO_URL = 'https://github.com/adcwb/ai-creative-studio'

export interface BilingualText {
  zh: string
  en: string
}

export interface DocStep {
  title: BilingualText
  detail: BilingualText
}

export interface DocHighlight {
  label: BilingualText
  value: BilingualText
}

export interface DocTerm {
  term: BilingualText
  enTag: string
  definition: BilingualText
  example?: BilingualText
}

export interface DocSection {
  id: string
  icon: IconName
  route?: string
  badge: BilingualText
  title: BilingualText
  summary: BilingualText
  steps: readonly DocStep[]
  tips: readonly BilingualText[]
  highlights?: readonly DocHighlight[]
  terms?: readonly DocTerm[]
}

export const DOC_WORKFLOW_STEPS: readonly BilingualText[] = [
  { zh: '1. 模型接入与主备槽位', en: '1. Provider & Fallback Slots' },
  { zh: '2. 文案合规与草稿持久化', en: '2. Copywriting & Compliance' },
  { zh: '3. 图像 / 画布 / ComfyUI', en: '3. Image, Canvas & ComfyUI' },
  { zh: '4. 漫剧批处理与多轨剪辑', en: '4. Drama Batch & NLE Cut' },
  { zh: '5. 声库打包与剪映 v6 交付', en: '5. Audio Bundle & Jianying v6' },
]

export const DOC_SECTIONS: readonly DocSection[] = [
  {
    id: 'quickstart',
    icon: 'spark',
    route: '/admin/catalog/providers',
    badge: { zh: '快速上手', en: 'Quickstart' },
    title: { zh: '快速上手与模型能力配置', en: 'Quickstart & Model Capability Setup' },
    summary: {
      zh: '首次使用建议先在管理台接入云端模型供应商（如阿里云百炼 DashScope、OpenAI 兼容网关等）并一键同步/绑定能力槽位，随后在任意工作空间即可直接生图、制剧与合成配音。',
      en: 'Connect a model provider in the Admin Console (e.g., Alibaba Bailian DashScope or an OpenAI-compatible gateway), sync model specs, bind capability slots, and start creating across workspaces.',
    },
    steps: [
      {
        title: { zh: '登录或创建工作空间', en: 'Sign In & Select Workspace' },
        detail: {
          zh: '点击官网「进入创作工作台」完成登录，在顶部空间切换器选择个人空间、部门空间或项目组空间，所有作品与素材权限严格按空间隔离。',
          en: 'Sign in via "Open Creative Workspace" and choose your personal, department, or group workspace from the topbar switcher.',
        },
      },
      {
        title: { zh: '配置供应商与一键同步模型', en: 'Configure Providers & Sync Models' },
        detail: {
          zh: '管理员点击右上角「切至管理台」进入「供应商密钥」与「模型目录」，填写 Base URL 与 API Key，点击「一键同步模型」与「刷新模型规格」，即可自动载入文本、图像、视频、语音模型及能力契约（capability_spec）。',
          en: 'Open Admin Console -> Providers & Model Catalog, enter your Base URL and API Key, then run Sync Models and Refresh Specs to populate models and capability_spec schemas.',
        },
      },
      {
        title: { zh: '核对能力槽位绑定', en: 'Verify Slot Bindings' },
        detail: {
          zh: '在「能力槽位」确认各创作场景对应的默认主模型与容灾回退模型，例如 image.hero_render、canvas.image_hq、drama.storyboard_llm、drama.shot_image、drama.shot_video 与 audio.tts_clone。',
          en: 'Inspect Slot Bindings to verify primary and fallback models for image.hero_render, canvas.image_hq, drama.storyboard_llm, drama.shot_image, drama.shot_video, and audio.tts_clone.',
        },
      },
    ],
    tips: [
      {
        zh: '右侧「参数检查器」实时展示当前页面槽位的画幅白名单、支持时长与参考图数量上限。',
        en: 'Use the right-hand Inspector tab anytime to view active slot aspect ratios, durations, and reference-image limits.',
      },
      {
        zh: '使用快捷键 ⌘K（或 Ctrl+K）可随时全局跳转工作台、唤起操作指令或 @Skill。',
        en: 'Press ⌘K (or Ctrl+K) anywhere to jump between studios, trigger actions, or invoke @Skills.',
      },
    ],
    highlights: [
      { label: { zh: '图像默认推荐', en: 'Recommended Image' }, value: { zh: 'qwen-image-3.0-pro / wan2.7-image-pro', en: 'qwen-image-3.0-pro / wan2.7-image-pro' } },
      { label: { zh: '视频默认推荐', en: 'Recommended Video' }, value: { zh: 'wan3.0-video / happywan', en: 'wan3.0-video / happywan' } },
      { label: { zh: '配音默认推荐', en: 'Recommended Voice' }, value: { zh: 'qwen-audio-3.0-tts-plus', en: 'qwen-audio-3.0-tts-plus' } },
    ],
  },
  {
    id: 'glossary',
    icon: 'script',
    badge: { zh: '专业术语', en: 'Glossary' },
    title: { zh: '核心专业术语百科（分镜、十要素与制作概念）', en: 'Core Filmmaking & Studio Glossary' },
    summary: {
      zh: '系统性梳理影视短剧创作、AIGC 多模态模型治理与非线性剪辑中的核心专业概念，帮助创作者与团队快速对齐标准语言。',
      en: 'Plain-language guide to filmmaking terminology, AIGC model governance contracts, and NLE editing concepts used across the platform.',
    },
    terms: [
      {
        term: { zh: '分镜（镜头）', en: 'Storyboard / Shot' },
        enTag: 'Storyboard / Shot',
        definition: {
          zh: '把连续剧本按画面调度拆解成的一个个独立拍摄/生成单元。每条分镜对应成片里的一段连续画面，包含景别、人物动作、对白和时长；多个分镜按顺序拼接即构成一集短剧。',
          en: 'An atomic visual unit decomposed from a script. Each shot represents one continuous camera take with framing, action, dialogue, and duration.',
        },
        example: {
          zh: '例如第 1 镜「雨夜踏入茶馆（5s）」+ 第 2 镜「义手特写倒茶（4s）」+ 第 3 镜「人物落座对话（5s）」。',
          en: 'Shot #1 Entering tea house (5s) + Shot #2 Prosthetic hand pouring tea (4s) + Shot #3 Seated dialogue (5s).',
        },
      },
      {
        term: { zh: '十要素', en: 'Ten Elements' },
        enTag: 'TenElements',
        definition: {
          zh: '本平台将影视分镜标准化拆解为 10 个结构化导演控制字段：1. 景别（shot_size，如特写/中景/全景）；2. 机位视角（camera_angle，如平视/俯拍/仰拍）；3. 运镜方式（camera_movement，如缓慢推进/摇镜/固定）；4. 主体动作与画面调度（subject_action）；5. 台词/旁白（dialogue）；6. 光线布光（lighting，如冷蓝雨夜配暖黄侧逆光）；7. 氛围情绪（atmosphere）；8. 环境音效（sound_fx）；9. 单镜时长（duration_sec）；10. 画幅比例（aspect_ratio，如 16:9 或 9:16）。',
          en: 'Standardized 10 director controls per shot: shot_size, camera_angle, camera_movement, subject_action, dialogue, lighting, atmosphere, sound_fx, duration_sec, and aspect_ratio.',
        },
        example: {
          zh: '规范填写十要素后，大模型与视频模型能稳定理解镜头语言，避免画面风格漂移或缺少动作描述。',
          en: 'Structured Ten Elements keep image and video prompts consistent in framing, lighting, and motion.',
        },
      },
      {
        term: { zh: 'Story Bible（剧集设定集）', en: 'Story Bible' },
        enTag: 'Story Bible',
        definition: {
          zh: '用于锁定整部剧集视觉连续性的总设定库，包括世界观风格描述、固定角色（外貌/服饰/三视图/绑定音色）与固定场景。锁定后，所有新生成分镜都会自动引用同一套设定，避免角色换脸或场景走样。',
          en: 'Master continuity bible locking world style, character sheets, voice IDs, and recurring locations so characters and scenes stay consistent across episodes.',
        },
      },
      {
        term: { zh: '首帧 / 关键帧与图生视频', en: 'Keyframe (First Frame) & I2V' },
        enTag: 'First Frame / I2V',
        definition: {
          zh: '在漫剧工坊中，先用图像模型生成静态高质量分镜图并点击「选用此候选」作为「首帧（First Frame）」，再交由视频模型以图生视频（Image-to-Video，简称 I2V）让首帧画面按运镜和动作指令动起来。',
          en: 'Generating a clean static keyframe image first, selecting it as the First Frame, and animating it with an Image-to-Video (I2V) model.',
        },
        example: {
          zh: '相比纯文生视频（T2V），先选定关键帧再跑 wan3.0-video 可精确控制人物服装、构图与场景细节。',
          en: 'I2V via wan3.0-video preserves character design and framing far more reliably than pure text-to-video.',
        },
      },
      {
        term: { zh: '能力槽位与能力契约', en: 'Slot & Capability Spec' },
        enTag: 'slot / capability_spec',
        definition: {
          zh: '「槽位（Slot）」指业务功能位（如 image.hero_render、drama.shot_video），用于把业务代码与具体模型解耦；「能力契约（capability_spec）」声明了该模型允许的画幅比例、分辨率、时长档位、最大提示词字数与参考图上限，入队前严格校验防止静默截断。',
          en: 'Slots decouple studio features from specific models; capability_spec defines strict pre-flight limits (aspect ratios, resolutions, durations, maxPromptChars, maxReferenceImages).',
        },
      },
      {
        term: { zh: '参考图垫图与蒙版重绘', en: 'Reference Image & Inpaint Mask' },
        enTag: 'Reference / Inpaint',
        definition: {
          zh: '「参考图（Reference Image）」把已有图片作为构图、风格或人物参照输入模型；「蒙版局部重绘（Inpaint Mask）」指只对图片上涂抹遮罩（Mask）的局部区域重新生成，其余背景像素保持不变。',
          en: 'Reference images guide composition/style/identity, while an inpaint mask regenerates only the painted region while keeping surrounding pixels intact.',
        },
      },
      {
        term: { zh: '零样本音色克隆', en: 'Zero-Shot Voice Cloning' },
        enTag: 'Zero-Shot TTS',
        definition: {
          zh: '无需对模型进行耗时的微调训练，仅提供一段 5~15 秒的干净人声参考样本，即可实时复刻说话人的音色、语调与节奏特征并用于多角色台词配音。',
          en: 'Clones a speaker’s timbre and cadence from a short 5–15s clean audio clip without fine-tuning, ready for multi-character dubbing.',
        },
      },
      {
        term: { zh: 'NLE 非线性时间轴与入出点', en: 'NLE Timeline & Trim In / Out' },
        enTag: 'NLE / Trim In-Out',
        definition: {
          zh: 'NLE（Non-Linear Editing，非线性编辑）允许在主视频轨、配音轨、BGM 轨和字幕轨上任意位置拖拽、分割与重排片段而不破坏原始文件；「入点（Trim In）/ 出点（Trim Out）」分别表示截取原素材的起始与结束毫秒位置。',
          en: 'Non-Linear Editing manipulates clips non-destructively across multi-track timelines; Trim In/Out mark millisecond start and end offsets within source media.',
        },
      },
      {
        term: { zh: '人声闪避 BGM', en: 'BGM Audio Ducking' },
        enTag: 'Audio Ducking',
        definition: {
          zh: '剪辑混音中的自动化音量压低技术：当配音轨检测到人物说话时，背景音乐（BGM）轨自动平滑衰减（如压低至 20% 增益），对白结束后再自然恢复音量，确保人声清晰不浑浊。',
          en: 'Automatically lowers BGM volume while dialogue clips play on the voice track, then smoothly restores music gain afterward.',
        },
      },
      {
        term: { zh: '流式渲染 MP4 与五级资产域', en: 'FFmpeg MP4 Render & 5-Scope Assets' },
        enTag: 'Render / Scope 1-5',
        definition: {
          zh: '「流式渲染 MP4」调用后端 FFmpeg 将时间轴所有视频、配音、BGM 与烧录字幕合成为单一标准 MP4 文件；「五级资产域（Scope 1~5）」控制资产可见范围，依次为 仅本人、项目组、本部门、部门树、全企业公开。',
          en: 'FFmpeg Render mixes all tracks and subtitles into one MP4 deliverable; Scope 1–5 enforces Personal, Group, Department, Dept-Tree, and Company-Public asset boundaries.',
        },
      },
    ],
    steps: [],
    tips: [
      {
        zh: '遇到未知技术词或参数约束时，也可以在右侧 AI 导演中直接提问，或查看「参数检查器」里的实时契约详情。',
        en: 'Hover or inspect the right-hand Inspector tab for live contract schemas whenever a model parameter constraint appears.',
      },
    ],
  },
  {
    id: 'image',
    icon: 'image',
    route: '/studio/image',
    badge: { zh: '视觉生成', en: 'Visual Generation' },
    title: { zh: '图像创作（文生图、参考垫图与蒙版重绘）', en: 'Image Studio (Txt2Img, Reference & Inpaint)' },
    summary: {
      zh: '面向海报设计、概念设定与商业视觉精修的工作台。支持 LLM 提示词增强、白名单画幅/分辨率校验、多参考图垫图与涂抹蒙版局部重绘。',
      en: 'Built for posters, concept art, and commercial retouching with LLM prompt enhancement, contract-validated aspect ratios/resolutions, multi-reference input, and mask inpainting.',
    },
    terms: [
      {
        term: { zh: '画幅白名单与 1K/2K 分辨率', en: 'Aspect Ratio Whitelist' },
        enTag: 'capability_spec',
        definition: {
          zh: '页面提供的比例（如 1:1、16:9、9:16、2:3）均由当前绑定模型的 capability_spec 动态下发，提交前校验可避免模型静默裁剪。',
          en: 'Available aspect ratios (1:1, 16:9, 9:16, 2:3) and 1K/2K tiers come straight from the bound model’s capability_spec.',
        },
      },
      {
        term: { zh: '蒙版局部重绘', en: 'Inpaint Mask' },
        enTag: 'supportsInpaintMask',
        definition: {
          zh: '在原图上用画笔标出要修改的选区后输入新提示词，仅重绘被遮罩区域（如替换海报文字、更换人物道具）。',
          en: 'Paint over the region to edit and describe the change; unaffected regions remain locked.',
        },
      },
    ],
    steps: [
      {
        title: { zh: '填写提示词与选择画幅/分辨率', en: 'Prompt, Aspect Ratio & Resolution' },
        detail: {
          zh: '输入画面描述后，可点击「AI 增强提示词」补充光影、构图与质感细节；从下拉菜单选择模型白名单支持的画幅比例（如 1:1、16:9、9:16、2:3）及 1K/2K 清晰度。',
          en: 'Describe your scene (optionally click AI Enhance Prompt), then select supported aspect ratios (1:1, 16:9, 9:16, 2:3) and 1K/2K resolution tiers.',
        },
      },
      {
        title: { zh: '上传参考图或蒙版局部重绘', en: 'Reference Images & Mask Inpainting' },
        detail: {
          zh: '可上传或从左侧「企业资产抽屉」一键插入参考图（自动校验数量上限）；若需改字或换装，打开蒙版画笔涂抹待替换区域并提交局部重绘。',
          en: 'Attach uploaded images or workspace assets as references, or paint an inpaint mask directly on an image to regenerate targeted regions.',
        },
      },
      {
        title: { zh: '沉淀资产与一键送入画布', en: 'Save to Assets or Send to Canvas' },
        detail: {
          zh: '生成结果支持一键保存至企业五级资产库（仅本人 / 项目组 / 本部门 / 企业公开），或直接发送至「无限画布」继续多模型对比与二次编排。',
          en: 'Save outputs into the 5-scope enterprise asset library or send them directly to Infinite Canvas for layout and comparison.',
        },
      },
    ],
    tips: [
      {
        zh: '从右侧资产抽屉点击「插入引用」或直接拖拽图片，可快速将已有资产填入当前参考图列表。',
        en: 'Drag any saved asset or click Insert Reference in the asset drawer to attach it as a reference image.',
      },
    ],
  },
  {
    id: 'canvas',
    icon: 'grid',
    route: '/studio/canvas',
    badge: { zh: '协同白板', en: 'Collaborative Canvas' },
    title: { zh: '无限设计画布（多模型并行与节点编排）', en: 'Infinite Canvas (Multi-Model & Node Graph)' },
    summary: {
      zh: '自由缩放与拖拽的无限节点工作区，支持用同一提示词同时向最多 4 个绑定模型发起并行对比生成，并管理多个设计画板。',
      en: 'Zoomable node graph workspace supporting parallel multi-model comparisons (up to 4 models simultaneously), drag-and-drop assets, and multi-board lifecycle management.',
    },
    steps: [
      {
        title: { zh: '新建、重命名、复制或删除画板', en: 'Create, Rename, Duplicate & Delete Boards' },
        detail: {
          zh: '顶部工具栏支持新建多张画板、重命名画板标题、一键复制现有节点布局生成新版本，或清理废弃画板。',
          en: 'Use the top toolbar to create new boards, rename titles, duplicate node layouts into variants, or delete unused boards.',
        },
      },
      {
        title: { zh: '多模型并行生成与对比', en: 'Parallel Multi-Model Comparison' },
        detail: {
          zh: '勾选 1~4 个目标图像模型并输入提示词，画布会自动为每个模型创建独立输出节点且不重叠排版，方便直观对比构图、色彩与文字渲染效果。',
          en: 'Select 1 to 4 models with a shared prompt; the canvas automatically lays out non-overlapping output nodes for side-by-side comparison.',
        },
      },
      {
        title: { zh: '拖拽资产、ComfyUI 节点与分层 ZIP 导出', en: 'Asset Drop, ComfyUI Execution & Layered ZIP' },
        detail: {
          zh: '支持撤销/重做、超分 2x / 智能扩图后期动作、在 ComfyUI 节点内编辑并运行工作流 JSON，以及导出包含真实素材与可编辑 SVG 的分层 ZIP 设计包。',
          en: 'Supports undo/redo, 2x upscale/outpaint actions, inline ComfyUI workflow JSON execution, and layered ZIP exports with real assets and editable SVGs.',
        },
      },
    ],
    tips: [
      {
        zh: '开启「多模型对比」可同时测试 qwen-image-3.0-pro 与 wan2.7-image-pro 的出图差异，快速挑选最佳首帧。',
        en: 'Compare qwen-image-3.0-pro and wan2.7-image-pro side by side before choosing keyframes for Drama Studio.',
      },
    ],
  },
  {
    id: 'drama',
    icon: 'clapper',
    route: '/studio/drama',
    badge: { zh: '漫剧生产', en: 'Drama Production' },
    title: { zh: '漫剧工坊（Story Bible、十要素分镜与动态视频）', en: 'Drama Studio (Story Bible, Storyboard & Shot Video)' },
    summary: {
      zh: '从一句话创意自动拆解多集剧本、锁定角色与场景一致性档案（Story Bible）、生成纯净单帧电影感关键帧与动态视频，并一键推送多轨剪辑台。',
      en: 'Turn a creative premise into structured episodes, lock character/scene Story Bible continuity, render single-frame keyframes and dynamic shot videos, and push to the Editor timeline.',
    },
    terms: [
      {
        term: { zh: '十要素分镜', en: 'Ten-Element Storyboard' },
        enTag: 'TenElements',
        definition: {
          zh: '每个镜头由「景别、视角、运镜、主体动作、台词、光线、氛围、音效、时长、画幅」10 项参数共同描述，决定关键帧与视频模型的动作表现。',
          en: 'Every shot captures 10 structured fields (shot_size, camera_angle, camera_movement, subject_action, dialogue, lighting, atmosphere, sound_fx, duration_sec, aspect_ratio).',
        },
      },
      {
        term: { zh: '已选用候选（首帧绑定）', en: 'Selected Candidate / First Frame' },
        enTag: 'first_frame',
        definition: {
          zh: '每个镜头可生成多组图片或视频候选；点击「选用此候选」标记为「已选用」后，生成镜头视频会自动将该单帧图片作为首帧输入，推送剪辑台时也会采用已选中的 MP4 视频。',
          en: 'Selecting an image candidate designates it as the I2V First Frame; selecting a video candidate marks it as the final shot pushed to the Editor.',
        },
      },
    ],
    steps: [
      {
        title: { zh: '创建剧集与 Story Bible 锁定设定', en: 'Create Series & Lock Story Bible' },
        detail: {
          zh: '新建剧集后维护「世界观与视觉风格」以及右侧「角色与场景固定设定库」，可为每个角色绑定声音实验室音色 ID，确保全剧人设与音色统一。',
          en: 'Configure world style and lock character/scene settings in the Story Bible, optionally binding Audio Lab voice IDs per character.',
        },
      },
      {
        title: { zh: 'LLM 一键生成剧本与全套分镜', en: 'Generate Script & Storyboard Shots' },
        detail: {
          zh: '输入故事创意或导入外部参考文案，点击「LLM 一键生成剧本与全套分镜」自动切分段落锚点与十要素分镜；支持 8 镜、12 镜或任意集数长度扩展。',
          en: 'Enter a story idea to auto-generate anchored script paragraphs and 10-element storyboard shots across any desired shot count.',
        },
      },
      {
        title: { zh: '生成并选用单帧关键帧，再驱动动态分镜视频', en: 'Select Keyframes & Generate Shot Videos' },
        detail: {
          zh: '先点击「生成分镜图」，确认单帧电影感画面无误后点击「选用此候选」（出现「已选用」标记）；再点击「生成镜头视频」或「剧本生成分镜视频」，wan3.0-video 将以选定关键帧为首帧生成真实动态 MP4 分镜。',
          en: 'Generate shot images first, inspect and click "Select Candidate" on each clean frame, then trigger wan3.0-video to synthesize real dynamic MP4 shot clips.',
        },
      },
      {
        title: { zh: '生成配音、调整顺序并一键推送至剪辑台', en: 'Reorder Shots, Batch Generate & Push to Editor' },
        detail: {
          zh: '支持在线修订分集脚本、上下按钮重排分镜顺序，以及服务端一键全集批量生成分镜图、对白配音与镜头视频（自动跳过已有成功产物的镜头），就绪后推送至剪辑台。',
          en: 'Edit episode scripts inline, reorder shots up/down, and run server-side batch generation for images, audio, and videos (skipping already succeeded shots) before pushing to Editor.',
        },
      },
    ],
    tips: [
      {
        zh: '单集总时长取决于「分镜数量 × 单镜时长」：例如 12 个分镜 × 5 秒 = 1 分钟完整剧集，或设单镜 10 秒获得更长连贯动作。',
        en: 'Episode runtime equals shot count x shot duration (e.g., 12 shots x 5s = 60s, or 10s per shot for longer motion).',
      },
      {
        zh: '若对某几条镜头动作不满意，可单独调整其「十要素」中的运镜与主体动作后重新生成该镜，无需重做整集。',
        en: 'You can tweak Ten Elements and regenerate individual shots without redoing the entire episode.',
      },
    ],
  },
  {
    id: 'editor',
    icon: 'timeline',
    route: '/studio/editor',
    badge: { zh: '后期剪辑', en: 'Post-Production' },
    title: { zh: '剪辑合成（多轨 NLE、BGM 闪避、MP4 渲染与剪映导出）', en: 'Video Editor (NLE Timeline, Ducking, MP4 & Jianying Export)' },
    summary: {
      zh: '内置网页端多轨非线性剪辑工作台，提供毫秒级裁剪、分割与撤销重做、实时预监与人声闪避混音、云端 FFmpeg 分段渲染 MP4 及剪映草稿一键导出。',
      en: 'Browser-based multi-track NLE supporting millisecond trimming, split/duplicate/undo-redo, live preview with voice-triggered BGM ducking, FFmpeg MP4 render, and Jianying draft export.',
    },
    terms: [
      {
        term: { zh: '人声闪避 BGM', en: 'Voice Ducking BGM' },
        enTag: 'ducking_json',
        definition: {
          zh: '当配音轨有台词片段播放时自动降低背景音乐音量（如降至 20%），防止背景乐盖过对白人声。',
          en: 'Automatically attenuates BGM track volume when dialogue plays on the voice track.',
        },
      },
      {
        term: { zh: '剪映草稿包', en: 'Jianying Draft ZIP' },
        enTag: 'draft_content.json',
        definition: {
          zh: '导出的 .zip 压缩包包含标准 draft_content.json、草稿元信息与离线视频/音频文件，解压后可直接拖入剪映专业版继续加特效、转场或字幕。',
          en: 'Self-contained ZIP with draft_content.json and localized media files ready to open directly in Jianying Pro desktop.',
        },
      },
    ],
    steps: [
      {
        title: { zh: '切换/新建/删除工程与调整画幅', en: 'Manage Projects & Aspect Ratio' },
        detail: {
          zh: '顶部下拉框可切换任意剪辑工程（同步更新页面 URL），支持新建空白工程、一键切换 16:9 / 9:16 画幅，或点击「删除工程」经二次确认清理旧工程。',
          en: 'Switch projects from the topbar dropdown, toggle 16:9 / 9:16 aspect ratios, create new projects, or delete obsolete projects safely.',
        },
      },
      {
        title: { zh: '多轨时间轴精细编辑、倍速与字幕样式', en: 'Multi-Track Editing, Speed & Subtitle Styling' },
        detail: {
          zh: '支持主视频轨、画中画/贴纸轨（overlay）、配音轨、BGM 轨与字幕轨：可拖入资产、裁剪分割、调节片段倍速（0.25x–4x），并自定义字幕字号、颜色、描边与对齐位置。',
          en: 'Edit video, overlay/sticker, voice, BGM, and subtitle tracks with asset drops, trimming, clip speed (0.25x–4x), and customizable subtitle font size, colors, outline, and alignment.',
        },
      },
      {
        title: { zh: '实时预监与一键 AI 粗剪', en: 'Live Preview & AI Rough Cut' },
        detail: {
          zh: '点击「播放时间轴」实时观看视频画面与双语字幕，开启「人声闪避 BGM」可在对白出现时自动压低背景音乐；也可使用「一键 AI 剪辑」自动节奏裁剪。',
          en: 'Play timeline with synced subtitles and automatic BGM ducking over dialogue, or run One-Click AI Rough Cut.',
        },
      },
      {
        title: { zh: '流式渲染 MP4 与导出剪映 v6 草稿包', en: 'Render MP4 & Export Jianying Pro v6 Draft' },
        detail: {
          zh: '点击「流式渲染 MP4」由后端 FFmpeg 合成完整带音轨成片（含倍速、画中画与自定义字幕样式）；点击「导出剪映草稿包」流式打包兼容剪映专业版 5.x/6.x 协议的 .zip 工程。',
          en: 'Render a complete FFmpeg MP4 (with speed, overlay tracks, and subtitle styling), or stream-export a Jianying Pro 5.x/6.x compatible draft ZIP.',
        },
      },
    ],
    tips: [
      {
        zh: '点击「抖音发布衔接」可直接针对当前工程生成抖音画质合规校验、话题排版文案并一键导出剪映草稿或渲染 MP4。',
        en: 'Click "Douyin Publish Prep" in the topbar to validate aspect specs, format captions/hashtags, and package exports for publishing.',
      },
    ],
  },
  {
    id: 'audio',
    icon: 'wave',
    route: '/studio/audio',
    badge: { zh: '声库合成', en: 'Audio & Voice' },
    title: { zh: '声音实验室（音色克隆、多角色配音、BGM 与听写）', en: 'Audio Lab (Voice Cloning, Dubbing, BGM/SFX & ASR)' },
    summary: {
      zh: '集零样本音色克隆、多角色分句台词合成、BGM 与音效生成、实时语音对话及智能音视频听写于一体的全栈音频工作室。',
      en: 'All-in-one audio suite covering 5–15s zero-shot voice cloning, multi-character dubbing, BGM & SFX synthesis, realtime voice chat, and ASR subtitle export.',
    },
    terms: [
      {
        term: { zh: '智能听写与 SRT / VTT 字幕', en: 'ASR & SRT / VTT Export' },
        enTag: 'ASR / SRT / VTT',
        definition: {
          zh: '自动语音识别（ASR）可将上传音频或视频的人声转为带说话人分离与毫秒级时间戳的文本分段，并导出标准 SRT 或 WebVTT 字幕文件。',
          en: 'Automatic Speech Recognition transcribes media into speaker-diarized timestamped segments exportable as SRT or VTT.',
        },
      },
    ],
    steps: [
      {
        title: { zh: '5-15 秒零样本声音克隆', en: '5–15s Zero-Shot Voice Cloning' },
        detail: {
          zh: '在「音色工坊」上传 5~15 秒干净人声参考音频，设置共享范围（仅自己可用 / 部门 / 企业公开），即可生成可在漫剧与配音台复用的专属音色档案。',
          en: 'Upload a 5–15s clean reference vocal clip in Voice Workshop with workspace scope permissions to mint reusable custom voice profiles.',
        },
      },
      {
        title: { zh: '多角色台词批量合成、干声打包与删除管理', en: 'Dubbing Synthesis, Audio+SRT Bundle & Cleanup' },
        detail: {
          zh: '支持 OpenAI 与百炼多协议 TTS/ASR、逐句设定情绪与语速；合成完成后可一键「导出干声与字幕」ZIP 包、推送剪辑台或点击「删除工程」清理旧项目，音效工坊清晰标注 AI 模型生成或程序合成预览来源。',
          en: 'Supports OpenAI and DashScope TTS/ASR with emotion and speed controls, one-click audio + aligned SRT ZIP export, project deletion, and clear AI vs. procedural SFX provenance badges.',
        },
      },
      {
        title: { zh: 'BGM / 音效工坊与实时语音对话', en: 'BGM / SFX Studio & Realtime Voice Chat' },
        detail: {
          zh: '切换到「BGM / 音效工坊」生成可保存至素材库的氛围配乐与拟音；在「实时语音对话」与多模态语音模型交互；在「智能听写转录台」识别音视频导出 SRT/VTT 字幕。',
          en: 'Generate background music/SFX in BGM / SFX Studio, test realtime voice conversation, or transcribe media into SRT/VTT subtitles.',
        },
      },
    ],
    tips: [
      {
        zh: '合成完成的台词、BGM 与听写字幕均可直接「保存至企业素材库」或「推送至剪辑台」，实现音画零门槛对齐。',
        en: 'Save synthesized dialogue, BGM, or transcribed SRT/VTT files straight into your asset library or active editor project.',
      },
    ],
  },
  {
    id: 'copywriting-workflows',
    icon: 'script',
    route: '/studio/workflows',
    badge: { zh: '文案与工作流', en: 'Copy & Workflows' },
    title: { zh: '文案工坊、持久化工作流与专职 Agent 编排', en: 'Copywriting, Durable Workflows & Agent Profiles' },
    summary: {
      zh: '文案草稿、创作模板、自动化工作流与专职 Agent 配置均已升级为服务端 PostgreSQL 持久化（迁移 0017），支持广告法合规检查与批量 CSV 矩阵生成。',
      en: 'Copywriting drafts, creative templates, automated pipelines, and editable Agent profiles are now persisted in PostgreSQL (migration 0017) with ad-law compliance checks and batch CSV execution.',
    },
    steps: [
      {
        title: { zh: '文案云端草稿与广告法合规检查', en: 'Cloud Copywriting Drafts & Compliance Check' },
        detail: {
          zh: '在「文案工坊」生成的内容自动写入服务端草稿库（支持载入与删除）；点击「广告法合规检查」实时识别绝对化与违禁用语并给出整改建议，无风险通过后可一键送入配音或漫剧。',
          en: 'Generated copy saves automatically to server-side drafts; run Compliance Check to flag risky ad-law claims with remediation hints before sending to Audio or Drama.',
        },
      },
      {
        title: { zh: '后台持久化流水线与批量矩阵', en: 'Durable Queue Pipeline & Batch Matrix' },
        detail: {
          zh: '在「模板与工作流」创建可复用模板，提交单条或「批量矩阵」（每行一条主题, 卖点）任务至 Worker 队列（workflow.execute），自动串联文案、主视觉、配音并生成可直连打开的剪辑工程。',
          en: 'Save shared templates and submit single or batch CSV jobs to the worker queue (workflow.execute) to chain copy, image, voice, and an auto-populated Editor project.',
        },
      },
      {
        title: { zh: '专职 Agent 配置中心 CRUD', en: 'Editable Agent Profiles' },
        detail: {
          zh: '管理员在 /admin/agent/orchestration 可新增、编辑与删除专职 Agent（slug、所属工作台、推理槽位、温度、系统提示词、绑定 Skills 与 MCP 工具网关）。',
          en: 'Administrators can create, edit, and delete Agent profiles (slug, studio domain, slot, temperature, system prompt, bound skills, and MCP servers) at /admin/agent/orchestration.',
        },
      },
    ],
    tips: [
      {
        zh: '升级生产环境时请确保执行数据库迁移以应用 0017_production_enhancements.sql。',
        en: 'Ensure migration 0017_production_enhancements.sql is applied before serving these endpoints in production.',
      },
    ],
  },
  {
    id: 'connectors-avatar',
    icon: 'plug',
    route: '/studio/connectors',
    badge: { zh: '生态协同', en: 'Ecosystem & Avatar' },
    title: { zh: '生态连接器、AI 导演与数字人演播厅', en: 'Connectors, AI Director & Digital Human Studio' },
    summary: {
      zh: '打通抖音开放平台、飞书文档与小红书 CLI 生态连接器，配合右侧 AI 导演 @Skill 协作成片，并为超级管理员提供低延迟数字人直播推流舞台。',
      en: 'Bridge Douyin, Feishu/Lark, and Xiaohongshu connectors, collaborate with AI Director @Skills, and operate the admin-only Digital Human OBS Clean Stage.',
    },
    steps: [
      {
        title: { zh: '生态连接器账号授权与素材提取', en: 'Connector Auth & Content Import' },
        detail: {
          zh: '点击顶部「连接器」完成抖音扫码隔离授权、飞书知识库导入或小红书素材提取，在漫剧工坊或剪辑台一键引用外部文案脚本与复盘数据。',
          en: 'Authorize Douyin (per-user isolated CLI directory), Feishu, or Xiaohongshu from the topbar Connectors modal to pull scripts and metrics.',
        },
      },
      {
        title: { zh: '呼出右侧 AI 导演与 @Skill', en: 'Collaborate with AI Director & @Skills' },
        detail: {
          zh: '工作台右侧常驻 AI 导演，自动感知当前画布节点或剪辑时间轴上下文，支持选择 @Skill 技能完成分镜润色、剪辑建议与平台逐字稿分析。',
          en: 'Use the right-hand AI Director panel—context-aware of your canvas or timeline—with specialized @Skills for story, cut, and platform analysis.',
        },
      },
      {
        title: { zh: '数字人演播厅（ADM 专属）', en: 'Digital Human Studio (Super Admin Only)' },
        detail: {
          zh: '拥有 ADM 权限的超级管理员可创建数字人形象、配置 WebRTC 人工实时接管与唇形驱动，并打开 /obs/live/:sessionId 零 UI 污染的 OBS 洁净舞台进行推流。',
          en: 'Super admins can manage digital human profiles, enable WebRTC human takeover, and open /obs/live/:sessionId as an OBS Clean Stage.',
        },
      },
    ],
    tips: [
      {
        zh: '官方 douyin-open-cli 当前提供扫码鉴权、作品拉取与逐字稿提取能力，成片发布通过「抖音发布衔接」生成校验方案与剪映草稿包完成闭环。',
        en: 'Official douyin-open-cli provides isolated QR auth, listing, and transcript extraction; publishing uses Douyin Publish Prep + Jianying/MP4 handoff.',
      },
    ],
  },
  {
    id: 'admin-deploy',
    icon: 'shield',
    route: '/admin/iam/departments',
    badge: { zh: '企业治理', en: 'Governance & Ops' },
    title: { zh: '企业治理、资产权限与私有化运维', en: 'Governance, Asset Scopes & Self-Hosting' },
    summary: {
      zh: '面向企业管理员的 RBAC 组织架构、五级资产隔离、异步任务排障中心与容器化私有部署运维说明。',
      en: 'Enterprise RBAC hierarchy, 5-level asset isolation, async task diagnostics center, and self-hosted PostgreSQL + S3/MinIO + Worker deployment guide.',
    },
    steps: [
      {
        title: { zh: '五级数据范围隔离', en: 'Five-Scope Data Isolation' },
        detail: {
          zh: '所有资产、画板与音色均严格区分 scope 1（仅本人）、scope 2（项目组）、scope 3（本部门）、scope 4（部门树）与 scope 5（企业公开），防止核心视觉资产越权泄露。',
          en: 'Assets, boards, and voices enforce scopes 1 (Personal), 2 (Group), 3 (Department), 4 (Department Tree), and 5 (Company Public).',
        },
      },
      {
        title: { zh: '异步任务中心与故障排查', en: 'Async Task Center & Diagnostics' },
        detail: {
          zh: '点击左下角「异步任务中心」或管理台「异步任务监控」，可查看图像、视频、配音与 FFmpeg 渲染任务的实时排队、耗时、重试次数与错误诊断。',
          en: 'Inspect queued/running/failed media, TTS, and FFmpeg tasks alongside retry counts and diagnostic details in Task Center.',
        },
      },
      {
        title: { zh: '私有化部署与在线热配置', en: 'Private Stack & Live System Config' },
        detail: {
          zh: '支持 1Panel / Docker Compose 一键部署（Server + Worker + PostgreSQL 18 + MinIO/S3 + FFmpeg）；超级管理员可在「系统配置」后台热更新注册开关、加密密钥与存储参数。',
          en: 'Deploy via Docker Compose or 1Panel (Server + Worker + PostgreSQL 18 + MinIO/S3 + FFmpeg) with live System Config overrides for super admins.',
        },
      },
    ],
    tips: [
      {
        zh: '若新增视频模型遇到「不支持参考图输入」，请进入「管理台 -> 模型目录」点击「刷新模型规格」或确认 capability_spec 包含 maxReferenceImages。',
        en: 'If a newly added video model rejects reference frames, click Refresh Model Specs in Admin -> Model Catalog to populate maxReferenceImages.',
      },
    ],
  },
]
