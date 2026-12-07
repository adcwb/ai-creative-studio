import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { DouyinBridgeModal } from '../components/DouyinBridgeModal'
import { StudioTheme } from '../design-system/StudioTheme'
import { useSessionStore } from '../stores/session'
import { DouyinCliPage } from './DouyinCliPage'

describe('Built-in douyin-open-cli UI & Admin Page', () => {
  beforeEach(() => {
    useSessionStore.setState({
      status: 'ready',
      session: {
        authenticated: true,
        is_super_admin: true,
        data_scope: 5,
        permissions: ['menu:admin:console', 'agent:mcp:manage'],
        csrf_token: 'csrf_test',
        workspaces: [{ id: 'ws_1', name: '主空间', kind: 'personal' }],
        registration_enabled: false,
        allowed_email_domains: [],
        user: {
          id: 'usr_admin',
          username: 'admin',
          display_name: '管理员',
          email: 'admin@studio.corp',
          status: 'active',
          auth_provider: 'local',
          role_codes: ['super_admin'],
          group_ids: [],
          created_at: '2026-12-01T00:00:00Z',
        },
      },
      error: undefined,
    })
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('renders DouyinCliPage status and triggers official install', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input)
      if (url.includes('/admin/integrations/douyin/status')) {
        return Response.json({
          installed: false,
          latest_version: '1.0.12',
          update_available: false,
          logged_in: false,
          skill_installed: false,
          auth_isolation_mode: 'per_user_auth_dir',
          write_publish_ready: false,
          capabilities: ['auth.qr_login', 'video.list', 'video.text'],
        })
      }
      if (url.includes('/admin/integrations/douyin/install') && init?.method === 'POST') {
        return Response.json({
          installed: true,
          version: '1.0.12',
          latest_version: '1.0.12',
          binary_path: '/app/data/bin/douyin-open-cli',
          skill_installed: true,
          skill_path: '/app/data/douyin-config/SKILL.md',
          auth_isolation_mode: 'per_user_auth_dir',
          write_publish_ready: false,
          capabilities: ['auth.qr_login', 'video.list', 'video.text'],
        })
      }
      return Response.json({})
    })
    globalThis.fetch = fetchMock as typeof fetch

    render(
      <StudioTheme appearance="dark">
        <MemoryRouter>
          <DouyinCliPage />
        </MemoryRouter>
      </StudioTheme>,
    )

    await waitFor(() => expect(screen.getByText('1.0.12')).toBeTruthy())
    fireEvent.click(screen.getByTestId('admin-douyin-install-btn'))
    await waitFor(() => expect(screen.getByText(/内置 douyin-open-cli 部署成功/)).toBeTruthy())
  })

  it('supports QR login flow and importing extracted video transcript into workbench', async () => {
    const onImportText = vi.fn()
    const onClose = vi.fn()
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input)
      if (url.includes('/integrations/douyin/status')) {
        return Response.json({
          installed: true,
          version: '1.0.12',
          logged_in: true,
          open_id: 'open_abc',
          skill_installed: true,
          auth_isolation_mode: 'per_user_auth_dir',
          write_publish_ready: false,
          capabilities: ['auth.qr_login', 'video.text'],
        })
      }
      if (url.includes('/integrations/douyin/auth/begin')) {
        const ct = new Headers(init?.headers).get('Content-Type')
        expect(ct).toBe('application/json')
        return Response.json({
          status: 'pending',
          qr_data_uri: 'data:image/png;base64,AAAA',
          instructions: '请扫码',
        })
      }
      if (url.includes('/integrations/douyin/videos/text')) {
        return Response.json({
          item_id: '744123456',
          high_quality_text: '三秒黄金开场：暗房光影与棱镜折射瞬间',
        })
      }
      return Response.json({ items: [] })
    })
    globalThis.fetch = fetchMock as typeof fetch

    render(
      <StudioTheme appearance="dark">
        <MemoryRouter>
          <DouyinBridgeModal open onClose={onClose} onImportText={onImportText} />
        </MemoryRouter>
      </StudioTheme>,
    )

    await waitFor(() => expect(screen.getByText('open_abc')).toBeTruthy())
    fireEvent.click(screen.getByTestId('douyin-auth-begin-btn'))
    await waitFor(() => expect(screen.getByAltText('抖音登录二维码')).toBeTruthy())

    fireEvent.click(screen.getByText('作品与收藏文案提取'))
    fireEvent.change(screen.getByPlaceholderText('输入抖音作品 item_id'), {
      target: { value: '744123456' },
    })
    fireEvent.click(screen.getByRole('button', { name: '提取文案' }))
    await waitFor(() => expect(screen.getByTestId('douyin-import-text-btn')).toBeTruthy())
    fireEvent.click(screen.getByTestId('douyin-import-text-btn'))
    expect(onImportText).toHaveBeenCalledWith('三秒黄金开场：暗房光影与棱镜折射瞬间')
  })
})
