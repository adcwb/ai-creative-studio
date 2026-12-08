import { useState } from 'react'
import { Link, NavLink, Outlet, useLocation } from 'react-router-dom'
import { BrandMark } from '../design-system/components/BrandMark'
import { Icon } from '../design-system/components/Icon'
import { StudioButton } from '../design-system/components/StudioButton'
import { StudioTag } from '../design-system/components/StudioTag'
import { ThemeToggle } from '../design-system/components/ThemeToggle'
import { StudioShellEmpty } from '../design-system/StudioShellEmpty'
import { useI18n } from '../i18n'
import { LanguagePicker } from '../i18n/LanguagePicker'
import { canOpenAdminConsole } from '../permissions'
import { useSessionStore } from '../stores/session'
import { ADMIN_NAV_GROUPS, visibleAdminNavGroups } from './navigation'
import './shells.css'

const ADMIN_TREE_STORAGE_KEY = 'studio.admin.nav.expanded'
const ADMIN_SIDEBAR_COLLAPSED_KEY = 'studio.admin.sidebar.collapsed'

function loadSidebarCollapsed(): boolean {
  try {
    return localStorage.getItem(ADMIN_SIDEBAR_COLLAPSED_KEY) === 'true'
  } catch {
    return false
  }
}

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
  const [prevPath, setPrevPath] = useState(location.pathname)
  const [sidebarCollapsed, setSidebarCollapsed] = useState<boolean>(() => loadSidebarCollapsed())
  const [expandedGroups, setExpandedGroups] = useState<Record<string, boolean>>(() =>
    loadInitialExpandedGroups(location.pathname),
  )

  const toggleSidebar = () => {
    setSidebarCollapsed((prev) => {
      const next = !prev
      try {
        localStorage.setItem(ADMIN_SIDEBAR_COLLAPSED_KEY, String(next))
      } catch {
        // ignore
      }
      return next
    })
  }

  const navGroups = visibleAdminNavGroups(session)
  const activeNavGroup = navGroups.find((group) =>
    group.items.some((item) => location.pathname.startsWith(item.path)),
  )
  const activeNavItem = activeNavGroup?.items.find((item) =>
    location.pathname.startsWith(item.path),
  )

  if (location.pathname !== prevPath) {
    setPrevPath(location.pathname)
    const matchedGroup = navGroups.find((group) =>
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

  const allExpanded = navGroups.every((g) => Boolean(expandedGroups[g.key]))

  const handleToggleAll = () => {
    const nextState: Record<string, boolean> = {}
    const target = !allExpanded
    for (const group of navGroups) {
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
      <a href="#admin-main-content" className="studio-skip-link">
        {t('跳转至主要内容')}
      </a>
      <header className="studio-topbar">
        <div className="studio-topbar-left">
          <Link className="studio-brand" to="/admin/iam/departments">
            <BrandMark size={24} />
            <span>{t('映创 Studio v2')}</span>
          </Link>
          <span className="studio-divider-slash" aria-hidden="true">
            /
          </span>
          <StudioTag tone="warning">{t('管理后台')}</StudioTag>
          {activeNavGroup && activeNavItem && (
            <div className="admin-topbar-breadcrumb">
              <span>{t(activeNavGroup.label)}</span>
              <span aria-hidden="true">/</span>
              <strong>{t(activeNavItem.label)}</strong>
            </div>
          )}
        </div>

        <div className="studio-topbar-right">
          <ThemeToggle />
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
        {sidebarCollapsed ? (
          <aside className="admin-sidebar-collapsed-rail" aria-label={t('管理后台')}>
            <button
              type="button"
              className="admin-sidebar-expand-btn"
              data-testid="admin-sidebar-expand-btn"
              aria-label={t('展开导航栏')}
              title={t('展开导航栏')}
              onClick={toggleSidebar}
            >
              <Icon name="sidebar" />
              <span>{t('导航')}</span>
            </button>
            <div className="admin-collapsed-groups">
              {navGroups.map((group) => {
                const hasActiveChild = group.items.some((item) =>
                  location.pathname.startsWith(item.path),
                )
                return (
                  <button
                    key={group.key}
                    type="button"
                    className={`admin-collapsed-group-btn${hasActiveChild ? ' is-active' : ''}`}
                    title={t(group.label)}
                    aria-label={t(group.label)}
                    data-testid={`admin-collapsed-group-${group.key}`}
                    onClick={() => {
                      setSidebarCollapsed(false)
                      try {
                        localStorage.setItem(ADMIN_SIDEBAR_COLLAPSED_KEY, 'false')
                      } catch {
                        // ignore
                      }
                      setExpandedGroups((prev) => ({ ...prev, [group.key]: true }))
                    }}
                  >
                    <Icon name={group.icon} />
                  </button>
                )
              })}
            </div>
          </aside>
        ) : (
          <aside className="admin-sidebar" aria-label={t('管理后台')}>
            <div className="admin-sidebar-header">
              <span className="admin-sidebar-heading">{t('功能导航')}</span>
              <div className="admin-sidebar-header-actions">
                <button
                  type="button"
                  className="admin-tree-collapse-all"
                  data-testid="admin-tree-toggle-all"
                  onClick={handleToggleAll}
                >
                  {t(allExpanded ? '全部收起' : '全部展开')}
                </button>
                <StudioButton
                  size="small"
                  variant="text"
                  ariaLabel={t('收起导航栏')}
                  title={t('收起导航栏')}
                  data-testid="admin-sidebar-collapse-btn"
                  icon={<Icon name="sidebar" />}
                  onClick={toggleSidebar}
                />
              </div>
            </div>
            <div role="tree" aria-label={t('管理后台')}>
              {navGroups.map((group) => {
                const isExpanded = Boolean(expandedGroups[group.key])
                const hasActiveChild = group.items.some((item) =>
                  location.pathname.startsWith(item.path),
                )
                const panelId = `admin-tree-panel-${group.key}`
                return (
                  <section key={group.key} className="admin-tree-group" role="group" aria-label={t(group.label)}>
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
        )}

        <main id="admin-main-content" tabIndex={-1} className="admin-content">
          <Outlet />
        </main>
      </div>
    </div>
  )
}
