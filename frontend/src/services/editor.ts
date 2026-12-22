import { ApiError, baseURL, request } from '../api'

export type TrackKind = 'video' | 'overlay' | 'voice' | 'bgm' | 'sfx' | 'subtitle'

export interface SubtitleStyle {
  font_name?: string
  font_size?: number
  primary_color?: string
  outline_color?: string
  alignment?: number
  margin_v?: number
}

export interface TransitionSpec {
  kind: 'none' | 'cross_dissolve' | 'fade_black' | 'wipe'
  duration_ms: number
}

export interface KeyframeSpec {
  time_ms: number
  property: string
  value: number
}

export interface DuckingConfig {
  enabled: boolean
  target_db: number
  attack_ms: number
  release_ms: number
}

export interface TimelineClip {
  id: string
  label: string
  media_url?: string
  start_ms: number
  duration_ms: number
  trim_in_ms: number
  trim_out_ms: number
  volume: number
  speed?: number
  text?: string
  voice_id?: string
  transition?: TransitionSpec
  keyframes?: KeyframeSpec[]
}

export interface TimelineTrack {
  id: string
  kind: TrackKind
  name: string
  muted: boolean
  clips: TimelineClip[]
}

export interface EditorProject {
  id: string
  workspace_id: string
  owner_user_id: string
  dept_id: string
  title: string
  fps: number
  width: number
  height: number
  tracks_json: TimelineTrack[]
  ducking_json: DuckingConfig
  subtitle_style?: SubtitleStyle
  last_render_task_id?: string
  last_render_url?: string
  created_at: string
  updated_at: string
}

export async function listEditorProjects(workspaceId: string): Promise<EditorProject[]> {
  const res = await request<{ items: EditorProject[] }>(
    `/editor/projects?workspace_id=${encodeURIComponent(workspaceId)}`,
  )
  return res.items ?? []
}

export async function createEditorProject(input: {
  workspace_id: string
  title: string
  fps?: number
  width?: number
  height?: number
  tracks_json?: TimelineTrack[]
  ducking_json?: DuckingConfig
  subtitle_style?: SubtitleStyle
}): Promise<EditorProject> {
  return request<EditorProject>('/editor/projects', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  })
}

export async function getEditorProject(projectId: string): Promise<EditorProject> {
  return request<EditorProject>(`/editor/projects/${encodeURIComponent(projectId)}`)
}

export async function deleteEditorProject(projectId: string): Promise<{ deleted: boolean; id: string }> {
  return request<{ deleted: boolean; id: string }>(`/editor/projects/${encodeURIComponent(projectId)}`, {
    method: 'DELETE',
  })
}

export interface EditorStoryboardSource {
  series_id: string
  episode_id: string
}

export function getEditorStoryboardSource(projectId: string, signal: AbortSignal) {
  return request<{ source: EditorStoryboardSource | null }>(
    `/editor/projects/${encodeURIComponent(projectId)}/storyboard-source`,
    { signal },
  )
}

export async function updateEditorProject(
  projectId: string,
  input: {
    title?: string
    fps?: number
    width?: number
    height?: number
    tracks_json: TimelineTrack[]
    ducking_json?: DuckingConfig
    subtitle_style?: SubtitleStyle
  },
): Promise<EditorProject> {
  return request<EditorProject>(`/editor/projects/${encodeURIComponent(projectId)}`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  })
}

export function createEditorRoughCut(projectId: string): Promise<EditorProject> {
  return request<EditorProject>(`/editor/projects/${encodeURIComponent(projectId)}/rough-cut`, {
    method: 'POST',
    timeoutMs: 300000,
  })
}

export type SubtitleMode = 'burn' | 'embedded' | 'off'

export async function triggerEditorRender(
  projectId: string,
  subtitles: SubtitleMode = 'burn',
): Promise<{ task_id: string; project: EditorProject }> {
  return request<{ task_id: string; project: EditorProject }>(
    `/editor/projects/${encodeURIComponent(projectId)}/render` + (subtitles === 'burn' ? '' : '?subtitles=' + subtitles),
    { method: 'POST' },
  )
}

export async function exportJianYingDraft(projectId: string): Promise<Blob> {
  const response = await fetch(
    `${baseURL}/api/v1/editor/projects/${encodeURIComponent(projectId)}/export/jianying`,
    { credentials: 'include' },
  )
  if (!response.ok) {
    let message = `剪映草稿导出失败 (${response.status})`
    let code: string | undefined
    let field: string | undefined
    try {
      const data = (await response.json()) as {
        error?: { code?: string; message?: string; field?: string }
      }
      if (data?.error?.message) message = data.error.message
      code = data?.error?.code
      field = data?.error?.field
    } catch {
      // keep HTTP fallback message
    }
    throw new ApiError(message, response.status, code, field)
  }
  return response.blob()
}
