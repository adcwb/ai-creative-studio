import { useCallback, useId, useMemo, useState } from 'react'
import { Drawer } from 'antd'
import { useSeriesEpisode } from '../features/series/episodeContext'
import { translate, useI18n } from '../i18n'
import { type DramaScript, scriptDraftError } from '../drama'
import { DramaSceneCard } from './DramaSceneCard'
import { StudioInput, StudioTextArea } from '../ui/StudioInput'
import { StudioButton } from '../ui/StudioButton'
import { StudioSegmented } from '../ui/StudioSegmented'
import { StudioStatusTag } from '../ui/StudioTag'
import { Icon } from './Icon'

export interface DramaScriptEditorProps {
  script: DramaScript
  provider?: string
  editing: boolean
  disabled: boolean
  dirty: boolean
  draftOnly?: boolean
  activeSceneIndex?: number
  onActiveSceneChange?: (index: number) => void
  onChange: (script: DramaScript) => void
  onEdit: () => void
  onCancel: () => void
  onSave: () => void
}

export function DramaScriptEditor({
  script,
  provider,
  editing,
  disabled,
  dirty,
  draftOnly = false,
  activeSceneIndex,
  onActiveSceneChange,
  onChange,
  onEdit,
  onCancel,
  onSave,
}: DramaScriptEditorProps) {
  useI18n()
  const prefix = useId()
  const seriesEpisode = useSeriesEpisode()
  const stable = script.structure_version === 2
  const episodeLabel = seriesEpisode ? translate('第 {p0} 集', { p0: seriesEpisode.episode.ordinal ?? 1 }) : null
  const validation = editing ? scriptDraftError(script) : ''

  // Scene Identity Key
  const sceneKey = useCallback((scene: { id?: string }, index: number) => scene.id ?? String(index), [])

  const [internalActiveKey, setActiveKey] = useState<string | null>(() =>
    script.scenes[0] ? sceneKey(script.scenes[0], 0) : null
  )

  const activeKey =
    activeSceneIndex !== undefined && script.scenes[activeSceneIndex]
      ? sceneKey(script.scenes[activeSceneIndex], activeSceneIndex)
      : internalActiveKey

  const [viewMode, setViewMode] = useState<'full' | 'focus'>('full')
  const [collapsedMap, setCollapsedMap] = useState<Record<string, boolean>>({})
  const [characterDrawerOpen, setCharacterDrawerOpen] = useState(false)

  const foundIndex = script.scenes.findIndex((scene, index) => sceneKey(scene, index) === activeKey)
  const activeScene = foundIndex >= 0 ? foundIndex : 0

  // Dialogue counts for characters
  const characterLineCounts = useMemo(() => {
    const counts: Record<string, number> = {}
    for (const scene of script.scenes) {
      for (const line of scene.dialogue) {
        const key = stable ? (line.character_id ?? line.character) : line.character
        counts[key] = (counts[key] ?? 0) + 1
      }
    }
    return counts
  }, [script.scenes, stable])

  // Select active scene handler
  const handleSelectActive = useCallback(
    (index: number) => {
      const target = script.scenes[index]
      if (target) {
        setActiveKey(sceneKey(target, index))
        onActiveSceneChange?.(index)
      }
    },
    [script.scenes, sceneKey, onActiveSceneChange]
  )

  // Focus mode navigation
  const handlePrevScene = useCallback(() => {
    if (activeScene > 0) {
      handleSelectActive(activeScene - 1)
    }
  }, [activeScene, handleSelectActive])

  const handleNextScene = useCallback(() => {
    if (activeScene < script.scenes.length - 1) {
      handleSelectActive(activeScene + 1)
    }
  }, [activeScene, script.scenes.length, handleSelectActive])

  // Collapse / Expand handlers
  const handleToggleCollapse = useCallback(
    (index: number) => {
      const target = script.scenes[index]
      if (!target) return
      const key = sceneKey(target, index)
      setCollapsedMap(prev => ({ ...prev, [key]: !prev[key] }))
    },
    [script.scenes, sceneKey]
  )

  const handleCollapseAll = useCallback(() => {
    const next: Record<string, boolean> = {}
    script.scenes.forEach((s, i) => {
      next[sceneKey(s, i)] = true
    })
    setCollapsedMap(next)
  }, [script.scenes, sceneKey])

  const handleExpandAll = useCallback(() => {
    setCollapsedMap({})
  }, [])

  // Character operations
  const handleRenameCharacter = useCallback(
    (index: number, name: string) => {
      const old = script.characters[index]
      onChange({
        ...script,
        characters: script.characters.map((c, i) => (i === index ? { ...c, name } : c)),
        scenes: script.scenes.map(s => ({
          ...s,
          dialogue: s.dialogue.map(d =>
            (stable ? d.character_id === old.id : d.character === old.name) ? { ...d, character: name } : d
          ),
        })),
      })
    },
    [script, stable, onChange]
  )

  const handleUpdateCharacterDesc = useCallback(
    (index: number, description: string) => {
      onChange({
        ...script,
        characters: script.characters.map((c, i) => (i === index ? { ...c, description } : c)),
      })
    },
    [script, onChange]
  )

  const handleAddCharacter = useCallback(() => {
    const newChar = {
      ...(stable ? { id: crypto.randomUUID() } : {}),
      name: translate('新角色') + (script.characters.length + 1),
      description: translate('角色设定'),
    }
    onChange({
      ...script,
      characters: [...script.characters, newChar],
    })
  }, [script, stable, onChange])

  const handleDeleteCharacter = useCallback(
    (index: number) => {
      onChange({
        ...script,
        characters: script.characters.filter((_, i) => i !== index),
      })
    },
    [script, onChange]
  )

  // Scene operations
  const handleUpdateHeading = useCallback(
    (index: number, heading: string) => {
      onChange({
        ...script,
        scenes: script.scenes.map((s, i) => (i === index ? { ...s, heading } : s)),
      })
    },
    [script, onChange]
  )

  const handleUpdateAction = useCallback(
    (index: number, action: string) => {
      onChange({
        ...script,
        scenes: script.scenes.map((s, i) => (i === index ? { ...s, action } : s)),
      })
    },
    [script, onChange]
  )

  const handleUpdateEpisodeNumber = useCallback(
    (index: number, episode_number: number) => {
      onChange({
        ...script,
        scenes: script.scenes.map((s, i) => (i === index ? { ...s, episode_number } : s)),
      })
    },
    [script, onChange]
  )

  const handleMoveUp = useCallback(
    (index: number) => {
      if (index <= 0) return
      const scenes = [...script.scenes]
      ;[scenes[index - 1], scenes[index]] = [scenes[index], scenes[index - 1]]
      onChange({ ...script, scenes })
      setActiveKey(sceneKey(scenes[index - 1], index - 1))
      onActiveSceneChange?.(index - 1)
    },
    [script, sceneKey, onChange, onActiveSceneChange]
  )

  const handleMoveDown = useCallback(
    (index: number) => {
      if (index >= script.scenes.length - 1) return
      const scenes = [...script.scenes]
      ;[scenes[index], scenes[index + 1]] = [scenes[index + 1], scenes[index]]
      onChange({ ...script, scenes })
      setActiveKey(sceneKey(scenes[index + 1], index + 1))
      onActiveSceneChange?.(index + 1)
    },
    [script, sceneKey, onChange, onActiveSceneChange]
  )

  const handleInsertAfter = useCallback(
    (index: number) => {
      const newScene = {
        ...(stable ? { id: crypto.randomUUID() } : {}),
        heading: translate('新场次'),
        action: translate('场景动作'),
        dialogue: [],
        episode_number: script.scenes[index]?.episode_number ?? 1,
      }
      const scenes = [...script.scenes.slice(0, index + 1), newScene, ...script.scenes.slice(index + 1)]
      onChange({ ...script, scenes })
      setActiveKey(sceneKey(newScene, index + 1))
      onActiveSceneChange?.(index + 1)
    },
    [script, stable, sceneKey, onChange, onActiveSceneChange]
  )

  const handleDeleteScene = useCallback(
    (index: number) => {
      if (script.scenes.length <= 1) return
      const scenes = script.scenes.filter((_, i) => i !== index)
      onChange({ ...script, scenes })
      const nextActive = Math.min(index, scenes.length - 1)
      if (scenes[nextActive]) {
        setActiveKey(sceneKey(scenes[nextActive], nextActive))
        onActiveSceneChange?.(nextActive)
      }
    },
    [script, sceneKey, onChange, onActiveSceneChange]
  )

  const handleAddDialogue = useCallback(
    (sceneIndex: number) => {
      if (!script.characters.length) return
      const firstChar = script.characters[0]
      onChange({
        ...script,
        scenes: script.scenes.map((s, i) =>
          i === sceneIndex
            ? {
                ...s,
                dialogue: [
                  ...s.dialogue,
                  {
                    ...(stable ? { character_id: firstChar.id } : {}),
                    character: firstChar.name,
                    text: translate('新对白'),
                  },
                ],
              }
            : s
        ),
      })
    },
    [script, stable, onChange]
  )

  const handleUpdateDialogueText = useCallback(
    (sceneIndex: number, lineIndex: number, text: string) => {
      onChange({
        ...script,
        scenes: script.scenes.map((s, i) =>
          i === sceneIndex
            ? {
                ...s,
                dialogue: s.dialogue.map((d, j) => (j === lineIndex ? { ...d, text } : d)),
              }
            : s
        ),
      })
    },
    [script, onChange]
  )

  const handleUpdateDialogueCharacter = useCallback(
    (sceneIndex: number, lineIndex: number, characterVal: string) => {
      onChange({
        ...script,
        scenes: script.scenes.map((s, i) => {
          if (i !== sceneIndex) return s
          return {
            ...s,
            dialogue: s.dialogue.map((d, j) => {
              if (j !== lineIndex) return d
              if (stable) {
                const foundChar = script.characters.find(c => c.id === characterVal)
                return {
                  ...d,
                  character_id: characterVal,
                  character: foundChar?.name ?? characterVal,
                }
              }
              return { ...d, character: characterVal }
            }),
          }
        }),
      })
    },
    [script, stable, onChange]
  )

  const handleDeleteDialogue = useCallback(
    (sceneIndex: number, lineIndex: number) => {
      onChange({
        ...script,
        scenes: script.scenes.map((s, i) =>
          i === sceneIndex
            ? {
                ...s,
                dialogue: s.dialogue.filter((_, j) => j !== lineIndex),
              }
            : s
        ),
      })
    },
    [script, onChange]
  )

  const handleAppendScene = useCallback(() => {
    const newScene = {
      ...(stable ? { id: crypto.randomUUID() } : {}),
      heading: translate('新场次'),
      action: translate('场景动作'),
      dialogue: [],
      episode_number: script.scenes.at(-1)?.episode_number ?? 1,
    }
    const nextIndex = script.scenes.length
    onChange({ ...script, scenes: [...script.scenes, newScene] })
    setActiveKey(sceneKey(newScene, nextIndex))
    onActiveSceneChange?.(nextIndex)
  }, [script, stable, sceneKey, onChange, onActiveSceneChange])

  return (
    <section className="panel drama-script" aria-labelledby={`${prefix}-heading`}>
      {/* Script Header Bar */}
      <div className="section-heading">
        <div>
          <span className="eyebrow">
            {draftOnly ? 'CANDIDATE / YOUR DECISION' : 'THE CURRENT DRAFT'}
          </span>
          <h2 id={`${prefix}-heading`}>{translate(draftOnly ? '候选剧本' : '当前剧本')}</h2>
        </div>
        <div>
          <StudioStatusTag
            status={editing ? 'running' : 'succeeded'}
            label={
              editing
                ? translate('编辑中 · 尚未保存')
                : translate(draftOnly ? '独立候选 · 尚未采纳' : '已持久保存')
            }
          />
        </div>
      </div>

      <p className="drama-source">
        {provider === 'manual'
          ? translate('手工创作 · 已保存的当前版本。')
          : !provider || provider.startsWith('mock')
            ? translate('mock-script · 程序生成的模拟剧本，非真实 AI 创作。')
            : translate('AI 生成，可继续编辑。')}
      </p>

      {/* Script Metadata (Title & Logline) */}
      <fieldset disabled={disabled} style={{ border: 0, padding: 0, margin: 0 }}>
        {editing ? (
          <div className="drama-script-intro">
            <div className="drama-scene-field-row">
              <label className="drama-field-label" htmlFor={`${prefix}-script-title`}>
                {translate('剧本标题')}
              </label>
              <StudioInput
                id={`${prefix}-script-title`}
                value={script.title}
                onChange={val => onChange({ ...script, title: val })}
                maxLength={80}
                placeholder={translate('剧本标题')}
              />
            </div>
            <div className="drama-scene-field-row" style={{ marginTop: '12px' }}>
              <label className="drama-field-label" htmlFor={`${prefix}-script-logline`}>
                {translate('故事梗概')}
              </label>
              <StudioTextArea
                id={`${prefix}-script-logline`}
                value={script.logline}
                onChange={val => onChange({ ...script, logline: val })}
                maxLength={300}
                rows={3}
                placeholder={translate('故事梗概')}
              />
            </div>
          </div>
        ) : (
          <div className="drama-script-intro">
            <h3>{script.title}</h3>
            <p className="drama-script-logline">{script.logline}</p>
          </div>
        )}

        {/* Compact Cast Bar */}
        <div className="drama-cast-bar">
          <div className="drama-cast-bar-left">
            <span className="drama-cast-bar-title">
              <Icon name="users" />
              {translate('登场人物 ({p0})', { p0: script.characters.length })}
            </span>
            <div className="drama-cast-chips">
              {script.characters.map((character, index) => (
                <button
                  key={character.id ?? index}
                  type="button"
                  className="drama-cast-chip"
                  onClick={() => setCharacterDrawerOpen(true)}
                  title={character.description}
                >
                  <span className="drama-cast-avatar" aria-hidden="true">
                    {character.name.slice(0, 1)}
                  </span>
                  <span>{character.name}</span>
                </button>
              ))}
            </div>
          </div>
          <StudioButton
            size="small"
            icon={<Icon name="settings" />}
            onClick={() => setCharacterDrawerOpen(true)}
          >
            {translate('角色设定与管理')}
          </StudioButton>
        </div>

        {/* Script View Bar & Controls */}
        <div className="drama-editor-view-bar">
          <div className="drama-editor-view-controls">
            <StudioSegmented
              value={viewMode}
              onChange={val => setViewMode(val as 'full' | 'focus')}
              options={[
                { value: 'full', label: translate('全文连读') },
                { value: 'focus', label: translate('聚焦单场') },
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
                  disabled={activeScene <= 0}
                  onClick={handlePrevScene}
                  title={translate('上一场')}
                  ariaLabel={translate('上一场')}
                >
                  {translate('上一场')}
                </StudioButton>
                <span className="drama-focus-indicator">
                  {translate('第 {p0} / {p1} 场', {
                    p0: activeScene + 1,
                    p1: script.scenes.length,
                  })}
                </span>
                <StudioButton
                  size="small"
                  disabled={activeScene >= script.scenes.length - 1}
                  onClick={handleNextScene}
                  title={translate('下一场')}
                  ariaLabel={translate('下一场')}
                >
                  {translate('下一场')}
                </StudioButton>
              </div>
            )}
          </div>

          <div>
            {!editing && (
              <StudioButton disabled={disabled} onClick={onEdit}>
                {translate('编辑剧本')}
              </StudioButton>
            )}
          </div>
        </div>

        {/* Scene Cards Rendering */}
        <div className="drama-scenes">
          {viewMode === 'full' ? (
            script.scenes.map((scene, index) => (
              <DramaSceneCard
                key={scene.id ?? index}
                scene={scene}
                sceneIndex={index}
                totalScenes={script.scenes.length}
                characters={script.characters}
                stable={stable}
                isEditing={editing}
                isActive={index === activeScene}
                isCollapsed={collapsedMap[sceneKey(scene, index)] ?? false}
                episodeLabel={episodeLabel}
                onToggleCollapse={handleToggleCollapse}
                onSelectActive={handleSelectActive}
                onUpdateHeading={handleUpdateHeading}
                onUpdateAction={handleUpdateAction}
                onUpdateEpisodeNumber={handleUpdateEpisodeNumber}
                onMoveUp={handleMoveUp}
                onMoveDown={handleMoveDown}
                onInsertAfter={handleInsertAfter}
                onDelete={handleDeleteScene}
                onAddDialogue={handleAddDialogue}
                onUpdateDialogueText={handleUpdateDialogueText}
                onUpdateDialogueCharacter={handleUpdateDialogueCharacter}
                onDeleteDialogue={handleDeleteDialogue}
              />
            ))
          ) : (
            /* Focus Mode: Only render active scene */
            script.scenes[activeScene] && (
              <DramaSceneCard
                key={script.scenes[activeScene].id ?? activeScene}
                scene={script.scenes[activeScene]}
                sceneIndex={activeScene}
                totalScenes={script.scenes.length}
                characters={script.characters}
                stable={stable}
                isEditing={editing}
                isActive={true}
                isCollapsed={false}
                episodeLabel={episodeLabel}
                onToggleCollapse={handleToggleCollapse}
                onSelectActive={handleSelectActive}
                onUpdateHeading={handleUpdateHeading}
                onUpdateAction={handleUpdateAction}
                onUpdateEpisodeNumber={handleUpdateEpisodeNumber}
                onMoveUp={handleMoveUp}
                onMoveDown={handleMoveDown}
                onInsertAfter={handleInsertAfter}
                onDelete={handleDeleteScene}
                onAddDialogue={handleAddDialogue}
                onUpdateDialogueText={handleUpdateDialogueText}
                onUpdateDialogueCharacter={handleUpdateDialogueCharacter}
                onDeleteDialogue={handleDeleteDialogue}
              />
            )
          )}
        </div>

        {/* Append Scene Button (when editing) */}
        {editing && (
          <div className="script-structure-actions" style={{ marginTop: '20px' }}>
            <StudioButton onClick={handleAppendScene}>
              {translate('添加场次')}
            </StudioButton>
            <p className="drama-help" style={{ margin: '8px 0 0' }}>
              {translate('调整场次后，已有分镜会标记为需要复核。')}
            </p>
          </div>
        )}
      </fieldset>

      {/* Editing Action Bar */}
      {editing && (
        <div className="drama-script-actions">
          {validation && (
            <p className="drama-validation" role="status">
              {validation}
            </p>
          )}
          <p>
            {translate(
              draftOnly
                ? '这里编辑的是本地候选；完成编辑后仍需明确采纳，才更新正式剧本。'
                : '保存会更新当前剧本，旧稿可在版本历史中恢复。'
            )}
          </p>
          <div>
            <StudioButton disabled={disabled} onClick={onCancel}>
              {translate('取消剧本编辑')}
            </StudioButton>
            <StudioButton
              variant="primary"
              disabled={disabled || !dirty || Boolean(validation)}
              onClick={onSave}
            >
              {translate(draftOnly ? '完成候选编辑' : '保存剧本')}
            </StudioButton>
          </div>
        </div>
      )}

      {/* Character Management Drawer */}
      <Drawer
        title={translate('角色设定与管理')}
        placement="right"
        size={420}
        open={characterDrawerOpen}
        onClose={() => setCharacterDrawerOpen(false)}
        extra={
          editing ? (
            <StudioButton size="small" variant="primary" onClick={handleAddCharacter}>
              {translate('添加角色')}
            </StudioButton>
          ) : null
        }
      >
        <div className="drama-character-drawer-list">
          {!script.characters.length && (
            <p className="page-empty">{translate('暂无角色，点击上方按钮添加')}</p>
          )}

          {script.characters.map((character, index) => {
            const charKey = stable ? (character.id ?? character.name) : character.name
            const lineCount = characterLineCounts[charKey] ?? 0
            const hasDialogue = script.scenes.some(s =>
              s.dialogue.some(d =>
                stable ? d.character_id === character.id : d.character === character.name
              )
            )

            return (
              <div key={character.id ?? index} className="drama-character-drawer-card">
                <div className="drama-character-drawer-card-header">
                  <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
                    <span className="drama-cast-avatar" aria-hidden="true">
                      {character.name.slice(0, 1)}
                    </span>
                    <strong style={{ fontSize: '14px' }}>{character.name}</strong>
                  </div>
                  <span className="drama-character-drawer-meta">
                    {lineCount} {translate('句对白')}
                  </span>
                </div>

                {editing ? (
                  <>
                    <div className="drama-scene-field-row">
                      <label className="drama-field-label" htmlFor={`${prefix}-character-name-${index}`}>{translate('角色名')}</label>
                      <StudioInput
                        id={`${prefix}-character-name-${index}`}
                        value={character.name}
                        maxLength={40}
                        onChange={val => handleRenameCharacter(index, val)}
                        placeholder={translate('角色名')}
                      />
                    </div>
                    <div className="drama-scene-field-row">
                      <label className="drama-field-label" htmlFor={`${prefix}-character-description-${index}`}>{translate('角色设定')}</label>
                      <StudioTextArea
                        id={`${prefix}-character-description-${index}`}
                        value={character.description}
                        maxLength={200}
                        rows={3}
                        onChange={val => handleUpdateCharacterDesc(index, val)}
                        placeholder={translate('角色设定')}
                      />
                    </div>
                    <div>
                      <StudioButton
                        size="small"
                        variant="danger"
                        disabled={hasDialogue}
                        onClick={() => handleDeleteCharacter(index)}
                      >
                        {translate('删除角色')}
                      </StudioButton>
                      {hasDialogue && (
                        <p className="drama-help" style={{ margin: '4px 0 0', fontSize: '11px' }}>
                          {translate('有对白的角色需先调整对白归属。')}
                        </p>
                      )}
                    </div>
                  </>
                ) : (
                  <p style={{ margin: '4px 0 0', fontSize: '13px', color: 'var(--ink-muted)', lineHeight: 1.6 }}>
                    {character.description}
                  </p>
                )}
              </div>
            )
          })}
        </div>
      </Drawer>
    </section>
  )
}
