import { Link } from 'react-router-dom'
import { StudioButton } from '../design-system/components/StudioButton'
import { StudioCard } from '../design-system/components/StudioCard'
import { StudioTag } from '../design-system/components/StudioTag'
import { useI18n } from '../i18n'
import { visibleStudioDomains } from '../shells/navigation'
import { useSessionStore } from '../stores/session'
import { AvatarStudioPage } from './avatar/AvatarStudioPage'

export function StudioHomePage() {
  const { t } = useI18n()
  const session = useSessionStore((state) => state.session)
  const domains = visibleStudioDomains(session).filter((item) => item.id !== 'home')

  return (
    <div className="studio-admin-grid" style={{ maxWidth: 1200, margin: '0 auto' }}>
      <header className="studio-page-header">
        <div>
          <h1>{t('欢迎来到映创 Studio v2')}</h1>
          <p>{t('从左侧 56px 图标轨或 ⌘K 快速进入专业创作域。')}</p>
        </div>
        <StudioTag tone="success">{t('全功能工作台就绪')}</StudioTag>
      </header>

      <div
        style={{
          display: 'grid',
          gridTemplateColumns: 'repeat(auto-fill, minmax(260px, 1fr))',
          gap: 16,
        }}
      >
        {domains.map((domain) => (
          <StudioCard
            key={domain.id}
            hoverable
            eyebrow={domain.phase}
            title={t(domain.label)}
            extra={
              <Link to={domain.path}>
                <StudioButton size="small">{t('进入工作台')}</StudioButton>
              </Link>
            }
          >
            <p style={{ margin: 0, fontSize: 13, color: 'var(--studio-muted)' }}>
              {t('通过左侧图标轨或 ⌘K 指令面板快速切换。')}
            </p>
          </StudioCard>
        ))}
      </div>
    </div>
  )
}

export function DigitalHumanPage() {
  return <AvatarStudioPage />
}
