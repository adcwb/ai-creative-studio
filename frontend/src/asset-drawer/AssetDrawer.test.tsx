import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { StudioTheme } from '../design-system/StudioTheme'
import { useShellStore } from '../stores/shell'
import { AssetDrawer } from './AssetDrawer'

describe('AssetDrawer resumable upload, retry, delete, and legacy badge', () => {
  afterEach(() => {
    vi.restoreAllMocks()
    useShellStore.setState({ assetDrawerOpen: false })
  })

  it('uploads file with retry resume on transient part error, renders thumbnail/legacy badge, and deletes asset', async () => {
    useShellStore.setState({ assetDrawerOpen: true })
    let partAttempts = 0
    let deleted = false
    const assets: Array<Record<string, unknown>> = [
      {
        id: 'ast_legacy',
        workspace_id: 'ws_demo',
        owner_user_id: 'u1',
        dept_id: 'd1',
        scope_level: 1,
        scope: 'self',
        kind: 'image',
        name: '旧版图资产',
        media_url: 's3://studio/legacy/old.png',
        locked_version: 1,
        created_at: '',
        updated_at: '',
      },
    ]

    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = typeof input === 'string' ? input : input.toString()
      const method = (init?.method ?? 'GET').toUpperCase()

      if (url.includes('/api/v1/assets?workspace_id=ws_demo') && method === 'GET') {
        return Response.json({ items: deleted ? [] : assets })
      }
      if (url.endsWith('/api/v1/assets/uploads') && method === 'POST') {
        return Response.json(
          {
            session: {
              id: 'upl_1',
              workspace_id: 'ws_demo',
              owner_user_id: 'u1',
              scope_level: 1,
              scope: 'self',
              asset_kind: 'image',
              asset_name: '品牌海报',
              filename: 'brand.png',
              content_type: 'image/png',
              total_size: 8,
              chunk_size: 8,
              total_parts: 1,
              storage_key: 'uploads/ws_demo/upl_1',
              status: 'uploading',
              created_at: '',
              updated_at: '',
            },
            uploaded_parts: [],
          },
          { status: 201 },
        )
      }
      if (url.endsWith('/api/v1/assets/uploads/upl_1/parts/1') && method === 'PUT') {
        partAttempts += 1
        if (partAttempts <= 3) {
          return Response.json({ error: { code: 'storage_error', message: '临时分片中断' } }, { status: 500 })
        }
        return Response.json({
          upload_id: 'upl_1',
          part_number: 1,
          byte_offset: 0,
          size_bytes: 8,
          storage_key: 'uploads/ws_demo/upl_1/part_00001',
          created_at: '',
        })
      }
      if (url.endsWith('/api/v1/assets/uploads/upl_1') && method === 'GET') {
        return Response.json({
          session: {
            id: 'upl_1',
            workspace_id: 'ws_demo',
            owner_user_id: 'u1',
            scope_level: 1,
            scope: 'self',
            asset_kind: 'image',
            asset_name: '品牌海报',
            filename: 'brand.png',
            content_type: 'image/png',
            total_size: 8,
            chunk_size: 8,
            total_parts: 1,
            storage_key: 'uploads/ws_demo/upl_1',
            status: 'uploading',
            created_at: '',
            updated_at: '',
          },
          uploaded_parts: [],
        })
      }
      if (url.endsWith('/api/v1/assets/uploads/upl_1/complete') && method === 'POST') {
        const created = {
          id: 'ast_new_1',
          workspace_id: 'ws_demo',
          owner_user_id: 'u1',
          dept_id: 'd1',
          scope_level: 1,
          scope: 'self',
          kind: 'image',
          name: '品牌海报',
          media_url: '/api/v1/media/assets/ws_demo/ast_new_1/v1.png',
          locked_version: 1,
          created_at: '',
          updated_at: '',
        }
        assets.unshift(created)
        return Response.json(created, { status: 201 })
      }
      if (url.endsWith('/api/v1/assets/ast_new_1') && method === 'DELETE') {
        deleted = true
        const idx = assets.findIndex((a) => a.id === 'ast_new_1')
        if (idx >= 0) assets.splice(idx, 1)
        return Response.json({ deleted: true })
      }
      return Response.json({})
    })

    globalThis.fetch = fetchMock as typeof fetch
    render(
      <StudioTheme>
        <AssetDrawer workspaceId="ws_demo" />
      </StudioTheme>,
    )

    await waitFor(() => expect(screen.getByText('旧版图资产')).toBeTruthy())
    expect(screen.getByText('s3://')).toBeTruthy()

    const fileInput = screen.getByTestId('asset-drawer-upload-input') as HTMLInputElement
    const file = new File([new Uint8Array([137, 80, 78, 71, 13, 10, 26, 10])], 'brand.png', {
      type: 'image/png',
    })
    fireEvent.change(fileInput, { target: { files: [file] } })

    // First attempt fails after internal retries -> Retry button appears
    await waitFor(() => expect(screen.getByRole('button', { name: '断点重试' })).toBeTruthy(), {
      timeout: 5000,
    })

    // Click Retry -> resumes session upl_1 and completes
    fireEvent.click(screen.getByRole('button', { name: '断点重试' }))
    await waitFor(() => expect(screen.getByText('品牌海报')).toBeTruthy())
    expect(screen.getByAltText('品牌海报')).toBeTruthy()

    // Delete newly uploaded asset
    fireEvent.click(screen.getByRole('button', { name: '删除资产 品牌海报' }))
    await waitFor(() => expect(screen.queryByText('品牌海报')).toBeNull())
  }, 15000)
})
