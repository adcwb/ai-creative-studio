import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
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

  it('cancels workspace requests when the avatar page unmounts', async () => {
    let releaseRequests!: () => void
    const pending = new Promise<void>((resolve) => { releaseRequests = resolve })
    const fetchMock = vi.fn<typeof fetch>(async () => {
      await pending
      return Response.json({ items: [] })
    })
    globalThis.fetch = fetchMock

    const { unmount } = renderAvatarPage(true)
    expect(fetchMock).toHaveBeenCalledTimes(3)
    unmount()
    await act(async () => { releaseRequests() })
    for (const [, init] of fetchMock.mock.calls) {
      expect(init?.signal?.aborted).toBe(true)
    }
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
      connectionState = "connected"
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

  it('uploads portrait image for admin avatar profile and renders preview', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = typeof input === 'string' ? input : input.toString()
      const method = (init?.method ?? 'GET').toUpperCase()
      if (url.includes('/api/v1/avatars/')) return Response.json({ items: [] })
      if (url.endsWith('/api/v1/assets/uploads') && method === 'POST') {
        return Response.json(
          {
            session: {
              id: 'upl_av_1',
              workspace_id: 'ws_demo',
              owner_user_id: 'usr_admin',
              scope_level: 1,
              scope: 'self',
              asset_kind: 'image',
              asset_name: 'host.png',
              filename: 'host.png',
              content_type: 'image/png',
              total_size: 4,
              chunk_size: 4,
              total_parts: 1,
              storage_key: 'uploads/ws_demo/upl_av_1',
              status: 'uploading',
              created_at: '',
              updated_at: '',
            },
            uploaded_parts: [],
          },
          { status: 201 },
        )
      }
      if (url.endsWith('/api/v1/assets/uploads/upl_av_1/parts/1') && method === 'PUT') {
        return Response.json({ upload_id: 'upl_av_1', part_number: 1, byte_offset: 0, size_bytes: 4, storage_key: 'k', created_at: '' })
      }
      if (url.endsWith('/api/v1/assets/uploads/upl_av_1/complete') && method === 'POST') {
        return Response.json(
          {
            id: 'ast_av_1',
            workspace_id: 'ws_demo',
            owner_user_id: 'usr_admin',
            dept_id: 'd1',
            scope_level: 1,
            scope: 'self',
            kind: 'image',
            name: 'host.png',
            media_url: '/api/v1/media/assets/ws_demo/ast_av_1/v1.png',
            locked_version: 1,
            created_at: '',
            updated_at: '',
          },
          { status: 201 },
        )
      }
      return Response.json({})
    })

    globalThis.fetch = fetchMock as typeof fetch
    renderAvatarPage(true)
    await waitFor(() => expect(screen.getByTestId('avatar-portrait-upload-input')).toBeTruthy())

    const file = new File([new Uint8Array([137, 80, 78, 71])], 'host.png', { type: 'image/png' })
    fireEvent.change(screen.getByTestId('avatar-portrait-upload-input'), { target: { files: [file] } })

    await waitFor(() => {
      const img = screen.getByAltText('媒体预览') as HTMLImageElement
      expect(img.src).toContain('/api/v1/media/assets/ws_demo/ast_av_1/v1.png')
    })
  })

  it('bounds avatar synthesis jobs with pagination and opens full script detail dialog', async () => {
    const longScript = '科普长文稿：今日解析高精度光学成像与企业私有大模型在视觉生成链路中的端到端加速原理。'
    const sampleJobs = Array.from({ length: 8 }, (_, idx) => ({
      id: `av_job_${idx + 1}`,
      workspace_id: 'ws_demo',
      owner_user_id: 'usr_admin',
      avatar_profile_id: 'av_1',
      script_text: idx === 0 ? longScript : `口播文稿_${idx + 1}`,
      engine_mode: 'musetalk_1_5',
      resolution: '1080p',
      fps: 25,
      ai_watermark_applied: true,
      status: 'succeeded',
      created_at: '2026-12-03T01:00:00Z',
      updated_at: '2026-12-03T01:00:00Z',
    }))

    globalThis.fetch = vi.fn(async (input: RequestInfo | URL) => {
      const url = typeof input === 'string' ? input : input.toString()
      if (url.includes('/api/v1/avatars/jobs')) {
        return Response.json({ items: sampleJobs })
      }
      return Response.json({ items: [] })
    }) as typeof fetch

    renderAvatarPage(true)

    await waitFor(() => expect(screen.getByTestId('avatar-job-card-av_job_1')).toBeTruthy())
    expect(screen.queryByTestId('avatar-job-card-av_job_7')).toBeNull()
    expect(screen.getByTestId('avatar-jobs-pagination').textContent).toContain('页码 1 / 2')

    fireEvent.click(screen.getByTestId('avatar-job-detail-av_job_1'))
    await waitFor(() => expect(screen.getByTestId('avatar-job-detail-dialog')).toBeTruthy())
    expect(screen.getByTestId('avatar-job-detail-script').textContent).toBe(longScript)

    fireEvent.click(screen.getAllByRole('button', { name: '关闭' })[0])
    await waitFor(() => expect(screen.queryByTestId('avatar-job-detail-dialog')).toBeNull())

    fireEvent.click(screen.getByRole('button', { name: '下一页' }))
    await waitFor(() => expect(screen.getByTestId('avatar-job-card-av_job_7')).toBeTruthy())
  })
})
