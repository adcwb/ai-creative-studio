import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ConnectorPickerModal } from '../components/ConnectorPickerModal'
import { StudioTheme } from '../design-system/StudioTheme'
import { useSessionStore } from '../stores/session'
import { ConnectorsStudioPage } from '../studios/connectors/ConnectorsStudioPage'
import { ConnectorsAdminPage } from './ConnectorsAdminPage'

const MOCK_CONNECTORS = [
  {
    code: 'douyin',
    name: '抖音开放平台',
    vendor: 'ByteDance Douyin',
    category: 'short_video',
    description: '官方 SHA-256 douyin-open-cli 连接器',
    auth_mode: 'qr_oauth',
    install_method: 'official_sha256_binary',
    capabilities: ['auth.qr_login', 'video.list', 'video.text', 'editor.jianying_publish_prep'],
    resource_kinds: ['videos', 'favorites'],
    skill_slug: 'douyin-assistant',
    env_override_key: 'DOUYIN_CLI_BIN',
    enabled: true,
    installed: true,
    version: '1.0.12',
    latest_version: '1.0.12',
    update_available: false,
    logged_in: true,
    account_label: 'open_douyin_1',
    skill_installed: true,
    auth_isolation_mode: 'per_user_auth_dir',
    write_publish_ready: false,
  },
  {
    code: 'feishu',
    name: '飞书 · Lark CLI',
    vendor: 'Lark / Feishu (@larksuite/cli)',
    category: 'workspace_docs',
    description: '飞书官方 @larksuite/cli 云文档与知识库连接器',
    auth_mode: 'oauth_device_url',
    install_method: 'npm_package',
    capabilities: ['auth.oauth_link', 'docs.search', 'docs.read', 'drive.list'],
    resource_kinds: ['docs', 'drive'],
    skill_slug: 'feishu-assistant',
    env_override_key: 'FEISHU_CLI_BIN',
    enabled: true,
    installed: true,
    version: '0.9.4',
    latest_version: '0.9.5',
    update_available: true,
    logged_in: false,
    skill_installed: true,
    auth_isolation_mode: 'per_user_home_dir',
    write_publish_ready: false,
    prereq_hint: '需服务器具备 Node.js >= 20 与 npm 环境',
  },
  {
    code: 'xiaohongshu',
    name: '小红书 · xhs CLI',
    vendor: 'xiaohongshu-cli (Python / uv)',
    category: 'social_notes',
    description: 'xiaohongshu-cli 爆款笔记搜索与正文提取连接器',
    auth_mode: 'qr_or_cookie',
    install_method: 'python_uv_pip',
    capabilities: ['auth.qr_or_cookie', 'notes.search', 'notes.read', 'topics.list'],
    resource_kinds: ['notes', 'topics'],
    skill_slug: 'xiaohongshu-assistant',
    env_override_key: 'XHS_CLI_BIN',
    enabled: true,
    installed: false,
    latest_version: '1.3.0',
    update_available: false,
    logged_in: false,
    skill_installed: true,
    auth_isolation_mode: 'per_user_home_dir',
    write_publish_ready: false,
    prereq_hint: '需服务器安装 uv 或 Python 3.10+',
  },
]

