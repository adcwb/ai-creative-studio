import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter, Outlet, Route, Routes, useLocation } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { StudioTheme } from '../../design-system/StudioTheme'
import { EditorStudioPage } from './EditorStudioPage'

function DramaDestination() {
  const { pathname, search } = useLocation()
  return <div>{pathname}{search}</div>
}

function renderEditorPage() {
  return render(
    <StudioTheme>
      <MemoryRouter initialEntries={['/studio/editor']}>
        <Routes>
          <Route element={<Outlet context={{ activeWorkspace: { id: 'ws_demo', name: 'Demo' } }} />}>
            <Route path="/studio/editor" element={<EditorStudioPage />} />
            <Route path="/studio/drama" element={<DramaDestination />} />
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

  it('links a legacy storyboard project without media to its source episode', async () => {
    const project = {
      id: 'project_old',
      title: 'Old episode',
      width: 1920,
      height: 1080,
      fps: 25,
      ducking_json: { enabled: false },
      tracks_json: [{
        id: 'tr_video',
        kind: 'video',
        name: 'Video',
        muted: false,
        clips: [{ id: 'v_shot_lighthouse_1', label: 'Lighthouse', start_ms: 0, duration_ms: 4000 }],
      }],
    }
    globalThis.fetch = vi.fn(async (input: RequestInfo | URL) => {
      const path = new URL(String(input)).pathname
      if (path.endsWith('/storyboard-source')) {
        return Response.json({ source: { series_id: 'ser_island', episode_id: 'ep_lighthouse' } })
      }
      if (path.endsWith('/project_old')) return Response.json(project)
      return Response.json({ items: [project] })
    }) as typeof fetch

    renderEditorPage()
    const generate = await screen.findByRole('button', { name: '去漫剧工坊生成视频' })
    expect((screen.getByRole('button', { name: '一键 AI 剪辑' }) as HTMLButtonElement).disabled).toBe(true)
    fireEvent.click(generate)
    expect(await screen.findByText('/studio/drama?series=ser_island&episode=ep_lighthouse&editor=project_old')).toBeTruthy()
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
    fireEvent.click(screen.getByRole('button', { name: '播放时间轴' }))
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

  it('targets dropped asset to single track, edits/deletes clips persistently, renders real video preview, and resets on workspace switch', async () => {
    let ws2Mode = false
    let currentProj = {
      id: 'ed_1',
      workspace_id: 'ws_demo',
      owner_user_id: 'u1',
      dept_id: 'd1',
      title: '多轨实测工程',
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
            { id: 'c1', label: '实拍片头', media_url: '/api/v1/media/outputs/ws_demo/v1.mp4', start_ms: 0, duration_ms: 4000, trim_in_ms: 0, trim_out_ms: 4000, volume: 1 },
          ],
        },
        { id: 'tr_vo', kind: 'voice', name: '配音轨', muted: false, clips: [] },
        { id: 'tr_bgm', kind: 'bgm', name: 'BGM 轨', muted: false, clips: [] },
        {
          id: 'tr_sub',
          kind: 'subtitle',
          name: '字幕轨',
          muted: false,
          clips: [
            { id: 'sub1', label: '字幕1', start_ms: 0, duration_ms: 2000, trim_in_ms: 0, trim_out_ms: 2000, volume: 1, text: '初始字幕' },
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
        return Response.json({ items: [currentProj] })
      }
      if (url.endsWith('/api/v1/editor/projects?workspace_id=ws_empty') && method === 'GET') {
        return Response.json({ items: [] })
      }
      if (url.endsWith('/api/v1/editor/projects/ed_1') && method === 'GET') {
        return Response.json(currentProj)
      }
      if (url.endsWith('/api/v1/editor/projects/ed_1') && method === 'PUT') {
        const body = JSON.parse(String(init?.body ?? '{}')) as { tracks_json?: typeof currentProj.tracks_json }
        currentProj = { ...currentProj, tracks_json: body.tracks_json ?? currentProj.tracks_json }
        return Response.json(currentProj)
      }
      return Response.json({})
    })

    globalThis.fetch = fetchMock as typeof fetch
    function DynamicWsEditor() {
      return (
        <Routes>
          <Route element={<Outlet context={{ activeWorkspace: { id: ws2Mode ? 'ws_empty' : 'ws_demo', name: 'Demo' } }} />}>
            <Route path="/studio/editor" element={<EditorStudioPage />} />
          </Route>
        </Routes>
      )
    }

    const { container, rerender } = render(
      <StudioTheme>
        <MemoryRouter initialEntries={['/studio/editor']}>
          <DynamicWsEditor />
        </MemoryRouter>
      </StudioTheme>,
    )

    await waitFor(() => expect(screen.getByTestId('editor-clip-c1')).toBeTruthy())
    // Real <video> element rendered for /api/v1/media/...mp4
    const videoEl = container.querySelector('video')
    expect(videoEl?.getAttribute('src')).toContain('/api/v1/media/outputs/ws_demo/v1.mp4')
    expect(videoEl?.getAttribute('crossorigin')).toBe('use-credentials')

    // Drop audio asset onto BGM track ONLY (tr_vo must remain empty)
    const bgmTrack = screen.getByTestId('editor-track-tr_bgm')
    fireEvent.drop(bgmTrack, {
      dataTransfer: {
        types: ['application/x-studio-asset'],
        getData: () =>
          JSON.stringify({
            id: 'ast_bgm',
            name: '品牌配乐',
            kind: 'audio',
            scope: 'self',
            media_url: '/api/v1/media/assets/ws_demo/ast_bgm/v1.mp3',
            locked_version: 1,
          }),
      },
    })
    await waitFor(() => expect(screen.getByText('品牌配乐')).toBeTruthy())
    expect(currentProj.tracks_json.find((t) => t.id === 'tr_bgm')?.clips.length).toBe(1)
    expect(currentProj.tracks_json.find((t) => t.id === 'tr_vo')?.clips.length).toBe(0)

    // Edit subtitle clip via inspector
    fireEvent.click(screen.getByTestId('editor-clip-sub1'))
    fireEvent.change(screen.getByLabelText('时长 (ms)'), { target: { value: '3500' } })
    fireEvent.change(screen.getByLabelText('字幕文本'), { target: { value: '已保存新字幕' } })
    fireEvent.click(screen.getByRole('button', { name: '保存片段修改' }))
    await waitFor(() => expect(screen.getAllByText('已保存新字幕').length).toBeGreaterThanOrEqual(2))
    expect(currentProj.tracks_json.find((t) => t.id === 'tr_sub')?.clips[0].duration_ms).toBe(3500)

    // Delete subtitle clip
    fireEvent.click(screen.getByTestId('editor-clip-sub1'))
    fireEvent.click(screen.getByRole('button', { name: '删除片段' }))
    await waitFor(() => expect(screen.queryByTestId('editor-clip-sub1')).toBeNull())

    // Switch to empty workspace -> immediately clears activeProject and shows empty state
    ws2Mode = true
    rerender(
      <StudioTheme>
        <MemoryRouter initialEntries={['/studio/editor']}>
          <DynamicWsEditor />
        </MemoryRouter>
      </StudioTheme>,
    )
    await waitFor(() => expect(screen.getByText('暂无剪辑工程')).toBeTruthy())
  })

  it('supports NLE split at playhead, duplicate clip, undo/redo, close gaps, and zoom', async () => {
    let currentProj = {
      id: 'ed_nle',
      workspace_id: 'ws_demo',
      owner_user_id: 'u1',
      dept_id: 'd1',
      title: 'NLE 实测工程',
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
            { id: 'c1', label: '主镜头', media_url: '/api/v1/media/outputs/ws_demo/v1.mp4', start_ms: 0, duration_ms: 4000, trim_in_ms: 0, trim_out_ms: 4000, volume: 1 },
          ],
        },
      ],
      created_at: '',
      updated_at: '',
    }

    globalThis.fetch = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input)
      const method = (init?.method ?? 'GET').toUpperCase()
      if (url.endsWith('/api/v1/editor/projects?workspace_id=ws_demo') && method === 'GET') {
        return Response.json({ items: [currentProj] })
      }
      if (url.endsWith('/api/v1/editor/projects/ed_nle') && method === 'GET') {
        return Response.json(currentProj)
      }
      if (url.endsWith('/api/v1/editor/projects/ed_nle') && method === 'PUT') {
        const body = JSON.parse(String(init?.body ?? '{}')) as { tracks_json?: typeof currentProj.tracks_json }
        currentProj = { ...currentProj, tracks_json: body.tracks_json ?? currentProj.tracks_json }
        return Response.json(currentProj)
      }
      return Response.json({})
    }) as typeof fetch

    renderEditorPage()
    await waitFor(() => expect(screen.getByTestId('editor-clip-c1')).toBeTruthy())
    expect(screen.getByTestId('editor-nle-toolbar')).toBeTruthy()
    expect(screen.getByTestId('editor-time-ruler')).toBeTruthy()

    // Select c1, scrub playhead to 1500ms, and split
    fireEvent.click(screen.getByTestId('editor-clip-c1'))
    fireEvent.change(screen.getByLabelText('时间轴播放指针'), { target: { value: '1500' } })
    fireEvent.click(screen.getByRole('button', { name: '分割片段' }))
    await waitFor(() => expect(currentProj.tracks_json[0].clips.length).toBe(2))
    expect(currentProj.tracks_json[0].clips[0].duration_ms).toBe(1500)
    expect(currentProj.tracks_json[0].clips[1].start_ms).toBe(1500)
    expect(currentProj.tracks_json[0].clips[1].duration_ms).toBe(2500)

    // Duplicate currently selected right half
    fireEvent.click(screen.getByRole('button', { name: '复制片段' }))
    await waitFor(() => expect(currentProj.tracks_json[0].clips.length).toBe(3))

    // Undo duplicate
    fireEvent.click(screen.getByRole('button', { name: '撤销' }))
    await waitFor(() => expect(currentProj.tracks_json[0].clips.length).toBe(2))

    // Redo duplicate
    fireEvent.click(screen.getByRole('button', { name: '重做' }))
    await waitFor(() => expect(currentProj.tracks_json[0].clips.length).toBe(3))

    // Zoom controls
    fireEvent.click(screen.getByRole('button', { name: '+' }))
    expect(screen.getByText('125%')).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: '适应窗口' }))
    expect(screen.getByText('100%')).toBeTruthy()
  })

  it('deletes the active editor project via confirmation dialog and updates remaining project list', async () => {
    const remainingProj = {
      id: 'ed_keep',
      workspace_id: 'ws_demo',
      owner_user_id: 'u1',
      dept_id: 'd1',
      title: '保留的剪辑工程',
      fps: 25,
      width: 1920,
      height: 1080,
      ducking_json: { enabled: true, target_db: -14, attack_ms: 100, release_ms: 200 },
      tracks_json: [
        { id: 'tr_v', kind: 'video', name: '主视频轨', muted: false, clips: [] },
        { id: 'tr_vo', kind: 'voice', name: '配音轨', muted: false, clips: [] },
        { id: 'tr_bgm', kind: 'bgm', name: 'BGM 轨', muted: false, clips: [] },
        { id: 'tr_sub', kind: 'subtitle', name: '字幕轨', muted: false, clips: [] },
      ],
      created_at: '',
      updated_at: '',
    }
    const delProj = { ...remainingProj, id: 'ed_del', title: '待删除的旧工程' }
    let deleted = false

    globalThis.fetch = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input)
      const method = (init?.method ?? 'GET').toUpperCase()
      if (url.endsWith('/api/v1/editor/projects?workspace_id=ws_demo') && method === 'GET') {
        return Response.json({ items: deleted ? [remainingProj] : [delProj, remainingProj] })
      }
      if (url.endsWith('/api/v1/editor/projects/ed_del') && method === 'GET') {
        return Response.json(delProj)
      }
      if (url.endsWith('/api/v1/editor/projects/ed_keep') && method === 'GET') {
        return Response.json(remainingProj)
      }
      if (url.endsWith('/api/v1/editor/projects/ed_del') && method === 'DELETE') {
        deleted = true
        return Response.json({ deleted: true, id: 'ed_del' })
      }
      return Response.json({})
    }) as typeof fetch

    renderEditorPage()
    await waitFor(() => expect(screen.getByTitle('待删除的旧工程')).toBeTruthy())

    fireEvent.click(screen.getByRole('button', { name: '删除工程' }))
    expect(screen.getAllByText('确认删除剪辑工程').length).toBeGreaterThanOrEqual(1)
    fireEvent.click(screen.getByRole('button', { name: '确认删除' }))

    await waitFor(() => expect(deleted).toBe(true))
    await waitFor(() => expect(screen.queryByTitle('待删除的旧工程')).toBeNull())
    expect(screen.getByTitle('保留的剪辑工程')).toBeTruthy()
  })
})
