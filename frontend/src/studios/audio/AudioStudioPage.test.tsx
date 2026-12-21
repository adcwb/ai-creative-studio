import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter, Outlet, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { StudioTheme } from '../../design-system/StudioTheme'
import { AudioStudioPage } from './AudioStudioPage'

function renderAudioPage() {
  return render(
    <StudioTheme>
      <MemoryRouter initialEntries={['/studio/audio']}>
        <Routes>
          <Route element={<Outlet context={{ activeWorkspace: { id: 'ws_demo', name: 'Demo' } }} />}>
            <Route path="/studio/audio" element={<AudioStudioPage />} />
          </Route>
        </Routes>
      </MemoryRouter>
    </StudioTheme>,
  )
}

describe('AudioStudioPage', () => {
  const originalFetch = globalThis.fetch

  beforeEach(() => {
    vi.restoreAllMocks()
  })

  afterEach(() => {
    globalThis.fetch = originalFetch
  })

  it('supports zero-shot voice cloning, dubbing synthesis, and ASR subtitle export', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input)
      const method = (init?.method ?? 'GET').toUpperCase()

      if (url.endsWith('/api/v1/audio/voices?workspace_id=ws_demo') && method === 'GET') {
        return Response.json({
          items: [
            {
              id: 'voice_corp_narrator',
              workspace_id: 'ws_demo',
              owner_user_id: 'system',
              dept_id: 'dept_default',
              scope: 'company',
              name: '企业知性旁白',
              language: 'zh-CN',
              engine: 'cosyvoice_2',
              reference_duration_sec: 8,
              tags: ['旁白'],
              is_builtin: true,
              created_at: '',
              updated_at: '',
            },
          ],
        })
      }
      if (url.endsWith('/api/v1/audio/voices') && method === 'POST') {
        return Response.json(
          {
            id: 'voice_custom_1',
            workspace_id: 'ws_demo',
            owner_user_id: 'u1',
            dept_id: 'd1',
            scope: 'self',
            name: '技术布道师',
            language: 'zh-CN',
            engine: 'cosyvoice_2',
            reference_audio_url: 's3://studio/voices/evangelist-8s.wav',
            reference_duration_sec: 8,
            tags: [],
            is_builtin: false,
            created_at: '',
            updated_at: '',
          },
          { status: 201 },
        )
      }
      if (url.endsWith('/api/v1/audio/dubbing?workspace_id=ws_demo') && method === 'GET') {
        return Response.json({
          items: [
            {
              id: 'dub_1',
              workspace_id: 'ws_demo',
              owner_user_id: 'u1',
              title: '春季科普配音',
              lines_json: [
                {
                  id: 'line_1',
                  character_name: '主讲人',
                  voice_id: 'voice_corp_narrator',
                  text: '今天介绍企业私有视觉工作台。',
                  emotion: 'neutral',
                  speed: 1,
                  pause_ms: 200,
                },
              ],
              created_at: '',
              updated_at: '',
            },
          ],
        })
      }
      if (url.endsWith('/api/v1/audio/dubbing/dub_1/lines/line_1/synthesize') && method === 'POST') {
        return Response.json(
          {
            task_id: 'task_tts_99',
            project: {
              id: 'dub_1',
              workspace_id: 'ws_demo',
              owner_user_id: 'u1',
              title: '春季科普配音',
              lines_json: [
                {
                  id: 'line_1',
                  character_name: '主讲人',
                  voice_id: 'voice_corp_narrator',
                  text: '今天介绍企业私有视觉工作台。',
                  emotion: 'neutral',
                  speed: 1,
                  pause_ms: 200,
                  output_task_id: 'task_tts_99',
                },
              ],
              created_at: '',
              updated_at: '',
            },
          },
          { status: 201 },
        )
      }
      if (url.endsWith('/api/v1/audio/transcripts?workspace_id=ws_demo') && method === 'GET') {
        return Response.json({
          items: [
            {
              id: 'tr_1',
              workspace_id: 'ws_demo',
              owner_user_id: 'u1',
              title: '发布会剪辑转录',
              source_media_url: 's3://studio/media/keynote.mp4',
              language: 'zh-CN',
              hotwords: ['映创'],
              diarization_enabled: true,
              segments_json: [
                {
                  id: 'seg_1',
                  speaker: '说话人 1',
                  text: '欢迎来到映创工作台。',
                  start_ms: 0,
                  end_ms: 2200,
                  words: [
                    { word: '欢迎', start_ms: 0, end_ms: 600 },
                    { word: '映创', start_ms: 1200, end_ms: 1800 },
                  ],
                },
              ],
              status: 'ready',
              created_at: '',
              updated_at: '',
            },
          ],
        })
      }
      if (url.endsWith('/api/v1/audio/transcripts/tr_1/export?format=srt') && method === 'GET') {
        return new Response('1\n00:00:00,000 --> 00:00:02,200\n[说话人 1] 欢迎来到映创工作台。\n', {
          status: 200,
          headers: { 'Content-Type': 'text/plain; charset=utf-8' },
        })
      }
      if (url.endsWith('/api/v1/editor/projects?workspace_id=ws_demo') && method === 'GET') {
        return Response.json({
          items: [
            {
              id: 'ed_1',
              workspace_id: 'ws_demo',
              owner_user_id: 'u1',
              dept_id: 'd1',
              title: '春季快剪工程',
              fps: 25,
              width: 1920,
              height: 1080,
              ducking_json: { enabled: true, target_db: -14, attack_ms: 100, release_ms: 200 },
              tracks_json: [
                { id: 'tr_voice', kind: 'voice', name: '配音轨', muted: false, clips: [] },
                { id: 'tr_subtitle', kind: 'subtitle', name: '字幕轨', muted: false, clips: [] },
              ],
              created_at: '',
              updated_at: '',
            },
          ],
        })
      }
      if (url.endsWith('/api/v1/editor/projects/ed_1') && method === 'PUT') {
        return Response.json({
          id: 'ed_1',
          workspace_id: 'ws_demo',
          owner_user_id: 'u1',
          dept_id: 'd1',
          title: '春季快剪工程',
          fps: 25,
          width: 1920,
          height: 1080,
          ducking_json: { enabled: true, target_db: -14, attack_ms: 100, release_ms: 200 },
          tracks_json: [],
          created_at: '',
          updated_at: '',
        })
      }
      return Response.json({})
    })

    globalThis.fetch = fetchMock as typeof fetch
    renderAudioPage()

    await waitFor(() => expect(screen.getByText('企业知性旁白')).toBeTruthy())

    // Clone a 8s voice
    fireEvent.change(screen.getByLabelText(/音色名称/), { target: { value: '技术布道师' } })
    fireEvent.change(screen.getByLabelText(/参考干声地址/), {
      target: { value: 's3://studio/voices/evangelist-8s.wav' },
    })
    fireEvent.click(screen.getByRole('button', { name: '提交零样本克隆' }))
    await waitFor(() => expect(screen.getByText('技术布道师')).toBeTruthy())
    const voicePost = fetchMock.mock.calls.find(
      ([u, opts]) => String(u).endsWith('/api/v1/audio/voices') && (opts?.method ?? 'GET') === 'POST',
    )
    expect(JSON.parse(String(voicePost?.[1]?.body ?? '{}')).engine).toBe('cosyvoice_2')

    // Switch to Dubbing Studio tab -> check waveform canvas, synthesize, and push to editor
    fireEvent.click(screen.getByText('多角色台词合成台'))
    await waitFor(() => expect(screen.getByTestId('audio-waveform-canvas')).toBeTruthy())
    expect(screen.getByLabelText('语速')).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: '合成该句配音' }))
    await waitFor(() => expect(screen.getByText(/task_tts_99/)).toBeTruthy())
    const pushBtn = await waitFor(() => screen.getByRole('button', { name: '发送至快剪时间轴' }))
    fireEvent.click(pushBtn)
    await waitFor(() => expect(screen.getByTestId('handoff-dialog-editor')).toBeTruthy())
    fireEvent.click(screen.getByTestId('handoff-confirm-btn'))
    await waitFor(() => expect(screen.getByText(/已发送至快剪时间轴: 春季快剪工程/)).toBeTruthy())

    // Switch to ASR Transcription tab, export SRT, and push subtitles to editor
    fireEvent.click(screen.getByText('智能听写转录台'))
    await waitFor(() => expect(screen.getByText('0-600ms')).toBeTruthy())
    fireEvent.click(screen.getByRole('button', { name: '导出 SRT' }))
    await waitFor(() => expect(screen.getByText(/00:00:00,000 --> 00:00:02,200/)).toBeTruthy())
    fireEvent.click(screen.getByRole('button', { name: '字幕推入剪辑台' }))
    await waitFor(() => expect(screen.getByTestId('handoff-dialog-editor')).toBeTruthy())
    fireEvent.click(screen.getByTestId('handoff-confirm-btn'))
    await waitFor(() => expect(screen.getByText(/已将字幕推入剪辑台: 春季快剪工程/)).toBeTruthy())
  }, 15000)

  it('supports uploading a local audio sample in Voice Clone and renders /api/v1/media preview', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = typeof input === 'string' ? input : input.toString()
      const method = (init?.method ?? 'GET').toUpperCase()
      if (url.endsWith('/api/v1/audio/voices?workspace_id=ws_demo')) return Response.json({ items: [] })
      if (url.endsWith('/api/v1/audio/dubbing?workspace_id=ws_demo')) return Response.json({ items: [] })
      if (url.endsWith('/api/v1/audio/transcripts?workspace_id=ws_demo')) return Response.json({ items: [] })
      if (url.endsWith('/api/v1/assets/uploads') && method === 'POST') {
        return Response.json(
          {
            session: {
              id: 'upl_aud_1',
              workspace_id: 'ws_demo',
              owner_user_id: 'u1',
              scope_level: 1,
              scope: 'self',
              asset_kind: 'audio',
              asset_name: 'voice-clip.wav',
              filename: 'voice-clip.wav',
              content_type: 'audio/wav',
              total_size: 4,
              chunk_size: 4,
              total_parts: 1,
              storage_key: 'uploads/ws_demo/upl_aud_1',
              status: 'uploading',
              created_at: '',
              updated_at: '',
            },
            uploaded_parts: [],
          },
          { status: 201 },
        )
      }
      if (url.endsWith('/api/v1/assets/uploads/upl_aud_1/parts/1') && method === 'PUT') {
        return Response.json({ upload_id: 'upl_aud_1', part_number: 1, byte_offset: 0, size_bytes: 4, storage_key: 'k', created_at: '' })
      }
      if (url.endsWith('/api/v1/assets/uploads/upl_aud_1/complete') && method === 'POST') {
        return Response.json(
          {
            id: 'ast_aud_1',
            workspace_id: 'ws_demo',
            owner_user_id: 'u1',
            dept_id: 'd1',
            scope_level: 1,
            scope: 'self',
            kind: 'audio',
            name: 'voice-clip.wav',
            media_url: '/api/v1/media/assets/ws_demo/ast_aud_1/v1.wav',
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
    renderAudioPage()
    await waitFor(() => expect(screen.getByTestId('voice-audio-upload-input')).toBeTruthy())

    const file = new File([new Uint8Array([82, 73, 70, 70])], 'voice-clip.wav', { type: 'audio/wav' })
    fireEvent.change(screen.getByTestId('voice-audio-upload-input'), { target: { files: [file] } })

    await waitFor(() => {
      const addr = screen.getByLabelText(/参考干声地址/) as HTMLInputElement
      expect(addr.value).toBe('/api/v1/media/assets/ws_demo/ast_aud_1/v1.wav')
    })
    expect(screen.getByTestId('audio-waveform-canvas')).toBeTruthy()
  })
})
