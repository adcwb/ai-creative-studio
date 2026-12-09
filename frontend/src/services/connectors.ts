import { request } from '../api'

export type ConnectorAuthMode = 'qr_oauth' | 'oauth_device_url' | 'qr_or_cookie' | (string & {})

export interface ConnectorStatusReport {
  code: string
  name: string
  vendor: string
  category: string
  description: string
  auth_mode: ConnectorAuthMode
  install_method: string
  docs_url?: string
  capabilities: string[]
  resource_kinds: string[]
  skill_slug?: string
  env_override_key?: string
  enabled: boolean
  binary_override?: string
  installed: boolean
  binary_path?: string
  version?: string
  latest_version?: string
  update_available: boolean
  logged_in: boolean
  credential_status?: string
  account_label?: string
  expires_at?: string
  skill_installed: boolean
  skill_path?: string
  auth_isolation_mode: string
  write_publish_ready: boolean
  oauth_configured?: boolean
  oauth_app_id?: string
  oauth_redirect_uri?: string
  prereq_hint?: string
  message?: string
}

export interface ConnectorUpdateConfigInput {
  enabled?: boolean
  binary_override?: string
  notes?: string
  oauth_app_id?: string
  oauth_app_secret?: string
  oauth_redirect_uri?: string
}

export interface ConnectorAuthBeginInput {
  force?: boolean
  app_id?: string
  app_secret?: string
  cookie?: string
  tenant?: string
}

export interface ConnectorAuthBeginResult {
  status: string
  qr_data_uri?: string
  auth_url?: string
  expires_at?: string
  account_label?: string
  instructions?: string
  guide_url?: string
}

export interface ConnectorAuthCompleteResult {
  status: string
  logged_in: boolean
  account_label?: string
  expires_at?: string
  retry_after_seconds?: number
  message?: string
}

export interface ConnectorResourceItem {
  id: string
  kind: string
  title: string
  summary?: string
  cover_url?: string
  source_url?: string
  author?: string
  updated_at?: string
  text?: string
  image_urls?: string[]
  metrics?: Record<string, number>
  media_type?: string
}

export interface ConnectorResourceListResult {
  items: ConnectorResourceItem[]
  next_cursor?: string
  has_more: boolean
  message?: string
}

export interface ConnectorResourceContent {
  id: string
  kind?: string
  title?: string
  text: string
  source_url?: string
  image_urls?: string[]
  author?: string
  updated_at?: string
}

export interface ConnectorPublishPrepInput {
  project_id?: string
  title: string
  description?: string
  hashtags?: string[]
  width?: number
  height?: number
  duration_sec?: number
  media_url?: string
}

export interface ConnectorPublishPrepPlan {
  title: string
  formatted_caption: string
  aspect_ratio: string
  spec_compatible: boolean
  warnings: string[]
  cli_capability_mode: string
  recommended_flow: string[]
  jianying_ready: boolean
  dry_run_command?: string
}

const JSON_HEADERS = { 'Content-Type': 'application/json' }

export async function listAdminConnectors(): Promise<ConnectorStatusReport[]> {
  const res = await request<{ items?: ConnectorStatusReport[] }>('/admin/connectors')
  return res.items ?? []
}

export function installAdminConnector(code: string): Promise<ConnectorStatusReport> {
  return request<ConnectorStatusReport>(`/admin/connectors/${encodeURIComponent(code)}/install`, {
    method: 'POST',
    headers: JSON_HEADERS,
    body: '{}',
  })
}

export function updateAdminConnectorConfig(
  code: string,
  input: ConnectorUpdateConfigInput,
): Promise<ConnectorStatusReport> {
  return request<ConnectorStatusReport>(`/admin/connectors/${encodeURIComponent(code)}`, {
    method: 'PATCH',
    headers: JSON_HEADERS,
    body: JSON.stringify(input),
  })
}

export async function listUserConnectors(): Promise<ConnectorStatusReport[]> {
  const res = await request<{ items?: ConnectorStatusReport[] }>('/connectors')
  return res.items ?? []
}

export function beginConnectorAuth(
  code: string,
  input: ConnectorAuthBeginInput = {},
): Promise<ConnectorAuthBeginResult> {
  return request<ConnectorAuthBeginResult>(`/connectors/${encodeURIComponent(code)}/auth/begin`, {
    method: 'POST',
    headers: JSON_HEADERS,
    body: JSON.stringify(input),
  })
}

export function completeConnectorAuth(code: string): Promise<ConnectorAuthCompleteResult> {
  return request<ConnectorAuthCompleteResult>(
    `/connectors/${encodeURIComponent(code)}/auth/complete`,
    {
      method: 'POST',
      headers: JSON_HEADERS,
      body: '{}',
    },
  )
}

export function logoutConnectorAuth(code: string): Promise<{ logged_out: boolean }> {
  return request<{ logged_out: boolean }>(`/connectors/${encodeURIComponent(code)}/auth/logout`, {
    method: 'POST',
    headers: JSON_HEADERS,
    body: '{}',
  })
}

export function listConnectorResources(
  code: string,
  params: { kind?: string; query?: string; count?: number; cursor?: string } = {},
): Promise<ConnectorResourceListResult> {
  const qs = new URLSearchParams()
  if (params.kind) qs.set('kind', params.kind)
  if (params.query) qs.set('query', params.query)
  if (typeof params.count === 'number' && params.count > 0) {
    qs.set('count', String(params.count))
  }
  if (params.cursor) qs.set('cursor', params.cursor)
  const suffix = qs.toString() ? `?${qs.toString()}` : ''
  return request<ConnectorResourceListResult>(
    `/connectors/${encodeURIComponent(code)}/resources${suffix}`,
  )
}

export function readConnectorResource(
  code: string,
  id: string,
  kind?: string,
): Promise<ConnectorResourceContent> {
  return request<ConnectorResourceContent>(
    `/connectors/${encodeURIComponent(code)}/resources/read`,
    {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify({ id, kind }),
    },
  )
}

export function prepareConnectorPublish(
  code: string,
  input: ConnectorPublishPrepInput,
): Promise<ConnectorPublishPrepPlan> {
  return request<ConnectorPublishPrepPlan>(
    `/connectors/${encodeURIComponent(code)}/publish-prep`,
    {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify(input),
    },
  )
}
