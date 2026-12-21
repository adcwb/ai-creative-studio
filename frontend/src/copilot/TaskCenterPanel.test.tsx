import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, expect, it, vi } from 'vitest'
import { StudioTheme } from '../design-system/StudioTheme'
import { TaskCenterPanel } from './TaskCenterPanel'

afterEach(() => vi.unstubAllGlobals())

it('retries a failed task, refreshes the detail and shows the correct media player', async () => {
  const task = {
    id: 'render-1', status: 'failed', workspace_id: 'ws', slot_code: 'editor.render_mp4',
    payload_json: { prompt: 'Film' }, created_at: new Date().toISOString(),
  }
  const renewed = { ...task, status: 'succeeded', result_json: { media_url: '/api/v1/media/outputs/ws/demo.mp4' } }
  let retried = false
  vi.stubGlobal('fetch', vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    if (String(input).endsWith('/tasks/render-1/retry') && init?.method === 'POST') {
      retried = true
      return Response.json(renewed)
    }
    return Response.json({ items: [retried ? renewed : task] })
  }))
  render(<StudioTheme><MemoryRouter><TaskCenterPanel /></MemoryRouter></StudioTheme>)
  fireEvent.click(await screen.findByTestId('task-center-detail-render-1'))
  const actions = screen.getAllByRole('button', { name: '重试' })
  fireEvent.click(actions[actions.length - 1])
  await waitFor(() => expect(document.querySelector('video')?.getAttribute('src')).toContain('demo.mp4'))
  expect(retried).toBe(true)
})
