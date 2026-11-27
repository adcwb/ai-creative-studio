import React from 'react'
import { translate } from '../i18n'
import type { ScriptCharacter, ScriptScene } from '../drama'
import { StudioInput, StudioTextArea } from '../ui/StudioInput'
import { StudioSelect } from '../ui/StudioSelect'
import { StudioButton } from '../ui/StudioButton'
import { Icon } from './Icon'

export interface DramaSceneCardProps {
  scene: ScriptScene
  sceneIndex: number
  totalScenes: number
  characters: ScriptCharacter[]
  stable: boolean
  isEditing: boolean
  isActive: boolean
  isCollapsed: boolean
  episodeLabel: string | null
  onToggleCollapse: (index: number) => void
  onSelectActive: (index: number) => void
  onUpdateHeading: (index: number, heading: string) => void
  onUpdateAction: (index: number, action: string) => void
  onUpdateEpisodeNumber: (index: number, ep: number) => void
  onMoveUp: (index: number) => void
  onMoveDown: (index: number) => void
  onInsertAfter: (index: number) => void
  onDelete: (index: number) => void
  onAddDialogue: (sceneIndex: number) => void
  onUpdateDialogueText: (sceneIndex: number, lineIndex: number, text: string) => void
  onUpdateDialogueCharacter: (sceneIndex: number, lineIndex: number, characterIdOrName: string) => void
  onDeleteDialogue: (sceneIndex: number, lineIndex: number) => void
}

