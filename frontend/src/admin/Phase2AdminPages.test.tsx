import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { StudioTheme } from '../design-system/StudioTheme'
import { McpGatewayPage } from './McpGatewayPage'
import { ModelsPage } from './ModelsPage'
import { ProvidersPage } from './ProvidersPage'
import { SkillsPage } from './SkillsPage'
import { SlotsPage } from './SlotsPage'
import { TasksPage } from './TasksPage'
import { TaskCenterPanel } from '../copilot/TaskCenterPanel'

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

  it('hydrates capability flags and allows configuring image_cutout on ModelsPage', async () => {
    let savedPayload: unknown = null
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url
      if (url.includes('/admin/catalog/models/mdl_1/capabilities')) {
        savedPayload = JSON.parse(String(init?.body ?? '{}'))
        return new Response(
          JSON.stringify({
            id: 'cap_2',
            model_id: 'mdl_1',
            modality: 'image_cutout',
            capability_spec: { modality: 'image_cutout' },
            enabled: true,
            created_at: '2026-12-02T00:00:00Z',
            updated_at: '2026-12-02T00:00:00Z',
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        )
      }
      if (url.includes('/admin/catalog/models')) {
        return new Response(
          JSON.stringify({
            items: [
              {
                id: 'mdl_1',
                provider_id: 'prv_1',
                model_code: 'qwen-image-3.0-pro',
                display_name: 'Qwen Image 3.0 Pro',
                status: 'active',
                capabilities: [
                  {
                    id: 'cap_1',
                    model_id: 'mdl_1',
                    modality: 'image_generation',
                    capability_spec: {
                      modality: 'image_generation',
                      aspectRatios: ['1:1', '16:9'],
                      resolutions: ['1K', '2K'],
                      maxReferenceImages: 4,
                      maxPromptChars: 4000,
                      supportsFirstLastFrame: true,
                      supportsStreaming: false,
                      supportsToolCalling: false,
                    },
                    enabled: false,
                    created_at: '2026-12-02T00:00:00Z',
                    updated_at: '2026-12-02T00:00:00Z',
                  },
                ],
                created_at: '2026-12-02T00:00:00Z',
                updated_at: '2026-12-02T00:00:00Z',
              },
            ],
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        )
      }
      return new Response(JSON.stringify({ items: [] }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      })
    })

    render(
      <StudioTheme appearance="dark">
        <MemoryRouter>
          <ModelsPage />
        </MemoryRouter>
      </StudioTheme>,
    )

    await waitFor(() => expect(screen.getByText('qwen-image-3.0-pro')).toBeTruthy())
    fireEvent.click(screen.getByText('配置能力契约'))

    const flCheckbox = screen.getByLabelText('支持首尾帧控制 (supportsFirstLastFrame)') as HTMLInputElement
    const streamCheckbox = screen.getByLabelText('支持流式输出 (supportsStreaming)') as HTMLInputElement
    const toolCheckbox = screen.getByLabelText('支持工具调用 (supportsToolCalling)') as HTMLInputElement
    const enabledCheckbox = screen.getByLabelText('启用该能力契约') as HTMLInputElement

    expect(flCheckbox.checked).toBe(true)
    expect(streamCheckbox.checked).toBe(false)
    expect(toolCheckbox.checked).toBe(false)
    expect(enabledCheckbox.checked).toBe(false)

    // Switch modality to image_cutout and save
    fireEvent.mouseDown(screen.getByLabelText('能力模态'))
    const cutoutOption = await waitFor(() => {
      const el = document.querySelector('[data-select-value="image_cutout"]')
      if (!el) throw new Error('image_cutout option not found')
      return el
    })
    fireEvent.click(cutoutOption)

    expect(enabledCheckbox.checked).toBe(true)
    fireEvent.click(screen.getByText('保存'))

    await waitFor(() => expect(savedPayload).not.toBeNull())
    expect(savedPayload).toMatchObject({
      modality: 'image_cutout',
      enabled: true,
      capability_spec: {
        modality: 'image_cutout',
        supportsFirstLastFrame: false,
        supportsStreaming: false,
        supportsToolCalling: false,
      },
    })
  })

  it('bounds TasksPage and TaskCenterPanel with pagination and detail dialogs', async () => {
    const sampleTasks = Array.from({ length: 12 }, (_, idx) => ({
      id: `tsk_adm_${idx + 1}`,
      idempotency_key: `idem_${idx + 1}`,
      user_id: 'u1',
      dept_id: 'dept_eng',
      workspace_id: 'ws_demo',
      slot_code: 'canvas.image_hq',
      status: idx === 11 ? 'failed' : 'succeeded',
      priority: 0,
      payload_json: { params: { prompt: `后台与任务中心长提示词测试记录_${idx + 1}` } },
      error_message: idx === 11 ? 'worker timeout' : undefined,
      attempt: 1,
      max_attempts: 3,
      created_at: '2026-12-03T01:00:00Z',
      updated_at: '2026-12-03T01:00:00Z',
    }))

    mockFetchJSON({
      '/admin/ops/tasks': { items: sampleTasks },
      '/admin/ops/usage': { items: [] },
      '/tasks': { items: sampleTasks },
    })

    render(
      <StudioTheme appearance="dark">
        <MemoryRouter>
          <TasksPage />
          <TaskCenterPanel />
        </MemoryRouter>
      </StudioTheme>,
    )

    await waitFor(() => expect(screen.getByTestId('admin-task-detail-tsk_adm_1')).toBeTruthy())
    expect(screen.queryByTestId('admin-task-detail-tsk_adm_11')).toBeNull()

    fireEvent.click(screen.getByTestId('admin-task-detail-tsk_adm_1'))
    await waitFor(() => expect(screen.getByTestId('admin-task-detail-dialog')).toBeTruthy())
    expect(screen.getByTestId('admin-task-detail-dialog').textContent).toContain(
      '后台与任务中心长提示词测试记录_1',
    )
    fireEvent.click(screen.getAllByRole('button', { name: '关闭' })[0])
    await waitFor(() => expect(screen.queryByTestId('admin-task-detail-dialog')).toBeNull())

    await waitFor(() => expect(screen.getByTestId('task-center-detail-tsk_adm_1')).toBeTruthy())
    expect(screen.queryByTestId('task-center-detail-tsk_adm_9')).toBeNull()

    fireEvent.click(screen.getByTestId('task-center-detail-tsk_adm_1'))
    await waitFor(() => expect(screen.getByTestId('task-center-detail-dialog')).toBeTruthy())
    expect(screen.getByTestId('task-center-detail-dialog').textContent).toContain(
      '后台与任务中心长提示词测试记录_1',
    )
  })
})
