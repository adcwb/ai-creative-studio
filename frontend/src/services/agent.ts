import { ApiError, baseURL, getCSRFToken, localizedError, request } from '../api'

export interface SkillVersion {
  id: string
  skill_id: string
  semver: string
  skill_markdown: string
  input_schema_json: {
    type?: string
    properties?: Record<string, { type?: string; title?: string }>
    required?: string[]
  }
  bound_tool_names: string[]
  published_by: string
  created_at: string
}

export interface SkillItem {
  id: string
  slug: string
  name: string
  category: string
  studio_domain: string
  description: string
  visibility_scope: 'company' | 'dept' | 'group'
  allowed_dept_ids: string[]
  allowed_group_ids: string[]
  active_version_id?: string | null
  active_version?: SkillVersion | null
  status: 'active' | 'disabled'
  created_at: string
  updated_at: string
}

export type MCPTransport = 'streamable_http' | 'sse' | 'stdio'

export interface MCPToolDescriptor {
  name: string
  description: string
}

export interface MCPServerItem {
  id: string
  server_code: string
  display_name: string
  transport: MCPTransport
  endpoint_url?: string
  stdio_command?: string
  stdio_args?: string[]
  has_auth_headers: boolean
  timeout_ms: number
  tool_allowlist: string[]
  allowed_role_codes: string[]
  discovered_tools_json: MCPToolDescriptor[]
  status: 'active' | 'disabled'
  last_probe_at?: string | null
  last_probe_status: string
  created_at: string
  updated_at: string
}

export interface InterruptProposal {
  id: string
  run_id: string
  checkpoint_id: string
  tool_name: string
  title: string
  summary: string
  proposal_json: Record<string, unknown>
  status: 'pending' | 'approved' | 'rejected'
  decided_by?: string
  decision_note?: string
  created_at: string
  decided_at?: string | null
}

export interface CopilotTokenUsage {
  input_tokens?: number
  output_tokens?: number
  total_tokens?: number
}

export interface CopilotEvent {
  type: 'status' | 'token' | 'tool_call' | 'tool_result' | 'interrupt' | 'done' | 'error'
  timestamp: string
  step?: string
  text?: string
  tool_name?: string
  tool_args?: Record<string, unknown>
  tool_result?: Record<string, unknown>
  interrupt?: InterruptProposal
  usage?: CopilotTokenUsage
  error_code?: string
  error_message?: string
}

export interface CopilotImageAttachment {
  url: string
  name?: string
  mime_type?: string
}

export interface CopilotThread {
  id: string
  user_id: string
  dept_id: string
  workspace_id: string
  title: string
  skill_slug?: string
  run_count: number
  last_prompt?: string
  created_at: string
  updated_at: string
}

export interface CopilotRun {
  id: string
  thread_id?: string
  user_id: string
  dept_id: string
  workspace_id: string
  studio_domain: string
  skill_slug?: string
  prompt: string
  inputs_json: Record<string, unknown>
  status: 'running' | 'interrupted' | 'completed' | 'rejected' | 'failed'
  events_json: CopilotEvent[]
  output_text: string
  error_code?: string
  pending_interrupt?: InterruptProposal | null
  created_at: string
  updated_at: string
}

export async function listVisibleSkills(): Promise<SkillItem[]> {
  const res = await request<{ items: SkillItem[] }>('/agent/skills')
  return res.items
}

export async function listAdminSkills(): Promise<SkillItem[]> {
  const res = await request<{ items: SkillItem[] }>('/admin/agent/skills')
  return res.items
}

export function createSkill(payload: {
  slug: string
  name?: string
  description?: string
  visibility_scope?: 'company' | 'dept' | 'group'
  semver?: string
  skill_markdown: string
  input_schema_json?: Record<string, unknown>
}): Promise<SkillItem> {
  return request<SkillItem>('/admin/agent/skills', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  })
}

export function publishSkillVersion(
  skillID: string,
  payload: {
    semver: string
    skill_markdown: string
    input_schema_json?: Record<string, unknown>
  },
): Promise<SkillItem> {
  return request<SkillItem>(`/admin/agent/skills/${skillID}/versions`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  })
}

export async function listSkillVersions(skillID: string): Promise<SkillVersion[]> {
  const res = await request<{ items: SkillVersion[] }>(`/admin/agent/skills/${skillID}/versions`)
  return res.items
}

