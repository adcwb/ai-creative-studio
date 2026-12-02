import { render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { StudioTheme } from '../design-system/StudioTheme'
import { SlotsPage } from './SlotsPage'

describe('SlotsPage BUG-10 table readability and horizontal scroll', () => {
  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('keeps long slot codes unbroken inside accessible horizontal scroll region with long model names', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input)
      if (url.endsWith('/api/v1/admin/catalog/slots')) {
        return Response.json({
          items: [
            {
              binding: {
                slot_code: 'drama.storyboard_director_enterprise_v2',
                display_name: '超长分镜导演业务用途名称示例',
                modality: 'chat_completion',
                primary_capability_id: 'cap_long_1',
                candidate_capability_ids: ['cap_long_1'],
                fallback_capability_id: '',
              },
              primary: {
                id: 'cap_long_1',
                model_id: 'mod_long_1',
                modality: 'chat_completion',
              },
            },
          ],
        })
      }
      if (url.endsWith('/api/v1/admin/catalog/models')) {
        return Response.json({
          items: [
            {
              id: 'mod_long_1',
              model_code: 'enterprise-ultra-long-reasoning-model-preview-2026',
              display_name: 'Enterprise Ultra Reasoning Vision Preview v2.5',
              capabilities: [
                {
                  id: 'cap_long_1',
                  model_id: 'mod_long_1',
                  modality: 'chat_completion',
                },
              ],
            },
          ],
        })
      }
      return Response.json({})
    })
    globalThis.fetch = fetchMock as typeof fetch

    render(
      <StudioTheme>
        <SlotsPage />
      </StudioTheme>,
    )

    await waitFor(() =>
      expect(screen.getByText('drama.storyboard_director_enterprise_v2')).toBeTruthy(),
    )
    const codeEl = screen.getByText('drama.storyboard_director_enterprise_v2')
    expect(codeEl.className).toContain('studio-slot-code')

    const region = screen.getByRole('region', { name: '语义业务槽位清单' })
    expect(region.getAttribute('tabindex')).toBe('0')
    expect(region.className).toContain('studio-table-scroll')
  })
})
