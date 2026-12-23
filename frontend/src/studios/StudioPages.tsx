import { Link } from 'react-router-dom'
import { Icon } from '../design-system/components/Icon'
import { StudioButton } from '../design-system/components/StudioButton'
import { StudioTag } from '../design-system/components/StudioTag'
import { useI18n } from '../i18n'
import { visibleStudioDomains, type StudioDomainNavItem } from '../shells/navigation'
import { useSessionStore } from '../stores/session'
import { useShellStore } from '../stores/shell'
import { AvatarStudioPage } from './avatar/AvatarStudioPage'

interface WorkbenchMeta {
  cover?: string
  accentTint?: string
  glyph?: string
  capabilityLabel: string
  desc: string
}

const WORKBENCH_META: Record<
  Exclude<StudioDomainNavItem['id'], 'home' | 'connectors'>,
  WorkbenchMeta
> = {
  image: {
    cover: '/brand/generated/image-stage.jpg',
    capabilityLabel: '文生图 · 多协议故障转移',
    desc: '支持 OpenAI、Ark、Gemini 与百炼协议，契约级画幅校验、提示词增强与五级资产入库。',
  },
  canvas: {
    cover: '/brand/generated/canvas-stage.jpg',
    capabilityLabel: 'ComfyUI · 分层 ZIP',
    desc: '多模型并行对比、撤销/重做、超分扩图后期、可执行 ComfyUI 节点与可编辑 SVG 分层包导出。',
  },
  drama: {
    cover: '/brand/generated/drama-stage.jpg',
    capabilityLabel: '批处理 · 首尾帧视频',
    desc: '剧本在线修订、镜头排序、Story Bible 连续性校验与全集批量出图/配音/视频合成。',
  },
  editor: {
    cover: '/brand/generated/editor-stage.jpg',
    capabilityLabel: '倍速画中画 · 剪映 v6',
    desc: '画中画贴纸轨、0.25x–4x 片段倍速、自定义字幕样式、BGM 自动闪避与剪映 v6 流式导出。',
  },
  audio: {
    cover: '/brand/generated/audio-stage.jpg',
    capabilityLabel: '多供应商语音 · 干声打包',
    desc: '零样本克隆、OpenAI 与百炼多协议 TTS/ASR、干声与对齐 SRT 打包导出及 SFX 来源标识。',
  },
  copywriting: {
    accentTint: 'linear-gradient(135deg, rgb(24 78 61 / 20%) 0%, rgb(15 23 21 / 8%) 100%)',
    glyph: 'Copy · Compliance',
    capabilityLabel: '云端草稿 · 合规检测',
    desc: '服务端 PostgreSQL 草稿持久化、广告法风险词实时检测，一键送入配音或漫剧工坊。',
  },
  workflows: {
    accentTint: 'linear-gradient(135deg, rgb(55 96 142 / 22%) 0%, rgb(15 23 21 / 8%) 100%)',
    glyph: 'workflow.execute',
    capabilityLabel: '后台队列 · 批量矩阵',
    desc: '共享创作模板、Worker 持久化自动化流水线、批量 CSV 矩阵生成并直连剪辑工程。',
  },
  delivery: {
    accentTint: 'linear-gradient(135deg, rgb(120 92 48 / 22%) 0%, rgb(15 23 21 / 8%) 100%)',
    glyph: 'Export · Deliver',
    capabilityLabel: '成片体检 · 打包交付',
    desc: '集中汇总成片视频、图像与配音资产，完成完整性检查、前缀命名下载与草稿包交付。',
  },
  avatar: {
    cover: '/brand/generated/avatar-stage.jpg',
    capabilityLabel: '唇形口播 · 实时导播',
    desc: '管理员专控唇形口播、WebRTC 全双工低延迟人工接管与 OBS 洁净直播舞台。',
  },
}

