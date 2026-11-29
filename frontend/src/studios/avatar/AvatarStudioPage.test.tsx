import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter, Outlet, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { StudioTheme } from '../../design-system/StudioTheme'
import type { SessionPayload } from '../../services/iam'
import { useSessionStore } from '../../stores/session'
import { AvatarStudioPage } from './AvatarStudioPage'
import { ObsCleanStagePage } from './ObsCleanStagePage'

const adminSession: SessionPayload = {
  authenticated: true,
  user: {
    id: 'usr_admin',
    username: 'admin',
    display_name: '系统管理员',
    email: 'admin@studio.corp',
    status: 'active',
    auth_provider: 'local',
    role_codes: ['super_admin'],
    group_ids: [],
    created_at: '2026-11-28T00:00:00Z',
  },
  permissions: ['menu:studio:avatar', 'avatar:studio:full_control'],
  data_scope: 5,
  is_super_admin: true,
  csrf_token: 'csrf_admin',
  workspaces: [{ id: 'ws_demo', name: 'Demo', kind: 'personal' }],
  registration_enabled: true,
  allowed_email_domains: ['studio.corp'],
}

function renderAvatarPage(isAdmin: boolean) {
  useSessionStore.setState({
    status: 'ready',
    session: isAdmin
      ? adminSession
      : { ...adminSession, is_super_admin: false, permissions: ['menu:studio:home'] },
  })
  return render(
    <StudioTheme>
      <MemoryRouter initialEntries={['/studio/avatar']}>
        <Routes>
          <Route element={<Outlet context={{ activeWorkspace: { id: 'ws_demo', name: 'Demo' } }} />}>
            <Route path="/studio/avatar" element={<AvatarStudioPage />} />
          </Route>
        </Routes>
      </MemoryRouter>
    </StudioTheme>,
  )
}

