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
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input)
      const method = (init?.method ?? 'GET').toUpperCase()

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
                original_asset_url: 's3://studio/assets/poster-clean.png',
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
                title: 'Flux / SDXL',
                pos_x: 220,
                pos_y: 220,
                width: 280,
                height: 220,
                locked: false,
                data_json: {
                  task_id: 'task_1',
                  slot_code: 'canvas.image_fast',
                  status: 'queued',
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
            original_asset_url: 's3://studio/assets/poster-clean.png',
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

    // Open MaskInpaintModal from generated artboard node and submit mask inpaint
    const inpaintBtn = await waitFor(() => screen.getByRole('button', { name: '局部重绘' }))
    fireEvent.click(inpaintBtn)
    await waitFor(() => expect(screen.getByTestId('inpaint-mask-canvas')).toBeTruthy())
    fireEvent.click(screen.getByRole('button', { name: '提交局部重绘' }))
    await waitFor(() =>
      expect(fetchMock).toHaveBeenCalledWith(
        expect.stringContaining('/nodes/node_gen_1/inpaint'),
        expect.objectContaining({
          method: 'POST',
          body: expect.stringContaining('"mask_data":"data:image/png;base64'),
        }),
      ),
    )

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

    await waitFor(() => expect(screen.getByText(/已从右侧资产抽屉拖入画布/)).toBeTruthy())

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
  }, 15000)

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
