import { useState } from 'react'
import { Link } from 'react-router-dom'
import { DouyinBridgeModal } from '../components/DouyinBridgeModal'
import { Icon } from '../design-system/components/Icon'
import { StudioButton } from '../design-system/components/StudioButton'
import { StudioTag } from '../design-system/components/StudioTag'
import { useI18n } from '../i18n'
import { visibleStudioDomains, type StudioDomainNavItem } from '../shells/navigation'
import { useSessionStore } from '../stores/session'
import { useShellStore } from '../stores/shell'
import { AvatarStudioPage } from './avatar/AvatarStudioPage'

interface WorkbenchMeta {
  cover: string
  slotCode: string
  desc: string
  gradedDrama?: boolean
}

const WORKBENCH_META: Record<Exclude<StudioDomainNavItem['id'], 'home'>, WorkbenchMeta> = {
  image: {
    cover: '/brand/generated/image-stage.jpg',
    slotCode: 'image.hero_render',
    desc: '契约级画幅与参考图上限校验，支持 AI 提示词增强与企业五级资产一键入库。',
  },
  canvas: {
    cover: '/brand/generated/hero-stage.jpg',
    slotCode: 'canvas.image_hq',
    desc: '无限节点画布编排、多模型并行出图对比、局部蒙版重绘与分层海报打包导出。',
  },
  drama: {
    cover: '/brand/scenes/sequence.webp',
    slotCode: 'drama.storyboard_llm',
    desc: '剧本十要素分镜拆解、Story Bible 连续性校验，以及一键推送至多轨时间轴。',
    gradedDrama: true,
  },
  editor: {
    cover: '/brand/generated/hero-stage.jpg',
    slotCode: 'editor.rough_cut',
    desc: '多轨视频/配音/BGM 自动闪避混音、AI 粗剪编排，以及实时 MP4 与剪映草稿导出。',
  },
  audio: {
    cover: '/brand/generated/audio-stage.jpg',
    slotCode: 'audio.voice_tts',
    desc: '零样本企业声库克隆、多角色台词批量合成与高精度带时间戳 SRT/VTT 字幕导出。',
  },
  avatar: {
    cover: '/brand/generated/avatar-stage.jpg',
    slotCode: 'avatar.lipsync_hd',
    desc: '管理员专控唇形口播、WebRTC 全双工低延迟人工接管与 OBS 洁净直播舞台。',
  },
}

export function StudioHomePage() {
  const { t } = useI18n()
  const session = useSessionStore((state) => state.session)
  const toggleAssetDrawer = useShellStore((state) => state.toggleAssetDrawer)
  const [douyinOpen, setDouyinOpen] = useState(false)

  const domains = visibleStudioDomains(session).filter(
    (item): item is StudioDomainNavItem & { id: Exclude<StudioDomainNavItem['id'], 'home'> } =>
      item.id !== 'home',
  )

  return (
    <div className="studio-admin-grid" style={{ maxWidth: 1320, margin: '0 auto' }}>
      <header className="studio-page-header">
        <div>
          <h1>{t('欢迎来到映创 Studio v2')}</h1>
          <p>{t('从左侧 56px 图标轨或 ⌘K 快速进入专业创作域，右侧可随时呼出 AI 导演与参数检查器。')}</p>
        </div>
        <div style={{ display: 'flex', gap: 10, flexWrap: 'wrap', alignItems: 'center' }}>
          <StudioTag tone="success">{t('全功能工作台就绪')}</StudioTag>
          <StudioButton size="small" onClick={toggleAssetDrawer}>
            {t('企业资产抽屉')}
          </StudioButton>
          <StudioButton size="small" variant="primary" onClick={() => setDouyinOpen(true)}>
            {t('抖音账号衔接')}
          </StudioButton>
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
          <span className="studio-stat-label">{t('抖音 CLI 生态')}</span>
          <strong className="studio-stat-value">{t('扫码授权 & 文案同步')}</strong>
        </div>
      </section>

      <div className="studio-launchpad-grid">
        {domains.map((domain) => {
          const meta = WORKBENCH_META[domain.id]
          return (
            <article key={domain.id} className="studio-launchpad-card">
              <div className="studio-launchpad-media">
                <img
                  src={meta.cover}
                  alt={t(domain.label)}
                  className={meta.gradedDrama ? 'is-drama-graded' : undefined}
                />
                <span className="studio-launchpad-badge">{meta.slotCode}</span>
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
                  <span style={{ fontSize: 12, color: 'var(--studio-muted)' }}>
                    {t('支持 AI 导演联动')}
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

      <DouyinBridgeModal open={douyinOpen} onClose={() => setDouyinOpen(false)} />
    </div>
  )
}

export function DigitalHumanPage() {
  return <AvatarStudioPage />
}
