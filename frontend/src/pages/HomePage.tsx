import { useState } from 'react'
import { Link } from 'react-router-dom'
import { BrandMark } from '../design-system/components/BrandMark'
import { Icon, type IconName } from '../design-system/components/Icon'
import { StudioButton } from '../design-system/components/StudioButton'
import { ThemeToggle } from '../design-system/components/ThemeToggle'
import { useI18n } from '../i18n'
import { LanguagePicker } from '../i18n/LanguagePicker'
import { canOpenAdminConsole } from '../permissions'
import { useSessionStore } from '../stores/session'
import './landing.css'

interface StageSlide {
  key: string
  src: string
  title: string
  subtitle: string
}

const STAGE_SLIDES: readonly StageSlide[] = [
  {
    key: 'stage',
    src: '/brand/generated/hero-stage.jpg',
    title: '暗房级视觉生产舞台',
    subtitle: '光学零偏色主题与多模态流水线协同',
  },
  {
    key: 'vision',
    src: '/brand/scenes/vision.webp',
    title: '视觉与无限画布',
    subtitle: '多模型同台对比、局部重绘与图层拆解',
  },
  {
    key: 'sequence',
    src: '/brand/scenes/sequence.webp',
    title: '漫剧与剪辑序列',
    subtitle: '分镜十要素拆解与多轨时间线合成导出',
  },
  {
    key: 'presence',
    src: '/brand/scenes/presence.webp',
    title: '声音与数字人演播',
    subtitle: '音色克隆、台词配音与洁净流直播舞台',
  },
]

const WORKBENCH_ITEMS: Array<{ icon: IconName; title: string; desc: string }> = [
  {
    icon: 'image',
    title: '图像创作',
    desc: '按语义业务槽位严格校验画幅比例、分辨率档位与参考图数量，避免静默参数裁切。',
  },
  {
    icon: 'layers',
    title: '无限设计画布',
    desc: '节点化灵感连线、多模型同题并发生成、局部重绘蒙版与分层海报包导出。',
  },
  {
    icon: 'clapper',
    title: '漫剧工坊',
    desc: '结合 Eino Agent 与标准 SKILL.md，一键完成剧集大纲、角色定妆与十要素分镜拆解。',
  },
  {
    icon: 'timeline',
    title: '剪辑合成',
    desc: '多轨音频、字幕与画面时间线编排，支持后台异步渲染 MP4 与工程文件输出。',
  },
  {
    icon: 'wave',
    title: '声音实验室',
    desc: '企业音色档案库、多角色对白配音表与异步语音合成任务追踪。',
  },
  {
    icon: 'person',
    title: '数字人演播厅',
    desc: '管理员专控的虚拟角色口型驱动、WebRTC 低延迟连麦与 OBS 洁净舞台窗口。',
  },
]

