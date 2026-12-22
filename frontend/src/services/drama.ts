import { request } from '../api'

export type ShotMediaKind = 'image' | 'video' | 'audio'

export type AssetKind = 'character' | 'scene' | 'prop'

export interface DramaSeries {
  id: string
  workspace_id: string
  owner_user_id: string
  dept_id: string
  title: string
  world_setting: string
  style_guide: string
  created_at: string
  updated_at: string
}

export interface BibleAsset {
  id: string
  series_id: string
  kind: AssetKind
  name: string
  description: string
  locked_version: number
  ref_image_urls: string[]
  voice_id?: string
  style_tokens: string[]
  created_at: string
  updated_at: string
}

export interface ScriptParagraph {
  id: string
  index: number
  speaker?: string
  text: string
}

export interface DramaEpisode {
  id: string
  series_id: string
  episode_number: number
  title: string
  script_text: string
  paragraphs_json: ScriptParagraph[]
  created_at: string
  updated_at: string
}

export interface TenElements {
  shot_size: string
  camera_angle: string
  camera_movement: string
  subject_action: string
  dialogue: string
  lighting: string
  atmosphere: string
  sound_fx: string
  duration_sec: number
  aspect_ratio: string
}

export interface AssetPinRef {
  asset_id: string
  asset_kind: AssetKind
  pinned_version: number
  voice_id?: string
}

export interface ShotCandidate {
  id: string
  task_id: string
  slot_code: string
  kind?: ShotMediaKind | string
  status?: 'queued' | 'running' | 'succeeded' | 'failed' | string
  error_message?: string
  model_code?: string
  media_url: string
  seed?: number
  selected: boolean
  created_at?: string
}

export interface DramaGenerationRun {
  id: string
  workspace_id: string
  series_id: string
  episode_id?: string
  kind: 'script' | 'storyboard' | string
  status: 'running' | 'succeeded' | 'failed' | string
  prompt_summary?: string
  model_code?: string
  result_episode_id?: string
  shot_count?: number
  error_message?: string
  created_by?: string
  created_at: string
  updated_at: string
  completed_at?: string | null
}

export interface DramaShot {
  id: string
  episode_id: string
  sequence_no: number
  source_paragraph_id: string
  title: string
  ten_elements_json: TenElements
  pinned_assets_json: AssetPinRef[]
  candidates_json: ShotCandidate[]
  selected_candidate_id: string
  status: string
  created_at: string
  updated_at: string
}

export interface ContinuityConflict {
  shot_id: string
  shot_title: string
  asset_id?: string
  code: string
  message: string
}

export interface SeriesDetail {
  series: DramaSeries
  assets: BibleAsset[]
  episodes: DramaEpisode[]
}

export async function listDramaSeries(workspaceId: string): Promise<DramaSeries[]> {
  const res = await request<{ items: DramaSeries[] }>(
    `/drama/series?workspace_id=${encodeURIComponent(workspaceId)}`,
  )
  return res.items ?? []
}

export async function createDramaSeries(input: {
  workspace_id: string
  title: string
  world_setting?: string
  style_guide?: string
}): Promise<DramaSeries> {
  return request<DramaSeries>('/drama/series', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  })
}

export async function updateDramaSeries(
  seriesId: string,
  input: {
    title?: string
    world_setting?: string
    style_guide?: string
  },
): Promise<DramaSeries> {
  return request<DramaSeries>(`/drama/series/${encodeURIComponent(seriesId)}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  })
}

export async function getDramaSeriesDetail(seriesId: string): Promise<SeriesDetail> {
  return request<SeriesDetail>(`/drama/series/${encodeURIComponent(seriesId)}`)
}

export async function upsertBibleAsset(
  seriesId: string,
  input: {
    id?: string
    kind: AssetKind
    name: string
    description?: string
    ref_image_urls?: string[]
    voice_id?: string
    style_tokens?: string[]
  },
): Promise<BibleAsset> {
  return request<BibleAsset>(`/drama/series/${encodeURIComponent(seriesId)}/assets`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  })
}

export async function createDramaEpisode(
  seriesId: string,
  input: { episode_number: number; title: string; script_text: string },
): Promise<DramaEpisode> {
  return request<DramaEpisode>(`/drama/series/${encodeURIComponent(seriesId)}/episodes`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  })
}

export async function updateDramaEpisode(
  episodeId: string,
  input: { episode_number?: number; title?: string; script_text?: string },
): Promise<DramaEpisode> {
  return request<DramaEpisode>(`/drama/episodes/${encodeURIComponent(episodeId)}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  })
}

export async function reorderDramaShots(
  episodeId: string,
  shotIds: string[],
): Promise<DramaShot[]> {
  const res = await request<{ items: DramaShot[] }>(
    `/drama/episodes/${encodeURIComponent(episodeId)}/shots/reorder`,
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ shot_ids: shotIds }),
    },
  )
  return res.items ?? []
}

export interface BatchGenerateEpisodeResult {
  submitted: number
  skipped: number
  task_ids: string[]
  failed: string[]
}

export async function batchGenerateDramaEpisode(
  episodeId: string,
  kind: ShotMediaKind,
  slotCode?: string,
): Promise<BatchGenerateEpisodeResult> {
  return request<BatchGenerateEpisodeResult>(
    `/drama/episodes/${encodeURIComponent(episodeId)}/batch-generate`,
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ kind, slot_code: slotCode }),
    },
  )
}

