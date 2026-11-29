import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter, Outlet, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { StudioTheme } from '../../design-system/StudioTheme'
import { EditorStudioPage } from './EditorStudioPage'

function renderEditorPage() {
  return render(
    <StudioTheme>
      <MemoryRouter initialEntries={['/studio/editor']}>
        <Routes>
          <Route element={<Outlet context={{ activeWorkspace: { id: 'ws_demo', name: 'Demo' } }} />}>
            <Route path="/studio/editor" element={<EditorStudioPage />} />
          </Route>
        </Routes>
      </MemoryRouter>
    </StudioTheme>,
  )
}

describe('EditorStudioPage', () => {
  const originalFetch = globalThis.fetch

  beforeEach(() => {
    vi.restoreAllMocks()
  })

  afterEach(() => {
    globalThis.fetch = originalFetch
    vi.restoreAllMocks()
  })

  it('displays live BGM ducking over voice clips, triggers MP4 render, and exports Jianying zip', async () => {
    const createObjectUrlMock = vi.fn(() => 'blob:mock-jianying-zip')
    const revokeObjectUrlMock = vi.fn()
    Object.defineProperty(URL, 'createObjectURL', {
      configurable: true,
      writable: true,
      value: createObjectUrlMock,
    })
    Object.defineProperty(URL, 'revokeObjectURL', {
      configurable: true,
      writable: true,
      value: revokeObjectUrlMock,
    })
    const projectPayload = {
      id: 'ed_1',
      workspace_id: 'ws_demo',
      owner_user_id: 'u1',
      dept_id: 'd1',
      title: '科普短片成片',
      fps: 25,
      width: 1920,
      height: 1080,
      ducking_json: { enabled: true, target_db: -14, attack_ms: 100, release_ms: 200 },
      tracks_json: [
        {
          id: 'tr_v',
          kind: 'video',
          name: '主视频轨',
          muted: false,
          clips: [
            { id: 'c1', label: '观测站外景', media_url: 's3://studio/v1.mp4', start_ms: 0, duration_ms: 4000, trim_in_ms: 0, trim_out_ms: 4000, volume: 1 },
          ],
        },
        {
          id: 'tr_vo',
          kind: 'voice',
          name: '配音轨',
          muted: false,
          clips: [
            { id: 'vo1', label: '林岚旁白', media_url: 's3://studio/vo1.wav', start_ms: 1000, duration_ms: 2000, trim_in_ms: 0, trim_out_ms: 2000, volume: 1 },
          ],
        },
        {
          id: 'tr_bgm',
          kind: 'bgm',
          name: 'BGM 轨',
          muted: false,
          clips: [
            { id: 'b1', label: '环境音乐', media_url: 's3://studio/bgm.wav', start_ms: 0, duration_ms: 4000, trim_in_ms: 0, trim_out_ms: 4000, volume: 1 },
          ],
        },
        {
          id: 'tr_sub',
          kind: 'subtitle',
          name: '字幕轨',
          muted: false,
          clips: [
            { id: 'sub1', label: '字幕1', start_ms: 1000, duration_ms: 2000, trim_in_ms: 0, trim_out_ms: 2000, volume: 1, text: '欢迎来到空间站。' },
          ],
        },
      ],
      created_at: '',
      updated_at: '',
    }

    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input)
      const method = (init?.method ?? 'GET').toUpperCase()

      if (url.endsWith('/api/v1/editor/projects?workspace_id=ws_demo') && method === 'GET') {
        return Response.json({ items: [projectPayload] })
      }
      if (url.endsWith('/api/v1/editor/projects/ed_1') && method === 'GET') {
        return Response.json(projectPayload)
      }
      if (url.endsWith('/api/v1/editor/projects/ed_1/render') && method === 'POST') {
        return Response.json(
          {
            task_id: 'task_render_402',
            project: { ...projectPayload, last_render_task_id: 'task_render_402', last_render_url: 's3://studio/renders/ed_1/task_render_402.mp4' },
          },
          { status: 201 },
        )
      }
      if (url.endsWith('/api/v1/editor/projects/ed_1/export/jianying') && method === 'GET') {
        return new Response(new Uint8Array([80, 75, 3, 4, 10, 20]), {
          status: 200,
          headers: { 'Content-Type': 'application/zip' },
        })
      }
      return Response.json({})
    })

    globalThis.fetch = fetchMock as typeof fetch
    renderEditorPage()

    await waitFor(() => expect(screen.getAllByText('观测站外景').length).toBeGreaterThanOrEqual(2))
    expect(screen.getByTestId('editor-preview-canvas')).toBeTruthy()

    // Toggle real-time playback preview
    fireEvent.click(screen.getByRole('button', { name: 'WebCodecs 实时预监' }))
    expect(screen.getByRole('button', { name: '暂停预监' })).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: '暂停预监' }))

    // At 0ms: outside voice clip -> BGM normal gain 100%
    expect(screen.getByText(/背景音乐正常增益/)).toBeTruthy()

    // Scrub playhead to 1500ms inside voice clip -> BGM ducking active & subtitle visible
    fireEvent.change(screen.getByLabelText('时间轴播放指针'), { target: { value: '1500' } })
    expect(screen.getByText(/人声触发 BGM 闪避压低/)).toBeTruthy()
    expect(screen.getAllByText('欢迎来到空间站。').length).toBeGreaterThanOrEqual(1)

    // Render MP4
    fireEvent.click(screen.getByRole('button', { name: '流式渲染 MP4' }))
    await waitFor(() =>
      expect(screen.getByText(/已提交 FFmpeg 分段 MP4 渲染任务: task_render_402/)).toBeTruthy(),
    )

    // Export Jianying zip draft once busy clears
    const exportBtn = await waitFor(() => screen.getByRole('button', { name: '导出剪映草稿包' }))
    fireEvent.click(exportBtn)
    await waitFor(() => expect(screen.getByText(/已生成剪映专业版草稿压缩包/)).toBeTruthy())
    expect(createObjectUrlMock).toHaveBeenCalledTimes(1)
    expect(revokeObjectUrlMock).toHaveBeenCalledWith('blob:mock-jianying-zip')
  })
})
