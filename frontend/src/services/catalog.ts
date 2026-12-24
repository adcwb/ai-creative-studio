import { request } from '../api'

export type ProviderProtocol =
  | 'openai_chat'
  | 'anthropic_messages'
  | 'gemini_native'
  | 'ark_visual'
  | 'minimax_video'
  | 'kling_video'
  | 'comfyui_http'
  | 'autodl_comfyui'

export type ModelModality =
  | 'text_chat'
  | 'image_generation'
  | 'image_inpaint'
  | 'image_cutout'
  | 'video_generation'
  | 'audio_tts'
  | 'audio_asr'
  | 'avatar_lipsync'
  | 'avatar_rtc'

export type ComputeNodeType = 'comfyui' | 'voice_worker' | 'avatar_worker'
export type ComputeNodeStatus = 'online' | 'draining' | 'offline'

export interface ProviderItem {
  id: string
  provider_code: string
  display_name: string
  protocol: ProviderProtocol
  base_url: string
  has_credential: boolean
  max_concurrency: number
  timeout_ms: number
  status: 'active' | 'disabled'
  last_probe_at?: string | null
  last_probe_status: string
  created_at: string
  updated_at: string
}

export interface CreateProviderPayload {
  provider_code: string
  display_name: string
  protocol: ProviderProtocol
  base_url: string
  api_key?: string
  max_concurrency?: number
  timeout_ms?: number
}

export interface ComputeNodeItem {
  id: string
  node_code: string
  display_name: string
  node_type: ComputeNodeType
  endpoint_url: string
  webrtc_url?: string
  gpu_info_json: Record<string, unknown>
  supported_engines: string[]
  max_slots: number
  active_leases: number
  last_heartbeat_at?: string | null
  status: ComputeNodeStatus
  created_at: string
  updated_at: string
}

export interface CreateComputeNodePayload {
  node_code: string
  display_name: string
  node_type: ComputeNodeType
  endpoint_url: string
  webrtc_url?: string
  supported_engines: string[]
  max_slots?: number
}

export interface CapabilitySpec {
  modality: ModelModality
  aspectRatios?: string[]
  resolutions?: string[]
  durations?: number[]
  maxReferenceImages?: number
  supportsInpaintMask?: boolean
  supportsFirstLastFrame?: boolean
  supportsStreaming?: boolean
  supportsToolCalling?: boolean
  maxPromptChars?: number
  brandIcon?: string
  requiredEngine?: string
}

export interface ModelCapability {
  id: string
  model_id: string
  modality: ModelModality
  capability_spec: CapabilitySpec
  enabled: boolean
  created_at: string
  updated_at: string
}

export interface ModelItem {
  id: string
  provider_id: string
  model_code: string
  display_name: string
  brand_icon?: string
  status: 'active' | 'disabled'
  capabilities: ModelCapability[]
  created_at: string
  updated_at: string
}

export interface SlotBinding {
  slot_code: string
  display_name: string
  modality: ModelModality
  primary_capability_id?: string | null
  candidate_capability_ids: string[]
  fallback_capability_id?: string | null
  updated_by?: string
  updated_at: string
}

export interface ResolvedSlotView {
  async_supported?: boolean
  binding: SlotBinding
  primary?: ModelCapability | null
  candidates?: ModelCapability[]
  fallback?: ModelCapability | null
  provider_code?: string
  model_code?: string
}

export interface TaskItem {
  id: string
  idempotency_key: string
  user_id: string
  dept_id: string
  workspace_id: string
  slot_code: string
  capability_id?: string | null
  node_id?: string | null
  status: 'queued' | 'leased' | 'running' | 'succeeded' | 'failed' | 'cancelled'
  priority: number
  payload_json: Record<string, unknown>
  result_json?: Record<string, unknown> | null
  error_code?: string
  error_message?: string
  lease_expires_at?: string | null
  attempt: number
  max_attempts: number
  created_at: string
  updated_at: string
  completed_at?: string | null
}

