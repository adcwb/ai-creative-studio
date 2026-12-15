import { create } from 'zustand'
import type { Workspace } from '../services/iam'

const workspaceKey = (userID: string) => `studio.workspace.v1:${encodeURIComponent(userID)}`

export function readSavedWorkspace(userID: string | undefined): string | null {
  if (!userID) return null
  try {
    return localStorage.getItem(workspaceKey(userID))
  } catch {
    return null
  }
}

function rememberWorkspace(userID: string, workspaceID: string) {
  try {
    localStorage.setItem(workspaceKey(userID), workspaceID)
  } catch {
    /* Selection still works in memory when storage is blocked. */
  }
}

/** Saved choice wins when it is still accessible; otherwise the personal space, then the first space. */
export function resolveWorkspace(
  workspaces: readonly Workspace[],
  savedID: string | null | undefined,
): Workspace | undefined {
  return (
    workspaces.find((item) => item.id === savedID) ??
    workspaces.find((item) => item.kind === 'personal') ??
    workspaces[0]
  )
}

export type InspectorTab = 'copilot' | 'inspector'

export interface EditorInspectorContext {
  projectId: string
  title: string
  width: number
  height: number
  fps: number
  totalMs: number
  playheadMs: number
  trackCount: number
  clipCount: number
  renderableVideoClips: number
  legacyMediaClips: number
  duckingEnabled: boolean
  ducked: boolean
  bgmGain: number
  selectedClip?: {
    trackName: string
    trackKind: string
    label: string
    startMs: number
    durationMs: number
    volume: number
    transitionKind?: string
    hasMedia: boolean
  } | null
}

export interface SpecPresetSelection {
  slotCode?: string
  aspectRatio?: string
  resolution?: string
  durationSec?: number
}

export type StudioUIActionKind =
  | 'navigate'
  | 'create_image'
  | 'canvas_generate'
  | 'create_drama'
  | 'editor_action'
  | 'audio_generate'

export interface StudioUIAction {
  id: string
  kind: StudioUIActionKind
  route: string
  label: string
  params: Record<string, unknown>
  createdAt: number
}

export const COMPACT_INSPECTOR_BREAKPOINT = 1024

export function isCompactViewport(): boolean {
  if (typeof window === 'undefined') {
    return false
  }
  return window.innerWidth > 0 && window.innerWidth <= COMPACT_INSPECTOR_BREAKPOINT
}

interface ShellState {
  paletteOpen: boolean
  assetDrawerOpen: boolean
  inspectorCollapsed: boolean
  inspectorTouchedByUser: boolean
  inspectorTab: InspectorTab
  workspaceId: string | null
  selectedSkillSlug: string | null
  editorContext: EditorInspectorContext | null
  selectedSpecPreset: SpecPresetSelection
  pendingUiAction: StudioUIAction | null
  autopilotStatus: string | null
  setPaletteOpen: (open: boolean) => void
  togglePalette: () => void
  setAssetDrawerOpen: (open: boolean) => void
  toggleAssetDrawer: () => void
  toggleInspector: () => void
  syncViewportCollapse: (compact: boolean) => void
  setInspectorTab: (tab: InspectorTab) => void
  setSelectedSkillSlug: (slug: string | null) => void
  openCopilotWithSkill: (slug: string | null) => void
  selectWorkspace: (userID: string, workspaceID: string) => void
  setEditorContext: (ctx: EditorInspectorContext | null) => void
  setSelectedSpecPreset: (preset: Partial<SpecPresetSelection>) => void
  enqueueUiAction: (action: StudioUIAction) => void
  consumeUiAction: (id: string) => void
  setAutopilotStatus: (status: string | null) => void
}

export const useShellStore = create<ShellState>()((set) => ({
  paletteOpen: false,
  assetDrawerOpen: false,
  inspectorCollapsed: isCompactViewport(),
  inspectorTouchedByUser: false,
  inspectorTab: 'copilot',
  workspaceId: null,
  selectedSkillSlug: null,
  editorContext: null,
  selectedSpecPreset: {},
  pendingUiAction: null,
  autopilotStatus: null,
  setPaletteOpen: (open) => set({ paletteOpen: open }),
  togglePalette: () => set((state) => ({ paletteOpen: !state.paletteOpen })),
  setAssetDrawerOpen: (open) => set({ assetDrawerOpen: open }),
  toggleAssetDrawer: () => set((state) => ({ assetDrawerOpen: !state.assetDrawerOpen })),
  toggleInspector: () =>
    set((state) => ({
      inspectorCollapsed: !state.inspectorCollapsed,
      inspectorTouchedByUser: true,
    })),
  syncViewportCollapse: (compact) =>
    set((state) => (state.inspectorTouchedByUser ? state : { inspectorCollapsed: compact })),
  setInspectorTab: (tab) => set({ inspectorTab: tab }),
  setSelectedSkillSlug: (slug) => set({ selectedSkillSlug: slug }),
  openCopilotWithSkill: (slug) =>
    set({
      inspectorCollapsed: false,
      inspectorTouchedByUser: true,
      inspectorTab: 'copilot',
      selectedSkillSlug: slug,
    }),
  selectWorkspace: (userID, workspaceID) => {
    rememberWorkspace(userID, workspaceID)
    set({ workspaceId: workspaceID })
  },
  setEditorContext: (ctx) => set({ editorContext: ctx }),
  setSelectedSpecPreset: (preset) =>
    set((state) => ({
      selectedSpecPreset: { ...state.selectedSpecPreset, ...preset },
    })),
  enqueueUiAction: (action) => set({ pendingUiAction: action }),
  consumeUiAction: (id) =>
    set((state) => (state.pendingUiAction?.id === id ? { pendingUiAction: null } : state)),
  setAutopilotStatus: (status) => set({ autopilotStatus: status }),
}))