export function HomePage() {
  const { t } = useI18n()
  const session = useSessionStore((state) => state.session)
  const [activeSlideKey, setActiveSlideKey] = useState<string>(STAGE_SLIDES[0].key)

  const authenticated = Boolean(session?.authenticated)
  const registrationEnabled = session?.registration_enabled !== false
  const showAdmin = canOpenAdminConsole(session)
  const activeSlide = STAGE_SLIDES.find((s) => s.key === activeSlideKey) ?? STAGE_SLIDES[0]

  return (
    <div className="landing-root">
      <header className="landing-header">
        <div className="landing-header-inner">
          <Link to="/" className="studio-brand">
            <BrandMark size={28} />
            <span>{t('映创 Studio v2')}</span>
          </Link>

          <nav className="landing-nav" aria-label={t('功能导航')}>
            <a href="#workbenches">{t('创作工作台')}</a>
            <a href="#architecture">{t('企业架构')}</a>
            <a href="#deployment">{t('私有部署')}</a>
          </nav>

          <div className="landing-header-actions">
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

      <main>
        <section className="landing-hero">
          <div className="landing-hero-copy">
            <span className="landing-kicker">
              <span className="landing-kicker-dot" aria-hidden="true" />
              <span>{t('映创 · 企业级私有 AI 创作平台')}</span>
            </span>

            <h1 className="landing-hero-title">
              {t('面向影视与视觉团队的私有化多模态创作中台')}
            </h1>

            <p className="landing-hero-desc">
              {t(
                '统一调度云端推理网关与内网 GPU 算力节点，将图像生成、无限画布、漫剧分镜、多轨剪辑、声音合成与数字人演播整合在同一座可控的企业工作台内。',
              )}
            </p>

            <div className="landing-hero-cta">
              {authenticated ? (
                <>
                  <Link to="/studio">
                    <StudioButton size="large" variant="primary">
                      {t('进入创作端')}
                    </StudioButton>
                  </Link>
                  {showAdmin && (
                    <Link to="/admin/iam/departments">
                      <StudioButton size="large">{t('打开管理后台')}</StudioButton>
                    </Link>
                  )}
                </>
              ) : (
                <>
                  <Link to="/login">
                    <StudioButton size="large" variant="primary">
                      {t('登录工作台')}
                    </StudioButton>
                  </Link>
                  {registrationEnabled && (
                    <Link to="/register">
                      <StudioButton size="large">{t('员工自主注册')}</StudioButton>
                    </Link>
                  )}
                </>
              )}
            </div>

            <div className="landing-hero-metrics">
              <div>
                <div className="landing-metric-value">6 Domains</div>
                <div className="landing-metric-label">{t('图像 · 画布 · 漫剧 · 剪辑 · 音频 · 数字人')}</div>
              </div>
              <div>
                <div className="landing-metric-value">5 Scopes</div>
                <div className="landing-metric-label">{t('个人 / 项目组 / 部门 / 子部门 / 全公司隔离')}</div>
              </div>
              <div>
                <div className="landing-metric-value">KEK + S3</div>
                <div className="landing-metric-label">{t('信封加密凭据与私有对象存储')}</div>
              </div>
            </div>
          </div>

          <div className="landing-stage-frame">
            <div className="landing-stage-media">
              <img
                key={activeSlide.src}
                src={activeSlide.src}
                alt={t(activeSlide.title)}
                className="landing-stage-img"
              />
              <div className="landing-stage-scrim" aria-hidden="true" />
              <div className="landing-stage-caption">
                <div>
                  <div className="landing-stage-caption-title">{t(activeSlide.title)}</div>
                  <div className="landing-stage-caption-sub">{t(activeSlide.subtitle)}</div>
                </div>
              </div>
            </div>

            <div className="landing-stage-tabs" role="tablist" aria-label={t('场景预览')}>
              {STAGE_SLIDES.map((slide) => (
                <button
                  key={slide.key}
                  type="button"
                  role="tab"
                  aria-selected={slide.key === activeSlide.key}
                  className={`landing-stage-tab${slide.key === activeSlide.key ? ' is-active' : ''}`}
                  onClick={() => setActiveSlideKey(slide.key)}
                >
                  <span className="landing-stage-tab-title">{t(slide.title)}</span>
                  <span className="landing-stage-tab-sub">{t(slide.subtitle)}</span>
                </button>
              ))}
            </div>
          </div>
        </section>

        <section id="workbenches" className="landing-section">
          <div className="landing-section-head">
            <div>
              <h2>{t('六大专业创作工作台')}</h2>
            </div>
            <p>
              {t('每一项能力都由后台模型目录与 capability_spec 物理契约严格约束，入队前完成参数校验与路由选择。')}
            </p>
          </div>

          <div className="landing-workbench-grid">
            {WORKBENCH_ITEMS.map((item) => (
              <article key={item.title} className="landing-workbench-item">
                <div className="landing-workbench-icon" aria-hidden="true">
                  <Icon name={item.icon} />
                </div>
                <h3>{t(item.title)}</h3>
                <p>{t(item.desc)}</p>
              </article>
            ))}
          </div>
        </section>

        <section id="architecture" className="landing-section">
          <div className="landing-section-head">
            <div>
              <h2>{t('四层算力目录与企业治理底座')}</h2>
            </div>
            <p>{t('从供应商凭据到业务语义槽位全部解耦，切换底层模型对一线创作端零停机生效。')}</p>
          </div>

          <div className="landing-arch-grid">
            <div className="landing-arch-band">
              <h3>{t('上游模型自动探测与热切换')}</h3>
              <p>
                {t('支持 OpenAI / Anthropic / Gemini / ComfyUI 等协议自动拉取上游可用模型，按语义槽位动态绑定主备链路。')}
              </p>
            </div>
            <div className="landing-arch-band">
              <h3>{t('五级企业资产数据边界')}</h3>
              <p>
                {t('部门树、跨部门项目组与角色白名单彼此独立正交，所有后台配置变更与敏感访问写入不可篡改审计日志。')}
              </p>
            </div>
            <div className="landing-arch-band" id="deployment">
              <h3>{t('1Panel 一键私有部署与超级管理员控制台')}</h3>
              <p>
                {t('开箱支持 PostgreSQL + S3 / MinIO + Worker 队列，超级管理员可在控制台集中配置数据库连接、注册开关与存储参数。')}
              </p>
            </div>
          </div>
        </section>

        <div className="landing-cta-banner">
          <div>
            <h2 style={{ margin: 0, fontSize: 20 }}>{t('准备好开始协作创作了吗？')}</h2>
            <p style={{ margin: '6px 0 0', color: 'var(--studio-muted)', fontSize: 13 }}>
              {authenticated
                ? t('您当前已登录，可直接返回工作台或进入超级管理员控制台。')
                : t('使用企业邮箱登录工作台，或根据管理员开放策略自主注册账号。')}
            </p>
          </div>
          <div style={{ display: 'flex', gap: 10 }}>
            {authenticated ? (
              <Link to="/studio">
                <StudioButton variant="primary">{t('进入创作端')}</StudioButton>
              </Link>
            ) : (
              <>
                <Link to="/login">
                  <StudioButton variant="primary">{t('登录')}</StudioButton>
                </Link>
                {registrationEnabled && (
                  <Link to="/register">
                    <StudioButton>{t('自主注册')}</StudioButton>
                  </Link>
                )}
              </>
            )}
          </div>
        </div>
      </main>

      <footer className="landing-footer">
        <div className="landing-footer-inner">
          <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
            <BrandMark size={22} />
            <span>{t('映创 Studio v2')}</span>
          </div>
          <div>{t('企业级私有 AI 创作平台 · PostgreSQL · Eino ADK · 1Panel Ready')}</div>
        </div>
      </footer>
    </div>
  )
}
