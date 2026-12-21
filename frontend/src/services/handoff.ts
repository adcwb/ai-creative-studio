import {
  createCanvasBoard,
  createCanvasNode,
  getCanvasBoardSnapshot,
  type CanvasBoard,
  type CanvasNode,
} from './canvas'
import {
  createEditorProject,
  updateEditorProject,
  type EditorProject,
  type TimelineClip,
  type TimelineTrack,
} from './editor'

export type HandoffTargetKind = 'canvas' | 'editor'

export function getLastHandoffTarget(workspaceId: string, kind: HandoffTargetKind): string {
  try {
    return window.localStorage.getItem(`studio.handoff.${kind}.${workspaceId}`) ?? ''
  } catch {
    return ''
  }
}

export function setLastHandoffTarget(workspaceId: string, kind: HandoffTargetKind, targetId: string): void {
  try {
    window.localStorage.setItem(`studio.handoff.${kind}.${workspaceId}`, targetId)
  } catch {
    // ignore storage quota or unavailable storage in sandboxed/test contexts
  }
}

export interface HandoffImageInput {
  workspaceId: string
  boardId?: string
  newBoardTitle?: string
  fallbackBoardTitle: string
  nodeTitle: string
  mediaUrl: string
  dataJson: Record<string, unknown>
  fallbackIndex?: number
  width?: number
  height?: number
}

export async function handoffImageToCanvas(
  input: HandoffImageInput,
): Promise<{ board: CanvasBoard; node: CanvasNode }> {
  const existingBoardId = input.boardId?.trim()
  let targetBoard: CanvasBoard
  if (existingBoardId) {
    targetBoard = {
      id: existingBoardId,
      workspace_id: input.workspaceId,
      owner_user_id: '',
      dept_id: '',
      title: input.fallbackBoardTitle,
      viewport_json: { x: 0, y: 0, zoom: 1 },
      created_at: '',
      updated_at: '',
    }
  } else {
    targetBoard = await createCanvasBoard({
      workspace_id: input.workspaceId,
      title: input.newBoardTitle?.trim() || input.fallbackBoardTitle,
    })
  }

  const width = input.width && input.width > 0 ? input.width : 320
  const height = input.height && input.height > 0 ? input.height : 280
  const idx = Math.max(0, input.fallbackIndex ?? 0)
  let posX = 120 + (idx % 4) * 60
  let posY = 100 + (idx % 3) * 60

  if (existingBoardId) {
    try {
      const snap = await getCanvasBoardSnapshot(existingBoardId)
      targetBoard = snap.board
      const existingNodes = snap.nodes ?? []
      const overlaps = (x: number, y: number) =>
        existingNodes.some((n) => {
          const nw = n.width > 0 ? n.width : 320
          const nh = n.height > 0 ? n.height : 280
          return x < n.pos_x + nw + 24 && x + width + 24 > n.pos_x && y < n.pos_y + nh + 24 && y + height + 24 > n.pos_y
        })
      let candidateX = 120
      let candidateY = 100
      for (let col = 0; col < 12; col += 1) {
        if (!overlaps(candidateX, candidateY)) {
          posX = candidateX
          posY = candidateY
          break
        }
        candidateX += 360
        if (col % 3 === 2) {
          candidateX = 120
          candidateY += 320
        }
      }
    } catch {
      // keep fallback coordinates when snapshot read fails
    }
  }

  const node = await createCanvasNode(targetBoard.id, {
    node_type: 'image_artboard',
    title: input.nodeTitle,
    pos_x: posX,
    pos_y: posY,
    width,
    height,
    data_json: {
      ...input.dataJson,
      media_url: input.mediaUrl,
    },
  })
  setLastHandoffTarget(input.workspaceId, 'canvas', targetBoard.id)
  return { board: targetBoard, node }
}

export interface HandoffEditorClipsInput {
  workspaceId: string
  project?: EditorProject
  newProjectTitle?: string
  fallbackProjectTitle: string
  trackKind: TimelineTrack['kind']
  trackId?: string
  trackName: string
  insertMode: 'end' | 'custom'
  customStartMs?: number
  clips: Array<Omit<TimelineClip, 'start_ms'> & { relative_start_ms?: number }>
  subtitleTrackName?: string
  subtitleClips?: Array<Omit<TimelineClip, 'start_ms'> & { relative_start_ms?: number }>
}

export async function handoffClipsToEditor(
  input: HandoffEditorClipsInput,
): Promise<EditorProject> {
  const targetProject =
    input.project ??
    (await createEditorProject({
      workspace_id: input.workspaceId,
      title: input.newProjectTitle?.trim() || input.fallbackProjectTitle,
    }))

  const tracks: TimelineTrack[] = [...(targetProject.tracks_json ?? [])]
  let targetIdx = input.trackId
    ? tracks.findIndex((tr) => tr.id === input.trackId)
    : tracks.findIndex((tr) => tr.kind === input.trackKind)
  if (targetIdx < 0) {
    tracks.push({
      id: `tr_${input.trackKind}_${Date.now()}`,
      kind: input.trackKind,
      name: input.trackName,
      muted: false,
      clips: [],
    })
    targetIdx = tracks.length - 1
  }

  const targetTrack = tracks[targetIdx]
  const baseStart =
    input.insertMode === 'custom'
      ? Math.max(0, Math.round(input.customStartMs ?? 0))
      : targetTrack.clips.reduce((acc, c) => Math.max(acc, c.start_ms + c.duration_ms), 0)

  const placedClips: TimelineClip[] = input.clips.map(({ relative_start_ms, ...rest }) => ({
    ...rest,
    start_ms: baseStart + Math.max(0, Math.round(relative_start_ms ?? 0)),
  }))

  tracks[targetIdx] = {
    ...targetTrack,
    clips: [...targetTrack.clips, ...placedClips],
  }

  if (input.subtitleClips && input.subtitleClips.length > 0) {
    let subIdx = tracks.findIndex((tr) => tr.kind === 'subtitle')
    if (subIdx < 0) {
      tracks.push({
        id: `tr_subtitle_${Date.now()}`,
        kind: 'subtitle',
        name: input.subtitleTrackName || 'Subtitle',
        muted: false,
        clips: [],
      })
      subIdx = tracks.length - 1
    }
    const subTrack = tracks[subIdx]
    const placedSubs: TimelineClip[] = input.subtitleClips.map(({ relative_start_ms, ...rest }) => ({
      ...rest,
      start_ms: baseStart + Math.max(0, Math.round(relative_start_ms ?? 0)),
    }))
    tracks[subIdx] = {
      ...subTrack,
      clips: [...subTrack.clips, ...placedSubs],
    }
  }

  const updated = await updateEditorProject(targetProject.id, { tracks_json: tracks })
  setLastHandoffTarget(input.workspaceId, 'editor', updated.id)
  return updated
}
