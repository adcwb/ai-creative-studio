import { useEffect, useState } from 'react'
import { fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { AssetDrawer, STUDIO_ASSET_DRAG_MIME, type StudioAssetItem } from '../asset-drawer/AssetDrawer'
import { StudioTheme } from '../design-system/StudioTheme'
import type { SessionPayload } from '../services/iam'
import { useSessionStore } from '../stores/session'
import { useShellStore } from '../stores/shell'
import { DigitalHumanPage, StudioHomePage } from '../studios/StudioPages'
import { StudioShell } from './StudioShell'

const designerSession: SessionPayload = {
  authenticated: true,
  user: {
    id: 'usr_designer',
    username: 'linxia',
    display_name: '林夏',
    email: 'linxia@studio.corp',
    status: 'active',
    auth_provider: 'local',
    role_codes: ['designer'],
    group_ids: [],
    created_at: '2026-11-28T00:00:00Z',
  },
  permissions: [
    'menu:studio:home',
    'menu:studio:image',
    'menu:studio:canvas',
    'menu:studio:drama',
    'menu:studio:editor',
    'menu:studio:audio',
  ],
  data_scope: 2,
  is_super_admin: false,
  csrf_token: 'csrf_designer',
  workspaces: [{ id: 'ws_personal', name: '林夏的个人空间', kind: 'personal' }],
  registration_enabled: true,
  allowed_email_domains: ['studio.corp'],
}

const superAdminSession: SessionPayload = {
  ...designerSession,
  user: {
    ...designerSession.user!,
    id: 'usr_admin',
    display_name: '系统管理员',
    email: 'admin@studio.corp',
    role_codes: ['super_admin'],
  },
  permissions: [
    ...designerSession.permissions,
    'menu:studio:avatar',
    'menu:admin:console',
    'avatar:studio:full_control',
  ],
  data_scope: 5,
  is_super_admin: true,
}

function setMockViewportWidth(width: number) {
  Object.defineProperty(window, 'innerWidth', {
    configurable: true,
    writable: true,
    value: width,
  })
  window.matchMedia = vi.fn().mockImplementation((query: string) => ({
    matches: width <= 1024 && query.includes('1024'),
    media: query,
    onchange: null,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
    addListener: vi.fn(),
    removeListener: vi.fn(),
    dispatchEvent: vi.fn(),
  }))
}

function renderShell(session: SessionPayload, initialPath = '/studio') {
  useSessionStore.setState({ status: 'ready', session, error: undefined })
  useShellStore.setState({
    paletteOpen: false,
    assetDrawerOpen: false,
    inspectorCollapsed: false,
    inspectorTouchedByUser: false,
    inspectorTab: 'copilot',
    workspaceId: null,
  })
  return render(
    <StudioTheme appearance="dark">
      <MemoryRouter initialEntries={[initialPath]}>
        <Routes>
          <Route path="/studio" element={<StudioShell />}>
            <Route index element={<StudioHomePage />} />
            <Route path="avatar" element={<DigitalHumanPage />} />
          </Route>
        </Routes>
      </MemoryRouter>
    </StudioTheme>,
  )
}

describe('StudioShell 56px icon rail, role isolation, ⌘K palette & AssetDrawer', () => {
  beforeEach(() => {
    localStorage.clear()
    setMockViewportWidth(1440)
  })

  it('hides ADM digital human icon and /admin entry from regular designers', () => {
    renderShell(designerSession)
    expect(screen.getByTestId('rail-domain-home')).toBeTruthy()
    expect(screen.getByTestId('rail-domain-image')).toBeTruthy()
    expect(screen.getByTestId('rail-domain-canvas')).toBeTruthy()
    expect(screen.getByTestId('rail-domain-drama')).toBeTruthy()
    expect(screen.getByTestId('rail-domain-editor')).toBeTruthy()
    expect(screen.getByTestId('rail-domain-audio')).toBeTruthy()
    expect(screen.queryByTestId('rail-domain-avatar')).toBeNull()
    expect(screen.queryByTestId('avatar-adm-badge')).toBeNull()
    expect(screen.queryByTestId('admin-console-entry')).toBeNull()
    expect(screen.queryByTestId('rail-admin-btn')).toBeNull()
    expect(screen.getByTestId('rail-task-center-btn')).toBeTruthy()
    expect(screen.getByTestId('rail-preferences-btn')).toBeTruthy()
  })

  it('hides studio domains from rail when session lacks corresponding menu permission', () => {
    renderShell({
      ...designerSession,
      permissions: ['menu:studio:home', 'menu:studio:drama'],
    })
    expect(screen.getByTestId('rail-domain-home')).toBeTruthy()
    expect(screen.getByTestId('rail-domain-drama')).toBeTruthy()
    expect(screen.queryByTestId('rail-domain-image')).toBeNull()
    expect(screen.queryByTestId('rail-domain-canvas')).toBeNull()
  })

  it('shows ADM digital human icon and /admin entries for super_admin', () => {
    renderShell(superAdminSession)
    expect(screen.getByTestId('rail-domain-avatar')).toBeTruthy()
    expect(screen.getByTestId('avatar-adm-badge').textContent).toBe('ADM')
    expect(screen.getByTestId('admin-console-entry')).toBeTruthy()
    expect(screen.getByTestId('rail-admin-btn')).toBeTruthy()
  })

  it('blocks non-admin direct navigation to /studio/avatar with 403 empty state', () => {
    renderShell(designerSession, '/studio/avatar')
    expect(screen.getByText('当前账户无权访问数字人演播厅')).toBeTruthy()
  })

  it('allows super_admin to view DigitalHumanPage placeholder', () => {
    renderShell(superAdminSession, '/studio/avatar')
    expect(screen.getByText('自研数字人演播厅')).toBeTruthy()
  })

  it('toggles non-modal AssetDrawer and opens ⌘K CommandPalette', () => {
    renderShell(designerSession)
    expect(screen.queryByTestId('asset-drawer')).toBeNull()

    fireEvent.click(screen.getByTestId('rail-asset-drawer-btn'))
    expect(screen.getByTestId('asset-drawer')).toBeTruthy()

    fireEvent.keyDown(window, { key: 'k', ctrlKey: true })
    expect(screen.getByRole('dialog')).toBeTruthy()
    expect(screen.getByRole('listbox')).toBeTruthy()
  })

  it('opens bottom-rail Task Center and Preferences dialogs', () => {
    renderShell(designerSession)

    fireEvent.click(screen.getByTestId('rail-task-center-btn'))
    expect(screen.getByRole('dialog')).toBeTruthy()
    expect(screen.getByText(/GPU 算力任务队列/)).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: '关闭' }))

    fireEvent.click(screen.getByTestId('rail-preferences-btn'))
    expect(screen.getByRole('dialog')).toBeTruthy()
    expect(screen.getByText('linxia@studio.corp')).toBeTruthy()
  })

  it('supports 5-scope filtering including 企业公开 and draggable asset MIME transfer', () => {
    useShellStore.setState({ assetDrawerOpen: true })
    const items: StudioAssetItem[] = [
      { id: 'ast_dept', name: '视觉一部角色卡', kind: 'character', scope: 'dept', media_url: 's3://studio/char/lin.png', locked_version: 2 },
      { id: 'ast_company', name: '集团标准 Logo', kind: 'brand', scope: 'company', media_url: 's3://studio/brand/logo.png', locked_version: 1 },
    ]
    render(
      <StudioTheme appearance="dark">
        <AssetDrawer items={items} />
      </StudioTheme>,
    )

    expect(screen.getByTestId('asset-card-ast_dept')).toBeTruthy()
    expect(screen.getByTestId('asset-card-ast_company')).toBeTruthy()

    const setData = vi.fn()
    fireEvent.dragStart(screen.getByTestId('asset-card-ast_company'), {
      dataTransfer: { setData, effectAllowed: '' },
    })
    expect(setData).toHaveBeenCalledWith(
      STUDIO_ASSET_DRAG_MIME,
      expect.stringContaining('ast_company'),
    )

    fireEvent.click(screen.getByText('企业公开'))
    expect(screen.queryByTestId('asset-card-ast_dept')).toBeNull()
    expect(screen.getByTestId('asset-card-ast_company')).toBeTruthy()
  })

  it('collapses and expands the right AI Director panel via dedicated header and edge controls', () => {
    renderShell(designerSession)
    expect(screen.getByTestId('ai-copilot-panel')).toBeTruthy()
    expect(screen.queryByTestId('inspector-expand-btn')).toBeNull()

    fireEvent.click(screen.getByTestId('inspector-collapse-btn'))
    expect(screen.queryByTestId('ai-copilot-panel')).toBeNull()
    expect(screen.getByTestId('inspector-expand-btn')).toBeTruthy()

    fireEvent.click(screen.getByTestId('inspector-expand-btn'))
    expect(screen.getByTestId('ai-copilot-panel')).toBeTruthy()
    expect(screen.queryByTestId('inspector-expand-btn')).toBeNull()
  })

  it('preserves left stage form state and mounted task state when collapsing or expanding AI Director', () => {
    let mountCount = 0
    function StatefulWorkbench() {
      const [draft, setDraft] = useState('')
      useEffect(() => {
        mountCount += 1
      }, [])
      return (
        <div>
          <input
            aria-label="左侧创作草稿"
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
          />
          <span data-testid="mount-count">{mountCount}</span>
        </div>
      )
    }

    useSessionStore.setState({ status: 'ready', session: designerSession, error: undefined })
    useShellStore.setState({
      paletteOpen: false,
      assetDrawerOpen: false,
      inspectorCollapsed: false,
      inspectorTouchedByUser: false,
      inspectorTab: 'copilot',
      workspaceId: null,
    })

    render(
      <StudioTheme appearance="dark">
        <MemoryRouter initialEntries={['/studio/image']}>
          <Routes>
            <Route path="/studio" element={<StudioShell />}>
              <Route path="image" element={<StatefulWorkbench />} />
            </Route>
          </Routes>
        </MemoryRouter>
      </StudioTheme>,
    )

    const input = screen.getByLabelText('左侧创作草稿') as HTMLInputElement
    fireEvent.change(input, { target: { value: '旗舰钛金属耳机海报提示词' } })
    expect(input.value).toBe('旗舰钛金属耳机海报提示词')
    expect(mountCount).toBe(1)

    fireEvent.click(screen.getByTestId('inspector-collapse-btn'))
    expect((screen.getByLabelText('左侧创作草稿') as HTMLInputElement).value).toBe(
      '旗舰钛金属耳机海报提示词',
    )
    expect(mountCount).toBe(1)

    fireEvent.click(screen.getByTestId('inspector-expand-btn'))
    expect((screen.getByLabelText('左侧创作草稿') as HTMLInputElement).value).toBe(
      '旗舰钛金属耳机海报提示词',
    )
    expect(mountCount).toBe(1)
  })

  it('defaults AI Director panel collapsed on <=1024px viewports while preserving manual expand', () => {
    setMockViewportWidth(768)
    renderShell(designerSession)

    expect(screen.queryByTestId('ai-copilot-panel')).toBeNull()
    expect(screen.queryByTestId('inspector-collapse-btn')).toBeNull()
    expect(screen.getByTestId('inspector-expand-btn')).toBeTruthy()

    fireEvent.click(screen.getByTestId('inspector-expand-btn'))
    expect(screen.getByTestId('ai-copilot-panel')).toBeTruthy()
    expect(screen.getByTestId('inspector-collapse-btn')).toBeTruthy()
    expect(useShellStore.getState().inspectorTouchedByUser).toBe(true)
  })

  it('keeps CopilotPanel mounted and preserves chat draft when navigating across studio routes', () => {
    useSessionStore.setState({ status: 'ready', session: designerSession, error: undefined })
    useShellStore.setState({
      workspaceId: 'ws_personal',
      inspectorCollapsed: false,
      inspectorTouchedByUser: true,
      inspectorTab: 'copilot',
      autopilotStatus: 'AI 导演已跳转「图像创作」并开始生图',
    })

    render(
      <StudioTheme>
        <MemoryRouter initialEntries={['/studio']}>
          <Routes>
            <Route path="/studio" element={<StudioShell />}>
              <Route index element={<StudioHomePage />} />
              <Route path="image" element={<div>图像创作舞台</div>} />
            </Route>
          </Routes>
        </MemoryRouter>
      </StudioTheme>,
    )

    expect(screen.getByTestId('studio-autopilot-banner').textContent).toContain(
      'AI 导演已跳转「图像创作」并开始生图',
    )
    const composer = screen.getByRole('textbox', { name: '导演指令' }) as HTMLTextAreaElement
    fireEvent.change(composer, { target: { value: '帮我制作一张赛博茶馆海报' } })
    expect(composer.value).toBe('帮我制作一张赛博茶馆海报')

    // Navigate via left navigation rail from /studio to /studio/image
    fireEvent.click(screen.getByRole('link', { name: '图像创作' }))
    expect(screen.getByText('图像创作舞台')).toBeTruthy()
    // Copilot composer input stays intact across route change
    expect((screen.getByRole('textbox', { name: '导演指令' }) as HTMLTextAreaElement).value).toBe(
      '帮我制作一张赛博茶馆海报',
    )
  })
})
