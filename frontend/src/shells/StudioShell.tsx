import { useEffect, useState } from 'react'
import { Link, NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom'
import { Group, Panel, Separator } from 'react-resizable-panels'
import { AssetDrawer } from '../asset-drawer/AssetDrawer'
import { ConnectorPickerModal } from '../components/ConnectorPickerModal'
import { CopilotPanel } from '../copilot/CopilotPanel'
import { TaskCenterPanel } from '../copilot/TaskCenterPanel'
import { BrandMark } from '../design-system/components/BrandMark'
import { Icon } from '../design-system/components/Icon'
import { StudioButton } from '../design-system/components/StudioButton'
import { StudioDialog } from '../design-system/components/StudioDialog'
import { StudioSegmented } from '../design-system/components/StudioSegmented'
import { StudioSelect } from '../design-system/components/StudioSelect'
import { StudioTag } from '../design-system/components/StudioTag'
import { ThemeToggle } from '../design-system/components/ThemeToggle'
import { useI18n } from '../i18n'
import { LanguagePicker } from '../i18n/LanguagePicker'
import { canOpenAdminConsole } from '../permissions'
import { useSessionStore } from '../stores/session'
import {
  COMPACT_INSPECTOR_BREAKPOINT,
  isCompactViewport,
  readSavedWorkspace,
  resolveWorkspace,
  useShellStore,
} from '../stores/shell'
import { CapabilityInspector } from './CapabilityInspector'
import { CommandPalette } from './CommandPalette'
import { STUDIO_DOMAINS, visibleStudioDomains } from './navigation'
import './shells.css'

export function StudioShell() {
  const { t } = useI18n()
  const location = useLocation()
  const navigate = useNavigate()
  const session = useSessionStore((state) => state.session)
  const logout = useSessionStore((state) => state.logout)

  const [tasksOpen, setTasksOpen] = useState(false)
  const [prefsOpen, setPrefsOpen] = useState(false)
  const [connectorOpen, setConnectorOpen] = useState(false)

  const paletteOpen = useShellStore((state) => state.paletteOpen)
  const setPaletteOpen = useShellStore((state) => state.setPaletteOpen)
  const assetDrawerOpen = useShellStore((state) => state.assetDrawerOpen)
  const toggleAssetDrawer = useShellStore((state) => state.toggleAssetDrawer)
  const inspectorCollapsed = useShellStore((state) => state.inspectorCollapsed)
  const toggleInspector = useShellStore((state) => state.toggleInspector)
  const syncViewportCollapse = useShellStore((state) => state.syncViewportCollapse)
  const inspectorTab = useShellStore((state) => state.inspectorTab)
  const setInspectorTab = useShellStore((state) => state.setInspectorTab)
  const workspaceId = useShellStore((state) => state.workspaceId)
  const selectWorkspace = useShellStore((state) => state.selectWorkspace)
  const autopilotStatus = useShellStore((state) => state.autopilotStatus)
  const setAutopilotStatus = useShellStore((state) => state.setAutopilotStatus)

  useEffect(() => {
    if (typeof window === 'undefined') {
      return
    }
    const query = `(max-width: ${COMPACT_INSPECTOR_BREAKPOINT}px)`
    const mql = typeof window.matchMedia === 'function' ? window.matchMedia(query) : null
    const apply = () => {
      syncViewportCollapse(mql ? mql.matches : isCompactViewport())
    }
    apply()
    if (mql) {
      mql.addEventListener('change', apply)
      return () => mql.removeEventListener('change', apply)
    }
    window.addEventListener('resize', apply)
    return () => window.removeEventListener('resize', apply)
  }, [syncViewportCollapse])

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
        event.preventDefault()
        setPaletteOpen(!useShellStore.getState().paletteOpen)
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [setPaletteOpen])

  if (!session?.authenticated || !session.user) {
    return null
  }

  const user = session.user
  const domains = visibleStudioDomains(session)
  const currentDomain =
    STUDIO_DOMAINS.find((item) =>
      item.path === '/studio'
        ? location.pathname === '/studio' || location.pathname === '/'
        : location.pathname.startsWith(item.path),
    ) ?? STUDIO_DOMAINS[0]

  const activeWorkspace = resolveWorkspace(
    session.workspaces,
    workspaceId ?? readSavedWorkspace(user.id),
  )

  const workspaceOptions = session.workspaces.map((item) => ({
    value: item.id,
    label: `${item.name} · ${t(
      item.kind === 'personal'
        ? '个人创作空间'
        : item.kind === 'dept'
          ? '部门空间'
          : '项目组空间',
    )}`,
  }))

  const showAdminEntry = canOpenAdminConsole(session)

  return (
    <div className="studio-shell-frame" data-shell="studio">
      <a href="#studio-main-stage" className="studio-skip-link">
        {t('跳转至主要内容')}
      </a>
      <header className="studio-topbar">
        <div className="studio-topbar-left">
          <Link className="studio-brand" to="/studio">
            <BrandMark size={24} />
            <span>{t('映创 Studio v2')}</span>
          </Link>
          <span className="studio-divider-slash" aria-hidden="true">
            /
          </span>
          <div className="studio-workspace-select" title={activeWorkspace?.name ?? ''}>
            <StudioSelect
              size="small"
              popupMatchSelectWidth={false}
              aria-label={t('切换工作空间')}
              value={activeWorkspace?.id ?? ''}
              options={workspaceOptions}
              disabled={workspaceOptions.length === 0}
              onChange={(next) => selectWorkspace(user.id, next)}
            />
          </div>
          <span className="studio-route-indicator">
            <span className="studio-route-dot" aria-hidden="true" />
            <span>{t(currentDomain.label)}</span>
          </span>
        </div>

        <button
          type="button"
          className="studio-cmdk-trigger"
          onClick={() => setPaletteOpen(true)}
          aria-label={t('全局指令与技能面板')}
        >
          <Icon name="search" />
          <span>{t('搜索页面、操作或 @Skill…')}</span>
          <kbd className="studio-kbd">{t('快捷键 ⌘K')}</kbd>
        </button>

        <div className="studio-topbar-right">
          <StudioButton
            size="small"
            icon={<Icon name="plug" />}
            data-testid="topbar-douyin-btn"
            onClick={() => setConnectorOpen(true)}
          >
            {t('连接器')}
          </StudioButton>
          <ThemeToggle />
          <LanguagePicker />
          {showAdminEntry && (
            <Link to="/admin/iam/departments" data-testid="admin-console-entry">
              <StudioButton size="small">{t('切至管理台')}</StudioButton>
            </Link>
          )}
          <span className="studio-user-chip" title={user.email}>
            {user.display_name}
          </span>
          <StudioButton
            size="small"
            variant="text"
            ariaLabel={t('退出登录')}
            icon={<Icon name="logout" />}
            onClick={() => void logout()}
          />
        </div>
      </header>

      <div className="studio-shell-body">
        <aside className="studio-icon-rail" aria-label={t('创作导航')}>
          <nav className="studio-rail-group">
            {domains.map((domain) => (
              <NavLink
                key={domain.id}
                to={domain.path}
                end={domain.path === '/studio'}
                title={t(domain.label)}
                aria-label={t(domain.label)}
                data-testid={`rail-domain-${domain.id}`}
                className={({ isActive }) => `studio-rail-btn${isActive ? ' is-active' : ''}`}
              >
                <Icon name={domain.icon} />
                {domain.adminOnly && (
                  <span className="studio-rail-badge" data-testid="avatar-adm-badge">
                    {t('ADM')}
                  </span>
                )}
              </NavLink>
            ))}
          </nav>

          <div className="studio-rail-group">
            <button
              type="button"
              className={`studio-rail-btn${assetDrawerOpen ? ' is-active' : ''}`}
              title={t('企业资产抽屉')}
              aria-label={t('企业资产抽屉')}
              aria-pressed={assetDrawerOpen}
              data-testid="rail-asset-drawer-btn"
              onClick={toggleAssetDrawer}
            >
              <Icon name="folder" />
            </button>
            <button
              type="button"
              className={`studio-rail-btn${tasksOpen ? ' is-active' : ''}`}
              title={t('异步任务中心')}
              aria-label={t('异步任务中心')}
              data-testid="rail-task-center-btn"
              onClick={() => setTasksOpen(true)}
            >
              <Icon name="grid" />
            </button>
            {showAdminEntry && (
              <Link
                to="/admin/iam/departments"
                className="studio-rail-btn"
                title={t('管理后台')}
                aria-label={t('管理后台')}
                data-testid="rail-admin-btn"
              >
                <Icon name="shield" />
              </Link>
            )}
            <button
              type="button"
              className={`studio-rail-btn${prefsOpen ? ' is-active' : ''}`}
              title={t('账户偏好')}
              aria-label={t('账户偏好')}
              data-testid="rail-preferences-btn"
              onClick={() => setPrefsOpen(true)}
            >
              <Icon name="settings" />
            </button>
            <button
              type="button"
              className={`studio-rail-btn${!inspectorCollapsed ? ' is-active' : ''}`}
              title={t(inspectorCollapsed ? '展开右栏' : '收起右栏')}
              aria-label={t(inspectorCollapsed ? '展开右栏' : '收起右栏')}
              data-testid="rail-inspector-toggle-btn"
              onClick={toggleInspector}
            >
              <Icon name="sidebar" />
            </button>
          </div>
        </aside>

        <AssetDrawer workspaceId={activeWorkspace?.id ?? 'ws_default'} />

        <Group
          orientation="horizontal"
          className="studio-workspace-split"
          id="studio-workspace-split"
        >
          <Panel id="studio-main-panel" defaultSize="74%" minSize="45%">
            <main className="studio-main-stage" id="studio-main-stage" tabIndex={-1}>
              {autopilotStatus && (
                <div className="studio-autopilot-banner" data-testid="studio-autopilot-banner" role="status">
                  <span className="studio-autopilot-dot" aria-hidden="true" />
                  <span>{autopilotStatus}</span>
                  <button
                    type="button"
                    className="studio-autopilot-dismiss"
                    aria-label={t('关闭')}
                    onClick={() => setAutopilotStatus(null)}
                  >
                    <Icon name="close" />
                  </button>
                </div>
              )}
              <Outlet context={{ activeWorkspace }} />
            </main>
          </Panel>
          {!inspectorCollapsed && (
            <Separator
              className="studio-resize-separator"
              aria-label={t('调整检查器宽度')}
            />
          )}
          {!inspectorCollapsed && (
            <Panel
              id="studio-inspector-panel"
              defaultSize="26%"
              minSize="280px"
              maxSize="480px"
            >
              <aside className="studio-inspector-rail" aria-label={t('参数检查器')}>
                <div className="studio-inspector-header">
                  <StudioSegmented<'copilot' | 'inspector'>
                    size="small"
                    block
                    aria-label={t('工作区面板')}
                    value={inspectorTab}
                    onChange={setInspectorTab}
                    options={[
                      { label: t('AI 导演'), value: 'copilot' },
                      { label: t('参数检查器'), value: 'inspector' },
                    ]}
                  />
                  <StudioButton
                    size="small"
                    variant="text"
                    ariaLabel={t('收起右栏')}
                    title={t('收起右栏')}
                    data-testid="inspector-collapse-btn"
                    icon={<Icon name="sidebar" />}
                    onClick={toggleInspector}
                  />
                </div>
                <div className="studio-inspector-body">
                  {inspectorTab === 'copilot' ? (
                    <CopilotPanel
                      key={`${user.id}:${activeWorkspace?.id}`}
                      userId={user.id}
                      studioDomain={currentDomain.id}
                      workspaceId={activeWorkspace?.id ?? 'ws_default'}
                      onNavigate={(to) => void navigate(to)}
                    />
                  ) : (
                    <CapabilityInspector studioDomain={currentDomain.id} />
                  )}
                </div>
              </aside>
            </Panel>
          )}
        </Group>
        {inspectorCollapsed && (
          <aside className="studio-inspector-collapsed-rail" aria-label={t('参数检查器')}>
            <button
              type="button"
              className="studio-inspector-expand-btn"
              data-testid="inspector-expand-btn"
              aria-label={t('展开 AI 导演与检查器')}
              title={t('展开 AI 导演与检查器')}
              onClick={toggleInspector}
            >
              <Icon name="sidebar" />
              <span>{t('AI 导演')}</span>
            </button>
          </aside>
        )}
      </div>

      {paletteOpen && (
        <CommandPalette session={session} onClose={() => setPaletteOpen(false)} />
      )}

      {tasksOpen && (
        <StudioDialog title={t('异步任务中心')} onClose={() => setTasksOpen(false)} width={820}>
          <div className="studio-dialog-body">
            <TaskCenterPanel />
          </div>
        </StudioDialog>
      )}

      {prefsOpen && (
        <StudioDialog title={t('账户偏好')} onClose={() => setPrefsOpen(false)} width={520}>
          <div className="studio-dialog-body studio-form-stack">
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
              <div>
                <strong>{user.display_name}</strong>
                <div style={{ fontSize: 12, color: 'var(--studio-muted)' }}>{user.email}</div>
              </div>
              <div style={{ display: 'flex', gap: 6 }}>
                {user.role_codes.map((code) => (
                  <StudioTag key={code}>{code}</StudioTag>
                ))}
              </div>
            </div>

            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
              <span>{t('主题模式')}</span>
              <ThemeToggle />
            </div>

            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
              <span>{t('界面语言')}</span>
              <LanguagePicker />
            </div>

            <p style={{ margin: 0, fontSize: 12, color: 'var(--studio-muted)' }}>
              {t('偏好自动保存在当前浏览器，仅应用于当前账户；不会同步到其他设备。')}
            </p>
          </div>
        </StudioDialog>
      )}

      <ConnectorPickerModal open={connectorOpen} onClose={() => setConnectorOpen(false)} />
    </div>
  )
}
