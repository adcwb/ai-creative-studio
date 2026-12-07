import { request } from '../api'

export interface DouyinStatusReport {
  installed: boolean
  binary_path?: string
  version?: string
  latest_version?: string
  update_available: boolean
  logged_in: boolean
  credential_status?: string
  open_id?: string
  expires_at?: string
  skill_installed: boolean
  skill_path?: string
  auth_isolation_mode: string
  write_publish_ready: boolean
  capabilities: string[]
  message?: string
}

export interface DouyinAuthBeginResult {
  status: string
  qr_data_uri?: string
  expires_at?: string
  open_id?: string
  instructions?: string
  guide_url?: string
}

export interface DouyinAuthCompleteResult {
  status: string
  logged_in: boolean
  open_id?: string
  expires_at?: string
  retry_after_seconds?: number
  message?: string
}

export interface DouyinVideoItem {
  item_id: string
  title: string
  cover_url?: string
  share_url?: string
  create_time?: number
  play_count?: number
  digg_count?: number
  comment_count?: number
  share_count?: number
  high_quality_text?: string
  media_type?: string
}

export interface DouyinVideoListResult {
  items: DouyinVideoItem[]
  cursor?: number
  has_more: boolean
}

export interface DouyinVideoTextResult {
  item_id: string
  high_quality_text: string
  log_id?: string
}

export interface DouyinPublishPrepInput {
  project_id?: string
  title: string
  description?: string
  hashtags?: string[]
  width?: number
  height?: number
  duration_sec?: number
  media_url?: string
}

export interface DouyinPublishPrepPlan {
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

export function getDouyinAdminStatus(): Promise<DouyinStatusReport> {
  return request<DouyinStatusReport>('/admin/integrations/douyin/status')
}

export function installDouyinCli(): Promise<DouyinStatusReport> {
  return request<DouyinStatusReport>('/admin/integrations/douyin/install', {
    method: 'POST',
    headers: JSON_HEADERS,
    body: '{}',
  })
}

export function getDouyinUserStatus(): Promise<DouyinStatusReport> {
  return request<DouyinStatusReport>('/integrations/douyin/status')
}

export function beginDouyinAuth(force = false): Promise<DouyinAuthBeginResult> {
  return request<DouyinAuthBeginResult>('/integrations/douyin/auth/begin', {
    method: 'POST',
    headers: JSON_HEADERS,
    body: JSON.stringify({ force }),
  })
}

export function completeDouyinAuth(): Promise<DouyinAuthCompleteResult> {
  return request<DouyinAuthCompleteResult>('/integrations/douyin/auth/complete', {
    method: 'POST',
    headers: JSON_HEADERS,
    body: '{}',
  })
}

export function logoutDouyinAuth(): Promise<{ logged_out: boolean }> {
  return request<{ logged_out: boolean }>('/integrations/douyin/auth/logout', {
    method: 'POST',
    headers: JSON_HEADERS,
    body: '{}',
  })
}

export function listDouyinVideos(count = 10, cursor = 0): Promise<DouyinVideoListResult> {
  const qs = new URLSearchParams({ count: String(count) })
  if (cursor > 0) qs.set('cursor', String(cursor))
  return request<DouyinVideoListResult>(`/integrations/douyin/videos?${qs}`)
}

export function listDouyinFavorites(count = 10, cursor = 0): Promise<DouyinVideoListResult> {
  const qs = new URLSearchParams({ count: String(count) })
  if (cursor > 0) qs.set('cursor', String(cursor))
  return request<DouyinVideoListResult>(`/integrations/douyin/favorites?${qs}`)
}

export function extractDouyinVideoText(itemId: string): Promise<DouyinVideoTextResult> {
  return request<DouyinVideoTextResult>('/integrations/douyin/videos/text', {
    method: 'POST',
    headers: JSON_HEADERS,
    body: JSON.stringify({ item_id: itemId }),
  })
}

export function prepareDouyinPublish(input: DouyinPublishPrepInput): Promise<DouyinPublishPrepPlan> {
  return request<DouyinPublishPrepPlan>('/integrations/douyin/publish-prep', {
    method: 'POST',
    headers: JSON_HEADERS,
    body: JSON.stringify(input),
  })
}
