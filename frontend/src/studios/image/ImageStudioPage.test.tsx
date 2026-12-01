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
      if (url.endsWith('/api/v1/tasks') && method === 'GET') {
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

    await waitFor(() => expect(screen.getByText('tsk_img_101')).toBeTruthy())
    expect(fetchMock).toHaveBeenCalledWith(
      expect.stringContaining('/api/v1/tasks'),
      expect.objectContaining({ method: 'POST' }),
    )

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
})