describe('Unified Connector Hub (Admin & Studio)', () => {
  beforeEach(() => {
    useSessionStore.setState({
      status: 'ready',
      session: {
        authenticated: true,
        is_super_admin: true,
        data_scope: 5,
        permissions: ['menu:admin:console', 'agent:mcp:manage', 'menu:studio:home'],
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

  it('renders ConnectorsAdminPage with Douyin, Feishu, and Xiaohongshu and triggers install/update', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input)
      if (url.endsWith('/api/v1/admin/connectors') && (!init?.method || init.method === 'GET')) {
        return Response.json({ items: MOCK_CONNECTORS })
      }
      if (url.endsWith('/api/v1/admin/connectors/xiaohongshu/install') && init?.method === 'POST') {
        expect(new Headers(init.headers).get('Content-Type')).toBe('application/json')
        return Response.json({
          ...MOCK_CONNECTORS[2],
          installed: true,
          version: '1.3.0',
        })
      }
      if (url.endsWith('/api/v1/admin/connectors/feishu') && init?.method === 'PATCH') {
        expect(new Headers(init.headers).get('Content-Type')).toBe('application/json')
        return Response.json({
          ...MOCK_CONNECTORS[1],
          enabled: false,
        })
      }
      return Response.json({})
    })
    globalThis.fetch = fetchMock as typeof fetch

    render(
      <StudioTheme appearance="dark">
        <MemoryRouter>
          <ConnectorsAdminPage />
        </MemoryRouter>
      </StudioTheme>,
    )

    await waitFor(() => expect(screen.getByTestId('admin-connector-card-douyin')).toBeTruthy())
    expect(screen.getByTestId('admin-connector-card-feishu')).toBeTruthy()
    expect(screen.getByTestId('admin-connector-card-xiaohongshu')).toBeTruthy()

    const feishuCard = within(screen.getByTestId('admin-connector-card-feishu'))
    expect(feishuCard.getByText('个人用户扫码登录 · 平台级飞书应用配置')).toBeTruthy()

    fireEvent.click(screen.getByTestId('admin-connector-install-xiaohongshu'))
    await waitFor(() => expect(screen.getByText(/小红书 · xhs CLI · CLI 部署就绪/)).toBeTruthy())

    fireEvent.click(screen.getByTestId('admin-connector-toggle-feishu'))
    await waitFor(() => expect(screen.getByText(/飞书 · Lark CLI 已停用/)).toBeTruthy())
  })

  it('renders ConnectorsStudioPage cards and supports multi-platform search/read/import in ConnectorPickerModal', async () => {
    const onImportText = vi.fn()
    const onClose = vi.fn()

    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input)
      if (url.endsWith('/api/v1/connectors') && (!init?.method || init.method === 'GET')) {
        return Response.json({
          items: MOCK_CONNECTORS.map((c) => (c.code === 'xiaohongshu' ? { ...c, installed: true, logged_in: true } : c)),
        })
      }
      if (url.includes('/api/v1/connectors/feishu/auth/begin')) {
        expect(new Headers(init?.headers).get('Content-Type')).toBe('application/json')
        return Response.json({
          status: 'pending',
          auth_url: 'https://open.feishu.cn/device?code=abc',
          instructions: '请点击链接授权',
        })
      }
      if (url.includes('/api/v1/connectors/xiaohongshu/resources?')) {
        return Response.json({
          items: [
            {
              id: 'note_001',
              kind: 'notes',
              title: '暗房光影构图笔记',
              author: '摄影师阿林',
              summary: '低饱和祖母绿冷暖对比技巧',
            },
          ],
          has_more: false,
        })
      }
      if (url.endsWith('/api/v1/connectors/xiaohongshu/resources/read')) {
        expect(new Headers(init?.headers).get('Content-Type')).toBe('application/json')
        return Response.json({
          id: 'note_001',
          kind: 'notes',
          title: '暗房光影构图笔记',
          text: '使用 35mm 镜头配合单一顶部冷光打亮玻璃棱镜，暗部保持深黑纯度。',
          image_urls: ['https://example.com/1.jpg'],
        })
      }
      return Response.json({ items: [] })
    })
    globalThis.fetch = fetchMock as typeof fetch

    render(
      <StudioTheme appearance="dark">
        <MemoryRouter>
          <ConnectorsStudioPage />
        </MemoryRouter>
      </StudioTheme>,
    )

    await waitFor(() => expect(screen.getByTestId('studio-connector-card-douyin')).toBeTruthy())
    expect(screen.getByTestId('studio-connector-card-feishu')).toBeTruthy()
    expect(screen.getByTestId('studio-connector-card-xiaohongshu')).toBeTruthy()

    render(
      <StudioTheme appearance="dark">
        <MemoryRouter>
          <ConnectorPickerModal
            open
            initialConnector="feishu"
            initialTab="auth"
            onClose={onClose}
            onImportText={onImportText}
          />
        </MemoryRouter>
      </StudioTheme>,
    )

    await waitFor(() => expect(screen.getByTestId('connector-auth-begin-btn')).toBeTruthy())
    const appIdInput = document.querySelector('input[name="connector_feishu_app_id"]') as HTMLInputElement | null
    const appSecretInput = document.querySelector('input[name="connector_feishu_app_secret"]') as HTMLInputElement | null
    expect(appIdInput?.getAttribute('autocomplete')).toBe('off')
    expect(appSecretInput?.getAttribute('autocomplete')).toBe('new-password')

    fireEvent.click(screen.getByTestId('connector-auth-begin-btn'))
    await waitFor(() => expect(screen.getByText('https://open.feishu.cn/device?code=abc')).toBeTruthy())
    expect(screen.getByTestId('connector-auth-url-qr-box')).toBeTruthy()
    expect(screen.getByText('飞书扫码授权已就绪')).toBeTruthy()

    const modal = within(screen.getByTestId('connector-picker-modal'))
    fireEvent.click(modal.getByText('小红书 · xhs CLI'))
    expect(screen.queryByText('飞书 OAuth 授权链接已生成')).toBeNull()
    fireEvent.click(modal.getByText('素材检索与提取'))
    fireEvent.click(modal.getByTestId('connector-search-btn'))
    await waitFor(() => expect(modal.getByText('暗房光影构图笔记')).toBeTruthy())
    fireEvent.click(modal.getByRole('button', { name: '读取正文' }))
    await waitFor(() => expect(modal.getByTestId('connector-import-text-btn')).toBeTruthy())
    fireEvent.click(modal.getByTestId('connector-import-text-btn'))

    expect(onImportText).toHaveBeenCalledWith(
      '使用 35mm 镜头配合单一顶部冷光打亮玻璃棱镜，暗部保持深黑纯度。',
      expect.objectContaining({
        connector: 'xiaohongshu',
        title: '暗房光影构图笔记',
      }),
    )
  })
})