export function dryRunSkill(
  skillID: string,
  payload: { prompt: string; inputs_json?: Record<string, unknown> },
): Promise<CopilotRun> {
  return request<CopilotRun>(`/admin/agent/skills/${skillID}/dry-run`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
    timeoutMs: 300000,
  })
}

export async function listVisibleMCPServers(): Promise<MCPServerItem[]> {
  const res = await request<{ items: MCPServerItem[] }>('/agent/mcp')
  return res.items
}

export async function listAdminMCPServers(): Promise<MCPServerItem[]> {
  const res = await request<{ items: MCPServerItem[] }>('/admin/agent/mcp')
  return res.items
}

export function createMCPServer(payload: {
  server_code: string
  display_name: string
  transport: MCPTransport
  endpoint_url?: string
  stdio_command?: string
  auth_headers?: Record<string, string>
  timeout_ms?: number
  tool_allowlist?: string[]
  allowed_role_codes?: string[]
}): Promise<MCPServerItem> {
  return request<MCPServerItem>('/admin/agent/mcp', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  })
}

export function updateMCPServer(
  id: string,
  payload: {
    display_name?: string
    endpoint_url?: string
    stdio_command?: string
    timeout_ms?: number
    tool_allowlist?: string[]
    allowed_role_codes?: string[]
    status?: 'active' | 'disabled'
  },
): Promise<MCPServerItem> {
  return request<MCPServerItem>(`/admin/agent/mcp/${id}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  })
}

export function deleteMCPServer(id: string): Promise<{ deleted: boolean; id: string }> {
  return request<{ deleted: boolean; id: string }>(`/admin/agent/mcp/${id}`, {
    method: 'DELETE',
  })
}

export function probeMCPServer(id: string): Promise<MCPServerItem> {
  return request<MCPServerItem>(`/admin/agent/mcp/${id}/probe`, {
    method: 'POST',
  })
}

export async function listCopilotThreads(workspaceId?: string): Promise<CopilotThread[]> {
  const qs = workspaceId ? `?workspace_id=${encodeURIComponent(workspaceId)}` : ''
  const res = await request<{ items: CopilotThread[] }>(`/copilot/threads${qs}`)
  return res.items ?? []
}

export async function getCopilotThread(
  threadId: string,
): Promise<{ thread: CopilotThread; runs: CopilotRun[] }> {
  return request<{ thread: CopilotThread; runs: CopilotRun[] }>(
    `/copilot/threads/${encodeURIComponent(threadId)}`,
  )
}

export function renameCopilotThread(threadId: string, title: string): Promise<CopilotThread> {
  return request<CopilotThread>(`/copilot/threads/${encodeURIComponent(threadId)}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ title }),
  })
}

export function deleteCopilotThread(threadId: string): Promise<{ deleted: boolean; id: string }> {
  return request<{ deleted: boolean; id: string }>(
    `/copilot/threads/${encodeURIComponent(threadId)}`,
    { method: 'DELETE' },
  )
}

export async function listCopilotRuns(): Promise<CopilotRun[]> {
  const res = await request<{ items: CopilotRun[] }>('/copilot/runs')
  return res.items
}

export async function startCopilotRun(
  payload: {
    workspace_id: string
    thread_id?: string
    studio_domain: string
    skill_slug?: string
    prompt: string
    inputs_json?: Record<string, unknown>
    images?: CopilotImageAttachment[]
    history_run_ids?: string[]
  },
  onEvent?: (eventType: string, data: unknown) => void,
  signal?: AbortSignal,
): Promise<CopilotRun> {
  return streamCopilotSSE('/copilot/runs', payload, onEvent, signal)
}

export async function resumeCopilotRun(
  runID: string,
  payload: { checkpoint_id: string; note?: string },
  onEvent?: (eventType: string, data: unknown) => void,
  signal?: AbortSignal,
): Promise<CopilotRun> {
  return streamCopilotSSE(`/copilot/runs/${runID}/resume`, payload, onEvent, signal)
}

export function rejectCopilotRun(
  runID: string,
  payload: { checkpoint_id: string; note?: string },
): Promise<CopilotRun> {
  return request<CopilotRun>(`/copilot/runs/${runID}/reject`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  })
}