export async function listDramaShots(episodeId: string): Promise<DramaShot[]> {
  const res = await request<{ items: DramaShot[] }>(
    `/drama/episodes/${encodeURIComponent(episodeId)}/shots`,
  )
  return res.items ?? []
}

export async function upsertDramaShot(
  episodeId: string,
  input: {
    id?: string
    sequence_no: number
    source_paragraph_id?: string
    title: string
    ten_elements_json: TenElements
    pinned_assets_json?: AssetPinRef[]
    candidates_json?: ShotCandidate[]
    selected_candidate_id?: string
    status?: string
  },
): Promise<DramaShot> {
  return request<DramaShot>(`/drama/episodes/${encodeURIComponent(episodeId)}/shots`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  })
}

export async function checkDramaContinuity(episodeId: string): Promise<ContinuityConflict[]> {
  const res = await request<{ conflicts: ContinuityConflict[] }>(
    `/drama/episodes/${encodeURIComponent(episodeId)}/continuity`,
  )
  return res.conflicts ?? []
}

export interface RepairContinuityResult {
  fixed_count: number
  shots: DramaShot[]
  remaining_conflicts: ContinuityConflict[]
}

export async function repairDramaContinuity(
  episodeId: string,
  input?: { shot_id?: string; asset_id?: string },
): Promise<RepairContinuityResult> {
  return request<RepairContinuityResult>(
    `/drama/episodes/${encodeURIComponent(episodeId)}/continuity/repair`,
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(input ?? {}),
    },
  )
}

export async function generateShotCandidate(
  episodeId: string,
  shotId: string,
  input?: string | { slot_code?: string; kind?: ShotMediaKind },
): Promise<{ task_id: string; shot: DramaShot }> {
  const payload =
    typeof input === 'string'
      ? { slot_code: input }
      : { slot_code: input?.slot_code, kind: input?.kind }
  return request<{ task_id: string; shot: DramaShot }>(
    `/drama/episodes/${encodeURIComponent(episodeId)}/shots/${encodeURIComponent(shotId)}/generate`,
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    },
  )
}

export async function pushEpisodeToEditor(
  episodeId: string,
  editorProjectId?: string,
): Promise<{ editor_project_id: string; clips_count: number }> {
  return request<{ editor_project_id: string; clips_count: number }>(
    `/drama/episodes/${encodeURIComponent(episodeId)}/push-editor`,
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ editor_project_id: editorProjectId }),
    },
  )
}

export interface BibleAssetDraft {
  kind: AssetKind
  name: string
  description: string
}

export function draftDramaBible(seriesId: string, input: { episode_id?: string; scene_idea?: string }) {
  return request<{ world_setting: string; style_guide: string; assets: BibleAssetDraft[] }>(
    `/drama/series/${encodeURIComponent(seriesId)}/bible-draft`,
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(input),
      timeoutMs: 300000,
    },
  )
}

export interface GenerateDramaFromSceneResult {
  episode: DramaEpisode
  assets: BibleAsset[]
  shots: DramaShot[]
  engine_source: string
}

export interface GenerateDramaStoryboardResult {
  episode_id: string
  shots: DramaShot[]
  engine_source: string
}

export async function generateDramaFromScene(
  seriesId: string,
  input: {
    scene_idea: string
    genre?: string
    target_shots?: number
    auto_storyboard: boolean
  },
): Promise<GenerateDramaFromSceneResult> {
  return request<GenerateDramaFromSceneResult>(
    `/drama/series/${encodeURIComponent(seriesId)}/generate-script`,
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(input),
      timeoutMs: 300000,
    },
  )
}

export async function generateEpisodeStoryboard(
  episodeId: string,
): Promise<GenerateDramaStoryboardResult> {
  return request<GenerateDramaStoryboardResult>(
    `/drama/episodes/${encodeURIComponent(episodeId)}/generate-storyboard`,
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: '{}',
      timeoutMs: 300000,
    },
  )
}

export async function selectShotCandidate(
  episodeId: string,
  shotId: string,
  candidateId: string,
): Promise<DramaShot> {
  return request<DramaShot>(
    `/drama/episodes/${encodeURIComponent(episodeId)}/shots/${encodeURIComponent(shotId)}/select-candidate`,
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ candidate_id: candidateId }),
    },
  )
}

export async function deleteDramaSeries(seriesId: string): Promise<void> {
  await request<{ deleted: boolean }>(`/drama/series/${encodeURIComponent(seriesId)}`, {
    method: 'DELETE',
  })
}

export async function deleteDramaAsset(seriesId: string, assetId: string): Promise<void> {
  await request<{ deleted: boolean }>(
    `/drama/series/${encodeURIComponent(seriesId)}/assets/${encodeURIComponent(assetId)}`,
    { method: 'DELETE' },
  )
}

export async function deleteDramaEpisode(episodeId: string): Promise<void> {
  await request<{ deleted: boolean }>(`/drama/episodes/${encodeURIComponent(episodeId)}`, {
    method: 'DELETE',
  })
}

export async function deleteDramaShot(episodeId: string, shotId: string): Promise<void> {
  await request<{ deleted: boolean }>(
    `/drama/episodes/${encodeURIComponent(episodeId)}/shots/${encodeURIComponent(shotId)}`,
    { method: 'DELETE' },
  )
}

export async function listDramaGenerationRuns(seriesId: string): Promise<DramaGenerationRun[]> {
  const res = await request<{ items: DramaGenerationRun[] }>(
    `/drama/series/${encodeURIComponent(seriesId)}/generation-runs`,
  )
  return res.items ?? []
}
