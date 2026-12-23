import { useEffect, useRef, useState, type KeyboardEvent } from 'react'
import { Link } from 'react-router-dom'
import { BrandMark } from '../design-system/components/BrandMark'
import { Icon } from '../design-system/components/Icon'
import { StudioButton } from '../design-system/components/StudioButton'
import { ThemeToggle } from '../design-system/components/ThemeToggle'
import { useI18n } from '../i18n'
import { LanguagePicker } from '../i18n/LanguagePicker'
import { canOpenAdminConsole } from '../permissions'
import { useSessionStore } from '../stores/session'
import { GITHUB_REPO_URL } from './docsContent'
import { GitHubRepoLink } from './GitHubRepoLink'
import { LandingStageVisual } from './LandingStageVisual'
import './landing.css'

interface StageTabSpec {
  key: 'canvas' | 'drama' | 'image' | 'audio' | 'avatar'
  tabLabel: string
  img?: string
  title: string
  desc: string
  slot: string
  railTitle: string
  railItems: readonly { label: string; badge: string }[]
  inspectorTitle: string
  specs: readonly { label: string; value: string; mono?: boolean }[]
}

const STAGE_TABS: readonly StageTabSpec[] = [
  {
    key: 'canvas',
    tabLabel: '无限设计画布',
    img: '/brand/generated/hero-stage.jpg',
    title: '无限设计画布 · 多模型对比、ComfyUI 与分层 ZIP',
    desc: '同一提示词并发分发至多模型，内置超分扩图、撤销重做、ComfyUI 节点运行与可编辑 SVG 分层包导出。',
    slot: 'canvas.image_hq',
    railTitle: '节点编排 & 五级资产域',
    railItems: [
      { label: '部门参考资产', badge: 'scope:3' },
      { label: '超分扩图后期', badge: '2x / outpaint' },
      { label: 'ComfyUI 工作流', badge: 'run-comfy' },
      { label: '真分层设计包', badge: 'ZIP / SVG' },
    ],
    inspectorTitle: 'capability_spec 物理契约',
    specs: [
      { label: '绑定能力模态', value: 'image_generation', mono: true },
      { label: '多模型与故障转移', value: 'OpenAI / Ark / Gemini', mono: true },
      { label: '队列与画布保障', value: 'PG 单事务租约锁 · 撤销重做与抠图去绿边' },
    ],
  },
  {
    key: 'drama',
    tabLabel: '漫剧工坊',
    img: '/brand/generated/drama-stage.jpg',
    title: '漫剧工坊 · 十要素分镜、排序与全集批处理',
    desc: '在线修订分集脚本、上下重排镜头，并支持服务端全集批量出图、配音与首尾帧视频合成。',
    slot: 'drama.storyboard_llm',
    railTitle: '剧本锚点 & Story Bible',
    railItems: [
      { label: '剧本在线修订', badge: 'PATCH ep' },
      { label: '镜头顺序重排', badge: 'reorder' },
      { label: '全集批量生成', badge: 'img/aud/vid' },
      { label: '连接器素材导入', badge: 'cli-hub' },
    ],
    inspectorTitle: '剧集与分镜契约',
    specs: [
      { label: '视频协议适配', value: 'Kling / MiniMax / Ark', mono: true },
      { label: '生产流水线', value: 'Script -> Shot -> Timeline', mono: true },
      { label: '连续性与导出', value: '版本冲突一键修复 · 推送剪辑台' },
    ],
  },
  {
    key: 'image',
    tabLabel: '图像创作',
    img: '/brand/generated/image-stage.jpg',
    title: '图像创作 · 严格契约参数校验与入库复用',
    desc: '绑定上游同步模型与画幅白名单，生成作品可直接沉淀至企业五级资产库。',
    slot: 'image.hero_render',
    railTitle: '提示词预设 & 入库资产',
    railItems: [
      { label: '企业视觉预设', badge: 'presets' },
      { label: '参考图上限约束', badge: 'max_ref' },
      { label: 'LLM 提示词增强', badge: 'enhance' },
      { label: '一键送入画布', badge: 'to canvas' },
    ],
    inspectorTitle: 'capability_spec 物理契约',
    specs: [
      { label: '绑定能力模态', value: 'image_generation', mono: true },
      { label: '白名单画幅比例', value: '1:1 · 4:3 · 16:9 · 21:9', mono: true },
      { label: '契约与资产治理', value: '入队前白名单校验 · 五级资产沉淀' },
    ],
  },
  {
    key: 'audio',
    tabLabel: '声音实验室',
    img: '/brand/generated/audio-stage.jpg',
    title: '声音实验室 · 多供应商语音与干声字幕打包',
    desc: '支持 OpenAI 与百炼多协议 TTS/ASR、配音工程删除与干声加对齐 SRT 一键 ZIP 导出。',
    slot: 'audio.voice_tts',
    railTitle: '企业声库 & 字幕同步',
    railItems: [
      { label: '多供应商语音', badge: 'TTS / ASR' },
      { label: '剧集对白合成', badge: 'batch TTS' },
      { label: '音效来源标识', badge: 'AI / synth' },
      { label: '干声字幕打包', badge: 'ZIP / SRT' },
    ],
    inspectorTitle: '声音与字幕契约',
    specs: [
      { label: '绑定能力模态', value: 'audio_tts + audio_asr', mono: true },
      { label: '音频交付规格', value: '48kHz WAV / MP3', mono: true },
      { label: '混音与同步保障', value: '字级时间戳对齐 · BGM 自动闪避' },
    ],
  },
  {
    key: 'avatar',
    tabLabel: '数字人演播厅',
    img: '/brand/generated/avatar-stage.jpg',
    title: '数字人演播厅 · WebRTC 接管与 OBS 洁净舞台',
    desc: '仅限超级管理员控制，支持实时口型驱动与主播人工无缝接管。',
    slot: 'avatar.lipsync_hd',
    railTitle: '演播权限 & 实时链路',
    railItems: [
      { label: '超级管理员专控', badge: 'ADM only' },
      { label: '唇形口播驱动', badge: 'lipsync' },
      { label: 'WebRTC 人工接管', badge: '18ms' },
      { label: 'OBS 洁净舞台', badge: 'clean feed' },
    ],
    inspectorTitle: '实时演播契约',
    specs: [
      { label: '绑定能力模态', value: 'avatar_rtc', mono: true },
      { label: '推流画幅规格', value: '16:9 · 9:16 (Clean Stage)', mono: true },
      { label: '安全与推流隔离', value: 'RBAC 强权限锁 · 零 UI 污染输出' },
    ],
  },
]

