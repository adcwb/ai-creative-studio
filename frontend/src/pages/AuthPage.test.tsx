import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import { StudioTheme } from '../design-system/StudioTheme'
import { useSessionStore } from '../stores/session'
import { AuthPage } from './AuthPage'
import { HomePage } from './HomePage'

describe('AuthPage self-registration and login', () => {
  it('renders self-registration with corporate domain hint and zero bulk-import UI', async () => {
    useSessionStore.setState({
      status: 'ready',
      session: {
        authenticated: false,
        permissions: [],
        data_scope: 0,
        is_super_admin: false,
        csrf_token: 'csrf_anon',
        workspaces: [],
        registration_enabled: true,
        allowed_email_domains: ['studio.corp'],
      },
      error: undefined,
    })

    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(
        JSON.stringify({
          authenticated: true,
          user: {
            id: 'usr_1',
            username: 'alice',
            display_name: 'Alice',
            email: 'alice@studio.corp',
            status: 'pending_assignment',
            auth_provider: 'local',
            role_codes: ['designer'],
            group_ids: [],
            created_at: '2026-11-28T00:00:00Z',
          },
          permissions: ['menu:studio:home'],
          data_scope: 1,
          is_super_admin: false,
          csrf_token: 'csrf_1',
          workspaces: [],
          registration_enabled: true,
          allowed_email_domains: ['studio.corp'],
        }),
        { status: 201, headers: { 'Content-Type': 'application/json' } },
      ),
    )

    const { container } = render(
      <StudioTheme appearance="dark">
        <AuthPage />
      </StudioTheme>,
    )

    expect(screen.queryByRole('button', { name: /导入/ })).toBeNull()
    expect(container.querySelector('input[type="file"]')).toBeNull()
    fireEvent.click(screen.getByText('自主注册'))
    expect(screen.getByText(/studio\.corp/)).toBeTruthy()

    fireEvent.change(screen.getByLabelText(/企业邮箱/), {
      target: { value: 'alice@studio.corp' },
    })
    fireEvent.change(screen.getByLabelText(/姓名 \/ 昵称/), {
      target: { value: 'Alice' },
    })
    fireEvent.change(screen.getByLabelText(/密码/), {
      target: { value: 'correct-horse-battery-staple' },
    })

    fireEvent.click(screen.getByRole('button', { name: '注册并登录' }))

    await waitFor(() => {
      expect(fetchSpy).toHaveBeenCalledWith(
        expect.stringContaining('/api/v1/auth/register'),
        expect.objectContaining({ method: 'POST' }),
      )
    })
  })

  it('renders official HomePage with brand mark, icon theme toggle, and login/register links', () => {
    useSessionStore.setState({
      status: 'ready',
      session: {
        authenticated: false,
        permissions: [],
        data_scope: 0,
        is_super_admin: false,
        csrf_token: 'csrf_anon',
        workspaces: [],
        registration_enabled: true,
        allowed_email_domains: [],
      },
      error: undefined,
    })

    const { container } = render(
      <StudioTheme appearance="dark">
        <MemoryRouter>
          <HomePage />
        </MemoryRouter>
      </StudioTheme>,
    )

    const markImg = container.querySelector('img[src="/brand/mark.svg"]')
    expect(markImg).toBeTruthy()
    expect(screen.getByRole('button', { name: '黑曜石暗房' })).toBeTruthy()
    expect(screen.getByRole('button', { name: 'D65 日光' })).toBeTruthy()
    const links = Array.from(container.querySelectorAll('a')).map((a) => a.getAttribute('href'))
    expect(links).toContain('/login')
    expect(links).toContain('/register')

    fireEvent.click(screen.getByRole('tab', { name: '漫剧工坊' }))
    expect(screen.getByTestId('landing-stage-drama')).toBeTruthy()
    fireEvent.click(screen.getByRole('tab', { name: '图像创作' }))
    expect(screen.getByTestId('landing-stage-image')).toBeTruthy()
    fireEvent.click(screen.getByRole('tab', { name: '声音实验室' }))
    expect(screen.getByTestId('landing-stage-audio')).toBeTruthy()
    fireEvent.click(screen.getByRole('tab', { name: '数字人演播厅' }))
    expect(screen.getByTestId('landing-stage-avatar')).toBeTruthy()
  })

  it('displays distinct session-expired banner and credential failure guidance without permission wording', async () => {
    useSessionStore.setState({
      status: 'ready',
      expiredReason: '当前账号登录会话已过期，请重新登录以继续工作。',
      session: {
        authenticated: false,
        permissions: [],
        data_scope: 0,
        is_super_admin: false,
        csrf_token: 'csrf_anon',
        workspaces: [],
        registration_enabled: true,
        allowed_email_domains: [],
      },
      error: undefined,
    })

    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(
        JSON.stringify({
          error: {
            code: 'authentication_failed',
            message: '邮箱或密码错误',
            category: 'authentication',
            request_id: 'req_auth_123',
            correlation_id: 'corr_auth_456',
          },
        }),
        { status: 401, headers: { 'Content-Type': 'application/json' } },
      ),
    )

    render(
      <StudioTheme appearance="dark">
        <AuthPage />
      </StudioTheme>,
    )

    expect(screen.getByTestId('auth-session-expired-banner')).toBeTruthy()
    expect(screen.getByText('登录会话已失效')).toBeTruthy()

    fireEvent.change(screen.getByLabelText(/企业邮箱/), { target: { value: 'u@studio.corp' } })
    fireEvent.change(screen.getByLabelText(/密码/), { target: { value: 'wrong-password-12345' } })
    fireEvent.click(screen.getByRole('button', { name: '登录' }))

    await waitFor(() => expect(screen.getByText('账号或密码错误')).toBeTruthy())
    expect(screen.queryByText('没有权限')).toBeNull()
    expect(screen.getByText('authentication_failed')).toBeTruthy()
    expect(screen.getByText(/req_auth_123/)).toBeTruthy()
  })
})
