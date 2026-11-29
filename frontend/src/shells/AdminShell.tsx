import { useState } from 'react'
import { Link, NavLink, Outlet, useLocation } from 'react-router-dom'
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

const ADMIN_TREE_STORAGE_KEY = 'studio.admin.nav.expanded'

function loadInitialExpandedGroups(pathname: string): Record<string, boolean> {
  const defaults: Record<string, boolean> = {}
  for (const group of ADMIN_NAV_GROUPS) {
    defaults[group.key] = true
  }
  try {
    const raw = localStorage.getItem(ADMIN_TREE_STORAGE_KEY)
    if (raw) {
      const parsed = JSON.parse(raw) as Record<string, unknown>
      for (const group of ADMIN_NAV_GROUPS) {
        if (typeof parsed[group.key] === 'boolean') {
          defaults[group.key] = parsed[group.key] as boolean
        }
      }
    }
  } catch {
    // ignore storage errors
  }
  const activeGroup = ADMIN_NAV_GROUPS.find((group) =>
    group.items.some((item) => pathname.startsWith(item.path)),
  )
  if (activeGroup) {
    defaults[activeGroup.key] = true
  }
  return defaults
}

export function AdminShell() {
  const { t } = useI18n()
  const location = useLocation()
  const session = useSessionStore((state) => state.session)
  const logout = useSessionStore((state) => state.logout)
  const { appearance, setAppearance } = useStudioTheme()
  const [prevPath, setPrevPath] = useState(location.pathname)
  const [expandedGroups, setExpandedGroups] = useState<Record<string, boolean>>(() =>
    loadInitialExpandedGroups(location.pathname),
  )

  if (location.pathname !== prevPath) {
    setPrevPath(location.pathname)
    const matchedGroup = ADMIN_NAV_GROUPS.find((group) =>
      group.items.some((item) => location.pathname.startsWith(item.path)),
    )
    if (matchedGroup && !expandedGroups[matchedGroup.key]) {
      const next = { ...expandedGroups, [matchedGroup.key]: true }
      setExpandedGroups(next)
    }
  }

  const toggleGroup = (key: string) => {
    setExpandedGroups((prev) => {
      const next = { ...prev, [key]: !prev[key] }
      try {
        localStorage.setItem(ADMIN_TREE_STORAGE_KEY, JSON.stringify(next))
      } catch {
        // ignore
      }
      return next
    })
  }

  const allExpanded = ADMIN_NAV_GROUPS.every((g) => Boolean(expandedGroups[g.key]))

  const handleToggleAll = () => {
    const nextState: Record<string, boolean> = {}
    const target = !allExpanded
    for (const group of ADMIN_NAV_GROUPS) {
      nextState[group.key] = target
    }
    setExpandedGroups(nextState)
    try {
      localStorage.setItem(ADMIN_TREE_STORAGE_KEY, JSON.stringify(nextState))
    } catch {
      // ignore
    }
  }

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
          <div className="admin-sidebar-header">
            <span className="admin-sidebar-heading">{t('功能导航')}</span>
            <button
              type="button"
              className="admin-tree-collapse-all"
              data-testid="admin-tree-toggle-all"
              onClick={handleToggleAll}
            >
              {t(allExpanded ? '全部收起' : '全部展开')}
            </button>
          </div>
          <div role="tree" aria-label={t('管理后台')}>
            {ADMIN_NAV_GROUPS.map((group) => {
              const isExpanded = Boolean(expandedGroups[group.key])
              const hasActiveChild = group.items.some((item) =>
                location.pathname.startsWith(item.path),
              )
              const panelId = `admin-tree-panel-${group.key}`
              return (
                <section key={group.key} className="admin-tree-group" role="treeitem" aria-expanded={isExpanded}>
                  <button
                    type="button"
                    className={`admin-tree-toggle${hasActiveChild ? ' has-active' : ''}`}
                    aria-expanded={isExpanded}
                    aria-controls={panelId}
                    data-testid={`admin-tree-group-${group.key}`}
                    onClick={() => toggleGroup(group.key)}
                  >
                    <Icon
                      name="chevron"
                      className={`admin-tree-chevron${isExpanded ? '' : ' is-collapsed'}`}
                    />
                    <Icon name={group.icon} className="admin-tree-icon" />
                    <span className="admin-tree-label">{t(group.label)}</span>
                    {!isExpanded && hasActiveChild && (
                      <span className="admin-tree-active-dot" aria-hidden="true" />
                    )}
                  </button>
                  {isExpanded && (
                    <nav id={panelId} className="admin-tree-children" role="group">
                      {group.items.map((item) => (
                        <NavLink
                          key={item.path}
                          to={item.path}
                          role="treeitem"
                          className={({ isActive }) => `admin-nav-link${isActive ? ' is-active' : ''}`}
                        >
                          <span>{t(item.label)}</span>
                          {item.phase && <StudioTag>{item.phase}</StudioTag>}
                        </NavLink>
                      ))}
                    </nav>
                  )}
                </section>
              )
            })}
          </div>
        </aside>

        <main className="admin-content">
          <Outlet />
        </main>
      </div>
    </div>
  )
}
