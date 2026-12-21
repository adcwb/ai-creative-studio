import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import { StudioTheme } from '../../design-system/StudioTheme'
import { WorkflowsStudioPage } from './WorkflowsStudioPage'

describe('WorkflowsStudioPage', () => {
  it('applies a built-in template and runs the real multi-step workflow pipeline', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input)
      if (url.endsWith('/api/v1/copilot/runs') && init?.method === 'POST') {
        return new Response(
          'event: run_summary\ndata: {"id":"run_wf_1","output_text":"开场文案\\n卖点文案"}\n\n',
          { status: 200, headers: { 'Content-Type': 'text/event-stream' } },
        )
      }
      if (url.includes('/api/v1/catalog/slots')) {
        return new Response(
          JSON.stringify({
            items: [{ async_supported: true, model_code: 'wanx', binding: { slot_code: 'image.hero_render', modality: 'image_generation' } }],
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        )
      }
      if (url.endsWith('/api/v1/tasks') && init?.method === 'POST') {
        return new Response(JSON.stringify({ id: 'tsk_wf_img_1' }), {
          status: 201,
          headers: { 'Content-Type': 'application/json' },
        })
      }
      if (url.includes('/api/v1/audio/voices')) {
        return new Response(JSON.stringify({ items: [{ id: 'voice_corp_narrator' }] }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        })
      }
      if (url.endsWith('/api/v1/audio/dubbing') && init?.method === 'POST') {
        return new Response(JSON.stringify({ id: 'dub_wf_1', title: '电商主视觉棚拍 · 配音' }), {
          status: 201,
          headers: { 'Content-Type': 'application/json' },
        })
      }
      if (url.endsWith('/api/v1/editor/projects') && init?.method === 'POST') {
        return new Response(JSON.stringify({ id: 'ed_wf_1', title: '电商主视觉棚拍 · 剪辑' }), {
          status: 201,
          headers: { 'Content-Type': 'application/json' },
        })
      }
      return new Response(JSON.stringify({ items: [] }), { status: 200, headers: { 'Content-Type': 'application/json' } })
    })
    vi.stubGlobal('fetch', fetchMock)

    render(
      <StudioTheme>
        <MemoryRouter>
          <WorkflowsStudioPage />
        </MemoryRouter>
      </StudioTheme>,
    )

    fireEvent.click(screen.getAllByRole('button', { name: '应用模板' })[0])
    await waitFor(() => expect(screen.getByRole('button', { name: '一键执行工作流' })).toBeTruthy())
    fireEvent.click(screen.getByRole('button', { name: '一键执行工作流' }))

    await waitFor(() => expect(screen.getByText('自动化工作流执行完成')).toBeTruthy())
    expect(screen.getByText(/tsk_wf_img_1/)).toBeTruthy()
  })
})
