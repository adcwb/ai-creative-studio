import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import { StudioTheme } from '../../design-system/StudioTheme'
import { DeliveryCenterPage } from './DeliveryCenterPage'

describe('DeliveryCenterPage', () => {
  it('aggregates finished editor renders, tasks, and library assets with integrity tags', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input)
      if (url.includes('/api/v1/editor/projects')) {
        return new Response(
          JSON.stringify({
            items: [{ id: 'ed_1', title: '宣传片成片', last_render_url: '/api/v1/media/outputs/ed_1.mp4', updated_at: '2026-12-21T00:00:00Z' }],
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        )
      }
      if (url.includes('/api/v1/tasks')) {
        return new Response(
          JSON.stringify({
            items: [{ id: 'tsk_img_1', slot_code: 'image.hero_render', status: 'succeeded', result_json: { media_url: '/api/v1/media/outputs/img_1.png' }, payload_json: { params: { prompt: '主视觉海报' } }, created_at: '2026-12-21T00:00:00Z' }],
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        )
      }
      if (url.includes('/api/v1/assets')) {
        return new Response(
          JSON.stringify({ items: [{ id: 'ast_1', kind: 'audio', name: '旧版配音', media_url: 's3://legacy/voice.wav', updated_at: '2026-12-21T00:00:00Z' }] }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        )
      }
      return new Response(JSON.stringify({ items: [] }), { status: 200, headers: { 'Content-Type': 'application/json' } })
    })
    vi.stubGlobal('fetch', fetchMock)

    render(
      <StudioTheme>
        <MemoryRouter>
          <DeliveryCenterPage />
        </MemoryRouter>
      </StudioTheme>,
    )

    await waitFor(() => expect(screen.getByText('宣传片成片')).toBeTruthy())
    expect(screen.getByText('主视觉海报')).toBeTruthy()
    expect(screen.getByText('旧版配音')).toBeTruthy()
    expect(screen.getAllByText('可交付').length).toBe(2)
    expect(screen.getByText('旧版外链')).toBeTruthy()

    fireEvent.click(screen.getByText('成片视频'))
    expect(screen.getByText('宣传片成片')).toBeTruthy()
    expect(screen.queryByText('主视觉海报')).toBeNull()
  })

  it('deletes editor, task, and asset deliverables with confirmation', async () => {
    const calls: Array<{ method: string; url: string }> = []
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input)
      const method = (init?.method ?? 'GET').toUpperCase()
      calls.push({ method, url })
      if (method === 'DELETE') {
        return new Response(JSON.stringify({ deleted: true }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        })
      }
      if (url.includes('/api/v1/editor/projects')) {
        return new Response(
          JSON.stringify({
            items: [{ id: 'ed_1', title: '宣传片成片', last_render_url: '/api/v1/media/outputs/ed_1.mp4', updated_at: '2026-12-21T00:00:00Z' }],
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        )
      }
      if (url.includes('/api/v1/tasks')) {
        return new Response(
          JSON.stringify({
            items: [{ id: 'tsk_img_1', slot_code: 'image.hero_render', status: 'succeeded', result_json: { media_url: '/api/v1/media/outputs/img_1.png' }, payload_json: { params: { prompt: '主视觉海报' } }, created_at: '2026-12-21T00:00:00Z' }],
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        )
      }
      if (url.includes('/api/v1/assets')) {
        return new Response(
          JSON.stringify({ items: [{ id: 'ast_1', kind: 'audio', name: '旧版配音', media_url: 's3://legacy/voice.wav', updated_at: '2026-12-21T00:00:00Z' }] }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        )
      }
      return new Response(JSON.stringify({ items: [] }), { status: 200, headers: { 'Content-Type': 'application/json' } })
    })
    vi.stubGlobal('fetch', fetchMock)

    render(
      <StudioTheme>
        <MemoryRouter>
          <DeliveryCenterPage />
        </MemoryRouter>
      </StudioTheme>,
    )

    await waitFor(() => expect(screen.getByText('宣传片成片')).toBeTruthy())

    // Delete editor project (first card)
    fireEvent.click(screen.getAllByRole('button', { name: '删除' })[0])
    fireEvent.click(screen.getByRole('button', { name: '确认删除' }))
    await waitFor(() => expect(screen.queryByText('宣传片成片')).toBeNull())
    expect(calls.some((c) => c.method === 'DELETE' && c.url.includes('/api/v1/editor/projects/ed_1'))).toBe(true)

    // Delete task deliverable (now first card)
    fireEvent.click(screen.getAllByRole('button', { name: '删除' })[0])
    fireEvent.click(screen.getByRole('button', { name: '确认删除' }))
    await waitFor(() => expect(screen.queryByText('主视觉海报')).toBeNull())
    expect(calls.some((c) => c.method === 'DELETE' && c.url.includes('/api/v1/tasks/tsk_img_1'))).toBe(true)

    // Delete library asset (last remaining card)
    fireEvent.click(screen.getAllByRole('button', { name: '删除' })[0])
    fireEvent.click(screen.getByRole('button', { name: '确认删除' }))
    await waitFor(() => expect(screen.queryByText('旧版配音')).toBeNull())
    expect(calls.some((c) => c.method === 'DELETE' && c.url.includes('/api/v1/assets/ast_1'))).toBe(true)
  })
})
