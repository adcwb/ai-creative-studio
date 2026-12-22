import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import { StudioTheme } from '../../design-system/StudioTheme'
import { CopywritingStudioPage } from './CopywritingStudioPage'

describe('CopywritingStudioPage', () => {
  it('generates copy via copilot run and creates a dubbing project', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input)
      if (url.endsWith('/api/v1/copilot/runs') && init?.method === 'POST') {
        const sse =
          'event: run_summary\ndata: {"id":"run_copy_1","output_text":"第一句开场白\\n第二句产品卖点"}\n\n'
        return new Response(sse, {
          status: 200,
          headers: { 'Content-Type': 'text/event-stream' },
        })
      }
      if (url.includes('/api/v1/audio/voices')) {
        return new Response(JSON.stringify({ items: [{ id: 'voice_corp_narrator' }] }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        })
      }
      if (url.endsWith('/api/v1/copywriting/drafts') && init?.method === 'POST') {
        const body = JSON.parse(String(init?.body ?? '{}')) as Record<string, unknown>
        return new Response(JSON.stringify({ id: 'cyd_1', ...body }), {
          status: 201,
          headers: { 'Content-Type': 'application/json' },
        })
      }
      if (url.endsWith('/api/v1/audio/dubbing') && init?.method === 'POST') {
        return new Response(JSON.stringify({ id: 'dub_copy_1' }), {
          status: 201,
          headers: { 'Content-Type': 'application/json' },
        })
      }
      return new Response(JSON.stringify({ items: [] }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      })
    })
    vi.stubGlobal('fetch', fetchMock)

    render(
      <StudioTheme>
        <MemoryRouter initialEntries={['/studio/copywriting']}>
          <Routes>
            <Route path="/studio/copywriting" element={<CopywritingStudioPage />} />
            <Route path="/studio/audio" element={<div data-testid="audio-landing" />} />
          </Routes>
        </MemoryRouter>
      </StudioTheme>,
    )

    fireEvent.change(screen.getByLabelText(/主题或产品信息/), { target: { value: '轻量化降噪耳机' } })
    fireEvent.click(screen.getByRole('button', { name: '生成文案' }))
    await waitFor(() => expect((screen.getByLabelText('文案正文') as HTMLTextAreaElement).value).toContain('第一句开场白'))

    fireEvent.click(screen.getByRole('button', { name: '送入配音' }))
    await waitFor(() => expect(screen.getByTestId('audio-landing')).toBeTruthy())
    const dubCall = fetchMock.mock.calls.find(([u, opt]) => String(u).endsWith('/api/v1/audio/dubbing') && opt?.method === 'POST')
    expect(dubCall).toBeTruthy()
    const payload = JSON.parse(String(dubCall?.[1]?.body ?? '{}'))
    expect(payload.lines_json.length).toBe(2)
  })
})
