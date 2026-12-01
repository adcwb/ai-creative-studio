import type { ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { StudioButton } from '../design-system/components/StudioButton'
import { StudioShellEmpty } from '../design-system/StudioShellEmpty'
import { useI18n } from '../i18n'
import { useSessionStore } from '../stores/session'
import { canAccessStudioDomain, type StudioDomainNavItem } from './navigation'

export function StudioRouteGuard({
  domain,
  children,
}: {
  domain: StudioDomainNavItem['id']
  children: ReactNode
}) {
  const { t } = useI18n()
  const session = useSessionStore((state) => state.session)

  if (!canAccessStudioDomain(session, domain)) {
    const isAvatar = domain === 'avatar'
    return (
      <div style={{ padding: 48, display: 'flex', justifyContent: 'center' }}>
        <StudioShellEmpty
          kind="no-access"
          badge="403"
          icon="shield"
          title={t(isAvatar ? '当前账户无权访问数字人演播厅' : '当前账户无权访问该工作台')}
          description={t(
            isAvatar ? '仅系统管理员可在当前阶段访问该工作台。' : '确认当前空间与角色，或请管理员授权。',
          )}
          action={
            <Link to="/studio">
              <StudioButton variant="primary">{t('返回灵感首页')}</StudioButton>
            </Link>
          }
        />
      </div>
    )
  }

  return <>{children}</>
}
