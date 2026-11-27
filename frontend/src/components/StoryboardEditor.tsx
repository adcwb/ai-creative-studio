import { useCallback, useState } from 'react'
import { translate, useI18n } from '../i18n'
import { storyboardDraftError, type StoryboardShot } from '../drama'
import { StoryboardShotCard } from './StoryboardShotCard'
import { StudioButton } from '../ui/StudioButton'
import { StudioSegmented } from '../ui/StudioSegmented'
import { StudioStatusTag } from '../ui/StudioTag'

export interface StoryboardEditorProps {
  shots: StoryboardShot[]
  sceneCount?: number
  sourceSceneIds?: string[]
  provider?: string
  editing: boolean
  disabled: boolean
  dirty: boolean
  sourceVersion: number
  stale: boolean
  activeShotIndex?: number
  onActiveShotChange?: (index: number) => void
  onChange: (shots: StoryboardShot[]) => void
  onEdit: () => void
  onCancel: () => void
  onSave: () => void
}

export function StoryboardEditor({
  shots,
  sceneCount = 0,
  sourceSceneIds,
  provider,
  editing,
  disabled,
  dirty,
  sourceVersion,
  stale,
  activeShotIndex,
  onActiveShotChange,
  onChange,
  onEdit,
  onCancel,
  onSave,
}: StoryboardEditorProps) {
  useI18n()
  const validation = editing ? storyboardDraftError(shots) : ''

  const [internalActiveKey, setInternalActiveKey] = useState<string | null>(() =>
    shots[0] ? shots[0].id : null
  )
  const [viewMode, setViewMode] = useState<'full' | 'focus'>('full')
  const [collapsedMap, setCollapsedMap] = useState<Record<string, boolean>>({})

  const activeKey =
    activeShotIndex !== undefined && shots[activeShotIndex]
      ? shots[activeShotIndex].id
      : internalActiveKey

  const foundIndex = shots.findIndex(s => s.id === activeKey)
  const activeShot = foundIndex >= 0 ? foundIndex : 0

  const handleSelectActive = useCallback(
    (index: number) => {
      const target = shots[index]
      if (target) {
        setInternalActiveKey(target.id)
        onActiveShotChange?.(index)
      }
    },
    [shots, onActiveShotChange]
  )

  const handlePrevShot = useCallback(() => {
    if (activeShot > 0) handleSelectActive(activeShot - 1)
  }, [activeShot, handleSelectActive])

  const handleNextShot = useCallback(() => {
    if (activeShot < shots.length - 1) handleSelectActive(activeShot + 1)
  }, [activeShot, shots.length, handleSelectActive])

  const handleToggleCollapse = useCallback(
    (index: number) => {
      const target = shots[index]
      if (!target) return
      setCollapsedMap(prev => ({ ...prev, [target.id]: !prev[target.id] }))
    },
    [shots]
  )

  const handleCollapseAll = useCallback(() => {
    const next: Record<string, boolean> = {}
    shots.forEach(s => {
      next[s.id] = true
    })
    setCollapsedMap(next)
  }, [shots])

  const handleExpandAll = useCallback(() => {
    setCollapsedMap({})
  }, [])

  const handleShotChange = useCallback(
    (index: number, patch: Partial<StoryboardShot>) => {
      onChange(shots.map((shot, item) => (item === index ? { ...shot, ...patch } : shot)))
    },
    [shots, onChange]
  )

  const handleMoveUp = useCallback(
    (index: number) => {
      if (index <= 0) return
      const reordered = [...shots]
      ;[reordered[index - 1], reordered[index]] = [reordered[index], reordered[index - 1]]
      onChange(reordered)
      setInternalActiveKey(reordered[index - 1].id)
      onActiveShotChange?.(index - 1)
    },
    [shots, onChange, onActiveShotChange]
  )

  const handleMoveDown = useCallback(
    (index: number) => {
      if (index >= shots.length - 1) return
      const reordered = [...shots]
      ;[reordered[index], reordered[index + 1]] = [reordered[index + 1], reordered[index]]
      onChange(reordered)
      setInternalActiveKey(reordered[index + 1].id)
      onActiveShotChange?.(index + 1)
    },
    [shots, onChange, onActiveShotChange]
  )

  const handleInsertAfter = useCallback(
    (index: number) => {
      const newShot: StoryboardShot = {
        id: crypto.randomUUID(),
        scene_index: shots[index]?.scene_index ?? 0,
        ...(shots[index]?.scene_id ? { scene_id: shots[index].scene_id } : {}),
        description: translate('新镜头画面'),
        shot_size: 'medium',
        camera_movement: 'static',
        duration_seconds: 3,
        dialogue: '',
      }
      const nextShots = [...shots.slice(0, index + 1), newShot, ...shots.slice(index + 1)]
      onChange(nextShots)
      setInternalActiveKey(newShot.id)
      onActiveShotChange?.(index + 1)
    },
    [shots, onChange, onActiveShotChange]
  )

  const handleDelete = useCallback(
    (index: number) => {
      if (shots.length <= 1) return
      const nextShots = shots.filter((_, item) => item !== index)
      onChange(nextShots)
      const nextActive = Math.min(index, nextShots.length - 1)
      if (nextShots[nextActive]) {
        setInternalActiveKey(nextShots[nextActive].id)
        onActiveShotChange?.(nextActive)
      }
    },
    [shots, onChange, onActiveShotChange]
  )

  const handleAppendShot = useCallback(() => {
    const newShot: StoryboardShot = {
      id: crypto.randomUUID(),
      scene_index: 0,
      description: translate('新镜头画面'),
      shot_size: 'medium',
      camera_movement: 'static',
      duration_seconds: 3,
      dialogue: '',
    }
    const nextIdx = shots.length
    onChange([...shots, newShot])
    setInternalActiveKey(newShot.id)
    onActiveShotChange?.(nextIdx)
  }, [shots, onChange, onActiveShotChange])

  return (
    <section className="panel drama-storyboard" aria-labelledby="storyboard-heading">
      <div className="section-heading">
        <div>
          <span className="eyebrow">04 / STORYBOARD SHOTS</span>
          <h2 id="storyboard-heading">{translate('当前分镜计划')}</h2>
        </div>
        <div>
          <StudioStatusTag
            status={editing ? 'running' : stale ? 'queued' : 'succeeded'}
            label={editing ? translate('编辑中 · 尚未保存') : translate('已持久保存')}
          />
        </div>
      </div>

      <p className="drama-source">
        {provider === 'manual'
          ? translate('手工创作 · 已保存的当前版本。')
          : !provider || provider.startsWith('mock')
            ? translate('mock-storyboard · 程序生成的模拟分镜，非真实 AI 创作。')
            : translate('{p0} · 模型生成来源，可能包含人工编辑；真实效果与费用未验证。', {
                p0: provider,
              })}{' '}
        {translate('来源：剧本版本 {p0}。', { p0: sourceVersion })}
      </p>

      {stale && (
        <div className="editing-note storyboard-stale" role="status">
          <strong>{translate('分镜已过期')}</strong>
          <p>
            {translate(
              '已保存剧本发生变化。下方场景编号仍引用来源剧本，可能与当前内容不同；编辑保存不会消除过期状态。重新生成成功后才会更新来源。'
            )}
          </p>
        </div>
      )}

      {/* View Mode & Toolbar */}
      <div className="drama-editor-view-bar">
        <div className="drama-editor-view-controls">
          <StudioSegmented
            value={viewMode}
            onChange={val => setViewMode(val as 'full' | 'focus')}
            options={[
              { value: 'full', label: translate('全景连读') },
              { value: 'focus', label: translate('聚焦单镜') },
            ]}
          />
          {viewMode === 'full' && (
            <>
              <StudioButton size="small" onClick={handleCollapseAll}>
                {translate('全部折叠')}
              </StudioButton>
              <StudioButton size="small" onClick={handleExpandAll}>
                {translate('全部展开')}
              </StudioButton>
            </>
          )}
          {viewMode === 'focus' && (
            <div className="drama-focus-nav">
              <StudioButton
                size="small"
                disabled={activeShot <= 0}
                onClick={handlePrevShot}
                title={translate('上一镜')}
                ariaLabel={translate('上一镜')}
              >
                {translate('上一镜')}
              </StudioButton>
              <span className="drama-focus-indicator">
                {translate('第 {p0} / {p1} 镜', {
                  p0: activeShot + 1,
                  p1: shots.length,
                })}
              </span>
              <StudioButton
                size="small"
                disabled={activeShot >= shots.length - 1}
                onClick={handleNextShot}
                title={translate('下一镜')}
                ariaLabel={translate('下一镜')}
              >
                {translate('下一镜')}
              </StudioButton>
            </div>
          )}
        </div>

        <div>
          {!editing && (
            <StudioButton disabled={disabled} onClick={onEdit}>
              {translate('编辑分镜')}
            </StudioButton>
          )}
        </div>
      </div>

      {/* Shots List */}
      <fieldset disabled={disabled} style={{ border: 0, padding: 0, margin: 0 }}>
        <div className="storyboard-shots">
          {viewMode === 'full' ? (
            shots.map((shot, index) => (
              <StoryboardShotCard
                key={shot.id}
                shot={shot}
                shotIndex={index}
                totalShots={shots.length}
                sceneCount={sceneCount}
                sourceSceneIds={sourceSceneIds}
                isEditing={editing}
                isActive={index === activeShot}
                isCollapsed={collapsedMap[shot.id] ?? false}
                disabled={disabled}
                onToggleCollapse={handleToggleCollapse}
                onSelectActive={handleSelectActive}
                onChange={handleShotChange}
                onMoveUp={handleMoveUp}
                onMoveDown={handleMoveDown}
                onInsertAfter={handleInsertAfter}
                onDelete={handleDelete}
              />
            ))
          ) : (
            shots[activeShot] && (
              <StoryboardShotCard
                key={shots[activeShot].id}
                shot={shots[activeShot]}
                shotIndex={activeShot}
                totalShots={shots.length}
                sceneCount={sceneCount}
                sourceSceneIds={sourceSceneIds}
                isEditing={editing}
                isActive={true}
                isCollapsed={false}
                disabled={disabled}
                onToggleCollapse={handleToggleCollapse}
                onSelectActive={handleSelectActive}
                onChange={handleShotChange}
                onMoveUp={handleMoveUp}
                onMoveDown={handleMoveDown}
                onInsertAfter={handleInsertAfter}
                onDelete={handleDelete}
              />
            )
          )}
        </div>
      </fieldset>

      {editing && (
        <div className="drama-script-actions">
          {validation && (
            <p className="drama-validation" role="status">
              {validation}
            </p>
          )}
          <p>{translate('按故事需要添加镜头。独立镜头无需剧本；场景引用对应来源剧本。')}</p>
          <div>
            <StudioButton disabled={disabled} onClick={handleAppendShot}>
              {translate('添加镜头')}
            </StudioButton>
            <StudioButton disabled={disabled} onClick={onCancel}>
              {translate('取消分镜编辑')}
            </StudioButton>
            <StudioButton
              variant="primary"
              disabled={disabled || !dirty || Boolean(validation)}
              onClick={onSave}
            >
              {translate('保存分镜')}
            </StudioButton>
          </div>
        </div>
      )}
    </section>
  )
}
