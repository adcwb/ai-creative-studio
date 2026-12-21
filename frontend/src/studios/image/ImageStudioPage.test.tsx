import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter, Outlet, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { StudioTheme } from '../../design-system/StudioTheme'
import { ImageStudioPage } from './ImageStudioPage'

function renderImagePage() {
  return render(
    <StudioTheme>
      <MemoryRouter initialEntries={['/studio/image']}>
        <Routes>
          <Route element={<Outlet context={{ activeWorkspace: { id: 'ws_demo', name: 'Demo' } }} />}>
            <Route path="/studio/image" element={<ImageStudioPage />} />
            <Route path="/studio/canvas" element={<div data-testid="canvas-route-landing">Canvas Route</div>} />
          </Route>
        </Routes>
      </MemoryRouter>
    </StudioTheme>,
  )
}

describe('ImageStudioPage', () => {
  const originalFetch = globalThis.fetch

  beforeEach(() => {
    vi.restoreAllMocks()
  })

  afterEach(() => {
    globalThis.fetch = originalFetch
  })

  it('loads image slots, applies presets, submits image tasks, and saves to asset library', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input)
      const method = (init?.method ?? 'GET').toUpperCase()

      if (url.endsWith('/api/v1/catalog/slots') && method === 'GET') {
        return Response.json({
          items: [
            {
              binding: {
                slot_code: 'canvas.image_hq',
                display_name: '图像生成主力',
                modality: 'image_generation',
                candidate_capability_ids: [],
                updated_at: '',
              },
              model_code: 'seedream-3.0',
              primary: {
                id: 'cap_img_1',
                model_id: 'm1',
                modality: 'image_generation',
                enabled: true,
                capability_spec: {
                  modality: 'image',
                  aspectRatios: ['1:1', '16:9'],
                  resolutions: ['1k', '2k'],
                  maxReferenceImages: 2,
                },
                created_at: '',
                updated_at: '',
              },
            },
          ],
        })
      }
      if (url.includes('/api/v1/tasks') && !url.includes('/tsk_enh_1') && method === 'GET') {
        return Response.json({ items: [] })
      }
      if (url.endsWith('/api/v1/tasks') && method === 'POST') {
        return Response.json(
          {
            id: 'tsk_img_101',
            idempotency_key: 'idem_1',
            user_id: 'u1',
            dept_id: 'd1',
            workspace_id: 'ws_demo',
            slot_code: 'canvas.image_hq',
            status: 'succeeded',
            priority: 0,
            payload_json: { params: { prompt: '极简工业设计产品', aspect_ratio: '16:9', resolution: '1k' } },
            result_json: { media_url: 'https://cdn.example.com/renders/tsk_img_101.png' },
            attempt: 0,
            max_attempts: 3,
            created_at: '',
            updated_at: '',
          },
          { status: 201 },
        )
      }
      if (url.endsWith('/api/v1/assets') && method === 'POST') {
        return Response.json(
          {
            id: 'ast_saved_1',
            workspace_id: 'ws_demo',
            owner_user_id: 'u1',
            dept_id: 'd1',
            scope_level: 1,
            scope: 'self',
            kind: 'image',
            name: '极简工业设计产品',
            media_url: 'https://cdn.example.com/renders/tsk_img_101.png',
            locked_version: 1,
            created_at: '',
            updated_at: '',
          },
          { status: 201 },
        )
      }
      return Response.json({ items: [] })
    })

    globalThis.fetch = fetchMock as typeof fetch
    renderImagePage()

    await waitFor(() => expect(screen.getByText('图像创作工作台')).toBeTruthy())
    await waitFor(() => expect(screen.getAllByText(/seedream-3.0/).length).toBeGreaterThan(0))

    fireEvent.click(screen.getByText('商业产品主视觉'))
    fireEvent.click(screen.getByRole('button', { name: '生成图像' }))

    await waitFor(() => expect(screen.getAllByText('tsk_img_101').length).toBeGreaterThan(0))
    expect(fetchMock).toHaveBeenCalledWith(
      expect.stringContaining('/api/v1/tasks'),
      expect.objectContaining({ method: 'POST' }),
    )

    fireEvent.click(screen.getByTestId('image-detail-btn-tsk_img_101'))
    await waitFor(() => expect(screen.getByTestId('image-preview-dialog')).toBeTruthy())
    expect(screen.getByTestId('image-detail-full-prompt').textContent).toContain('极简工业设计产品')

    fireEvent.click(screen.getByRole('button', { name: '保存至素材库' }))
    await waitFor(() => expect(screen.getByText(/已保存至企业素材库: tsk_img_101/)).toBeTruthy())
    const assetCall = fetchMock.mock.calls.find(
      ([u, opts]) => String(u).endsWith('/api/v1/assets') && (opts?.method ?? 'GET') === 'POST',
    )
    expect(assetCall).toBeTruthy()
    const savedPayload = JSON.parse(String(assetCall?.[1]?.body ?? '{}'))
    expect(savedPayload.scope).toBe('self')
    expect(savedPayload.kind).toBe('image')
  })

  it('disables generation and prompt enhancement when slots are unbound', async () => {
    const fetchMock = vi.fn(async () => Response.json({ items: [] }))
    globalThis.fetch = fetchMock as typeof fetch
    renderImagePage()

    await waitFor(() =>
      expect(screen.getAllByText(/图像生成能力未配置/).length).toBeGreaterThan(0),
    )
    const generateBtn = screen.getByRole('button', { name: '生成图像' }) as HTMLButtonElement
    expect(generateBtn.disabled).toBe(true)
    const enhanceBtn = screen.getByRole('button', { name: '提示词增强能力未配置' }) as HTMLButtonElement
    expect(enhanceBtn.disabled).toBe(true)
  })

  it('opens preview lightbox and creates canvas node when clicking 送入无限画布', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input)
      const method = (init?.method ?? 'GET').toUpperCase()
      if (url.endsWith('/api/v1/catalog/slots') && method === 'GET') {
        return Response.json({ items: [] })
      }
      if (url.includes('/api/v1/tasks') && method === 'GET') {
        return Response.json({
          items: [
            {
              id: 'tsk_img_202',
              idempotency_key: 'idem_202',
              user_id: 'u1',
              dept_id: 'd1',
              workspace_id: 'ws_demo',
              slot_code: 'canvas.image_hq',
              status: 'succeeded',
              priority: 0,
              payload_json: { params: { prompt: '极简建筑光影', aspect_ratio: '16:9', resolution: '1k' } },
              result_json: { media_url: 'https://cdn.example.com/renders/tsk_img_202.png' },
              attempt: 1,
              max_attempts: 3,
              created_at: '',
              updated_at: '',
            },
          ],
        })
      }
      if (url.includes('/api/v1/canvas/boards?workspace_id=ws_demo') && method === 'GET') {
        return Response.json({ items: [] })
      }
      if (url.endsWith('/api/v1/canvas/boards') && method === 'POST') {
        return Response.json(
          {
            id: 'brd_auto_1',
            workspace_id: 'ws_demo',
            owner_user_id: 'u1',
            dept_id: 'd1',
            title: '默认创作画板',
            viewport_json: { x: 0, y: 0, zoom: 1 },
            created_at: '',
            updated_at: '',
          },
          { status: 201 },
        )
      }
      if (url.endsWith('/api/v1/canvas/boards/brd_auto_1/nodes') && method === 'POST') {
        return Response.json(
          {
            id: 'cnd_img_1',
            board_id: 'brd_auto_1',
            node_type: 'image_artboard',
            title: '极简建筑光影',
            pos_x: 120,
            pos_y: 100,
            width: 320,
            height: 280,
            locked: false,
            data_json: {},
            created_at: '',
            updated_at: '',
          },
          { status: 201 },
        )
      }
      return Response.json({ items: [] })
    })
    globalThis.fetch = fetchMock as typeof fetch
    renderImagePage()

    await waitFor(() => expect(screen.getByTestId('image-preview-thumb-tsk_img_202')).toBeTruthy())
    fireEvent.click(screen.getByTestId('image-preview-thumb-tsk_img_202'))
    await waitFor(() => expect(screen.getByTestId('image-preview-dialog')).toBeTruthy())
    expect(screen.getByTestId('image-detail-full-prompt').textContent).toContain('极简建筑光影')
    fireEvent.click(screen.getAllByRole('button', { name: '关闭' })[0])
    await waitFor(() => expect(screen.queryByTestId('image-preview-dialog')).toBeNull())

    fireEvent.click(screen.getByTestId('image-detail-btn-tsk_img_202'))
    await waitFor(() => expect(screen.getByTestId('image-preview-dialog')).toBeTruthy())
    fireEvent.click(screen.getByRole('button', { name: '送入无限画布' }))
    await waitFor(() => expect(screen.getByTestId('handoff-dialog-canvas')).toBeTruthy())
    fireEvent.click(screen.getByTestId('handoff-confirm-btn'))
    await waitFor(() => expect(screen.getByTestId('canvas-route-landing')).toBeTruthy())

    const nodeCall = fetchMock.mock.calls.find(
      ([u, opts]) =>
        String(u).endsWith('/api/v1/canvas/boards/brd_auto_1/nodes') &&
        (opts?.method ?? 'GET') === 'POST',
    )
    expect(nodeCall).toBeTruthy()
    const nodePayload = JSON.parse(String(nodeCall?.[1]?.body ?? '{}'))
    expect(nodePayload.node_type).toBe('image_artboard')
    expect(nodePayload.data_json.asset_url).toBe('https://cdn.example.com/renders/tsk_img_202.png')
  })

  it('renders bounded gallery with prompt clamping, rich detail dialog, search filtering, and pagination', async () => {
    const longPrompt =
      '超长提示词描述：未来主义企业品牌数字展厅中庭，拉丝铝合金悬挑连廊与柔和漫反射天窗日光，极简主义建筑空间构图，85mm 移轴镜头写实摄影级细节呈现'
    const sampleTasks = Array.from({ length: 8 }, (_, idx) => ({
      id: `tsk_page_${idx + 1}`,
      idempotency_key: `idem_${idx + 1}`,
      user_id: 'u1',
      dept_id: 'd1',
      workspace_id: 'ws_demo',
      slot_code: idx === 6 ? 'canvas.image_fast' : 'canvas.image_hq',
      status: idx === 7 ? 'failed' : 'succeeded',
      priority: 0,
      payload_json: {
        params: {
          prompt:
            idx === 0
              ? longPrompt
              : idx === 6
                ? '赛博霓虹夜景海报'
                : `工业产品渲染图_${idx + 1}`,
          aspect_ratio: '16:9',
          resolution: '1k',
          extra:
            idx === 0
              ? {
                  negative_prompt: '避免杂乱背景与畸变',
                  seed: 4242,
                  reference_urls: ['/api/v1/media/assets/ref_detail.png'],
                }
              : undefined,
        },
      },
      result_json:
        idx === 7 ? undefined : { media_url: `https://cdn.example.com/renders/p_${idx + 1}.png` },
      error_message: idx === 7 ? 'upstream timeout' : undefined,
      attempt: 1,
      max_attempts: 3,
      created_at: '',
      updated_at: '',
    }))

    globalThis.fetch = vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input)
      if (url.includes('/api/v1/tasks')) {
        return Response.json({ items: sampleTasks })
      }
      return Response.json({ items: [] })
    }) as typeof fetch

    renderImagePage()

    // Default page size is 6 -> tasks 1..6 on page 1, tasks 7..8 on page 2; live preview card removed
    await waitFor(() => expect(screen.getByTestId('image-history-card-tsk_page_1')).toBeTruthy())
    expect(screen.queryByTestId('image-active-preview')).toBeNull()
    expect(screen.queryByTestId('image-history-card-tsk_page_7')).toBeNull()
    expect(screen.getByTestId('image-history-pagination').textContent).toContain('页码 1 / 2')

    const clampedPrompt = screen.getByTestId('image-card-prompt-tsk_page_1')
    expect(clampedPrompt.className).toContain('studio-line-clamp-2')
    expect(clampedPrompt.textContent).toBe(longPrompt)

    // Open detail dialog for task 1 and inspect full prompt, negative prompt, seed, references, and next navigation
    fireEvent.click(screen.getByTestId('image-detail-btn-tsk_page_1'))
    await waitFor(() => expect(screen.getByTestId('image-preview-dialog')).toBeTruthy())
    expect(screen.getByTestId('image-detail-full-prompt').textContent).toBe(longPrompt)
    expect(screen.getByTestId('image-detail-negative-prompt').textContent).toBe('避免杂乱背景与畸变')
    expect(screen.getByTestId('image-preview-dialog').textContent).toContain('4242')
    expect(screen.getByTestId('image-preview-dialog').textContent).toContain('/api/v1/media/assets/ref_detail.png')

    fireEvent.click(screen.getByRole('button', { name: '下一条' }))
    await waitFor(() => expect(screen.getByTestId('image-detail-full-prompt').textContent).toBe('工业产品渲染图_2'))
    fireEvent.click(screen.getAllByRole('button', { name: '关闭' })[0])
    await waitFor(() => expect(screen.queryByTestId('image-preview-dialog')).toBeNull())

    // Go to page 2 and verify task 7 & 8
    fireEvent.click(screen.getByTestId('image-history-next'))
    await waitFor(() => expect(screen.getByTestId('image-history-card-tsk_page_7')).toBeTruthy())
    expect(screen.getByTestId('image-history-pagination').textContent).toContain('页码 2 / 2')

    // Search resets to page 1 and filters matching record
    fireEvent.change(screen.getByLabelText('搜索历史记录'), { target: { value: '赛博霓虹' } })
    await waitFor(() => expect(screen.getByTestId('image-history-card-tsk_page_7')).toBeTruthy())
    expect(screen.queryByTestId('image-history-card-tsk_page_8')).toBeNull()
    expect(screen.getByTestId('image-history-pagination').textContent).toContain('共 1 条记录')
  })

  it('deletes a history task and removes it from preview and list', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input)
      const method = (init?.method ?? 'GET').toUpperCase()
      if (url.includes('/api/v1/tasks') && method === 'GET') {
        return Response.json({
          items: [
            {
              id: 'tsk_del_1',
              idempotency_key: 'idem_del_1',
              user_id: 'u1',
              dept_id: 'd1',
              workspace_id: 'ws_demo',
              slot_code: 'canvas.image_fast',
              status: 'failed',
              priority: 0,
              payload_json: { params: { prompt: '失败的历史记录', aspect_ratio: '16:9', resolution: '1k' } },
              error_message: 'dashscope image response missing image url',
              attempt: 1,
              max_attempts: 3,
              created_at: '',
              updated_at: '',
            },
          ],
        })
      }
      if (url.endsWith('/api/v1/tasks/tsk_del_1') && method === 'DELETE') {
        return Response.json({ deleted: true, id: 'tsk_del_1' })
      }
      return Response.json({ items: [] })
    })
    globalThis.fetch = fetchMock as typeof fetch
    renderImagePage()

    await waitFor(() => expect(screen.getByTestId('image-delete-task-tsk_del_1')).toBeTruthy())
    fireEvent.click(screen.getByTestId('image-delete-task-tsk_del_1'))

    await waitFor(() => expect(screen.getByText(/已删除历史记录: tsk_del_1/)).toBeTruthy())
    expect(screen.queryByTestId('image-history-card-tsk_del_1')).toBeNull()
    expect(fetchMock).toHaveBeenCalledWith(
      expect.stringContaining('/api/v1/tasks/tsk_del_1'),
      expect.objectContaining({ method: 'DELETE' }),
    )
  })

  it('enhances prompt via LLM slot, auto-fills prompt textarea, and supports undo', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input)
      const method = (init?.method ?? 'GET').toUpperCase()
      if (url.endsWith('/api/v1/catalog/slots') && method === 'GET') {
        return Response.json({
          items: [
            {
              binding: {
                slot_code: 'image.prompt_enhance',
                display_name: '提示词增强',
                modality: 'text_chat',
                candidate_capability_ids: [],
                updated_at: '',
              },
              model_code: 'qwen-plus',
              primary: {
                id: 'cap_enh_1',
                model_id: 'm_enh',
                modality: 'text_chat',
                enabled: true,
                capability_spec: { modality: 'text_chat' },
                created_at: '',
                updated_at: '',
              },
            },
          ],
        })
      }
      if (url.includes('/api/v1/tasks') && !url.includes('/tsk_enh_1') && method === 'GET') {
        return Response.json({ items: [] })
      }
      if (url.endsWith('/api/v1/tasks') && method === 'POST') {
        return Response.json(
          {
            id: 'tsk_enh_1',
            idempotency_key: 'idem_enh',
            user_id: 'u1',
            dept_id: 'd1',
            workspace_id: 'ws_demo',
            slot_code: 'image.prompt_enhance',
            status: 'queued',
            priority: 0,
            payload_json: { params: { prompt: '极简钛金属音响' } },
            attempt: 0,
            max_attempts: 3,
            created_at: '',
            updated_at: '',
          },
          { status: 201 },
        )
      }
      if (url.endsWith('/api/v1/tasks/tsk_enh_1') && method === 'GET') {
        return Response.json({
          id: 'tsk_enh_1',
          idempotency_key: 'idem_enh',
          user_id: 'u1',
          dept_id: 'd1',
          workspace_id: 'ws_demo',
          slot_code: 'image.prompt_enhance',
          status: 'succeeded',
          priority: 0,
          payload_json: { params: { prompt: '极简钛金属音响' } },
          result_json: {
            enhanced_prompt: '拉丝钛金属桌面音响特写，三点柔光棚拍，85mm定焦微距，纯净深灰背景',
          },
          attempt: 1,
          max_attempts: 3,
          created_at: '',
          updated_at: '',
        })
      }
      return Response.json({ items: [] })
    })

    globalThis.fetch = fetchMock as typeof fetch
    renderImagePage()

    await waitFor(() => expect(screen.getByRole('button', { name: '增强描述词' })).toBeTruthy())
    const promptBox = screen.getByLabelText(/画面提示词/) as HTMLTextAreaElement
    fireEvent.change(promptBox, { target: { value: '极简钛金属音响' } })

    fireEvent.click(screen.getByRole('button', { name: '增强描述词' }))
    await waitFor(
      () => expect(screen.getByText(/已优化画面提示词，可直接微调或点击“生成图像”/)).toBeTruthy(),
      { timeout: 3000 },
    )
    expect(promptBox.value).toBe('拉丝钛金属桌面音响特写，三点柔光棚拍，85mm定焦微距，纯净深灰背景')
    expect(screen.queryByTestId('image-history-card-tsk_enh_1')).toBeNull()

    fireEvent.click(screen.getByTestId('image-undo-enhance-btn'))
    expect(promptBox.value).toBe('极简钛金属音响')
  })

  it('isolates history by workspace, ignores stale responses, and avoids refetching history on model switch (BUG-04)', async () => {
    let taskFetchCount = 0
    let resolveSlowWs1: ((res: Response) => void) | null = null

    const fetchMock = vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input)
      const method = (init?.method ?? 'GET').toUpperCase()
      if (url.endsWith('/api/v1/catalog/slots') && method === 'GET') {
        return Promise.resolve(
          Response.json({
            items: [
              {
                binding: { slot_code: 'canvas.image_fast', display_name: 'Fast', modality: 'image_generation', candidate_capability_ids: [], updated_at: '' },
                model_code: 'model-fast',
                primary: { id: 'cap_f', model_id: 'mf', modality: 'image_generation', enabled: true, capability_spec: { modality: 'image', aspectRatios: ['16:9'], resolutions: ['1K'] }, created_at: '', updated_at: '' },
              },
              {
                binding: { slot_code: 'canvas.image_hq', display_name: 'HQ', modality: 'image_generation', candidate_capability_ids: [], updated_at: '' },
                model_code: 'model-hq',
                primary: { id: 'cap_h', model_id: 'mh', modality: 'image_generation', enabled: true, capability_spec: { modality: 'image', aspectRatios: ['16:9'], resolutions: ['1K', '2K'] }, created_at: '', updated_at: '' },
              },
            ],
          }),
        )
      }
      if (url.includes('/api/v1/tasks?workspace_id=ws_1')) {
        taskFetchCount += 1
        return new Promise<Response>((resolve) => {
          resolveSlowWs1 = resolve
        })
      }
      if (url.includes('/api/v1/tasks?workspace_id=ws_2')) {
        taskFetchCount += 1
        return Promise.resolve(
          Response.json({
            items: [
              {
                id: 'tsk_ws2_only',
                idempotency_key: 'i2',
                user_id: 'u1',
                dept_id: 'd1',
                workspace_id: 'ws_2',
                slot_code: 'canvas.image_hq',
                status: 'succeeded',
                priority: 0,
                payload_json: { prompt: '空间二专属作品', aspect_ratio: '16:9', resolution: '1K' },
                result_json: { media_url: '/api/v1/media/outputs/ws_2/tsk_ws2_only.png' },
                attempt: 1,
                max_attempts: 3,
                created_at: '',
                updated_at: '',
              },
            ],
          }),
        )
      }
      if (url.includes('/api/v1/tasks?workspace_id=ws_empty')) {
        taskFetchCount += 1
        return Promise.resolve(Response.json({ items: [] }))
      }
      return Promise.resolve(Response.json({ items: [] }))
    })
    globalThis.fetch = fetchMock as typeof fetch

    function WorkspaceHarness({ wsId }: { wsId: string }) {
      return (
        <StudioTheme>
          <MemoryRouter initialEntries={['/studio/image']}>
            <Routes>
              <Route element={<Outlet context={{ activeWorkspace: { id: wsId, name: wsId } }} />}>
                <Route path="/studio/image" element={<ImageStudioPage />} />
              </Route>
            </Routes>
          </MemoryRouter>
        </StudioTheme>
      )
    }

    const { rerender } = render(<WorkspaceHarness wsId="ws_1" />)
    await waitFor(() => expect(resolveSlowWs1).not.toBeNull())

    // Rapid switch to ws_2 before ws_1 settles
    rerender(<WorkspaceHarness wsId="ws_2" />)
    await waitFor(() => expect(screen.getByTestId('image-history-card-tsk_ws2_only')).toBeTruthy())

    // Late ws_1 response must NOT overwrite ws_2
    resolveSlowWs1!(
      Response.json({
        items: [
          {
            id: 'tsk_ws1_stale',
            idempotency_key: 'i1',
            user_id: 'u1',
            dept_id: 'd1',
            workspace_id: 'ws_1',
            slot_code: 'canvas.image_fast',
            status: 'succeeded',
            priority: 0,
            payload_json: { prompt: '旧空间晚返回', aspect_ratio: '16:9', resolution: '1K' },
            attempt: 1,
            max_attempts: 3,
            created_at: '',
            updated_at: '',
          },
        ],
      }),
    )
    await new Promise((r) => setTimeout(r, 30))
    expect(screen.queryByTestId('image-history-card-tsk_ws1_stale')).toBeNull()
    expect(screen.getByTestId('image-history-card-tsk_ws2_only')).toBeTruthy()

    // Changing model slot dropdown must NOT refetch history tasks
    const countBeforeModelSwitch = taskFetchCount
    const slotSelect = screen.getByLabelText('生成模型槽位')
    fireEvent.mouseDown(slotSelect)
    const hqOption = await screen.findByText(/model-hq/)
    fireEvent.click(hqOption)
    await new Promise((r) => setTimeout(r, 30))
    expect(taskFetchCount).toBe(countBeforeModelSwitch)

    // Switch to empty workspace clears history and shows empty state
    rerender(<WorkspaceHarness wsId="ws_empty" />)
    await waitFor(() => expect(screen.getByText('暂无图像探索记录')).toBeTruthy())
    expect(screen.queryByTestId('image-history-card-tsk_ws2_only')).toBeNull()
  })

  it('reuses full params, clears optional fields, and warns on incompatible params (BUG-08)', async () => {
    const tasks = [
      {
        id: 'tsk_full',
        idempotency_key: 'i_full',
        user_id: 'u1',
        dept_id: 'd1',
        workspace_id: 'ws_demo',
        slot_code: 'canvas.image_hq',
        status: 'succeeded',
        priority: 0,
        payload_json: {
          prompt: '完整参数主图',
          aspect_ratio: '16:9',
          resolution: '1k',
          extra: {
            negative_prompt: '禁止水印与模糊',
            seed: 9527,
            reference_urls: ['/api/v1/media/assets/ref1.png'],
            reference_versions: [2],
          },
        },
        result_json: { media_url: 'https://cdn.example.com/full.png' },
        attempt: 1,
        max_attempts: 3,
        created_at: '',
        updated_at: '',
      },
      {
        id: 'tsk_bad_ratio',
        idempotency_key: 'i_bad',
        user_id: 'u1',
        dept_id: 'd1',
        workspace_id: 'ws_demo',
        slot_code: 'canvas.image_hq',
        status: 'succeeded',
        priority: 0,
        payload_json: {
          params: {
            prompt: '旧比例任务',
            aspect_ratio: '21:9',
            resolution: '4K',
          },
        },
        result_json: { media_url: 'https://cdn.example.com/bad.png' },
        attempt: 1,
        max_attempts: 3,
        created_at: '',
        updated_at: '',
      },
    ]

    globalThis.fetch = vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input)
      if (url.endsWith('/api/v1/catalog/slots')) {
        return Response.json({
          items: [
            {
              binding: { slot_code: 'canvas.image_hq', display_name: 'HQ', modality: 'image_generation', candidate_capability_ids: [], updated_at: '' },
              model_code: 'qwen-image-3.0-pro',
              primary: {
                id: 'cap_hq',
                model_id: 'm_hq',
                modality: 'image_generation',
                enabled: true,
                capability_spec: { modality: 'image', aspectRatios: ['1:1', '16:9'], resolutions: ['1K', '2K'], maxReferenceImages: 2 },
                created_at: '',
                updated_at: '',
              },
            },
          ],
        })
      }
      if (url.includes('/api/v1/tasks')) {
        return Response.json({ items: tasks })
      }
      return Response.json({ items: [] })
    }) as typeof fetch

    renderImagePage()
    await waitFor(() => expect(screen.getByTestId('image-history-card-tsk_full')).toBeTruthy())

    const reuseButtons = screen.getAllByRole('button', { name: '复用参数' })
    // Index 0 is tsk_full card, index 1 is tsk_bad_ratio card
    fireEvent.click(reuseButtons[0])

    expect((screen.getByLabelText(/画面提示词/) as HTMLTextAreaElement).value).toBe('完整参数主图')
    expect((screen.getByLabelText(/反向提示词/) as HTMLInputElement).value).toBe('禁止水印与模糊')
    expect((screen.getByLabelText(/随机种子/) as HTMLInputElement).value).toBe('9527')
    expect(screen.getByText('ref1.png ×')).toBeTruthy()

    // Reuse record without optional fields and with unsupported ratio/resolution
    fireEvent.click(reuseButtons[1])
    expect((screen.getByLabelText(/画面提示词/) as HTMLTextAreaElement).value).toBe('旧比例任务')
    expect((screen.getByLabelText(/反向提示词/) as HTMLInputElement).value).toBe('')
    expect((screen.getByLabelText(/随机种子/) as HTMLInputElement).value).toBe('')
    expect(screen.queryByText('ref1.png ×')).toBeNull()
    expect(screen.getByTestId('image-reuse-warnings').textContent).toContain('21:9')
    expect(screen.getByTestId('image-reuse-warnings').textContent).toContain('4K')
    expect((screen.getByRole('button', { name: '生成图像' }) as HTMLButtonElement).disabled).toBe(true)
  })

  it('preserves user prompt edits when enhance finishes late and surfaces enhance failures', async () => {
    let resolvePoll: ((res: Response) => void) | null = null
    let mode: 'edit_race' | 'fail' = 'edit_race'

    globalThis.fetch = vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input)
      const method = (init?.method ?? 'GET').toUpperCase()
      if (url.endsWith('/api/v1/catalog/slots')) {
        return Promise.resolve(
          Response.json({
            items: [
              {
                binding: { slot_code: 'image.prompt_enhance', display_name: '增强', modality: 'text_chat', candidate_capability_ids: [], updated_at: '' },
                model_code: 'qwen-plus',
                primary: { id: 'cap_e', model_id: 'me', modality: 'text_chat', enabled: true, capability_spec: { modality: 'text_chat' }, created_at: '', updated_at: '' },
              },
            ],
          }),
        )
      }
      if (url.endsWith('/api/v1/tasks') && method === 'POST') {
        return Promise.resolve(
          Response.json(
            {
              id: mode === 'edit_race' ? 'tsk_enh_race' : 'tsk_enh_fail',
              idempotency_key: 'k',
              user_id: 'u1',
              dept_id: 'd1',
              workspace_id: 'ws_demo',
              slot_code: 'image.prompt_enhance',
              status: 'queued',
              priority: 0,
              payload_json: {},
              attempt: 0,
              max_attempts: 3,
              created_at: '',
              updated_at: '',
            },
            { status: 201 },
          ),
        )
      }
      if (url.endsWith('/api/v1/tasks/tsk_enh_race')) {
        return new Promise<Response>((resolve) => {
          resolvePoll = resolve
        })
      }
      if (url.endsWith('/api/v1/tasks/tsk_enh_fail')) {
        return Promise.resolve(
          Response.json({
            id: 'tsk_enh_fail',
            idempotency_key: 'k',
            user_id: 'u1',
            dept_id: 'd1',
            workspace_id: 'ws_demo',
            slot_code: 'image.prompt_enhance',
            status: 'failed',
            error_message: '上游文本模型超时',
            priority: 0,
            payload_json: {},
            attempt: 1,
            max_attempts: 3,
            created_at: '',
            updated_at: '',
          }),
        )
      }
      return Promise.resolve(Response.json({ items: [] }))
    }) as typeof fetch

    renderImagePage()
    await waitFor(() => expect(screen.getByRole('button', { name: '增强描述词' })).toBeTruthy())

    const promptBox = screen.getByLabelText(/画面提示词/) as HTMLTextAreaElement
    fireEvent.change(promptBox, { target: { value: '初始草稿' } })
    fireEvent.click(screen.getByRole('button', { name: '增强描述词' }))

    await waitFor(() => expect(resolvePoll).not.toBeNull(), { timeout: 2500 })
    // User edits prompt while enhance is still running
    fireEvent.change(promptBox, { target: { value: '用户手动补充后的提示词' } })

    resolvePoll!(
      Response.json({
        id: 'tsk_enh_race',
        idempotency_key: 'k',
        user_id: 'u1',
        dept_id: 'd1',
        workspace_id: 'ws_demo',
        slot_code: 'image.prompt_enhance',
        status: 'succeeded',
        priority: 0,
        payload_json: {},
        result_json: { enhanced_prompt: 'AI扩写版本' },
        attempt: 1,
        max_attempts: 3,
        created_at: '',
        updated_at: '',
      }),
    )

    await waitFor(() => expect(screen.getByTestId('image-pending-enhance-banner')).toBeTruthy())
    expect(promptBox.value).toBe('用户手动补充后的提示词')
    fireEvent.click(screen.getByRole('button', { name: '应用增强结果' }))
    expect(promptBox.value).toBe('AI扩写版本')

    // Failure case
    mode = 'fail'
    fireEvent.click(screen.getByRole('button', { name: /增强描述词/ }))
    await waitFor(() => expect(screen.getByText(/上游文本模型超时/)).toBeTruthy(), { timeout: 2500 })
    expect(promptBox.value).toBe('AI扩写版本')
  })
})