export function StudioHomePage() {
  const { t } = useI18n()
  const session = useSessionStore((state) => state.session)
  const toggleAssetDrawer = useShellStore((state) => state.toggleAssetDrawer)

  const domains = visibleStudioDomains(session).filter(
    (
      item,
    ): item is StudioDomainNavItem & {
      id: Exclude<StudioDomainNavItem['id'], 'home' | 'connectors'>
    } => item.id !== 'home' && item.id !== 'connectors',
  )

  return (
    <div className="studio-admin-grid" style={{ maxWidth: 1320, margin: '0 auto' }}>
      <header className="studio-page-header">
        <div>
          <h1>{t('欢迎来到映创 Studio v2')}</h1>
          <p>{t('从左侧导航轨或 ⌘K 快速进入全部创作工作台，右侧可随时呼出 AI 导演与参数检查器。')}</p>
        </div>
        <div className="studio-header-actions">
          <StudioButton size="small" onClick={toggleAssetDrawer}>
            {t('企业资产抽屉')}
          </StudioButton>
          <Link to="/studio/connectors">
            <StudioButton size="small" variant="primary" icon={<Icon name="plug" />}>
              {t('连接器中心')}
            </StudioButton>
          </Link>
        </div>
      </header>

      <section className="studio-stat-strip" aria-label={t('工作区概览')}>
        <div className="studio-stat-cell">
          <span className="studio-stat-label">{t('已授权创作工作台')}</span>
          <strong className="studio-stat-value studio-tabular">{domains.length}</strong>
        </div>
        <div className="studio-stat-cell">
          <span className="studio-stat-label">{t('可用空间数量')}</span>
          <strong className="studio-stat-value studio-tabular">
            {session?.workspaces?.length ?? 0}
          </strong>
        </div>
        <div className="studio-stat-cell">
          <span className="studio-stat-label">{t('数据权限范围')}</span>
          <strong className="studio-stat-value studio-tabular">
            scope:{session?.data_scope ?? 1}
          </strong>
        </div>
        <div className="studio-stat-cell">
          <span className="studio-stat-label">{t('生态连接器')}</span>
          <strong className="studio-stat-value">
            <Link to="/studio/connectors" style={{ color: 'inherit', textDecoration: 'none' }}>
              {t('抖音 · 飞书 · 小红书')}
            </Link>
          </strong>
        </div>
      </section>

      <div className="studio-launchpad-grid">
        {domains.map((domain) => {
          const meta = WORKBENCH_META[domain.id]
          return (
            <article key={domain.id} className="studio-launchpad-card">
              <div
                className="studio-launchpad-media"
                style={meta.cover ? undefined : { background: meta.accentTint, display: 'flex', flexDirection: 'column', alignItems: 'center', justifyContent: 'center', gap: 10, padding: 20 }}
              >
                {meta.cover ? (
                  <img src={meta.cover} alt={t(domain.label)} />
                ) : (
                  <>
                    <span style={{ color: 'var(--studio-accent)', transform: 'scale(1.5)' }} aria-hidden="true">
                      <Icon name={domain.icon} />
                    </span>
                    <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--studio-ink)', letterSpacing: '-0.01em' }}>
                      {meta.glyph}
                    </span>
                  </>
                )}
              </div>
              <div className="studio-launchpad-body">
                <div className="studio-launchpad-head">
                  <h2 className="studio-launchpad-title">
                    <Icon name={domain.icon} />
                    <span>{t(domain.label)}</span>
                  </h2>
                  {domain.adminOnly && <StudioTag tone="warning">{t('ADM')}</StudioTag>}
                </div>
                <p className="studio-launchpad-desc">{t(meta.desc)}</p>
                <div className="studio-launchpad-foot">
                  <span className="studio-launchpad-caption">
                    {t(meta.capabilityLabel)}
                  </span>
                  <Link to={domain.path}>
                    <StudioButton size="small" variant="primary">
                      {t('进入工作台')}
                    </StudioButton>
                  </Link>
                </div>
              </div>
            </article>
          )
        })}
      </div>
    </div>
  )
}

export function DigitalHumanPage() {
  return <AvatarStudioPage />
}