export interface UsageSummaryItem {
  dept_id: string
  slot_code: string
  model_id: string
  request_count: number
  input_tokens: number
  output_tokens: number
  media_seconds: number
  avg_latency_ms: number
}

export async function listProviders(): Promise<ProviderItem[]> {
  const res = await request<{ items: ProviderItem[] }>('/admin/catalog/providers')
  return res.items
}

export function createProvider(payload: CreateProviderPayload): Promise<ProviderItem> {
  return request<ProviderItem>('/admin/catalog/providers', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  })
}

export function updateProvider(
  id: string,
  payload: Partial<CreateProviderPayload> & { status?: 'active' | 'disabled' },
): Promise<ProviderItem> {
  return request<ProviderItem>(`/admin/catalog/providers/${id}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  })
}

export function deleteProvider(id: string): Promise<{ deleted: boolean; id: string }> {
  return request<{ deleted: boolean; id: string }>(`/admin/catalog/providers/${id}`, {
    method: 'DELETE',
  })
}

export function probeProvider(id: string): Promise<ProviderItem> {
  return request<ProviderItem>(`/admin/catalog/providers/${id}/probe`, {
    method: 'POST',
    timeoutMs: 45000,
  })
}

export interface UpstreamModelItem {
  id: string
  display_name?: string
  owned_by?: string
}

export async function discoverProviderModels(providerId: string): Promise<UpstreamModelItem[]> {
  const res = await request<{ items: UpstreamModelItem[] }>(
    `/admin/catalog/providers/${providerId}/models`,
    { timeoutMs: 45000 },
  )
  return res.items ?? []
}

export interface SyncProviderModelsResult {
  provider_id: string
  provider_name: string
  total: number
  created: number
  updated?: number
  skipped: number
  models: ModelItem[]
}

export function syncProviderModels(providerId: string): Promise<SyncProviderModelsResult> {
  return request<SyncProviderModelsResult>(`/admin/catalog/providers/${providerId}/sync-models`, {
    method: 'POST',
    timeoutMs: 45000,
  })
}

export async function listComputeNodes(): Promise<ComputeNodeItem[]> {
  const res = await request<{ items: ComputeNodeItem[] }>('/admin/catalog/nodes')
  return res.items
}

export function createComputeNode(payload: CreateComputeNodePayload): Promise<ComputeNodeItem> {
  return request<ComputeNodeItem>('/admin/catalog/nodes', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  })
}

export function updateComputeNode(
  id: string,
  payload: Partial<Omit<CreateComputeNodePayload, 'node_code' | 'node_type'>> & {
    status?: ComputeNodeStatus
  },
): Promise<ComputeNodeItem> {
  return request<ComputeNodeItem>(`/admin/catalog/nodes/${id}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  })
}

export function probeComputeNode(id: string): Promise<ComputeNodeItem> {
  return request<ComputeNodeItem>(`/admin/catalog/nodes/${id}/probe`, {
    method: 'POST',
    timeoutMs: 45000,
  })
}

export async function listModels(): Promise<ModelItem[]> {
  const res = await request<{ items: ModelItem[] }>('/admin/catalog/models')
  return res.items
}

export function createModel(payload: {
  provider_id: string
  model_code: string
  display_name: string
  brand_icon?: string
}): Promise<ModelItem> {
  return request<ModelItem>('/admin/catalog/models', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  })
}