describe('AvatarStudioPage', () => {
  const originalFetch = globalThis.fetch
  const originalPeer = (globalThis as { RTCPeerConnection?: unknown }).RTCPeerConnection

  beforeEach(() => {
    vi.restoreAllMocks()
  })

  afterEach(() => {
    globalThis.fetch = originalFetch
    ;(globalThis as { RTCPeerConnection?: unknown }).RTCPeerConnection = originalPeer
  })

  it('blocks non-admin access with 403 empty state without issuing avatar requests', () => {
    const fetchMock = vi.fn()
    globalThis.fetch = fetchMock as typeof fetch
    renderAvatarPage(false)
    expect(screen.getByText('当前账户无权访问数字人演播厅')).toBeTruthy()
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('allows super_admin to create profile, negotiate WebRTC, and switch live human takeover', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input)
      const method = (init?.method ?? 'GET').toUpperCase()

      if (url.endsWith('/api/v1/avatars/profiles?workspace_id=ws_demo') && method === 'GET') {
        return Response.json({
          items: [
            {
              id: 'av_1',
              workspace_id: 'ws_demo',
              owner_user_id: 'usr_admin',
              name: '企业科普官',
              portrait_image_url: 's3://studio/host.png',
              voice_id: 'voice_corp_narrator',
              preferred_engine: 'musetalk_1_5',
              ai_watermark_required: true,
              status: 'ready',
              created_at: '',
              updated_at: '',
            },
          ],
        })
      }
      if (url.endsWith('/api/v1/avatars/jobs?workspace_id=ws_demo') && method === 'GET') {
        return Response.json({ items: [] })
      }
      if (url.endsWith('/api/v1/avatars/live?workspace_id=ws_demo') && method === 'GET') {
        return Response.json({
          items: [
            {
              id: 'live_1',
              workspace_id: 'ws_demo',
              owner_user_id: 'usr_admin',
              avatar_profile_id: 'av_1',
              title: '技术开放日直播',
              output_mode: 'obs_clean',
              state: 'script_cruise',
              script_queue: ['欢迎光临'],
              danmaku_queue: [],
              human_takeover_active: false,
              ai_watermark_applied: true,
              created_at: '',
              updated_at: '',
            },
          ],
        })
      }
      if (url.endsWith('/api/v1/avatars/webrtc/signal') && method === 'POST') {
        return Response.json({
          session_id: 'rtc_501',
          engine: 'flashhead_rtc',
          vad: 'silero_vad',
          sdp_answer: 'v=0\r\ns=rtc_501\r\n',
          barge_in_enabled: true,
          ai_watermark_applied: true,
        })
      }
      if (url.endsWith('/api/v1/avatars/live/live_1/state') && method === 'POST') {
        return Response.json({
          id: 'live_1',
          workspace_id: 'ws_demo',
          owner_user_id: 'usr_admin',
          avatar_profile_id: 'av_1',
          title: '技术开放日直播',
          output_mode: 'obs_clean',
          state: 'human_takeover',
          script_queue: ['欢迎光临'],
          danmaku_queue: [],
          human_takeover_active: true,
          ai_watermark_applied: true,
          created_at: '',
          updated_at: '',
        })
      }
      return Response.json({})
    })

    const createOfferMock = vi.fn(async () => ({ type: 'offer', sdp: 'v=0\r\no=real-peer 0 0 IN IP4 127.0.0.1\r\n' }))
    const setLocalMock = vi.fn(async () => {})
    const setRemoteMock = vi.fn(async () => {})
    const closeMock = vi.fn()
    ;(globalThis as { RTCPeerConnection?: unknown }).RTCPeerConnection = class MockPeerConnection {
      createDataChannel = vi.fn()
      createOffer = createOfferMock
      setLocalDescription = setLocalMock
      setRemoteDescription = setRemoteMock
      close = closeMock
    }
    const openSpy = vi.spyOn(window, 'open').mockImplementation(() => null)

    globalThis.fetch = fetchMock as typeof fetch
    renderAvatarPage(true)

    await waitFor(() => expect(screen.getByText('自研数字人演播厅')).toBeTruthy())

    // WebRTC tab -> full peer connection lifecycle
    fireEvent.click(screen.getByText('WebRTC 全双工实时对话'))
    fireEvent.click(screen.getByRole('button', { name: '发起 WebRTC 信令协商' }))
    await waitFor(() => expect(screen.getByText('已协商通道: rtc_501')).toBeTruthy())
    expect(createOfferMock).toHaveBeenCalledTimes(1)
    expect(setLocalMock).toHaveBeenCalledTimes(1)
    expect(setRemoteMock).toHaveBeenCalledWith({ type: 'answer', sdp: 'v=0\r\ns=rtc_501\r\n' })
    expect(screen.getByText('Peer 状态: connected')).toBeTruthy()

    // Live director tab -> human takeover & OBS clean window
    fireEvent.click(screen.getByText('防风控直播导播台'))
    await waitFor(() => expect(screen.getByText('技术开放日直播')).toBeTruthy())
    fireEvent.click(screen.getByRole('button', { name: '真人麦克风一键接管' }))
    await waitFor(() => expect(screen.getByText('真人麦克风接管中')).toBeTruthy())
    fireEvent.click(screen.getByRole('button', { name: '打开 OBS 纯净源窗口' }))
    expect(openSpy).toHaveBeenCalledWith(
      '/obs/live/live_1',
      '_blank',
      'noopener,noreferrer,width=1280,height=720',
    )
  })

  it('renders standalone chromeless ObsCleanStagePage with mandatory AI watermark', () => {
    render(
      <StudioTheme>
        <MemoryRouter initialEntries={['/obs/live/live_1']}>
          <Routes>
            <Route path="/obs/live/:sessionId" element={<ObsCleanStagePage />} />
          </Routes>
        </MemoryRouter>
      </StudioTheme>,
    )
    expect(screen.getByTestId('obs-clean-stage')).toBeTruthy()
    expect(screen.getByTestId('obs-clean-canvas')).toBeTruthy()
    expect(screen.getByText('AI GENERATED · COMPLIANCE WATERMARK')).toBeTruthy()
    expect(screen.getByText(/OBS 浏览器纯净源 \(防风控推荐\) · live_1/)).toBeTruthy()
  })
})
