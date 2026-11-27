import React from 'react'
import { directorFieldLabels, directorValues } from '../director'
import { translate } from '../i18n'
import { cameraMovementLabels, shotSizeLabels, type StoryboardShot } from '../drama'
import { StudioInput, StudioTextArea } from '../ui/StudioInput'
import { StudioSelect } from '../ui/StudioSelect'
import { StudioButton } from '../ui/StudioButton'
import { StudioTag } from '../ui/StudioTag'
import { Icon } from './Icon'

export interface StoryboardShotCardProps {
  shot: StoryboardShot
  shotIndex: number
  totalShots: number
  sceneCount: number
  sourceSceneIds?: string[]
  isEditing: boolean
  isActive: boolean
  isCollapsed: boolean
  disabled: boolean
  onToggleCollapse: (index: number) => void
  onSelectActive: (index: number) => void
  onChange: (index: number, patch: Partial<StoryboardShot>) => void
  onMoveUp: (index: number) => void
  onMoveDown: (index: number) => void
  onInsertAfter: (index: number) => void
  onDelete: (index: number) => void
}

function StoryboardShotCardComponent({
  shot,
  shotIndex,
  totalShots,
  sceneCount,
  sourceSceneIds,
  isEditing,
  isActive,
  isCollapsed,
  disabled,
  onToggleCollapse,
  onSelectActive,
  onChange,
  onMoveUp,
  onMoveDown,
  onInsertAfter,
  onDelete,
}: StoryboardShotCardProps) {
  const shotNumber = String(shotIndex + 1).padStart(2, '0')
  const totalSceneChoices = (sourceSceneIds?.length ?? sceneCount) + 1

  const sceneOptions = Array.from({ length: totalSceneChoices }, (_, i) => ({
    value: String(i),
    label: i === 0 ? translate('独立镜头') : translate('来源剧本第 {p0} 场', { p0: i }),
  }))

  const shotSizeOptions = Object.entries(shotSizeLabels).map(([value, label]) => ({
    value,
    label: translate(label),
  }))

  const cameraOptions = Object.entries(cameraMovementLabels).map(([value, label]) => ({
    value,
    label: translate(label),
  }))

  const sceneRefLabel =
    shot.scene_index === 0
      ? translate('独立镜头')
      : translate('来源剧本第 {p0} 场', { p0: shot.scene_index })

  const directorEntries = directorValues(shot)

  return (
    <article
      className={`storyboard-shot-card storyboard-shot${isActive ? ' is-active' : ''}${isCollapsed ? ' is-collapsed' : ''}`}
      data-shot-index={shotIndex}
      id={`shot-${shot.id}`}
      tabIndex={0}
      onClick={() => {
        if (!isActive) onSelectActive(shotIndex)
      }}
    >
      {/* Card Header */}
      <div className="storyboard-shot-card-header">
        <div className="storyboard-shot-card-title-group">
          <span className="storyboard-shot-badge">SHOT {shotNumber}</span>
          <div className="storyboard-shot-tags">
            <StudioTag>{sceneRefLabel}</StudioTag>
            <StudioTag tone="success">{translate(shotSizeLabels[shot.shot_size])}</StudioTag>
            <StudioTag>{translate(cameraMovementLabels[shot.camera_movement])}</StudioTag>
            <StudioTag>{`${shot.duration_seconds} ${translate('秒')}`}</StudioTag>
          </div>
        </div>

        <div className="drama-scene-card-actions">
          {(!isEditing || !isActive) && (
            <button
              type="button"
              className="drama-scene-collapse-btn"
              onClick={e => {
                e.stopPropagation()
                onToggleCollapse(shotIndex)
              }}
              aria-label={isCollapsed ? translate('展开此镜') : translate('折叠此镜')}
              title={isCollapsed ? translate('展开此镜') : translate('折叠此镜')}
            >
              <Icon
                name="chevron"
                className={`drama-scene-collapse-icon${isCollapsed ? ' is-collapsed' : ''}`}
              />
            </button>
          )}

          {isEditing && (
            <div className="drama-scene-toolbar" onClick={e => e.stopPropagation()}>
              {isActive ? (
                <>
                  <StudioButton
                    size="small"
                    disabled={disabled || shotIndex === 0}
                    onClick={() => onMoveUp(shotIndex)}
                    title={translate('上移第 {p0} 镜', { p0: shotIndex + 1 })}
                    ariaLabel={translate('上移第 {p0} 镜', { p0: shotIndex + 1 })}
                  >
                    {translate('上移第 {p0} 镜', { p0: shotIndex + 1 })}
                  </StudioButton>
                  <StudioButton
                    size="small"
                    disabled={disabled || shotIndex >= totalShots - 1}
                    onClick={() => onMoveDown(shotIndex)}
                    title={translate('下移第 {p0} 镜', { p0: shotIndex + 1 })}
                    ariaLabel={translate('下移第 {p0} 镜', { p0: shotIndex + 1 })}
                  >
                    {translate('下移第 {p0} 镜', { p0: shotIndex + 1 })}
                  </StudioButton>
                  <StudioButton
                    size="small"
                    disabled={disabled}
                    onClick={() => onInsertAfter(shotIndex)}
                    title={translate('在此镜后插入新镜头')}
                    ariaLabel={translate('在此镜后插入新镜头')}
                  >
                    {translate('在此镜后插入新镜头')}
                  </StudioButton>
                  <StudioButton
                    size="small"
                    variant="danger"
                    disabled={disabled || totalShots <= 1}
                    onClick={() => onDelete(shotIndex)}
                    title={translate('删除第 {p0} 镜', { p0: shotIndex + 1 })}
                    ariaLabel={translate('删除第 {p0} 镜', { p0: shotIndex + 1 })}
                  >
                    {translate('删除第 {p0} 镜', { p0: shotIndex + 1 })}
                  </StudioButton>
                </>
              ) : (
                <StudioButton size="small" onClick={() => onSelectActive(shotIndex)}>
                  {translate('编辑本镜')}
                </StudioButton>
              )}
            </div>
          )}
        </div>
      </div>

      {/* Collapsed Preview vs Expanded Body */}
      {isCollapsed ? (
        <p className="drama-scene-summary">
          {shot.description.slice(0, 100)}
          {shot.description.length > 100 ? '…' : ''}
        </p>
      ) : isEditing && isActive ? (
        <div className="drama-scene-card-body">
          <div className="storyboard-fields">
            <div className="drama-scene-field-row">
              <label className="drama-field-label" htmlFor={`shot-scene-${shotIndex}`}>
                {translate('第 {p0} 镜场景引用', { p0: shotIndex + 1 })}
              </label>
              <StudioSelect
                id={`shot-scene-${shotIndex}`}
                value={String(shot.scene_index)}
                options={sceneOptions}
                onChange={val => {
                  const nextIdx = Number(val)
                  onChange(shotIndex, {
                    scene_index: nextIdx,
                    ...(sourceSceneIds ? { scene_id: sourceSceneIds[nextIdx - 1] } : {}),
                  })
                }}
                aria-label={translate('第 {p0} 镜场景引用', { p0: shotIndex + 1 })}
              />
            </div>

            <div className="drama-scene-field-row">
              <label className="drama-field-label" htmlFor={`shot-size-${shotIndex}`}>
                {translate('第 {p0} 镜景别', { p0: shotIndex + 1 })}
              </label>
              <StudioSelect
                id={`shot-size-${shotIndex}`}
                value={shot.shot_size}
                options={shotSizeOptions}
                onChange={val =>
                  onChange(shotIndex, { shot_size: val as StoryboardShot['shot_size'] })
                }
                aria-label={translate('第 {p0} 镜景别', { p0: shotIndex + 1 })}
              />
            </div>

            <div className="drama-scene-field-row">
              <label className="drama-field-label" htmlFor={`shot-camera-${shotIndex}`}>
                {translate('第 {p0} 镜运镜', { p0: shotIndex + 1 })}
              </label>
              <StudioSelect
                id={`shot-camera-${shotIndex}`}
                value={shot.camera_movement}
                options={cameraOptions}
                onChange={val =>
                  onChange(shotIndex, {
                    camera_movement: val as StoryboardShot['camera_movement'],
                  })
                }
                aria-label={translate('第 {p0} 镜运镜', { p0: shotIndex + 1 })}
              />
            </div>

            <div className="drama-scene-field-row">
              <label className="drama-field-label" htmlFor={`shot-duration-${shotIndex}`}>
                {translate('第 {p0} 镜时长（秒）', { p0: shotIndex + 1 })}
              </label>
              <StudioInput
                id={`shot-duration-${shotIndex}`}
                value={String(shot.duration_seconds || '')}
                onChange={val => onChange(shotIndex, { duration_seconds: Number(val) || 1 })}
                placeholder="3"
              />
            </div>
          </div>

          <details className="storyboard-shot-director-details">
            <summary>{translate('导演说明')}</summary>
            <div className="storyboard-shot-director-grid">
              {(Object.keys(directorFieldLabels) as (keyof typeof directorFieldLabels)[]).map(
                field => (
                  <div key={field} className="drama-scene-field-row">
                    <label className="drama-field-label">
                      {translate('第 {p0} 镜：{p1}', {
                        p0: shotIndex + 1,
                        p1: translate(directorFieldLabels[field]),
                      })}
                    </label>
                    <StudioTextArea
                      aria-label={translate('第 {p0} 镜：{p1}', {
                        p0: shotIndex + 1,
                        p1: translate(directorFieldLabels[field]),
                      })}
                      maxLength={1000}
                      rows={2}
                      value={shot[field] ?? ''}
                      onChange={val => onChange(shotIndex, { [field]: val })}
                    />
                  </div>
                )
              )}
            </div>
          </details>

          <div className="drama-scene-field-row">
            <label className="drama-field-label" htmlFor={`shot-description-${shotIndex}`}>
              {translate('第 {p0} 镜画面描述', { p0: shotIndex + 1 })}
            </label>
            <StudioTextArea
              id={`shot-description-${shotIndex}`}
              value={shot.description}
              maxLength={1000}
              rows={3}
              onChange={val => onChange(shotIndex, { description: val })}
            />
            <div className="field-footer">
              <span>{translate('1–1000 字')}</span>
              <span>{[...shot.description.trim()].length} / 1000</span>
            </div>
          </div>

          <div className="drama-scene-field-row">
            <label className="drama-field-label" htmlFor={`shot-dialogue-${shotIndex}`}>
              {translate('第 {p0} 镜对白', { p0: shotIndex + 1 })}
            </label>
            <StudioTextArea
              id={`shot-dialogue-${shotIndex}`}
              value={shot.dialogue}
              maxLength={2000}
              rows={2}
              onChange={val => onChange(shotIndex, { dialogue: val })}
            />
            <div className="field-footer">
              <span>{translate('可留空，最多 2000 字')}</span>
              <span>{[...shot.dialogue.trim()].length} / 2000</span>
            </div>
          </div>
        </div>
      ) : (
        <div className="drama-scene-card-body">
          <p className="drama-action">{shot.description}</p>
          {directorEntries.length > 0 && (
            <details className="storyboard-shot-director-details">
              <summary>{translate('导演说明')}</summary>
              <div style={{ marginTop: '8px', display: 'grid', gap: '6px' }}>
                {directorEntries.map(([key, label]) => (
                  <p key={key} style={{ margin: 0, fontSize: '12px', color: 'var(--ink-muted)' }}>
                    <strong style={{ color: 'var(--ink)' }}>{translate(label)}</strong>：
                    {shot[key as keyof typeof directorFieldLabels]}
                  </p>
                ))}
              </div>
            </details>
          )}
          <div className="drama-dialogue" style={{ marginTop: '12px' }}>
            <div className="drama-dialogue-row">
              <div className="drama-dialogue-speaker-info">
                <strong className="drama-dialogue-speaker-name">{translate('对白')}</strong>
              </div>
              <p className="drama-dialogue-line-text">
                {shot.dialogue || translate('无对白')}
              </p>
            </div>
          </div>
        </div>
      )}
    </article>
  )
}

function arePropsEqual(prev: StoryboardShotCardProps, next: StoryboardShotCardProps) {
  return (
    prev.shot === next.shot &&
    prev.shotIndex === next.shotIndex &&
    prev.totalShots === next.totalShots &&
    prev.sceneCount === next.sceneCount &&
    prev.sourceSceneIds === next.sourceSceneIds &&
    prev.isEditing === next.isEditing &&
    prev.isActive === next.isActive &&
    prev.isCollapsed === next.isCollapsed &&
    prev.disabled === next.disabled
  )
}

export const StoryboardShotCard = React.memo(StoryboardShotCardComponent, arePropsEqual)
