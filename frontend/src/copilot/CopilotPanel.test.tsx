import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { StudioTheme } from '../design-system/StudioTheme'
import { useShellStore } from '../stores/shell'
import { CopilotPanel } from './CopilotPanel'

describe('Right AI Copilot (@Skill + Interrupt / Resume)', () => {
  afterEach(() => {
    vi.restoreAllMocks()
    sessionStorage.clear()
  })

  it('loads skills & MCP badges, renders Interrupt card on SSE, and completes on Resume', async () => {
    useShellStore.setState({ selectedSkillSlug: 'storyboard-breakdown' })

    const encoder = new TextEncoder()
    const interruptSummary = {
      id: 'run_1',
      user_id: 'usr_1',
      dept_id: 'dept_1',
      workspace_id: 'ws_1',
      studio_domain: 'drama',
      skill_slug: 'storyboard-breakdown',
      prompt: '拆解第 1 集',
      inputs_json: {},
      status: 'interrupted',
      events_json: [],
      output_text: '',
      pending_interrupt: {
        id: 'int_1',
        run_id: 'run_1',
        checkpoint_id: 'chk_1',
        tool_name: 'batch_update_storyboard',
        title: '确认批量更新分镜卡',
        summary: '将写入第 1 集 8 个镜头',
        proposal_json: { count: 8 },
        status: 'pending',
        created_at: '2026-11-28T00:00:00Z',
      },
      created_at: '2026-11-28T00:00:00Z',
      updated_at: '2026-11-28T00:00:00Z',
    }
    const completedSummary = {
      ...interruptSummary,
      status: 'completed',
      pending_interrupt: null,
      output_text: '已成功写入 8 个镜头分镜描述',
    }

    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url
      if (url.endsWith('/agent/skills')) {
        return new Response(
          JSON.stringify({
            items: [
              {
                id: 'sk_1',
                slug: 'storyboard-breakdown',
                name: '十要素分镜拆解',
                category: 'drama',
                studio_domain: 'drama',
                description: '拆解分镜',
                visibility_scope: 'company',
                allowed_dept_ids: [],
                allowed_group_ids: [],
                status: 'active',
                active_version: {
                  id: 'skv_1',
                  skill_id: 'sk_1',
                  semver: '1.0.0',
                  skill_markdown: '---\nname: s\ndescription: d\n---\nbody',
                  input_schema_json: {
                    type: 'object',
                    properties: { episode_no: { type: 'string', title: '集数' } },
                  },
                  bound_tool_names: ['batch_update_storyboard'],
                  published_by: 'system',
                  created_at: '2026-11-28T00:00:00Z',
                },
                created_at: '2026-11-28T00:00:00Z',
                updated_at: '2026-11-28T00:00:00Z',
              },
            ],
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        )
      }
      if (url.endsWith('/agent/mcp')) {
        return new Response(
          JSON.stringify({
            items: [
              {
                id: 'mcp_1',
                server_code: 'comfy-mcp',
                display_name: 'Comfy MCP',
                transport: 'streamable_http',
                has_auth_headers: false,
                timeout_ms: 15000,
                tool_allowlist: [],
                allowed_role_codes: [],
                discovered_tools_json: [],
                status: 'active',
                last_probe_status: 'healthy',
                created_at: '2026-11-28T00:00:00Z',
                updated_at: '2026-11-28T00:00:00Z',
              },
            ],
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        )
      }
      if (url.endsWith('/copilot/runs')) {
        const sse =
          `event: status\ndata: ${JSON.stringify({ type: 'status', step: 'eino_adk_init', text: '启动 AI 导演' })}\n\n` +
          `event: interrupt\ndata: ${JSON.stringify({ type: 'interrupt', tool_name: 'batch_update_storyboard', interrupt: interruptSummary.pending_interrupt })}\n\n` +
          `event: run_summary\ndata: ${JSON.stringify(interruptSummary)}\n\n`
        return new Response(
          new ReadableStream({
            start(controller) {
              controller.enqueue(encoder.encode(sse))
              controller.close()
            },
          }),
          { status: 200, headers: { 'Content-Type': 'text/event-stream' } },
        )
      }
      if (url.endsWith('/copilot/runs/run_1/resume')) {
        const sse =
          `event: token\ndata: ${JSON.stringify({ type: 'token', text: '已成功写入 8 个镜头分镜描述' })}\n\n` +
          `event: run_summary\ndata: ${JSON.stringify(completedSummary)}\n\n`
        return new Response(
          new ReadableStream({
            start(controller) {
              controller.enqueue(encoder.encode(sse))
              controller.close()
            },
          }),
          { status: 200, headers: { 'Content-Type': 'text/event-stream' } },
        )
      }
      return new Response('{}', { status: 404 })
    })

    render(
      <StudioTheme appearance="dark">
        <CopilotPanel studioDomain="drama" workspaceId="ws_1" />
      </StudioTheme>,
    )

    await waitFor(() => expect(screen.getByText('MCP: comfy-mcp')).toBeTruthy())
    expect(screen.getByText('集数')).toBeTruthy()

    const promptInput = screen.getByPlaceholderText('输入创作要求、分镜拆解指令或批量修改要求…')
    fireEvent.change(promptInput, { target: { value: '拆解第 1 集' } })
    fireEvent.click(screen.getByText('发送给 AI 导演'))

    await waitFor(() => expect(screen.getByTestId('copilot-interrupt-card')).toBeTruthy())
    expect(screen.getByText('确认批量更新分镜卡')).toBeTruthy()

    fireEvent.click(screen.getByText('确认执行'))
    await waitFor(() => expect(screen.queryByTestId('copilot-interrupt-card')).toBeNull())
    expect(screen.getByTestId('copilot-output-log').textContent).toContain('已成功写入 8 个镜头分镜描述')
  })
  it('sends a free-text reply with the previous completed run', async () => {
    useShellStore.setState({ selectedSkillSlug: null })
    const requests: { prompt: string; history_run_ids: string[] }[] = []
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      if (!String(input).endsWith('/copilot/runs')) return Response.json({ items: [] })
      const body = JSON.parse(String(init?.body))
      requests.push(body)
      return Response.json({
        id: `turn_${requests.length}`, workspace_id: 'ws_image', studio_domain: 'image',
        prompt: body.prompt, status: 'completed',
        output_text: requests.length === 1 ? '请选择合适的画幅。' : '按竖版海报继续。',
      })
    })

    render(<StudioTheme><CopilotPanel studioDomain="image" workspaceId="ws_image" /></StudioTheme>)
    fireEvent.change(screen.getByRole('textbox', { name: '导演指令' }), { target: { value: '设计一张封面' } })
    fireEvent.click(screen.getByRole('button', { name: '发送给 AI 导演' }))
    expect(await screen.findByText('请选择合适的画幅。')).toBeTruthy()
    const reply = screen.getByRole('textbox', { name: '回复 AI 导演' })
    expect(reply).toHaveProperty('value', '')
    fireEvent.change(reply, { target: { value: '用竖版' } })
    fireEvent.click(screen.getByRole('button', { name: '发送给 AI 导演' }))
    expect(await screen.findByText('按竖版海报继续。')).toBeTruthy()
    expect(requests[1]).toMatchObject({ prompt: '用竖版', history_run_ids: ['turn_1'] })
    expect(screen.getByText('设计一张封面')).toBeTruthy()
  })

  it('auto-selects @studio-autopilot and dispatches ui_action + route navigation from SSE', async () => {
    useShellStore.setState({
      selectedSkillSlug: null,
      pendingUiAction: null,
      autopilotStatus: null,
    })
    const onNavigate = vi.fn()
    const encoder = new TextEncoder()

    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url
      if (url.endsWith('/agent/skills')) {
        return new Response(
          JSON.stringify({
            items: [
              {
                id: 'skill_studio_autopilot',
                slug: 'studio-autopilot',
                name: '全站自动创作导演',
                category: 'general',
                studio_domain: 'home',
                description: '默认全站自动操作技能',
                visibility_scope: 'company',
                allowed_dept_ids: [],
                allowed_group_ids: [],
                active_version: {
                  id: 'skv_1',
                  skill_id: 'skill_studio_autopilot',
                  semver: '1.0.0',
                  skill_markdown: '',
                  input_schema_json: { type: 'object', properties: {} },
                  bound_tool_names: ['studio_create_image'],
                  published_by: 'system',
                  created_at: '',
                },
                status: 'active',
                created_at: '',
                updated_at: '',
              },
            ],
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        )
      }
      if (url.endsWith('/agent/mcp')) {
        return Response.json({ items: [] })
      }
      if (url.endsWith('/copilot/runs')) {
        const sseBody = new ReadableStream({
          start(controller) {
            controller.enqueue(
              encoder.encode(
                `event: tool_result\ndata: ${JSON.stringify({
                  tool_name: 'studio_create_image',
                  tool_result: {
                    status: 'ui_action_dispatched',
                    ui_action: {
                      kind: 'create_image',
                      route: '/studio/image',
                      label: 'AI 导演已跳转「图像创作」并开始生图',
                      params: { prompt: '赛博茶馆竖版海报', aspect_ratio: '9:16', auto_submit: true },
                    },
                  },
                })}\n\n`,
              ),
            )
            controller.enqueue(
              encoder.encode(
                `event: done\ndata: ${JSON.stringify({
                  id: 'run_auto_1',
                  user_id: 'usr_1',
                  dept_id: 'dept_1',
                  workspace_id: 'ws_auto',
                  studio_domain: 'home',
                  skill_slug: 'studio-autopilot',
                  prompt: '帮我画一张赛博茶馆海报',
                  inputs_json: {},
                  status: 'completed',
                  events_json: [],
                  output_text: '已跳转图像创作并发起生成。',
                  created_at: '',
                  updated_at: '',
                })}\n\n`,
              ),
            )
            controller.close()
          },
        })
        return new Response(sseBody, { status: 200, headers: { 'Content-Type': 'text/event-stream' } })
      }
      return Response.json({ items: [] })
    })

    render(
      <StudioTheme>
        <CopilotPanel studioDomain="home" workspaceId="ws_auto" onNavigate={onNavigate} />
      </StudioTheme>,
    )

    await waitFor(() => expect(useShellStore.getState().selectedSkillSlug).toBe('studio-autopilot'))
    expect(screen.getByText('自动操盘开启')).toBeTruthy()

    fireEvent.change(screen.getByRole('textbox', { name: '导演指令' }), {
      target: { value: '帮我画一张赛博茶馆海报' },
    })
    fireEvent.click(screen.getByRole('button', { name: '发送给 AI 导演' }))

    await waitFor(() => expect(onNavigate).toHaveBeenCalledWith('/studio/image'))
    const pending = useShellStore.getState().pendingUiAction
    expect(pending).toMatchObject({
      kind: 'create_image',
      route: '/studio/image',
      params: { prompt: '赛博茶馆竖版海报', aspect_ratio: '9:16', auto_submit: true },
    })
    expect(useShellStore.getState().autopilotStatus).toBe('AI 导演已跳转「图像创作」并开始生图')
  })

  it('renders Markdown headings, bold emphasis, ordered lists, and tables cleanly instead of raw tokens', async () => {
    useShellStore.setState({ selectedSkillSlug: null, pendingUiAction: null, autopilotStatus: null })
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      if (!String(input).endsWith('/copilot/runs')) return Response.json({ items: [] })
      const body = JSON.parse(String(init?.body))
      return Response.json({
        id: 'run_md_1',
        workspace_id: 'ws_md',
        studio_domain: 'home',
        prompt: body.prompt,
        status: 'completed',
        output_text: [
          '### 确认 3 件事',
          '',
          '1. **用途/形式**：竖版海报',
          '2. **画幅**：`9:16`',
          '',
          '| 风格 | 视觉特点 |',
          '| --- | --- |',
          '| 国风水墨 | 留白意境 |',
        ].join('\n'),
      })
    })

    render(
      <StudioTheme>
        <CopilotPanel studioDomain="home" workspaceId="ws_md" />
      </StudioTheme>,
    )

    fireEvent.click(screen.getByRole('button', { name: '帮我画一张国风二十四节气竖版海报' }))

    const log = await screen.findByTestId('copilot-output-log')
    await waitFor(() => expect(log.querySelector('strong')?.textContent).toBe('用途/形式'))
    expect(log.querySelector('ol li')?.textContent).toContain('竖版海报')
    expect(log.querySelector('table thead th')?.textContent).toBe('风格')
    expect(log.querySelector('table tbody td')?.textContent).toBe('国风水墨')
    expect(log.textContent).not.toContain('**用途/形式**')
    expect(log.textContent).not.toContain('| --- |')
  })

  it('uploads image attachment, submits image-only copilot run, and renders thumbnail in user bubble', async () => {
    useShellStore.setState({ selectedSkillSlug: null, pendingUiAction: null, autopilotStatus: null })
    let sentBody: Record<string, unknown> | null = null

    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url
      if (url.endsWith('/assets/uploads') && init?.method === 'POST') {
        return Response.json({
          session: {
            id: 'upl_dir_1',
            workspace_id: 'ws_img',
            owner_user_id: 'usr_1',
            scope_level: 1,
            scope: 'self',
            asset_kind: 'image',
            asset_name: 'ref.png',
            filename: 'ref.png',
            content_type: 'image/png',
            total_size: 8,
            chunk_size: 5 * 1024 * 1024,
            total_parts: 1,
            storage_key: 'assets/ws_img/usr_1/ref.png',
            status: 'pending',
            created_at: '',
            updated_at: '',
          },
          uploaded_parts: [],
        })
      }
      if (url.includes('/assets/uploads/upl_dir_1/parts/1')) {
        return Response.json({ upload_id: 'upl_dir_1', part_number: 1, size_bytes: 8 })
      }
      if (url.endsWith('/assets/uploads/upl_dir_1/complete')) {
        return Response.json({
          id: 'ast_dir_1',
          workspace_id: 'ws_img',
          name: 'ref.png',
          kind: 'image',
          scope: 'self',
          media_url: '/api/v1/media/assets/ws_img/usr_1/ref.png',
          locked_version: 1,
        })
      }
      if (url.endsWith('/copilot/runs') && init?.method === 'POST') {
        sentBody = JSON.parse(String(init.body)) as Record<string, unknown>
        return Response.json({
          id: 'run_img_1',
          user_id: 'usr_1',
          dept_id: 'dept_1',
          workspace_id: 'ws_img',
          studio_domain: 'image',
          prompt: sentBody.prompt,
          inputs_json: { images: sentBody.images },
          status: 'completed',
          events_json: [],
          output_text: '已看到参考图主体结构，建议以 9:16 竖版构图重绘。',
          created_at: '',
          updated_at: '',
        })
      }
      return Response.json({ items: [] })
    })

    render(
      <StudioTheme>
        <CopilotPanel studioDomain="image" workspaceId="ws_img" />
      </StudioTheme>,
    )

    const fileInput = screen.getByTestId('copilot-image-input') as HTMLInputElement
    const file = new File([new Uint8Array([137, 80, 78, 71, 13, 10, 26, 10])], 'ref.png', {
      type: 'image/png',
    })
    fireEvent.change(fileInput, { target: { files: [file] } })

    const previewStrip = await screen.findByTestId('copilot-attachments')
    await waitFor(() =>
      expect(previewStrip.querySelector('img')?.getAttribute('src')).toContain(
        '/api/v1/media/assets/ws_img/usr_1/ref.png',
      ),
    )

    fireEvent.click(screen.getByRole('button', { name: '发送给 AI 导演' }))

    const log = await screen.findByTestId('copilot-output-log')
    await waitFor(() =>
      expect(log.textContent).toContain('已看到参考图主体结构，建议以 9:16 竖版构图重绘。'),
    )
    expect(sentBody).toMatchObject({
      prompt: '请分析这些图片并给出创作建议',
      images: [
        {
          url: '/api/v1/media/assets/ws_img/usr_1/ref.png',
          name: 'ref.png',
          mime_type: 'image/png',
        },
      ],
    })
    expect(log.querySelector('.studio-director-bubble-user img')?.getAttribute('src')).toContain(
      '/api/v1/media/assets/ws_img/usr_1/ref.png',
    )
  })

  it('clears the composer input immediately on send before the response completes', async () => {
    useShellStore.setState({ selectedSkillSlug: null, pendingUiAction: null, autopilotStatus: null })
    let resolveRun!: (resp: Response) => void
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      if (!String(input).endsWith('/copilot/runs')) return Response.json({ items: [] })
      return new Promise<Response>((resolve) => {
        resolveRun = resolve
      })
    })

    render(
      <StudioTheme>
        <CopilotPanel studioDomain="drama" workspaceId="ws_clear" />
      </StudioTheme>,
    )

    const input = screen.getByRole('textbox', { name: '导演指令' }) as HTMLTextAreaElement
    fireEvent.change(input, { target: { value: '帮我继续创作第3集' } })
    fireEvent.click(screen.getByRole('button', { name: '发送给 AI 导演' }))

    // Immediately cleared while request is still in-flight
    await waitFor(() => expect(input.value).toBe(''))
    expect(screen.getByText('帮我继续创作第3集')).toBeTruthy()

    resolveRun(
      Response.json({
        id: 'run_clear_1',
        workspace_id: 'ws_clear',
        studio_domain: 'drama',
        prompt: '帮我继续创作第3集',
        status: 'completed',
        output_text: '已生成第3集。',
      }),
    )
    expect(await screen.findByText('已生成第3集。')).toBeTruthy()
  })

  it('loads, switches, renames, and deletes persistent conversation threads', async () => {
    localStorage.clear()
    let threads = [
      {
        id: 'thr_1',
        user_id: 'usr_1',
        dept_id: 'd1',
        workspace_id: 'ws_hist',
        title: '春分奇遇导演对话',
        run_count: 1,
        last_prompt: '生成第3集',
        created_at: '2026-12-23T08:00:00Z',
        updated_at: '2026-12-23T09:00:00Z',
      },
      {
        id: 'thr_2',
        user_id: 'usr_1',
        dept_id: 'd1',
        workspace_id: 'ws_hist',
        title: '赛博茶馆策划',
        run_count: 1,
        last_prompt: '写茶馆脚本',
        created_at: '2026-12-22T08:00:00Z',
        updated_at: '2026-12-22T09:00:00Z',
      },
    ]
    const runsByThread: Record<string, unknown[]> = {
      thr_1: [
        {
          id: 'run_t1',
          thread_id: 'thr_1',
          workspace_id: 'ws_hist',
          studio_domain: 'drama',
          prompt: '生成第3集',
          status: 'completed',
          output_text: '第3集已创建。',
          events_json: [],
        },
      ],
      thr_2: [
        {
          id: 'run_t2',
          thread_id: 'thr_2',
          workspace_id: 'ws_hist',
          studio_domain: 'drama',
          prompt: '写茶馆脚本',
          status: 'completed',
          output_text: '茶馆脚本已生成。',
          events_json: [],
        },
      ],
    }
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input)
      const method = (init?.method ?? 'GET').toUpperCase()
      if (url.includes('/copilot/threads?')) {
        return Response.json({ items: threads })
      }
      if (url.includes('/copilot/threads/thr_1') && method === 'GET') {
        return Response.json({ thread: threads[0], runs: runsByThread.thr_1 })
      }
      if (url.includes('/copilot/threads/thr_2') && method === 'GET') {
        return Response.json({ thread: threads[1], runs: runsByThread.thr_2 })
      }
      if (url.includes('/copilot/threads/thr_2') && method === 'PATCH') {
        const body = JSON.parse(String(init?.body ?? '{}')) as { title: string }
        threads = threads.map((t) => (t.id === 'thr_2' ? { ...t, title: body.title } : t))
        return Response.json(threads.find((t) => t.id === 'thr_2'))
      }
      if (url.includes('/copilot/threads/thr_2') && method === 'DELETE') {
        threads = threads.filter((t) => t.id !== 'thr_2')
        return Response.json({ deleted: true, id: 'thr_2' })
      }
      return Response.json({ items: [] })
    })

    render(
      <StudioTheme>
        <CopilotPanel studioDomain="drama" workspaceId="ws_hist" userId="usr_1" />
      </StudioTheme>,
    )

    // Auto-loads the latest thread (thr_1)
    expect(await screen.findByText('第3集已创建。')).toBeTruthy()

    // Open history drawer and switch to thr_2
    fireEvent.click(screen.getByRole('button', { name: '历史对话 (2)' }))
    expect(await screen.findByTestId('copilot-history-drawer')).toBeTruthy()
    fireEvent.click(screen.getByText('赛博茶馆策划'))
    expect(await screen.findByText('茶馆脚本已生成。')).toBeTruthy()

    // Rename thr_2
    fireEvent.click(screen.getByRole('button', { name: '历史对话 (2)' }))
    fireEvent.click(screen.getAllByRole('button', { name: '重命名' })[1])
    fireEvent.change(screen.getByRole('textbox', { name: '重命名对话' }), {
      target: { value: '茶馆第二版' },
    })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    expect(await screen.findByText('茶馆第二版')).toBeTruthy()

    // Delete thr_2
    fireEvent.click(screen.getAllByRole('button', { name: '删除' })[1])
    fireEvent.click(screen.getByRole('button', { name: '确认删除' }))
    await waitFor(() => expect(screen.queryByText('茶馆第二版')).toBeNull())
    expect(screen.queryByText('茶馆脚本已生成。')).toBeNull()
  })
})
