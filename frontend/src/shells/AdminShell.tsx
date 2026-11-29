import { Link, NavLink, Outlet } from 'react-router-dom'
import { Icon } from '../design-system/components/Icon'
import { StudioButton } from '../design-system/components/StudioButton'
import { StudioSegmented } from '../design-system/components/StudioSegmented'
import { StudioTag } from '../design-system/components/StudioTag'
import { StudioShellEmpty } from '../design-system/StudioShellEmpty'
import { useStudioTheme } from '../design-system/themeContext'
import type { StudioThemeMode } from '../design-system/tokens'
import { useI18n } from '../i18n'
import { LanguagePicker } from '../i18n/LanguagePicker'
import { canOpenAdminConsole } from '../permissions'
import { useSessionStore } from '../stores/session'
import { ADMIN_NAV_GROUPS } from './navigation'
import './shells.css'

export function AdminShell() {
  const { t } = useI18n()
  const session = useSessionStore((state) => state.session)
  const logout = useSessionStore((state) => state.logout)
  const { appearance, setAppearance } = useStudioTheme()

  if (!session?.authenticated || !session.user) {
    return null
  }

  if (!canOpenAdminConsole(session)) {
    return (
      <div className="admin-shell-frame" style={{ justifyContent: 'center', padding: 48 }}>
        <StudioShellEmpty
          kind="no-access"
          badge="403"
          icon="shield"
          title={t('没有权限')}
          description={t('确认当前空间与角色，或请管理员授权。')}
          action={
            <Link to="/studio">
              <StudioButton variant="primary">{t('返回创作端')}</StudioButton>
            </Link>
          }
        />
      </div>
    )
  }

  return (
    <div className="admin-shell-frame" data-shell="admin">
      <header className="studio-topbar">
        <div className="studio-topbar-left">
          <Link className="studio-brand" to="/admin/iam/departments">
            <span className="studio-brand-mark" aria-hidden="true">
              A
            </span>
            <span>{t('映创 Studio v2')}</span>
          </Link>
          <span className="studio-divider-slash" aria-hidden="true">
            /
          </span>
          <StudioTag tone="warning">{t('管理后台')}</StudioTag>
        </div>

        <div className="studio-topbar-right">
          <StudioSegmented<StudioThemeMode>
            size="small"
            aria-label={t('主题模式')}
            value={appearance}
            onChange={setAppearance}
            options={[
              { label: t('黑曜石暗房'), value: 'dark' },
              { label: t('D65 日光'), value: 'light' },
            ]}
          />
          <LanguagePicker />
          <Link to="/studio">
            <StudioButton size="small" variant="primary">
              {t('返回创作端')}
            </StudioButton>
          </Link>
          <span className="studio-user-chip">{session.user.display_name}</span>
          <StudioButton
            size="small"
            variant="text"
            ariaLabel={t('退出登录')}
            icon={<Icon name="logout" />}
            onClick={() => void logout()}
          />
        </div>
      </header>

      <div className="admin-shell-body">
        <aside className="admin-sidebar" aria-label={t('管理后台')}>
          {ADMIN_NAV_GROUPS.map((group) => (
            <section key={group.key}>
              <h2 className="admin-nav-group-title">{t(group.label)}</h2>
              <nav className="admin-nav-list">
                {group.items.map((item) => (
                  <NavLink
                    key={item.path}
                    to={item.path}
                    className={({ isActive }) => `admin-nav-link${isActive ? ' is-active' : ''}`}
                  >
                    <span>{t(item.label)}</span>
                    {item.phase && <StudioTag>{item.phase}</StudioTag>}
                  </NavLink>
                ))}
              </nav>
            </section>
          ))}
        </aside>

        <main className="admin-content">
          <Outlet />
        </main>
      </div>
    </div>
  )
}
