import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Link } from 'react-router-dom'
import { AnimaticWorkspace } from './AnimaticWorkspace'
import { gatewayCreationRequired } from '../../creationGateway'
import { translate } from '../../i18n'
import { localizedError } from '../../api'
import { cameraMovementLabels, shotSizeLabels, storyboardGenerationLabels } from '../../drama'
import { directorValues } from '../../director'
import { StoryboardEditor } from '../../components/StoryboardEditor'
import { Icon } from '../../components/Icon'
import { RuntimeModelPicker } from '../../components/RuntimeModelPicker'
import { StudioButton } from '../../ui/StudioButton'
import { StudioProgress } from '../../ui/StudioProgress'
import { StudioStatusTag } from '../../ui/StudioTag'
import { StudioWorkbench } from '../../ui/StudioWorkbench'
import { StickyActionBar } from '../../ui/StickyActionBar'
import { NextStepDock } from '../../ui/NextStepDock'
import { ReadingOutline, type OutlineEntry } from '../../reading/ReadingOutline'
import { SceneNavigator } from '../../reading/SceneNavigator'
import { FindInPage } from '../../reading/FindInPage'
import { useReadingPosition } from '../../reading/useReadingPosition'
import type { ReadingCanvasHandle } from '../../reading/ReadingCanvas'
import type { ProjectEditorState } from './useProjectEditor'

