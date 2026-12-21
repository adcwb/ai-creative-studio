import { useEffect, useMemo, useState } from 'react'
import { useI18n } from '../../i18n'
import { listCanvasBoards, type CanvasBoard } from '../../services/canvas'
import { listEditorProjects, type EditorProject, type TimelineTrack } from '../../services/editor'
import { getLastHandoffTarget } from '../../services/handoff'
import { StudioButton } from './StudioButton'
import { StudioDialog } from './StudioDialog'
import { StudioError } from './StudioError'
import { StudioField } from './StudioField'
import { StudioInput } from './StudioInput'
import { StudioSegmented } from './StudioSegmented'
import { StudioSelect } from './StudioSelect'

const NEW_TARGET_ID = '__new__'

export interface HandoffSelection {
  targetId?: string
  newTitle?: string
  board?: CanvasBoard
  project?: EditorProject
  trackId?: string
  insertMode: 'end' | 'custom'
  customStartMs: number
}

export function SendToTargetDialog({
  mode,
  workspaceId,
  title,
  defaultNewTitle,
  defaultTrackKind = 'voice',
  busy = false,
  onConfirm,
  onClose,
}: {
  mode: 'canvas' | 'editor'
  workspaceId: string
  title: string
  defaultNewTitle: string
  defaultTrackKind?: TimelineTrack['kind']
  busy?: boolean
  onConfirm: (selection: HandoffSelection) => Promise<void> | void
  onClose: () => void
}) {
  const { t } = useI18n()
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<unknown>(undefined)
  const [boards, setBoards] = useState<CanvasBoard[]>([])
  const [projects, setProjects] = useState<EditorProject[]>([])
  const [selectedId, setSelectedId] = useState<string>(NEW_TARGET_ID)
  const [newTitle, setNewTitle] = useState(defaultNewTitle)
  const [selectedTrackId, setSelectedTrackId] = useState<string>('')
  const [insertMode, setInsertMode] = useState<'end' | 'custom'>('end')
  const [customStartMs, setCustomStartMs] = useState('0')

  useEffect(() => {
    let active = true
    const last = getLastHandoffTarget(workspaceId, mode)
    const loader =
      mode === 'canvas'
        ? listCanvasBoards(workspaceId).then((list) => {
            if (!active) return
            setBoards(list)
            const initial = list.find((b) => b.id === last)?.id ?? list[0]?.id ?? NEW_TARGET_ID
            setSelectedId(initial)
          })
        : listEditorProjects(workspaceId).then((list) => {
            if (!active) return
            setProjects(list)
            const initial = list.find((p) => p.id === last)?.id ?? list[0]?.id ?? NEW_TARGET_ID
            setSelectedId(initial)
          })
    loader
      .catch((err) => {
        if (active) setError(err)
      })
      .finally(() => {
        if (active) setLoading(false)
      })
    return () => {
      active = false
    }
  }, [mode, workspaceId])

  const activeProject = useMemo(
    () => (mode === 'editor' ? projects.find((p) => p.id === selectedId) : undefined),
    [mode, projects, selectedId],
  )

  const matchingTracks = useMemo(
    () => (activeProject?.tracks_json ?? []).filter((tr) => tr.kind === defaultTrackKind),
    [activeProject, defaultTrackKind],
  )

  const effectiveTrackId = useMemo(() => {
    if (mode !== 'editor') return ''
    if (selectedTrackId === '__create_track__') return ''
    if (matchingTracks.some((tr) => tr.id === selectedTrackId)) return selectedTrackId
    return matchingTracks[0]?.id ?? ''
  }, [matchingTracks, mode, selectedTrackId])

  const targetOptions = useMemo(() => {
    const items =
      mode === 'canvas'
        ? boards.map((b) => ({ label: b.title, value: b.id }))
        : projects.map((p) => ({ label: p.title, value: p.id }))
    return [
      ...items,
      { label: mode === 'canvas' ? t('新建画板') : t('新建剪辑工程'), value: NEW_TARGET_ID },
    ]
  }, [boards, mode, projects, t])

  const handleSubmit = async () => {
    setError(undefined)
    try {
      const parsedStart = Math.max(0, Math.round(Number(customStartMs) || 0))
      await onConfirm({
        targetId: selectedId === NEW_TARGET_ID ? undefined : selectedId,
        newTitle: selectedId === NEW_TARGET_ID ? newTitle.trim() || defaultNewTitle : undefined,
        board: mode === 'canvas' ? boards.find((b) => b.id === selectedId) : undefined,
        project: activeProject,
        trackId: effectiveTrackId || undefined,
        insertMode,
        customStartMs: parsedStart,
      })
    } catch (err) {
      setError(err)
    }
  }

  return (
    <StudioDialog title={title} width={480} onClose={onClose}>
      <div
        className="studio-dialog-body"
        data-testid={`handoff-dialog-${mode}`}
        style={{ display: 'flex', flexDirection: 'column', gap: 12 }}
      >
        {error !== undefined && <StudioError error={error} />}
        <StudioField label={mode === 'canvas' ? t('目标画板') : t('目标剪辑工程')}>
          {(props) => (
            <StudioSelect
              {...props}
              aria-label={mode === 'canvas' ? t('目标画板') : t('目标剪辑工程')}
              value={selectedId}
              disabled={loading}
              options={targetOptions}
              onChange={setSelectedId}
            />
          )}
        </StudioField>

        {selectedId === NEW_TARGET_ID && (
          <StudioField label={mode === 'canvas' ? t('新画板名称') : t('新工程名称')}>
            {(props) => (
              <StudioInput
                {...props}
                value={newTitle}
                onChange={setNewTitle}
                placeholder={defaultNewTitle}
              />
            )}
          </StudioField>
        )}

        {mode === 'editor' && (
          <>
            {matchingTracks.length > 0 && (
              <StudioField label={t('目标轨道')}>
                {(props) => (
                  <StudioSelect
                    {...props}
                    aria-label={t('目标轨道')}
                    value={selectedTrackId === '__create_track__' ? '__create_track__' : effectiveTrackId}
                    options={[
                      ...matchingTracks.map((tr) => ({ label: tr.name, value: tr.id })),
                      { label: t('自动新建轨道'), value: '__create_track__' },
                    ]}
                    onChange={setSelectedTrackId}
                  />
                )}
              </StudioField>
            )}
            <StudioField label={t('插入位置')}>
              {() => (
                <StudioSegmented<'end' | 'custom'>
                  size="small"
                  value={insertMode}
                  onChange={setInsertMode}
                  options={[
                    { label: t('轨道末尾'), value: 'end' },
                    { label: t('指定时间 (ms)'), value: 'custom' },
                  ]}
                />
              )}
            </StudioField>
            {insertMode === 'custom' && (
              <StudioField label={t('插入时间 (ms)')}>
                {(props) => (
                  <StudioInput
                    {...props}
                    type="number"
                    value={customStartMs}
                    onChange={setCustomStartMs}
                  />
                )}
              </StudioField>
            )}
          </>
        )}
      </div>
      <div className="studio-dialog-actions">
        <StudioButton onClick={onClose}>{t('取消')}</StudioButton>
        <StudioButton
          variant="primary"
          loading={busy}
          disabled={loading}
          data-testid="handoff-confirm-btn"
          onClick={() => void handleSubmit()}
        >
          {t('确认发送')}
        </StudioButton>
      </div>
    </StudioDialog>
  )
}