const WAVE_HEIGHTS = ['28%', '64%', '92%', '48%', '82%', '36%', '74%', '56%', '30%']

export function HomePage() {
  const { t } = useI18n()
  const session = useSessionStore((state) => state.session)
  const [activeStageKey, setActiveStageKey] = useState<StageTabSpec['key']>('canvas')
  const [direction, setDirection] = useState<'forward' | 'backward'>('forward')
  const [autoPlay, setAutoPlay] = useState(
    () =>
      !(
        typeof window !== 'undefined' &&
        typeof window.matchMedia === 'function' &&
        window.matchMedia('(prefers-reduced-motion: reduce)').matches
      ),
  )
  const [stagePaused, setStagePaused] = useState(false)
  const [headerScrolled, setHeaderScrolled] = useState(false)
  const tabRefs = useRef<Partial<Record<StageTabSpec['key'], HTMLButtonElement | null>>>({})

  useEffect(() => {
    const onScroll = () => {
      setHeaderScrolled(window.scrollY > 12)
    }
    onScroll()
    window.addEventListener('scroll', onScroll, { passive: true })
    return () => window.removeEventListener('scroll', onScroll)
  }, [])

  useEffect(() => {
    if (!autoPlay || stagePaused) return undefined
    const timer = window.setInterval(() => {
      setDirection('forward')
      setActiveStageKey((current) => {
        const idx = STAGE_TABS.findIndex((item) => item.key === current)
        return STAGE_TABS[(idx + 1) % STAGE_TABS.length].key
      })
    }, 6500)
    return () => window.clearInterval(timer)
  }, [autoPlay, stagePaused])

  const handleSelectStage = (nextKey: StageTabSpec['key']) => {
    const curIdx = STAGE_TABS.findIndex((item) => item.key === activeStageKey)
    const nextIdx = STAGE_TABS.findIndex((item) => item.key === nextKey)
    setDirection(nextIdx >= curIdx ? 'forward' : 'backward')
    setActiveStageKey(nextKey)
    setAutoPlay(false)
  }

  const handleTabKeyDown = (event: KeyboardEvent<HTMLButtonElement>, currentIdx: number) => {
    let nextIdx = -1
    if (event.key === 'ArrowRight') nextIdx = (currentIdx + 1) % STAGE_TABS.length
    else if (event.key === 'ArrowLeft') nextIdx = (currentIdx - 1 + STAGE_TABS.length) % STAGE_TABS.length
    else if (event.key === 'Home') nextIdx = 0
    else if (event.key === 'End') nextIdx = STAGE_TABS.length - 1
    if (nextIdx < 0) return
    event.preventDefault()
    const nextKey = STAGE_TABS[nextIdx].key
    handleSelectStage(nextKey)
    tabRefs.current[nextKey]?.focus()
  }

  const authenticated = Boolean(session?.authenticated)
  const registrationEnabled = session?.registration_enabled !== false
  const showAdmin = canOpenAdminConsole(session)
  const activeStage = STAGE_TABS.find((item) => item.key === activeStageKey) ?? STAGE_TABS[0]

  return (
    <div className="landing-root">
      <a href="#landing-main" className="studio-skip-link">
        {t('跳转至主要内容')}
      </a>
      <div className="landing-ambient" aria-hidden="true" />

      <header className="landing-header" data-scrolled={headerScrolled ? 'true' : 'false'}>
        <div className="landing-header-inner">
          <Link to="/" className="studio-brand">
            <BrandMark size={28} />
            <span>{t('映创 Studio v2')}</span>
          </Link>

          <nav className="landing-nav" aria-label={t('功能导航')}>
            <a href="#workbenches">{t('创作工作台')}</a>
            <a href="#architecture">{t('算力与治理')}</a>
            <a href="#deployment">{t('私有化部署')}</a>
            <Link to="/docs">{t('使用文档')}</Link>
          </nav>

          <div className="landing-header-actions">
            <GitHubRepoLink />
            <ThemeToggle />
            <LanguagePicker />
            {authenticated ? (
              <>
                {showAdmin && (
                  <Link to="/admin/iam/departments">
                    <StudioButton size="small">{t('管理后台')}</StudioButton>
                  </Link>
                )}
                <Link to="/studio">
                  <StudioButton size="small" variant="primary">
                    {t('进入创作端')}
                  </StudioButton>
                </Link>
              </>
            ) : (
              <>
                <Link to="/login">
                  <StudioButton size="small" variant={registrationEnabled ? 'default' : 'primary'}>
                    {t('登录')}
                  </StudioButton>
                </Link>
                {registrationEnabled && (
                  <Link to="/register">
                    <StudioButton size="small" variant="primary">
                      {t('自主注册')}
                    </StudioButton>
                  </Link>
                )}
              </>
            )}
          </div>
        </div>
      </header>

      <main id="landing-main" tabIndex={-1} className="landing-main">
        <section className="landing-hero">
          <h1 className="landing-hero-title">
            {t('面向影视与视觉团队的私有化多模态创作中台')}
          </h1>

          <p className="landing-hero-desc">
            {t(
              '统一纳管云端模型网关与内网 GPU 算力，将生图、画布、分镜、剪辑、声库与外部连接器协同于企业工作台之中。',
            )}
          </p>

          <div className="landing-hero-cta">
            <Link to={authenticated ? '/studio' : '/login'}>
              <StudioButton size="large" variant="primary">
                {t('进入创作工作台')}
              </StudioButton>
            </Link>
            <Link to="/docs">
              <StudioButton size="large">{t('阅读使用文档')}</StudioButton>
            </Link>
          </div>

          <div
            className="landing-stage-shell"
            data-direction={direction}
            data-autoplay={autoPlay && !stagePaused ? 'running' : 'paused'}
            onMouseEnter={() => setStagePaused(true)}
            onMouseLeave={() => setStagePaused(false)}
            onFocusCapture={() => setStagePaused(true)}
            onBlurCapture={(event) => {
              if (!event.currentTarget.contains(event.relatedTarget as Node | null)) {
                setStagePaused(false)
              }
            }}
          >
            <div className="landing-stage-bar">
              <div className="landing-window-dots" aria-hidden="true">
                <span />
                <span />
                <span />
              </div>

              <div className="landing-stage-tabs" role="tablist" aria-label={t('场景预览')}>
                {STAGE_TABS.map((item, idx) => {
                  const isActive = item.key === activeStage.key
                  return (
                    <button
                      key={item.key}
                      ref={(el) => {
                        tabRefs.current[item.key] = el
                      }}
                      id={`landing-tab-${item.key}`}
                      type="button"
                      role="tab"
                      tabIndex={isActive ? 0 : -1}
                      aria-selected={isActive}
                      aria-controls={`landing-panel-${item.key}`}
                      className={`landing-stage-tab${isActive ? ' is-active' : ''}`}
                      onKeyDown={(event) => handleTabKeyDown(event, idx)}
                      onClick={(event) => {
                        handleSelectStage(item.key)
                        event.currentTarget.scrollIntoView?.({ block: 'nearest', inline: 'nearest' })
                      }}
                    >
                      {t(item.tabLabel)}
                    </button>
                  )
                })}
              </div>

              <span className="landing-stage-shortcut">{t('快捷键 ⌘K')}</span>
            </div>

            <div
              id={`landing-panel-${activeStage.key}`}
              role="tabpanel"
              aria-labelledby={`landing-tab-${activeStage.key}`}
              className="landing-stage-body"
            >
              <div className="landing-stage-rail">
                <div className="landing-stage-label" key={`rail-title-${activeStage.key}`}>
                  {t(activeStage.railTitle)}
                </div>
                {activeStage.railItems.map((item, idx) => (
                  <div
                    key={`${activeStage.key}-rail-${idx}`}
                    className="landing-stage-rail-row"
                    style={{ '--stagger': idx } as Record<string, number>}
                  >
                    <span>{t(item.label)}</span>
                    <code>{item.badge}</code>
                  </div>
                ))}
              </div>

              <div className="landing-stage-canvas" data-direction={direction}>
                <LandingStageVisual
                  stageKey={activeStage.key}
                  img={activeStage.img}
                  alt={t(activeStage.title)}
                />
                <div key={`overlay-${activeStage.key}`} className="landing-stage-overlay">
                  <div>
                    <h3>{t(activeStage.title)}</h3>
                    <p>{t(activeStage.desc)}</p>
                  </div>
                  <span className="landing-stage-slot-tag">{activeStage.slot}</span>
                </div>
              </div>

              <div className="landing-stage-inspector">
                <div className="landing-stage-label" key={`insp-title-${activeStage.key}`}>
                  <span>{t(activeStage.inspectorTitle)}</span>
                </div>
                {activeStage.specs.map((spec, idx) => (
                  <div
                    key={`${activeStage.key}-spec-${idx}`}
                    className="landing-spec-row"
                    style={{ '--stagger': idx } as Record<string, number>}
                  >
                    <div className="landing-spec-key">{t(spec.label)}</div>
                    <div className={`landing-spec-val${spec.mono ? ' is-mono' : ''}`}>
                      {spec.mono ? spec.value : t(spec.value)}
                    </div>
                  </div>
                ))}
              </div>
            </div>
          </div>
        </section>

        <div className="landing-protocol-strip">
          <div className="landing-protocol-inner">
            <span className="landing-protocol-label">{t('原生兼容主流协议与企业基础设施')}</span>
            <div className="landing-protocol-items">
              <span>OpenAI Compatible</span>
              <span>Gemini Native</span>
              <span>Kling / MiniMax Video</span>
              <span>Aliyun Bailian / Ark</span>
              <span>ComfyUI Workflow</span>
              <span>Jianying Pro v6</span>
              <span>PostgreSQL 18</span>
              <span>S3 / MinIO</span>
            </div>
          </div>
        </div>

        <section id="workbenches" className="landing-section">
          <div className="landing-section-head">
            <div>
              <h2>{t('八大专业创作工作台')}</h2>
            </div>
            <p>
              {t('覆盖文案合规、视觉画布、漫剧分镜、多轨剪辑、声库配音与持久化自动化工作流。')}
            </p>
          </div>

          <div className="landing-workbench-matrix">
            <article className="landing-workbench-cell is-wide">
              <div className="landing-workbench-copy">
                <h3>
                  <Icon name="layers" />
                  <span>{t('无限设计画布 · 节点连线与多模型同台')}</span>
                </h3>
                <p>{t('支持参考图拖入、多模型并行出图比较、局部蒙版重绘与分层海报图层包导出。')}</p>
              </div>
              <div className="landing-workbench-readout">
                <div className="landing-readout-row">
                  <strong>Prompt Node</strong>
                  <span>{t('主视觉暗房建筑构图 · 16:9')}</span>
                </div>
                <div className="landing-readout-row">
                  <strong>flux-pro</strong>
                  <span>{t('2K 渲染完成 · 4.2s')}</span>
                </div>
                <div className="landing-readout-row">
                  <strong>seedream-4</strong>
                  <span>{t('局部重绘校验通过')}</span>
                </div>
              </div>
            </article>

            <article className="landing-workbench-cell is-wide">
              <div className="landing-workbench-copy">
                <h3>
                  <Icon name="clapper" />
                  <span>{t('漫剧工坊 · Eino ADK 与 @Skill 分镜引擎')}</span>
                </h3>
                <p>{t('将长篇剧本与人物设定通过标准 SKILL.md 与 MCP 工具网关，自动拆解为十要素分镜并校验连续性。')}</p>
              </div>
              <div className="landing-workbench-readout">
                <div className="landing-readout-row">
                  <strong>@storyboard</strong>
                  <span>{t('十要素分镜拆解中…')}</span>
                </div>
                <div className="landing-readout-row">
                  <strong>Interrupt</strong>
                  <span>{t('等待主创确认 8 个镜头')}</span>
                </div>
                <div className="landing-readout-row">
                  <strong>Push Editor</strong>
                  <span>{t('一键推入剪辑时间轴')}</span>
                </div>
              </div>
            </article>

            <article className="landing-workbench-cell">
              <div className="landing-workbench-copy">
                <h3>
                  <Icon name="image" />
                  <span>{t('图像创作')}</span>
                </h3>
                <p>{t('契约级参数校验，杜绝越界分辨率与静默裁切。')}</p>
              </div>
              <div className="landing-workbench-readout">
                <div className="landing-readout-row">
                  <strong>qwen-image-plus</strong>
                  <span>{t('1:1 · 2K · 4 参考图')}</span>
                </div>
              </div>
            </article>

            <article className="landing-workbench-cell">
              <div className="landing-workbench-copy">
                <h3>
                  <Icon name="timeline" />
                  <span>{t('剪辑合成')}</span>
                </h3>
                <p>{t('多轨画面、对白、BGM 自动闪避与 MP4 / 剪映包导出。')}</p>
              </div>
              <div className="landing-workbench-readout">
                <div className="landing-mini-timeline">
                  <div className="landing-mini-track">
                    <div className="landing-mini-clip" style={{ width: '45%' }} />
                    <div className="landing-mini-clip" style={{ width: '35%' }} />
                  </div>
                  <div className="landing-mini-track">
                    <div className="landing-mini-clip" style={{ width: '70%' }} />
                  </div>
                </div>
              </div>
            </article>

            <article className="landing-workbench-cell">
              <div className="landing-workbench-copy">
                <h3>
                  <Icon name="wave" />
                  <span>{t('声音实验室')}</span>
                </h3>
                <p>{t('零样本音色克隆、多角色配音台账与字幕导出。')}</p>
              </div>
              <div className="landing-workbench-readout">
                <div className="landing-mini-wave" aria-hidden="true">
                  {WAVE_HEIGHTS.map((height, idx) => (
                    <span key={idx} style={{ height }} />
                  ))}
                </div>
              </div>
            </article>

            <article className="landing-workbench-cell">
              <div className="landing-workbench-copy">
                <h3>
                  <Icon name="script" />
                  <span>{t('文案工坊')}</span>
                </h3>
                <p>{t('云端持久化草稿与广告法风险词实时检测，一键送入配音或漫剧。')}</p>
              </div>
              <div className="landing-workbench-readout">
                <div className="landing-readout-row">
                  <strong>Compliance</strong>
                  <span>{t('绝对化用语检测')}</span>
                </div>
              </div>
            </article>

            <article className="landing-workbench-cell">
              <div className="landing-workbench-copy">
                <h3>
                  <Icon name="spark" />
                  <span>{t('自动化工作流')}</span>
                </h3>
                <p>{t('Worker 队列持久化流水线、批量矩阵与专职 Agent 配置中心。')}</p>
              </div>
              <div className="landing-workbench-readout">
                <div className="landing-readout-row">
                  <strong>workflow.execute</strong>
                  <span>{t('直连成片剪辑工程')}</span>
                </div>
              </div>
            </article>

            <article className="landing-workbench-cell">
              <div className="landing-workbench-copy">
                <h3>
                  <Icon name="person" />
                  <span>{t('数字人演播厅')}</span>
                </h3>
                <p>{t('管理员专控唇形口播、WebRTC 低延迟接管与 OBS 洁净舞台。')}</p>
              </div>
              <div className="landing-workbench-readout">
                <div className="landing-readout-row">
                  <strong>ADM · Live</strong>
                  <span>{t('WebRTC 24ms · OBS 洁净流就绪')}</span>
                </div>
              </div>
            </article>
          </div>
        </section>

        <section id="architecture" className="landing-section" style={{ paddingTop: 12 }}>
          <div className="landing-section-head">
            <div>
              <h2>{t('四层解耦架构与企业安全治理')}</h2>
            </div>
            <p>{t('供应商凭据采用 KEK 信封加密，切换底层模型对一线创作团队零感知、零停机。')}</p>
          </div>

          <div className="landing-arch-flow">
            <div className="landing-arch-step">
              <h3>{t('一键同步上游模型')}</h3>
              <span className="landing-arch-meta">{t('第一层 · 供应商池')}</span>
              <p>{t('自动拉取阿里云百炼、OpenAI、Anthropic、Gemini 与 ComfyUI 模型列表并加密保存密钥。')}</p>
            </div>
            <div className="landing-arch-step">
              <h3>{t('物理边界强校验')}</h3>
              <span className="landing-arch-meta">{t('第二层 · 能力契约')}</span>
              <p>{t('为每个模型自动推断或精细声明画幅、时长、字数与参考图上限，拦截无效入队请求。')}</p>
            </div>
            <div className="landing-arch-step">
              <h3>{t('热切换与主备回退')}</h3>
              <span className="landing-arch-meta">{t('第三层 · 业务槽位')}</span>
              <p>{t('按业务用途绑定主选与候选模型，随时在后台零停机切换底层引擎。')}</p>
            </div>
            <div className="landing-arch-step">
              <h3>{t('防重放与全链路审计')}</h3>
              <span className="landing-arch-meta">{t('第四层 · 租约队列')}</span>
              <p>{t('PostgreSQL 单事务任务租约保障高并发不丢失，全部管理变更写入审计台账。')}</p>
            </div>
          </div>
        </section>

        <section id="deployment" className="landing-section" style={{ paddingTop: 12 }}>
          <div className="landing-deploy-split">
            <div>
              <h2>{t('专为私有化与 1Panel 面板打磨的交付体验')}</h2>
              <p>
                {t('拒绝复杂的云依赖与黑盒配置。从数据库、对象存储到开放注册策略，超级管理员可在控制台直接完成管理与审计。')}
              </p>
              <ul className="landing-deploy-list">
                <li>{t('支持 PostgreSQL 18 + S3 / MinIO + Worker 异步队列容器化部署')}</li>
                <li>{t('超级管理员专属「系统配置」后台，在线修改数据库连接串、注册开关与存储端点')}</li>
                <li>{t('部门树、跨部门项目组与五级数据范围隔离，保障核心商业视觉资产安全')}</li>
              </ul>
            </div>
            <div className="landing-deploy-terminal">
              <div className="landing-deploy-comment"># 1Panel v2 App Store · Private Stack</div>
              <div>
                DATABASE_URL ={' '}
                <span className="landing-deploy-highlight">
                  postgresql://studio:***@postgresql:5432/ai_creative_studio
                </span>
              </div>
              <div>
                BLOB_S3_ENDPOINT = <span className="landing-deploy-highlight">http://minio:9000</span>
              </div>
              <div>
                STUDIO_KEK_FILE ={' '}
                <span className="landing-deploy-highlight">/app/data/studio.kek (0600 AES-GCM)</span>
              </div>
              <div>
                AUTH_ALLOW_REGISTRATION = <span className="landing-deploy-highlight">false (hot-reload)</span>
              </div>
              <div>
                PROVIDER_SYNC ={' '}
                <span className="landing-deploy-highlight">POST /admin/catalog/providers/&#123;id&#125;/sync-models</span>
              </div>
            </div>
          </div>
        </section>
      </main>

      <footer className="landing-footer">
        <div className="landing-footer-inner">
          <div className="landing-footer-col">
            <div className="studio-brand" style={{ marginBottom: 10 }}>
              <BrandMark size={24} />
              <span>{t('映创 Studio v2')}</span>
            </div>
            <p>{t('企业级私有 AI 创作中台，专为影视制作、品牌设计与多模态内容团队构建。')}</p>
          </div>
          <div className="landing-footer-col">
            <h4>{t('创作工作台')}</h4>
            <a href="#workbenches">{t('图像创作与无限画布')}</a>
            <a href="#workbenches">{t('漫剧工坊与剪辑合成')}</a>
            <a href="#workbenches">{t('声音实验室与数字人')}</a>
          </div>
          <div className="landing-footer-col">
            <h4>{t('企业治理')}</h4>
            <a href="#architecture">{t('模型自动同步与槽位路由')}</a>
            <a href="#architecture">{t('五级资产权限与审计日志')}</a>
            <a href="#deployment">{t('超级管理员系统配置')}</a>
          </div>
          <div className="landing-footer-col">
            <h4>{t('快速入口')}</h4>
            <Link to="/docs">{t('功能使用文档')}</Link>
            <a href={GITHUB_REPO_URL} target="_blank" rel="noopener noreferrer">
              GitHub
            </a>
            {authenticated ? (
              <Link to="/studio">{t('进入创作端')}</Link>
            ) : (
              <>
                <Link to="/login">{t('员工工作台登录')}</Link>
                {registrationEnabled && <Link to="/register">{t('企业邮箱自主注册')}</Link>}
              </>
            )}
          </div>
        </div>
      </footer>
    </div>
  )
}