function DramaSceneCardComponent({
  scene,
  sceneIndex,
  totalScenes,
  characters,
  stable,
  isEditing,
  isActive,
  isCollapsed,
  episodeLabel,
  onToggleCollapse,
  onSelectActive,
  onUpdateHeading,
  onUpdateAction,
  onUpdateEpisodeNumber,
  onMoveUp,
  onMoveDown,
  onInsertAfter,
  onDelete,
  onAddDialogue,
  onUpdateDialogueText,
  onUpdateDialogueCharacter,
  onDeleteDialogue,
}: DramaSceneCardProps) {
  const fieldId = React.useId()
  const sceneNumber = String(sceneIndex + 1).padStart(2, '0')
  const sceneId = scene.id ?? String(sceneIndex)

  // Character options for StudioSelect
  const characterOptions = characters.map(c => ({
    value: stable ? (c.id ?? c.name) : c.name,
    label: c.name,
  }))

  const epDisplay = episodeLabel ?? translate('第 {p0} 集', { p0: scene.episode_number ?? 1 })

  return (
    <article
      className={`drama-scene-card drama-scene${isActive ? ' is-active' : ''}${isCollapsed ? ' is-collapsed' : ''}`}
      data-scene-index={sceneIndex}
      id={`scene-${sceneId}`}
      tabIndex={0}
      onClick={() => {
        if (!isActive) onSelectActive(sceneIndex)
      }}
    >
      {/* Scene Header */}
      <div className="drama-scene-card-header">
        <div className="drama-scene-card-title-group">
          <span className="drama-scene-card-badge">SCENE {sceneNumber}</span>
          <span className="drama-scene-card-ep">{epDisplay}</span>
          {!isEditing && (
            <h3 className="drama-scene-card-heading">
              {scene.heading || translate('无标题场次')}
            </h3>
          )}
        </div>

        <div className="drama-scene-card-actions">
          {/* Collapse/Expand Toggle (available in read mode or non-active edit mode) */}
          {(!isEditing || !isActive) && (
            <button
              type="button"
              className="drama-scene-collapse-btn"
              onClick={e => {
                e.stopPropagation()
                onToggleCollapse(sceneIndex)
              }}
              aria-label={isCollapsed ? translate('展开此场') : translate('折叠此场')}
              title={isCollapsed ? translate('展开此场') : translate('折叠此场')}
            >
              <span className="drama-scene-dialogue-count">
                {scene.dialogue.length} {translate('句对白')}
              </span>
              <Icon name="chevron" className={`drama-scene-collapse-icon${isCollapsed ? ' is-collapsed' : ''}`} />
            </button>
          )}

          {/* Edit mode controls */}
          {isEditing && (
            <div className="drama-scene-toolbar" onClick={e => e.stopPropagation()}>
              {isActive ? (
                <>
                  <StudioButton
                    size="small"
                    disabled={sceneIndex === 0}
                    onClick={() => onMoveUp(sceneIndex)}
                    title={translate('上移场次')}
                    ariaLabel={translate('上移场次')}
                  >
                    {translate('上移场次')}
                  </StudioButton>
                  <StudioButton
                    size="small"
                    disabled={sceneIndex >= totalScenes - 1}
                    onClick={() => onMoveDown(sceneIndex)}
                    title={translate('下移场次')}
                    ariaLabel={translate('下移场次')}
                  >
                    {translate('下移场次')}
                  </StudioButton>
                  <StudioButton
                    size="small"
                    onClick={() => onInsertAfter(sceneIndex)}
                    title={translate('在此场后插入新场次')}
                    ariaLabel={translate('在此场后插入新场次')}
                  >
                    {translate('在此场后插入新场次')}
                  </StudioButton>
                  <StudioButton
                    size="small"
                    variant="danger"
                    disabled={totalScenes <= 1}
                    onClick={() => onDelete(sceneIndex)}
                    title={translate('删除场次')}
                    ariaLabel={translate('删除场次')}
                  >
                    {translate('删除场次')}
                  </StudioButton>
                </>
              ) : (
                <StudioButton
                  size="small"
                  onClick={() => onSelectActive(sceneIndex)}
                >
                  {translate('编辑本场')}
                </StudioButton>
              )}
            </div>
          )}
        </div>
      </div>

      {/* Collapsed state preview */}
      {isCollapsed ? (
        <p className="drama-scene-summary">
          {scene.action ? scene.action.slice(0, 100) + (scene.action.length > 100 ? '…' : '') : translate('场景动作')}
        </p>
      ) : (
        /* Expanded state body */
        <div className="drama-scene-card-body">
          {/* Editing Active Scene Form */}
          {isEditing && isActive ? (
            <div className="drama-scene-edit-fields">
              {!episodeLabel && (
                <div className="drama-scene-field-row">
                  <label className="drama-field-label" htmlFor={`${fieldId}-episode`}>{translate('所属集数')}</label>
                  <StudioInput
                    id={`${fieldId}-episode`}
                    value={String(scene.episode_number ?? 1)}
                    onChange={val => onUpdateEpisodeNumber(sceneIndex, Number(val) || 1)}
                    placeholder={translate('所属集数')}
                  />
                </div>
              )}

              <div className="drama-scene-field-row">
                <label className="drama-field-label" htmlFor={`${fieldId}-heading`}>
                  {translate('第 {p0} 场标题', { p0: sceneIndex + 1 })}
                </label>
                <StudioInput
                  id={`${fieldId}-heading`}
                  value={scene.heading}
                  onChange={val => onUpdateHeading(sceneIndex, val)}
                  maxLength={100}
                  placeholder={translate('第 {p0} 场标题', { p0: sceneIndex + 1 })}
                />
              </div>

              <div className="drama-scene-field-row">
                <label className="drama-field-label" htmlFor={`${fieldId}-action`}>
                  {translate('第 {p0} 场动作', { p0: sceneIndex + 1 })}
                </label>
                <StudioTextArea
                  id={`${fieldId}-action`}
                  value={scene.action}
                  onChange={val => onUpdateAction(sceneIndex, val)}
                  maxLength={1000}
                  rows={3}
                  placeholder={translate('场景动作与环境描写')}
                />
              </div>
            </div>
          ) : (
            /* Read-only or non-active edit mode action text */
            <p className="drama-action">{scene.action}</p>
          )}

          {/* Dialogue Section */}
          <div className={`drama-dialogue${isEditing && isActive ? ' is-editing' : ''}`}>
            {scene.dialogue.map((line, lineIndex) => {
              const speakerKey = stable ? (line.character_id ?? line.character) : line.character
              return (
                <div key={`${sceneId}-${lineIndex}`} className="drama-dialogue-row">
                  {isEditing && isActive ? (
                    <>
                      <div className="drama-dialogue-speaker-select">
                        <StudioSelect
                          value={speakerKey}
                          options={characterOptions}
                          onChange={val => onUpdateDialogueCharacter(sceneIndex, lineIndex, val)}
                          aria-label={translate('对白角色')}
                        />
                      </div>
                      <div className="drama-dialogue-text-input">
                        <StudioTextArea
                          value={line.text}
                          onChange={val => onUpdateDialogueText(sceneIndex, lineIndex, val)}
                          rows={2}
                          maxLength={300}
                          placeholder={translate('台词内容')}
                          aria-label={`${translate('第 {p0} 场对白', { p0: sceneIndex + 1 })}${lineIndex + 1}`}
                        />
                      </div>
                      <div className="drama-dialogue-delete-action">
                        <StudioButton
                          size="small"
                          variant="danger"
                          icon={<Icon name="close" />}
                          onClick={() => onDeleteDialogue(sceneIndex, lineIndex)}
                          title={translate('删除对白')}
                          ariaLabel={translate('删除对白')}
                        />
                      </div>
                    </>
                  ) : (
                    <>
                      <div className="drama-dialogue-speaker-info">
                        <span className="drama-dialogue-avatar" aria-hidden="true">
                          {line.character.slice(0, 1)}
                        </span>
                        <strong className="drama-dialogue-speaker-name">{line.character}</strong>
                      </div>
                      <p className="drama-dialogue-line-text">{line.text}</p>
                    </>
                  )}
                </div>
              )
            })}

            {isEditing && isActive && (
              <div className="drama-dialogue-add-btn">
                <StudioButton
                  size="small"
                  disabled={!characters.length}
                  onClick={() => onAddDialogue(sceneIndex)}
                >
                  {translate('添加对白')}
                </StudioButton>
              </div>
            )}
          </div>
        </div>
      )}
    </article>
  )
}

function arePropsEqual(prev: DramaSceneCardProps, next: DramaSceneCardProps) {
  return (
    prev.scene === next.scene &&
    prev.sceneIndex === next.sceneIndex &&
    prev.totalScenes === next.totalScenes &&
    prev.characters === next.characters &&
    prev.stable === next.stable &&
    prev.isEditing === next.isEditing &&
    prev.isActive === next.isActive &&
    prev.isCollapsed === next.isCollapsed &&
    prev.episodeLabel === next.episodeLabel
  )
}

export const DramaSceneCard = React.memo(DramaSceneCardComponent, arePropsEqual)
