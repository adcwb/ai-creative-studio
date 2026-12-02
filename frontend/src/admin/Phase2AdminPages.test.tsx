import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { StudioTheme } from '../design-system/StudioTheme'
import { McpGatewayPage } from './McpGatewayPage'
import { ModelsPage } from './ModelsPage'
import { ProvidersPage } from './ProvidersPage'
import { SkillsPage } from './SkillsPage'
import { SlotsPage } from './SlotsPage'

function mockFetchJSON(routes: Record<string, unknown>) {
  return vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
    const url = typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url
    for (const [suffix, payload] of Object.entries(routes)) {
      if (url.includes(suffix)) {
        return new Response(JSON.stringify(payload), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        })
      }
    }
    return new Response(JSON.stringify({ items: [] }), {
      status: 200,
      headers: { 'Content-Type': 'application/json' },
    })
  })
}

describe('Phase 2 Admin Catalog & Agent Consoles', () => {
  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('renders ProvidersPage with provider pool and GPU compute nodes', async () => {
    const fetchSpy = mockFetchJSON({
      '/admin/catalog/providers/prv_1/sync-models': {
        provider_id: 'prv_1',
        provider_name: 'Corporate LLM',
        total: 4,
        created: 3,
        skipped: 1,
        models: [],
      },
      '/admin/catalog/providers': {
        items: [
          {
            id: 'prv_1',
            provider_code: 'openai-corp',
            display_name: 'Corporate LLM',
            protocol: 'openai_chat',
            base_url: 'https://llm.corp.test/v1',
            has_credential: true,
            max_concurrency: 10,
            timeout_ms: 60000,
            status: 'active',
            last_probe_status: 'healthy',
            created_at: '2026-11-28T00:00:00Z',
            updated_at: '2026-11-28T00:00:00Z',
          },
        ],
      },
      '/admin/catalog/nodes': {
        items: [
          {
            id: 'node_1',
            node_code: 'gpu-comfy-01',
            display_name: 'A100 ComfyUI',
            node_type: 'comfyui',
            endpoint_url: 'http://10.0.0.10:8188',
            gpu_info_json: {},
            supported_engines: ['comfyui'],
            max_slots: 4,
            active_leases: 1,
            status: 'online',
            created_at: '2026-11-28T00:00:00Z',
            updated_at: '2026-11-28T00:00:00Z',
          },
        ],
      },
    })

    render(
      <StudioTheme appearance="dark">
        <MemoryRouter>
          <ProvidersPage />
        </MemoryRouter>
      </StudioTheme>,
    )

    await waitFor(() => expect(screen.getByText('Corporate LLM')).toBeTruthy())
    expect(screen.getByText('A100 ComfyUI')).toBeTruthy()
    expect(screen.getByText('KEK 已加密')).toBeTruthy()

    fireEvent.click(screen.getByText('同步模型'))
    await waitFor(() =>
      expect(fetchSpy).toHaveBeenCalledWith(
        expect.stringContaining('/admin/catalog/providers/prv_1/sync-models'),
        expect.objectContaining({ method: 'POST' }),
      ),
    )
    await waitFor(() =>
      expect(screen.getByText(/上游模型同步完成 · Corporate LLM/)).toBeTruthy(),
    )
  })

  it('renders SlotsPage, SkillsPage, and McpGatewayPage cleanly', async () => {
    mockFetchJSON({
      '/admin/catalog/slots': {
        items: [
          {
            binding: {
              slot_code: 'canvas.image_hq',
              display_name: '无限画布高清主图',
              modality: 'image_generation',
              candidate_capability_ids: [],
              updated_at: '2026-11-28T00:00:00Z',
            },
          },
        ],
      },
      '/admin/catalog/models': { items: [] },
      '/admin/agent/skills': {
        items: [
          {
            id: 'sk_1',
            slug: 'storyboard-breakdown',
            name: '十要素分镜拆解',
            category: 'drama',
            studio_domain: 'drama',
            description: '拆解十要素',
            visibility_scope: 'company',
            allowed_dept_ids: [],
            allowed_group_ids: [],
            status: 'active',
            active_version: {
              id: 'skv_1',
              skill_id: 'sk_1',
              semver: '1.0.0',
              skill_markdown: '---\nname: test\ndescription: d\n---\nbody',
              input_schema_json: {},
              bound_tool_names: ['batch_update_storyboard'],
              published_by: 'system',
              created_at: '2026-11-28T00:00:00Z',
            },
            created_at: '2026-11-28T00:00:00Z',
            updated_at: '2026-11-28T00:00:00Z',
          },
        ],
      },
      '/admin/agent/mcp': {
        items: [
          {
            id: 'mcp_1',
            server_code: 'brand-mcp',
            display_name: '品牌规范 MCP',
            transport: 'streamable_http',
            endpoint_url: 'https://mcp.corp.test/rpc',
            has_auth_headers: true,
            timeout_ms: 15000,
            tool_allowlist: ['list_brand_colors'],
            allowed_role_codes: ['designer'],
            discovered_tools_json: [{ name: 'list_brand_colors', description: '色卡' }],
            status: 'active',
            last_probe_status: 'healthy',
            created_at: '2026-11-28T00:00:00Z',
            updated_at: '2026-11-28T00:00:00Z',
          },
        ],
      },
    })

    render(
      <StudioTheme appearance="dark">
        <MemoryRouter>
          <SlotsPage />
          <SkillsPage />
          <McpGatewayPage />
        </MemoryRouter>
      </StudioTheme>,
    )

    await waitFor(() => expect(screen.getByText('canvas.image_hq')).toBeTruthy())
    expect(screen.getByText('@storyboard-breakdown')).toBeTruthy()
    expect(screen.getByText('品牌规范 MCP')).toBeTruthy()
  })

  it('auto-fetches upstream models when opening add-model dialog on ModelsPage', async () => {
    const fetchSpy = mockFetchJSON({
      '/admin/catalog/models': { items: [] },
      '/admin/catalog/providers/prv_1/models': {
        items: [
          { id: 'gpt-4.1', display_name: 'GPT-4.1', owned_by: 'openai' },
          { id: 'gpt-image-1', display_name: 'GPT Image 1', owned_by: 'openai' },
        ],
      },
      '/admin/catalog/providers': {
        items: [
          {
            id: 'prv_1',
            provider_code: 'openai-corp',
            display_name: 'Corporate LLM',
            protocol: 'openai_chat',
            base_url: 'https://llm.corp.test/v1',
            has_credential: true,
            max_concurrency: 10,
            timeout_ms: 60000,
            status: 'active',
            last_probe_status: 'healthy',
            created_at: '2026-11-28T00:00:00Z',
            updated_at: '2026-11-28T00:00:00Z',
          },
        ],
      },
    })

    render(
      <StudioTheme appearance="dark">
        <MemoryRouter>
          <ModelsPage />
        </MemoryRouter>
      </StudioTheme>,
    )

    await waitFor(() => expect(screen.getByText('新增模型')).toBeTruthy())
    fireEvent.click(screen.getByText('新增模型'))

    await waitFor(() =>
      expect(fetchSpy).toHaveBeenCalledWith(
        expect.stringContaining('/admin/catalog/providers/prv_1/models'),
        expect.anything(),
      ),
    )
    await waitFor(() =>
      expect(screen.getByText(/已拉取 2 个上游模型/)).toBeTruthy(),
    )
    expect(screen.getByLabelText('模型标识')).toBeTruthy()
    expect(screen.getByText('重新拉取')).toBeTruthy()
  })
})
