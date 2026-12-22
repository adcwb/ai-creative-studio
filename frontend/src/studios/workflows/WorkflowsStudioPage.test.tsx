import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import { StudioTheme } from '../../design-system/StudioTheme'
import { WorkflowsStudioPage } from './WorkflowsStudioPage'

describe('WorkflowsStudioPage', () => {
  it('applies a built-in template and submits a durable background workflow run', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input)
      if (url.endsWith('/api/v1/workflows/runs') && init?.method === 'POST') {
        const body = JSON.parse(String(init?.body ?? '{}')) as { title: string; brief: string; aspect_ratio: string; steps: string[] }
        return new Response(
          JSON.stringify({
            id: 'wfr_1',
            workspace_id: 'ws_default',
            owner_user_id: 'u_1',
            title: body.title,
            brief: body.brief,
            aspect_ratio: body.aspect_ratio,
            status: 'succeeded',
            steps: body.steps.map((key) => ({ key, label: key, enabled: true, status: 'succeeded' })),
            result: { editor_project_id: 'ed_wf_1' },
            created_at: '',
            updated_at: '',
          }),
          { status: 201, headers: { 'Content-Type': 'application/json' } },
        )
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
    await waitFor(() => expect(screen.getByRole('button', { name: '提交后台工作流' })).toBeTruthy())
    fireEvent.click(screen.getByRole('button', { name: '提交后台工作流' }))

    await waitFor(() => expect(screen.getByText('工作流已提交至后台队列执行')).toBeTruthy())
    expect(screen.getByRole('button', { name: '打开剪辑工程' })).toBeTruthy()
  })
})
