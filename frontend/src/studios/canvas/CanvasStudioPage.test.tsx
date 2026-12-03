import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter, Outlet, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { STUDIO_ASSET_DRAG_MIME } from '../../asset-drawer/AssetDrawer'
import { StudioTheme } from '../../design-system/StudioTheme'
import { CanvasStudioPage } from './CanvasStudioPage'

function renderCanvasPage() {
  return render(
    <StudioTheme>
      <MemoryRouter initialEntries={['/studio/canvas']}>
        <Routes>
          <Route element={<Outlet context={{ activeWorkspace: { id: 'ws_demo', name: 'Demo' } }} />}>
            <Route path="/studio/canvas" element={<CanvasStudioPage />} />
          </Route>
        </Routes>
      </MemoryRouter>
    </StudioTheme>,
  )
}

describe('CanvasStudioPage', () => {
  const originalFetch = globalThis.fetch

  beforeEach(() => {
    vi.restoreAllMocks()
  })

  afterEach(() => {
    globalThis.fetch = originalFetch
  })

  it('loads board, triggers multi-model compare, edits poster layers, and accepts AssetDrawer drops', async () => {
    const OriginalImage = globalThis.Image
    globalThis.Image = class MockImage {
      onload: (() => void) | null = null
      onerror: (() => void) | null = null
      set src(_val: string) {
        queueMicrotask(() => this.onload?.())
      }
    } as unknown as typeof Image

    try {
      const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const url = String(input)
        const method = (init?.method ?? 'GET').toUpperCase()

        if (url.endsWith('/api/v1/catalog/slots') && method === 'GET') {
          return Response.json({
            items: [
              {
                binding: { slot_code: 'canvas.image_fast', display_name: '快速生图', modality: 'image_generation', candidate_capability_ids: [], updated_at: '' },
                model_code: 'qwen-image-3.0-pro',
                primary: { id: 'cap_fast', model_id: 'm1', modality: 'image_generation', enabled: true, capability_spec: { modality: 'image', aspectRatios: ['16:9', '1:1'], resolutions: ['1K', '2K'], maxReferenceImages: 2 }, created_at: '', updated_at: '' },
              },
              {
                binding: { slot_code: 'canvas.image_hq', display_name: '高清主图', modality: 'image_generation', candidate_capability_ids: [], updated_at: '' },
                model_code: 'seedream-3.0',
                primary: { id: 'cap_hq', model_id: 'm2', modality: 'image_generation', enabled: true, capability_spec: { modality: 'image', aspectRatios: ['16:9', '9:16'], resolutions: ['1K'], maxReferenceImages: 1 }, created_at: '', updated_at: '' },
              },
            ],
          })
        }
        if (url.endsWith('/api/v1/canvas/boards?workspace_id=ws_demo') && method === 'GET') {
          return Response.json({
            items: [
              {
                id: 'board_1',
                workspace_id: 'ws_demo',
                owner_user_id: 'u1',
                dept_id: 'd1',
                title: '主视觉画板',
                viewport_json: { x: 0, y: 0, zoom: 1 },
                created_at: '',
                updated_at: '',
              },
            ],
          })
        }
        if (url.endsWith('/api/v1/canvas/boards/board_1') && method === 'GET') {
          return Response.json({
            board: {
              id: 'board_1',
              workspace_id: 'ws_demo',
              owner_user_id: 'u1',
              dept_id: 'd1',
              title: '主视觉画板',
              viewport_json: { x: 0, y: 0, zoom: 1 },
              created_at: '',
              updated_at: '',
            },
            nodes: [
              {
                id: 'node_poster',
                board_id: 'board_1',
                node_type: 'poster_composer',
                title: '春季海报合成',
                pos_x: 120,
                pos_y: 80,
                width: 300,
                height: 220,
                locked: false,
                data_json: {
                  original_asset_url: 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==',
                  layers: [
                    {
                      id: 'l1',
                      kind: 'text',
                      text: '品牌主标题',
                      x: 20,
                      y: 20,
                      width: 240,
                      height: 40,
                      font_size: 28,
                      color: '#ffffff',
                      locked: false,
                      z_index: 1,
                    },
                  ],
                },
                created_at: '',
                updated_at: '',
              },
            ],
            edges: [],
          })
        }
        if (url.endsWith('/api/v1/canvas/boards/board_1/generate') && method === 'POST') {
          return Response.json(
            {
              task_ids: ['task_1', 'task_2'],
              nodes: [
                {
                  id: 'node_gen_1',
                  board_id: 'board_1',
                  node_type: 'image_artboard',
                  title: 'qwen-image-3.0-pro #1',
                  pos_x: 220,
                  pos_y: 220,
                  width: 280,
                  height: 220,
                  locked: false,
                  data_json: {
                    task_id: 'task_1',
                    slot_code: 'canvas.image_fast',
                    status: 'succeeded',
                    asset_url: 'https://cdn.example.com/renders/gen_1.png',
                  },
                  created_at: '',
                  updated_at: '',
                },
              ],
              edges: [],
            },
            { status: 201 },
          )
        }
        if (url.endsWith('/api/v1/canvas/boards/board_1/nodes') && method === 'POST') {
          const parsed = JSON.parse(String(init?.body ?? '{}')) as { node_type?: string }
          if (parsed.node_type === 'sticky_note') {
            return Response.json(
              {
                id: 'node_sticky_1',
                board_id: 'board_1',
                node_type: 'sticky_note',
                title: '便签',
                pos_x: 100,
                pos_y: 100,
                width: 240,
                height: 160,
                locked: false,
                data_json: { text: '' },
                created_at: '',
                updated_at: '',
              },
              { status: 201 },
            )
          }
          return Response.json(
            {
              id: 'node_drop_1',
              board_id: 'board_1',
              node_type: 'image_artboard',
              title: '品牌主Logo',
              pos_x: 100,
              pos_y: 100,
              width: 280,
              height: 200,
              locked: false,
              data_json: { asset_id: 'asset_logo', asset_name: '品牌主Logo' },
              created_at: '',
              updated_at: '',
            },
            { status: 201 },
          )
        }
        if (url.endsWith('/api/v1/canvas/boards/board_1/nodes/node_poster/layers') && method === 'PUT') {
          const parsed = JSON.parse(String(init?.body ?? '{}'))
          return Response.json({
            id: 'node_poster',
            board_id: 'board_1',
            node_type: 'poster_composer',
            title: '春季海报合成',
            pos_x: 120,
            pos_y: 80,
            width: 300,
            height: 220,
            locked: false,
            data_json: {
              original_asset_url: 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==',
              layers: parsed.layers,
            },
            created_at: '',
            updated_at: '',
          })
        }
        if (url.endsWith('/api/v1/canvas/boards/board_1/nodes/node_gen_1/inpaint') && method === 'POST') {
          return Response.json({ task_id: 'task_inpaint_77' }, { status: 201 })
        }
        return Response.json({})
      })

      globalThis.fetch = fetchMock as typeof fetch
      renderCanvasPage()

      await waitFor(() => expect(screen.getByText('春季海报合成')).toBeTruthy())
      expect(screen.getByTestId('canvas-wire-bar')).toBeTruthy()
      expect(screen.getByTestId('canvas-quick-add-dock')).toBeTruthy()
      fireEvent.click(screen.getByRole('button', { name: '+ 便签' }))
      await waitFor(() =>
        expect(fetchMock).toHaveBeenCalledWith(
          expect.stringContaining('/api/v1/canvas/boards/board_1/nodes'),
          expect.objectContaining({ method: 'POST' }),
        ),
      )

      const promptInput = screen.getByLabelText('多模型并发生成提示词')
      fireEvent.change(promptInput, { target: { value: '极简银色金属科技产品海报' } })
      fireEvent.click(screen.getByRole('button', { name: '并发生成对比' }))

      await waitFor(() => expect(screen.getByText(/已并发下发模型对比任务/)).toBeTruthy())
      // Verify BUG-01 canonical uppercase resolution & idempotency key sent
      const genCall = fetchMock.mock.calls.find(
        ([u, o]) => String(u).endsWith('/generate') && (o?.method ?? 'GET') === 'POST',
      )
      const genBody = JSON.parse(String(genCall?.[1]?.body ?? '{}'))
      expect(genBody.resolution).toBe('1K')
      expect(genBody.idempotency_key).toBeTruthy()

      // Open MaskInpaintModal from generated artboard node and submit mask inpaint
      const inpaintBtn = await waitFor(() => screen.getByRole('button', { name: '局部重绘' }))
      fireEvent.click(inpaintBtn)
      const mask = await screen.findByTestId('inpaint-mask-canvas')
      const form = screen.getByRole('dialog')
      const image = form.querySelector('img')!
      Object.defineProperties(image, { naturalWidth: { value: 1344 }, naturalHeight: { value: 768 } })
      const context = {
        clearRect: vi.fn(), beginPath: vi.fn(), arc: vi.fn(), fill: vi.fn(),
        getImageData: vi.fn(() => ({ data: new Uint8ClampedArray([255, 255, 255, 255]) })),
        putImageData: vi.fn(),
      } as unknown as CanvasRenderingContext2D
      const getContext = vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(context)
      const dataURLSpy = vi.spyOn(HTMLCanvasElement.prototype, 'toDataURL').mockReturnValue('data:image/png;base64,cG5n')
      const submit = screen.getByRole('button', { name: '提交局部重绘' })
      expect(submit).toHaveProperty('disabled', true)
      fireEvent.load(image)
      fireEvent.pointerDown(mask, { clientX: 90, clientY: 60, pointerId: 1 })
      fireEvent.change(screen.getByLabelText('重绘提示词'), { target: { value: '细化水面倒影' } })
      fireEvent.click(submit)
      await waitFor(() =>
        expect(fetchMock).toHaveBeenCalledWith(
          expect.stringContaining('/nodes/node_gen_1/inpaint'),
          expect.objectContaining({
            method: 'POST',
            body: expect.stringContaining('"mask_data":"data:image/png;base64'),
          }),
        ),
      )

      getContext.mockRestore()
      dataURLSpy.mockRestore()

      // Drag & Drop from AssetDrawer
      const dropZone = screen.getByTestId('canvas-drop-zone')
      fireEvent.drop(dropZone, {
        clientX: 180,
        clientY: 160,
        dataTransfer: {
          types: [STUDIO_ASSET_DRAG_MIME],
          getData: (mime: string) =>
            mime === STUDIO_ASSET_DRAG_MIME
              ? JSON.stringify({
                  id: 'asset_logo',
                  name: '品牌主Logo',
                  kind: 'image',
                  scope: 'dept',
                  media_url: 'https://cdn.example.com/assets/logo.png',
                  locked_version: 2,
                })
              : '',
        },
      })

      await waitFor(() => expect(screen.getByText(/已从左侧资产抽屉拖入画布/)).toBeTruthy())

      // Non-destructive poster layer edit & composite PNG export
      fireEvent.click(screen.getByText('编辑海报图层'))
      await waitFor(() => expect(screen.getByText(/已锁定原始底图/)).toBeTruthy())
      fireEvent.click(screen.getByRole('button', { name: '下载合成 PNG' }))
      await waitFor(() => expect(screen.getByText(/已导出合成海报 PNG/)).toBeTruthy())
      fireEvent.click(screen.getByRole('button', { name: '保存图层结构' }))
      await waitFor(() =>
        expect(fetchMock).toHaveBeenCalledWith(
          expect.stringContaining('/nodes/node_poster/layers'),
          expect.objectContaining({ method: 'PUT' }),
        ),
      )
    } finally {
      globalThis.Image = OriginalImage
    }
  }, 15000)

  it('deletes poster node persistently and shows error when poster base asset fails to load (BUG-06, BUG-09)', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input)
      const method = (init?.method ?? 'GET').toUpperCase()
      if (url.endsWith('/api/v1/catalog/slots')) {
        return Response.json({ items: [] })
      }
      if (url.endsWith('/api/v1/canvas/boards?workspace_id=ws_demo')) {
        return Response.json({
          items: [
            { id: 'board_p', workspace_id: 'ws_demo', owner_user_id: 'u1', dept_id: 'd1', title: 'P', viewport_json: { x: 0, y: 0, zoom: 1 }, created_at: '', updated_at: '' },
          ],
        })
      }
      if (url.endsWith('/api/v1/canvas/boards/board_p') && method === 'GET') {
        return Response.json({
          board: { id: 'board_p', workspace_id: 'ws_demo', owner_user_id: 'u1', dept_id: 'd1', title: 'P', viewport_json: { x: 0, y: 0, zoom: 1 }, created_at: '', updated_at: '' },
          nodes: [
            {
              id: 'node_poster_bad',
              board_id: 'board_p',
              node_type: 'poster_composer',
              title: '无效底图海报',
              pos_x: 100,
              pos_y: 80,
              width: 300,
              height: 220,
              locked: false,
              data_json: { original_asset_url: 's3://studio/assets/missing.png', layers: [] },
              created_at: '',
              updated_at: '',
            },
          ],
          edges: [],
        })
      }
      if (url.endsWith('/api/v1/canvas/boards/board_p/nodes/node_poster_bad') && method === 'DELETE') {
        return Response.json({ deleted: true, id: 'node_poster_bad' })
      }
      return Response.json({})
    })
    globalThis.fetch = fetchMock as typeof fetch
    renderCanvasPage()

    await waitFor(() => expect(screen.getByText('无效底图海报')).toBeTruthy())
    fireEvent.click(screen.getByText('编辑海报图层'))
    await waitFor(() => expect(screen.getByRole('button', { name: '下载合成 PNG' })).toBeTruthy())
    fireEvent.click(screen.getByRole('button', { name: '下载合成 PNG' }))
    await waitFor(() => expect(screen.getByText(/海报素材地址不可在浏览器读取/)).toBeTruthy())
    fireEvent.click(screen.getByRole('button', { name: '关闭' }))

    fireEvent.click(screen.getByTestId('poster-delete-node_poster_bad'))
    await waitFor(() => expect(screen.queryByText('无效底图海报')).toBeNull())
    expect(fetchMock).toHaveBeenCalledWith(
      expect.stringContaining('/nodes/node_poster_bad'),
      expect.objectContaining({ method: 'DELETE' }),
    )
  })

  it('shows board placeholder when empty and creates a default board via empty-state action', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input)
      const method = (init?.method ?? 'GET').toUpperCase()
      if (url.endsWith('/api/v1/canvas/boards?workspace_id=ws_demo') && method === 'GET') {
        return Response.json({ items: [] })
      }
      if (url.endsWith('/api/v1/canvas/boards') && method === 'POST') {
        return Response.json(
          {
            id: 'board_default',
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
      if (url.endsWith('/api/v1/canvas/boards/board_default') && method === 'GET') {
        return Response.json({
          board: {
            id: 'board_default',
            workspace_id: 'ws_demo',
            owner_user_id: 'u1',
            dept_id: 'd1',
            title: '默认创作画板',
            viewport_json: { x: 0, y: 0, zoom: 1 },
            created_at: '',
            updated_at: '',
          },
          nodes: [],
          edges: [],
        })
      }
      return Response.json({})
    })
    globalThis.fetch = fetchMock as typeof fetch
    renderCanvasPage()

    await waitFor(() => expect(screen.getByText('暂无画板，请先新建')).toBeTruthy())
    fireEvent.click(screen.getByRole('button', { name: '新建默认画板' }))
    await waitFor(() => expect(screen.getByTestId('canvas-wire-bar')).toBeTruthy())
  })
})