export function ProjectStoryboard({ state }: { state: ProjectEditorState }) {
  const {
    space,
    id,
    editor,
    creative,
    effectiveStoryboard,
    storyboardPreview,
    storyboardChoice,
    setStoryboardChoice,
    storyboardGeneration,
    storyboardActive,
    setConfirmStoryboard,
  } = state

  const shots = useMemo(() => editor.shots ?? [], [editor.shots])
  const { index: readingIndex, publish, select } = useReadingPosition(shots.length)
  const [editingIndex, setEditingIndex] = useState(0)
  const shotIndex = editor.editingStoryboard ? editingIndex : readingIndex
  const outline = useRef<ReadingCanvasHandle | null>(null)
  const [highlight, setHighlight] = useState(-1)
  const publishRef = useRef(publish)
  useEffect(() => {
    publishRef.current = publish
  }, [publish])

  const jump = useCallback(
    (next: number) => {
      setHighlight(next)
      if (editor.editingStoryboard) setEditingIndex(next)
      select(next)
      outline.current?.scrollToIndex(next)
      document.querySelectorAll<HTMLElement>('.storyboard-shot')[next]?.scrollIntoView({ behavior: 'instant', block: 'start' })
    },
    [editor.editingStoryboard, select]
  )

  useEffect(() => {
    if (editor.editingStoryboard) return
    const nodes = [...document.querySelectorAll<HTMLElement>('.storyboard-shot')]
    if (!nodes.length) return
    const seen = new Map<number, number>()
    const observer = new IntersectionObserver(
      entries => {
        for (const entry of entries) {
          seen.set(nodes.indexOf(entry.target as HTMLElement), entry.intersectionRatio)
        }
        let best = -1
        let ratio = 0
        for (const [index, value] of seen) {
          if (value > ratio) {
            ratio = value
            best = index
          }
        }
        if (best >= 0) publishRef.current(best)
      },
      { threshold: [0, 0.25, 0.5, 0.75, 1] }
    )
    for (const node of nodes) observer.observe(node)
    return () => observer.disconnect()
  }, [shots.length, editor.editingStoryboard])

  const entries = useMemo<OutlineEntry[]>(
    () =>
      shots.map((shot, index) => ({
        key: shot.id,
        title: `SHOT ${String(index + 1).padStart(2, '0')} · ${translate(shotSizeLabels[shot.shot_size])}`,
        summary: shot.description.slice(0, 50),
        status: index === shotIndex ? 'active' : 'idle',
      })),
    [shots, shotIndex]
  )

  const texts = useMemo(
    () => shots.map(shot => `${shot.description} ${shot.dialogue}`),
    [shots]
  )

  if (!editor.project) return null
  const project = editor.project
  const sourceBoard = editor.baseline?.storyboard ?? project.storyboard
  const sourceSceneIds =
    sourceBoard?.structure_version === 2
      ? sourceBoard.source_scene_ids ?? []
      : !sourceBoard && project.structure_version === 2
        ? project.script?.scenes.map(scene => scene.id!) ?? []
        : undefined

  const current = shots[shotIndex]
  const currentDirectors = current ? directorValues(current) : []

  const generationControls = (
    <>
      <RuntimeModelPicker
        compact
        gatewayOnly
        space={space}
        capability="text"
        preview={storyboardPreview}
        value={storyboardChoice}
        onChange={setStoryboardChoice}
        disabled={editor.locked}
      />

      <section
        className="panel drama-generation storyboard-generation compact-generation"
        aria-labelledby="storyboard-generation-heading"
      >
        <div className="section-heading">
          <div>
            <span className="eyebrow">03 / FROM SCENES TO SHOTS</span>
            <h2 id="storyboard-generation-heading">
              {gatewayCreationRequired || effectiveStoryboard?.mode === 'real'
                ? translate('生成 AI 分镜')
                : translate('生成模拟分镜')}
            </h2>
          </div>
          <span>
            {gatewayCreationRequired
              ? storyboardChoice?.model.name ?? translate('请选择此功能的模型')
              : creative?.provider ?? translate('读取创作配置…')}
          </span>
        </div>

        <p>
          {translate(
            '从已保存的剧本生成镜头计划，再编辑画面、景别、运镜、时长和对白。生成成功替换当前计划，失败保留旧计划。'
          )}
        </p>

        {!project.script && (
          <p className="drama-help">{translate('可以先手工建立镜头；从剧本生成分镜需要先保存剧本。')}</p>
        )}

        {storyboardGeneration && (
          <div className="drama-generation-state">
            <StudioStatusTag
              status={
                storyboardGeneration.status === 'failed'
                  ? 'failed'
                  : storyboardGeneration.status === 'succeeded'
                    ? 'succeeded'
                    : storyboardGeneration.status === 'running'
                      ? 'running'
                      : 'queued'
              }
              label={translate(storyboardGenerationLabels[storyboardGeneration.status])}
            />
            {storyboardActive && (
              <div style={{ marginTop: '12px' }}>
                <StudioProgress
                  progress={storyboardGeneration.progress}
                  status={
                    storyboardGeneration.status === 'running' ? 'running' : 'queued'
                  }
                  label={translate('分镜生成进度')}
                />
              </div>
            )}
            {storyboardGeneration.error && (
              <div className="error" role="alert">
                {localizedError(storyboardGeneration.error, storyboardGeneration.error_code)}
                {storyboardGeneration.error_code && <code>（{storyboardGeneration.error_code}）</code>}
                <p>{translate('旧分镜计划仍保留。检查并保存剧本后，可以再次生成。')}</p>
              </div>
            )}
          </div>
        )}

        {(editor.briefDirty || editor.editingScript || editor.editingStoryboard) && (
          <p className="drama-help">{translate('请先保存或取消当前编辑，再生成分镜。')}</p>
        )}

        <StudioButton
          variant="primary"
          icon={<Icon name="spark" />}
          disabled={
            editor.locked ||
            !effectiveStoryboard?.ready ||
            !project.script ||
            editor.briefDirty ||
            editor.editingScript ||
            editor.editingStoryboard ||
            Boolean(editor.loadError)
          }
          onClick={() => {
            if (project.storyboard) setConfirmStoryboard(true)
            else editor.submit('generateStoryboard')
          }}
        >
          {storyboardActive
            ? translate('分镜生成中…')
            : editor.busy === 'generateStoryboard'
              ? translate('正在提交分镜…')
              : project.storyboard
                ? translate('重新生成分镜')
                : gatewayCreationRequired || effectiveStoryboard?.mode === 'real'
                  ? translate('生成 AI 分镜（可能计费）')
                  : translate('生成模拟分镜')}
        </StudioButton>
      </section>
    </>
  )

  const body = (
    <>
      {!project.storyboard && !editor.editingStoryboard && (
        <div style={{ marginBottom: '12px' }}>
          <StudioButton
            variant="primary"
            disabled={editor.locked}
            onClick={() => {
              editor.setShots([
                {
                  id: crypto.randomUUID(),
                  scene_index: 0,
                  description: translate('新镜头画面'),
                  shot_size: 'medium',
                  camera_movement: 'static',
                  duration_seconds: 3,
                  dialogue: '',
                },
              ])
              setEditingIndex(0)
              editor.setEditingStoryboard(true)
            }}
          >
            {translate('手工建立镜头')}
          </StudioButton>
        </div>
      )}

      {!project.storyboard && generationControls}

      {project.storyboard || editor.editingStoryboard ? (
        <StoryboardEditor
          sourceSceneIds={sourceSceneIds}
          sceneCount={project.script?.scenes.length ?? 0}
          provider={project.storyboard?.provider ?? 'manual'}
          shots={editor.shots}
          sourceVersion={
            editor.baseline?.storyboard?.source_script_version ??
            project.storyboard?.source_script_version ??
            project.script_version
          }
          stale={
            (editor.baseline?.storyboard?.source_script_version ??
              project.storyboard?.source_script_version ??
              project.script_version) !== project.script_version
          }
          editing={editor.editingStoryboard}
          disabled={
            editor.locked ||
            editor.briefDirty ||
            editor.editingScript ||
            Boolean(editor.loadError)
          }
          dirty={editor.storyboardDirty}
          activeShotIndex={shotIndex}
          onActiveShotChange={jump}
          onChange={editor.setShots}
          onEdit={() => {
            setEditingIndex(readingIndex)
            select(readingIndex)
            editor.setEditingStoryboard(true)
          }}
          onCancel={editor.cancelStoryboard}
          onSave={() => editor.submit('storyboard')}
        />
      ) : (
        project.script && (
          <section className="panel drama-no-script storyboard-empty">
            <Icon name="script" />
            <h2>{translate('还没有分镜计划')}</h2>
            <p>{translate('剧本已保存。选择网关模型生成分镜后，可以逐镜编辑并保存。')}</p>
          </section>
        )
      )}

      {project.storyboard && generationControls}

      <AnimaticWorkspace
        key={`${space}:${project.id}`}
        project={project}
        space={space}
        onDirtyChange={state.setToolsDirty}
        disabled={
          Boolean(editor.busy) ||
          editor.loading ||
          Boolean(editor.loadError) ||
          editor.editingStoryboard ||
          editor.editingScript ||
          editor.briefDirty
        }
      />

      {project.storyboard && id && (
        <NextStepDock>
          <Link className="button-link primary" to={`/projects/${id}/production${current ? '?' + new URLSearchParams({shot: current.id}) : ''}`}>
            {translate('下一步：进入镜头制作')}
          </Link>
        </NextStepDock>
      )}
    </>
  )

  if (!shots.length) return body

  return (
    <>
      <FindInPage texts={texts} label={translate('查找分镜内容')} onJump={jump} />
      <StudioWorkbench
        outlineTitle={translate('分镜大纲')}
        inspectorTitle={translate('镜头属性')}
        outline={
          <ReadingOutline
            entries={entries}
            activeIndex={shotIndex}
            onSelect={jump}
            label={translate('分镜大纲')}
            controlRef={outline}
            initialIndex={shotIndex}
          />
        }
        inspector={
          <div className="scene-inspector">
            {current && (
              <>
                <h3>{translate('镜头属性')}</h3>
                <dl>
                  <div>
                    <dt>{translate('所属场次')}</dt>
                    <dd>
                      {current.scene_index === 0
                        ? translate('独立镜头')
                        : translate('来源剧本第 {p0} 场', { p0: current.scene_index })}
                    </dd>
                  </div>
                  <div>
                    <dt>{translate('景别')}</dt>
                    <dd>{translate(shotSizeLabels[current.shot_size])}</dd>
                  </div>
                  <div>
                    <dt>{translate('运镜')}</dt>
                    <dd>{translate(cameraMovementLabels[current.camera_movement])}</dd>
                  </div>
                  <div>
                    <dt>{translate('时长')}</dt>
                    <dd>
                      {current.duration_seconds} {translate('秒')}
                    </dd>
                  </div>
                </dl>

                {currentDirectors.length > 0 && (
                  <>
                    <h3 style={{ marginTop: '20px' }}>{translate('导演说明')}</h3>
                    <dl>
                      {currentDirectors.map(([key, label]) => (
                        <div key={key} style={{ flexDirection: 'column', gap: '2px' }}>
                          <dt>{translate(label)}</dt>
                          <dd style={{ fontSize: '12px', color: 'var(--ink)' }}>
                            {current[key as keyof typeof current] as string}
                          </dd>
                        </div>
                      ))}
                    </dl>
                  </>
                )}
              </>
            )}
          </div>
        }
        toolbar={
          <StickyActionBar
            label={translate('分镜导航')}
            status={
              <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
                <StudioStatusTag
                  status={editor.editingStoryboard ? 'running' : 'succeeded'}
                  label={
                    editor.editingStoryboard
                      ? translate('编辑中 · 尚未保存')
                      : translate('已持久保存')
                  }
                />
                <span>
                  {highlight >= 0
                    ? translate('已定位到匹配镜头')
                    : translate('滚动或点击大纲定位镜头')}
                </span>
              </div>
            }
          >
            <SceneNavigator
              index={shotIndex}
              total={shots.length}
              onSelect={jump}
              unit={translate('镜')}
            />
          </StickyActionBar>
        }
        measure
      >
        {body}
      </StudioWorkbench>
    </>
  )
}
