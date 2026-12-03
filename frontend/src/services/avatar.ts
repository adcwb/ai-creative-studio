import { request } from '../api'

export type EngineMode = 'musetalk_1_5' | 'echomimic_v2' | 'flashhead_rtc'
export type OutputMode = 'obs_clean' | 'rtmp_push'
export type LiveState = 'idle' | 'script_cruise' | 'danmaku_interject' | 'human_takeover' | 'stopped'

export interface AvatarProfile {
  id: string
  workspace_id: string
  owner_user_id: string
  name: string
  portrait_image_url?: string
  base_video_url?: string
  voice_id: string
  preferred_engine: EngineMode
  ai_watermark_required: boolean
  status: string
  created_at: string
  updated_at: string
}

export interface AvatarJob {
  id: string
  workspace_id: string
  owner_user_id: string
  avatar_profile_id: string
  engine_mode: EngineMode
  script_text: string
  resolution: string
  fps: number
  ai_watermark_applied: boolean
  task_id: string
  output_url?: string
  status: string
  created_at: string
  updated_at: string
}

export interface DanmakuItem {
  id: string
  author: string
  content: string
  priority: number
}

export interface LiveSession {
  id: string
  workspace_id: string
  owner_user_id: string
  avatar_profile_id: string
  title: string
  output_mode: OutputMode
  rtmp_target_url?: string
  state: LiveState
  script_queue: string[]
  danmaku_queue: DanmakuItem[]
  human_takeover_active: boolean
  ai_watermark_applied: boolean
  created_at: string
  updated_at: string
}

export interface WebRTCSignalResponse {
  session_id: string
  engine: string
  vad: string
  sdp_answer: string
  barge_in_enabled: boolean
  ai_watermark_applied: boolean
}

export async function listAvatarProfiles(workspaceId: string, signal?: AbortSignal): Promise<AvatarProfile[]> {
  const res = await request<{ items: AvatarProfile[] }>(
    `/avatars/profiles?workspace_id=${encodeURIComponent(workspaceId)}`,
    { signal },
  )
  return res.items ?? []
}

export async function createAvatarProfile(input: {
  workspace_id: string
  name: string
  portrait_image_url?: string
  base_video_url?: string
  voice_id: string
  preferred_engine?: EngineMode
}): Promise<AvatarProfile> {
  return request<AvatarProfile>('/avatars/profiles', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  })
}

export async function listAvatarJobs(workspaceId: string, signal?: AbortSignal): Promise<AvatarJob[]> {
  const res = await request<{ items: AvatarJob[] }>(
    `/avatars/jobs?workspace_id=${encodeURIComponent(workspaceId)}`,
    { signal },
  )
  return res.items ?? []
}

export async function createAvatarJob(input: {
  workspace_id: string
  avatar_profile_id: string
  engine_mode?: EngineMode
  script_text: string
  resolution?: string
  fps?: number
}): Promise<AvatarJob> {
  return request<AvatarJob>('/avatars/jobs', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  })
}

export async function negotiateAvatarWebRTC(input: {
  avatar_profile_id: string
  sdp_offer: string
  barge_in_enabled: boolean
}): Promise<WebRTCSignalResponse> {
  return request<WebRTCSignalResponse>('/avatars/webrtc/signal', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  })
}

export async function listLiveSessions(workspaceId: string, signal?: AbortSignal): Promise<LiveSession[]> {
  const res = await request<{ items: LiveSession[] }>(
    `/avatars/live?workspace_id=${encodeURIComponent(workspaceId)}`,
    { signal },
  )
  return res.items ?? []
}

export async function startLiveSession(input: {
  workspace_id: string
  avatar_profile_id: string
  title: string
  output_mode: OutputMode
  rtmp_target_url?: string
  script_queue?: string[]
}): Promise<LiveSession> {
  return request<LiveSession>('/avatars/live', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  })
}

export async function enqueueLiveDanmaku(
  sessionId: string,
  input: { author: string; content: string; priority: number },
): Promise<LiveSession> {
  return request<LiveSession>(`/avatars/live/${encodeURIComponent(sessionId)}/danmaku`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  })
}

export async function switchLiveState(
  sessionId: string,
  state: LiveState,
): Promise<LiveSession> {
  return request<LiveSession>(`/avatars/live/${encodeURIComponent(sessionId)}/state`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ state }),
  })
}
