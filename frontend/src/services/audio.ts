import { baseURL, request } from '../api'

export type VoiceScope = 'self' | 'group' | 'dept' | 'company'

export interface VoiceProfile {
  id: string
  workspace_id: string
  owner_user_id: string
  dept_id: string
  scope: VoiceScope | string
  name: string
  language: string
  engine: string
  reference_audio_url?: string
  reference_duration_sec: number
  reference_transcript?: string
  tags: string[]
  is_builtin: boolean
  created_at: string
  updated_at: string
}

export interface CloneVoiceInput {
  workspace_id: string
  scope?: VoiceScope
  name: string
  language?: string
  engine?: string
  reference_audio_url: string
  reference_duration_sec: number
  reference_transcript?: string
  tags?: string[]
}

export interface DubbingLine {
  id: string
  character_name: string
  voice_id: string
  text: string
  emotion?: string
  speed: number
  pause_ms: number
  output_task_id?: string
  output_url?: string
}

export interface DubbingProject {
  id: string
  workspace_id: string
  owner_user_id: string
  title: string
  lines_json: DubbingLine[]
  created_at: string
  updated_at: string
}

export interface WordTimestamp {
  word: string
  start_ms: number
  end_ms: number
}

export interface TranscriptSegment {
  id: string
  speaker?: string
  text: string
  start_ms: number
  end_ms: number
  words?: WordTimestamp[]
}

export interface Transcript {
  task_id?: string
  error_message?: string
  id: string
  workspace_id: string
  owner_user_id: string
  title: string
  source_media_url: string
  language: string
  hotwords: string[]
  diarization_enabled: boolean
  segments_json: TranscriptSegment[]
  status: string
  created_at: string
  updated_at: string
}

export interface CreateTranscriptInput {
  workspace_id: string
  title: string
  source_media_url: string
  language?: string
  hotwords?: string[]
  diarization_enabled: boolean
}

export async function listVoices(workspaceId: string): Promise<VoiceProfile[]> {
  const res = await request<{ items: VoiceProfile[] }>(
    `/audio/voices?workspace_id=${encodeURIComponent(workspaceId)}`,
  )
  return res.items ?? []
}

export async function cloneVoice(input: CloneVoiceInput): Promise<VoiceProfile> {
  return request<VoiceProfile>('/audio/voices', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  })
}

export async function deleteVoice(voiceId: string): Promise<{ deleted: boolean; id: string }> {
  return request<{ deleted: boolean; id: string }>(
    `/audio/voices/${encodeURIComponent(voiceId)}`,
    { method: 'DELETE' },
  )
}

export async function listDubbingProjects(workspaceId: string): Promise<DubbingProject[]> {
  const res = await request<{ items: DubbingProject[] }>(
    `/audio/dubbing?workspace_id=${encodeURIComponent(workspaceId)}`,
  )
  return res.items ?? []
}

export async function createDubbingProject(input: {
  workspace_id: string
  title: string
  lines_json?: DubbingLine[]
}): Promise<DubbingProject> {
  return request<DubbingProject>('/audio/dubbing', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  })
}

export async function updateDubbingProject(
  projectId: string,
  input: { title?: string; lines_json: DubbingLine[] },
): Promise<DubbingProject> {
  return request<DubbingProject>(`/audio/dubbing/${encodeURIComponent(projectId)}`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  })
}

export async function deleteDubbingProject(projectId: string): Promise<{ deleted: boolean; id: string }> {
  return request<{ deleted: boolean; id: string }>(`/audio/dubbing/${encodeURIComponent(projectId)}`, {
    method: 'DELETE',
  })
}

export async function exportDubbingBundle(projectId: string): Promise<Blob> {
  const response = await fetch(
    `${baseURL}/api/v1/audio/dubbing/${encodeURIComponent(projectId)}/export`,
    { credentials: 'include' },
  )
  if (!response.ok) {
    throw new Error(`dubbing bundle export failed (${response.status})`)
  }
  return response.blob()
}

export async function synthesizeDubbingLine(
  projectId: string,
  lineId: string,
): Promise<{ task_id: string; project: DubbingProject }> {
  return request<{ task_id: string; project: DubbingProject }>(
    `/audio/dubbing/${encodeURIComponent(projectId)}/lines/${encodeURIComponent(lineId)}/synthesize`,
    { method: 'POST' },
  )
}

export async function listTranscripts(workspaceId: string): Promise<Transcript[]> {
  const res = await request<{ items: Transcript[] }>(
    `/audio/transcripts?workspace_id=${encodeURIComponent(workspaceId)}`,
  )
  return res.items ?? []
}

export async function createTranscript(
  input: CreateTranscriptInput,
): Promise<{ transcript: Transcript; task_id: string }> {
  return request<{ transcript: Transcript; task_id: string }>('/audio/transcripts', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  })
}

export async function updateTranscriptSegments(
  transcriptId: string,
  segments_json: TranscriptSegment[],
): Promise<Transcript> {
  return request<Transcript>(`/audio/transcripts/${encodeURIComponent(transcriptId)}/segments`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ segments_json }),
  })
}

export async function exportSubtitles(
  transcriptId: string,
  format: 'srt' | 'vtt',
): Promise<string> {
  const response = await fetch(
    `${baseURL}/api/v1/audio/transcripts/${encodeURIComponent(transcriptId)}/export?format=${encodeURIComponent(format)}`,
    { credentials: 'include' },
  )
  if (!response.ok) {
    throw new Error(`subtitle export failed (${response.status})`)
  }
  return response.text()
}

export interface GenerateSoundFXInput {
  workspace_id: string
  kind: 'bgm' | 'sfx'
  style?: string
  prompt: string
  duration_sec: number
}

export async function generateSoundFX(input: GenerateSoundFXInput): Promise<{ task_id: string }> {
  return request<{ task_id: string }>('/audio/sound-effects/generate', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  })
}
