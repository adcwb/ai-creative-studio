import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { StudioTheme } from '../design-system/StudioTheme'
import { useShellStore } from '../stores/shell'
import { CopilotPanel } from './CopilotPanel'

describe('Right AI Copilot (@Skill + Interrupt / Resume)', () => {
  afterEach(() => {
    vi.restoreAllMocks()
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
})
