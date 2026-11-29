import { render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AssetDrawer } from '../asset-drawer/AssetDrawer'
import { StudioTheme } from '../design-system/StudioTheme'
import { useShellStore } from '../stores/shell'
import { CapabilityInspector } from './CapabilityInspector'

describe('CapabilityInspector & live AssetDrawer', () => {
  const originalFetch = globalThis.fetch

  beforeEach(() => {
    vi.restoreAllMocks()
    useShellStore.setState({ assetDrawerOpen: true })
  })

  afterEach(() => {
    globalThis.fetch = originalFetch
  })

  it('renders dynamic aspect ratios and maxReferenceImages from /api/v1/catalog/slots and loads /api/v1/assets', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input)
      if (url.endsWith('/api/v1/catalog/slots')) {
        return Response.json({
          items: [
            {
              binding: {
                slot_code: 'canvas.default_image',
                display_name: '默认生图槽位',
                modality: 'image_generation',
                candidate_capability_ids: [],
                updated_at: '',
              },
              provider_code: 'ark',
              model_code: 'seedream-3.0',
              primary: {
                id: 'cap_1',
                model_id: 'm1',
                modality: 'image_generation',
                enabled: true,
                created_at: '',
                updated_at: '',
                capability_spec: {
                  modality: 'image_generation',
                  aspectRatios: ['1:1', '16:9'],
                  resolutions: ['1K', '2K'],
                  maxReferenceImages: 2,
                  supportsInpaintMask: true,
                },
              },
            },
          ],
        })
      }
      if (url.includes('/api/v1/assets')) {
        return Response.json({
          items: [
            {
              id: 'ast_1',
              workspace_id: 'ws_demo',
              owner_user_id: 'u1',
              dept_id: 'd1',
              scope_level: 2,
              scope: 'group',
              kind: 'brand',
              name: '双十一品牌主标',
              media_url: 's3://studio/brand/logo.png',
              locked_version: 1,
              created_at: '',
              updated_at: '',
            },
          ],
        })
      }
      return Response.json({ items: [] })
    })

    globalThis.fetch = fetchMock as typeof fetch
    render(
      <StudioTheme>
        <CapabilityInspector studioDomain="canvas" />
        <AssetDrawer workspaceId="ws_demo" />
      </StudioTheme>,
    )

    await waitFor(() => expect(screen.getByText('16:9')).toBeTruthy())
    expect(screen.queryByText('9:16')).toBeNull()
    expect(screen.getByText('参考图上限: 2')).toBeTruthy()
    expect(screen.getByText('支持蒙版局部重绘')).toBeTruthy()
    await waitFor(() => expect(screen.getByText('双十一品牌主标')).toBeTruthy())
  })
})