async function streamCopilotSSE(
  path: string,
  payload: unknown,
  onEvent?: (eventType: string, data: unknown) => void,
  signal?: AbortSignal,
): Promise<CopilotRun> {
  const headers = new Headers({
    'Content-Type': 'application/json',
    Accept: 'text/event-stream',
  })
  const csrf = getCSRFToken()
  if (csrf) {
    headers.set('X-CSRF-Token', csrf)
  }
  const response = await fetch(`${baseURL}/api/v1${path}`, {
    method: 'POST',
    headers,
    credentials: 'include',
    body: JSON.stringify(payload),
    signal,
  })
  if (!response.ok) {
    const body = (await response.json().catch(() => null)) as {
      error?: { message?: string; code?: string; field?: string }
    } | null
    const detail = body?.error
    throw new ApiError(
      localizedError(detail?.message, detail?.code ?? String(response.status)),
      response.status,
      detail?.code,
      detail?.field,
    )
  }

  const contentType = response.headers.get('Content-Type') ?? ''
  if (!contentType.includes('text/event-stream') || !response.body) {
    return (await response.json()) as CopilotRun
  }

  const reader = response.body.getReader()
  const decoder = new TextDecoder()
  let buffer = ''
  let summaryRun: CopilotRun | null = null
  let streamError: ApiError | undefined

  const processBlock = (block: string) => {
    let eventName = 'message'
    const dataLines: string[] = []
    for (const line of block.split(/\r?\n/)) {
      if (line.startsWith('event:')) {
        eventName = line.slice(6).trim()
      } else if (line.startsWith('data:')) {
        dataLines.push(line.slice(5).trim())
      }
    }
    if (dataLines.length === 0) return
    const rawData = dataLines.join('\n')
    try {
      const parsed = JSON.parse(rawData) as unknown
      if (eventName === 'run_summary') {
        summaryRun = parsed as CopilotRun
      } else if (eventName === 'error') {
        const detail = parsed as { error_code?: string; error_message?: string }
        streamError = new ApiError(localizedError(detail.error_message, detail.error_code), 500, detail.error_code)
      } else {
        onEvent?.(eventName, parsed)
      }
    } catch {
      /* ignore malformed SSE frame */
    }
  }

  while (true) {
    const { done, value } = await reader.read()
    if (done) break
    buffer += decoder.decode(value, { stream: true })
    let idx = buffer.indexOf('\n\n')
    while (idx >= 0) {
      const chunk = buffer.slice(0, idx)
      buffer = buffer.slice(idx + 2)
      if (chunk.trim()) {
        processBlock(chunk)
      }
      idx = buffer.indexOf('\n\n')
    }
  }
  if (buffer.trim()) {
    processBlock(buffer)
  }
  if (!summaryRun) {
    if (streamError) throw streamError
    throw new ApiError(localizedError(undefined, 'internal_error'), 500, 'internal_error')
  }
  return summaryRun
}

// --- Server-side Copywriting Drafts & Compliance ---

export interface CopywritingDraft {
  id: string
  workspace_id: string
  owner_user_id: string
  template: string
  topic: string
  audience: string
  target_length: number
  reference_text: string
  output_text: string
  created_at: string
  updated_at: string
}

export interface ComplianceIssue {
  term: string
  severity: 'error' | 'warning'
  category: string
  suggestion: string
  position: number
}

export async function listCopywritingDrafts(workspaceId: string): Promise<CopywritingDraft[]> {
  const res = await request<{ items: CopywritingDraft[] }>(
    `/copywriting/drafts?workspace_id=${encodeURIComponent(workspaceId)}`,
  )
  return res.items ?? []
}

export function createCopywritingDraft(payload: {
  workspace_id: string
  template: string
  topic: string
  audience?: string
  target_length?: number
  reference_text?: string
  output_text: string
}): Promise<CopywritingDraft> {
  return request<CopywritingDraft>('/copywriting/drafts', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  })
}