export function updateModel(
  id: string,
  payload: { display_name?: string; brand_icon?: string; status?: 'active' | 'disabled' },
): Promise<ModelItem> {
  return request<ModelItem>(`/admin/catalog/models/${id}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  })
}

export function upsertCapability(
  modelID: string,
  payload: { modality: ModelModality; capability_spec: CapabilitySpec; enabled?: boolean },
): Promise<ModelCapability> {
  return request<ModelCapability>(`/admin/catalog/models/${modelID}/capabilities`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  })
}

export async function listAdminSlots(): Promise<ResolvedSlotView[]> {
  const res = await request<{ items: ResolvedSlotView[] }>('/admin/catalog/slots')
  return res.items
}

export async function listPublicSlots(): Promise<ResolvedSlotView[]> {
  const res = await request<{ items: ResolvedSlotView[] }>('/catalog/slots')
  return res.items
}

export function updateSlotBinding(
  slotCode: string,
  payload: {
    primary_capability_id?: string | null
    candidate_capability_ids: string[]
    fallback_capability_id?: string | null
  },
): Promise<SlotBinding> {
  return request<SlotBinding>(`/admin/catalog/slots/${encodeURIComponent(slotCode)}`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  })
}

export interface ListTasksOptions {
  status?: string
  workspaceId?: string
  limit?: number
}

export async function listOwnTasks(
  statusOrOptions?: string | ListTasksOptions,
): Promise<TaskItem[]> {
  const opts: ListTasksOptions =
    typeof statusOrOptions === 'string'
      ? { status: statusOrOptions }
      : (statusOrOptions ?? {})
  const params = new URLSearchParams()
  if (opts.workspaceId) params.set('workspace_id', opts.workspaceId)
  if (opts.status) params.set('status', opts.status)
  if (opts.limit && opts.limit > 0) params.set('limit', String(opts.limit))
  const qs = params.toString()
  const res = await request<{ items: TaskItem[] }>(`/tasks${qs ? `?${qs}` : ''}`)
  return res.items ?? []
}

export function getTask(id: string): Promise<TaskItem> {
  return request<TaskItem>(`/tasks/${encodeURIComponent(id)}`)
}

export function submitTask(payload: {
  idempotency_key: string
  workspace_id: string
  slot_code: string
  capability_id?: string | null
  params: {
    prompt?: string
    aspect_ratio?: string
    resolution?: string
    duration_seconds?: number
    reference_image_count?: number
    requires_inpaint_mask?: boolean
    requires_first_last_frame?: boolean
    extra?: Record<string, unknown>
  }
}): Promise<TaskItem> {
  return request<TaskItem>('/tasks', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  })
}

export async function listAllTasks(status?: string): Promise<TaskItem[]> {
  const query = status ? `?status=${encodeURIComponent(status)}` : ''
  const res = await request<{ items: TaskItem[] }>(`/admin/ops/tasks${query}`)
  return res.items
}

export function onTaskRetried(handler: (task: TaskItem) => void) {
  const listener = (event: Event) => handler((event as CustomEvent<TaskItem>).detail)
  window.addEventListener('studio-task-retried', listener)
  return () => window.removeEventListener('studio-task-retried', listener)
}

export async function retryTask(id: string): Promise<TaskItem> {
  const task = await request<TaskItem>('/tasks/' + encodeURIComponent(id) + '/retry', { method: 'POST' })
  window.dispatchEvent(new CustomEvent('studio-task-retried', { detail: task }))
  return task
}

export function cancelTask(id: string): Promise<TaskItem> {
  return request<TaskItem>(`/tasks/${id}/cancel`, { method: 'POST' })
}

export function deleteTask(id: string): Promise<{ deleted: boolean; id: string }> {
  return request<{ deleted: boolean; id: string }>(`/tasks/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  })
}

export function reclaimExpiredTasks(): Promise<{ reclaimed: number }> {
  return request<{ reclaimed: number }>('/admin/ops/tasks/reclaim', { method: 'POST' })
}

export async function listUsageSummaries(deptId?: string): Promise<UsageSummaryItem[]> {
  const query = deptId ? `?dept_id=${encodeURIComponent(deptId)}` : ''
  const res = await request<{ items: UsageSummaryItem[] }>(`/admin/ops/usage${query}`)
  return res.items
}