export function deleteCopywritingDraft(id: string): Promise<{ deleted: boolean; id: string }> {
  return request<{ deleted: boolean; id: string }>(`/copywriting/drafts/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  })
}

export function checkCopywritingCompliance(text: string): Promise<{ issues: ComplianceIssue[]; passed: boolean }> {
  return request<{ issues: ComplianceIssue[]; passed: boolean }>('/copywriting/compliance-check', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ text }),
  })
}

// --- Creative Templates & Durable Workflow Runs ---

export interface CreativeTemplateRecord {
  id: string
  workspace_id: string
  owner_user_id: string
  category: string
  title: string
  prompt: string
  aspect_ratio: string
  negative_prompt: string
  created_at: string
  updated_at: string
}

export interface WorkflowStepState {
  key: string
  label: string
  enabled: boolean
  status: 'pending' | 'skipped' | 'running' | 'succeeded' | 'failed'
  output?: string
  media_url?: string
  error_message?: string
}

export interface WorkflowRunRecord {
  id: string
  workspace_id: string
  owner_user_id: string
  title: string
  brief: string
  aspect_ratio: string
  steps: WorkflowStepState[]
  status: 'queued' | 'running' | 'succeeded' | 'failed'
  error_message?: string
  result?: Record<string, unknown>
  created_at: string
  updated_at: string
  completed_at?: string | null
}

export async function listCreativeTemplates(workspaceId: string): Promise<CreativeTemplateRecord[]> {
  const res = await request<{ items: CreativeTemplateRecord[] }>(
    `/workflows/templates?workspace_id=${encodeURIComponent(workspaceId)}`,
  )
  return res.items ?? []
}

export function createCreativeTemplate(payload: {
  workspace_id: string
  category: string
  title: string
  prompt: string
  aspect_ratio?: string
  negative_prompt?: string
}): Promise<CreativeTemplateRecord> {
  return request<CreativeTemplateRecord>('/workflows/templates', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  })
}

export function deleteCreativeTemplate(id: string): Promise<{ deleted: boolean; id: string }> {
  return request<{ deleted: boolean; id: string }>(`/workflows/templates/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  })
}

export async function listWorkflowRuns(workspaceId: string): Promise<WorkflowRunRecord[]> {
  const res = await request<{ items: WorkflowRunRecord[] }>(
    `/workflows/runs?workspace_id=${encodeURIComponent(workspaceId)}`,
  )
  return res.items ?? []
}

export function startWorkflowRun(payload: {
  workspace_id: string
  title: string
  brief: string
  aspect_ratio: string
  steps: string[]
}): Promise<WorkflowRunRecord> {
  return request<WorkflowRunRecord>('/workflows/runs', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  })
}

export async function startBatchWorkflowRuns(payload: {
  workspace_id: string
  aspect_ratio: string
  steps: string[]
  items: Array<{ title: string; brief: string }>
}): Promise<{ items: WorkflowRunRecord[]; count: number }> {
  return request<{ items: WorkflowRunRecord[]; count: number }>('/workflows/runs/batch', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  })
}

// --- Editable Agent Profiles ---

export interface AgentProfileRecord {
  id: string
  slug: string
  name: string
  description: string
  studio_domain: string
  slot_code: string
  system_prompt: string
  temperature: number
  max_iterations: number
  bound_skill_slugs: string[]
  bound_mcp_codes: string[]
  status: 'active' | 'disabled'
  created_by: string
  created_at: string
  updated_at: string
}

export async function listAgentProfiles(): Promise<AgentProfileRecord[]> {
  const res = await request<{ items: AgentProfileRecord[] }>('/admin/agent/profiles')
  return res.items ?? []
}

export function createAgentProfile(payload: {
  slug: string
  name: string
  description?: string
  studio_domain?: string
  slot_code?: string
  system_prompt?: string
  temperature?: number
  max_iterations?: number
  bound_skill_slugs?: string[]
  bound_mcp_codes?: string[]
  status?: 'active' | 'disabled'
}): Promise<AgentProfileRecord> {
  return request<AgentProfileRecord>('/admin/agent/profiles', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  })
}

export function updateAgentProfile(
  id: string,
  payload: {
    slug?: string
    name?: string
    description?: string
    studio_domain?: string
    slot_code?: string
    system_prompt?: string
    temperature?: number
    max_iterations?: number
    bound_skill_slugs?: string[]
    bound_mcp_codes?: string[]
    status?: 'active' | 'disabled'
  },
): Promise<AgentProfileRecord> {
  return request<AgentProfileRecord>(`/admin/agent/profiles/${encodeURIComponent(id)}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  })
}

export function deleteAgentProfile(id: string): Promise<{ deleted: boolean; id: string }> {
  return request<{ deleted: boolean; id: string }>(`/admin/agent/profiles/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  })
}
