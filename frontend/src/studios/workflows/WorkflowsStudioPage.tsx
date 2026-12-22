import { useCallback, useEffect, useMemo, useState } from 'react'
import { Link, useNavigate, useOutletContext } from 'react-router-dom'
import { StudioButton } from '../../design-system/components/StudioButton'
import { StudioCard } from '../../design-system/components/StudioCard'
import { StudioEmpty } from '../../design-system/components/StudioEmpty'
import { StudioError } from '../../design-system/components/StudioError'
import { StudioField } from '../../design-system/components/StudioField'
import { StudioInput, StudioTextArea } from '../../design-system/components/StudioInput'
import { StudioSegmented } from '../../design-system/components/StudioSegmented'
import { StudioSelect } from '../../design-system/components/StudioSelect'
import { StudioTag } from '../../design-system/components/StudioTag'
import { useI18n } from '../../i18n'
import {
  createCreativeTemplate,
  deleteCreativeTemplate,
  listCreativeTemplates,
  listWorkflowRuns,
  startBatchWorkflowRuns,
  startWorkflowRun,
  type CreativeTemplateRecord,
  type WorkflowRunRecord,
} from '../../services/agent'
import { useShellStore } from '../../stores/shell'

type WorkflowTab = 'templates' | 'pipeline' | 'batch'
type TemplateCategory = 'all' | 'image' | 'poster' | 'script' | 'drama' | 'audio'
type StepKey = 'copy' | 'image' | 'audio' | 'editor'

interface TemplateView {
  id: string
  category: Exclude<TemplateCategory, 'all'>
  title: string
  prompt: string
  aspectRatio?: string
  custom?: boolean
}

const BUILTIN_TEMPLATES: TemplateView[] = [
  {
    id: 'tpl_ecom_hero',
    category: 'image',
    title: '电商主视觉棚拍',
    prompt: '极简浅灰影棚光影，主体居中留白，商业级微距材质质感，高端产品摄影',
    aspectRatio: '1:1',
  },
  {
    id: 'tpl_launch_poster',
    category: 'poster',
    title: '品牌发布会竖版海报',
    prompt: '深色建筑感背景，上方预留标题与副标安全区，克制边缘轮廓光，现代排版感',
    aspectRatio: '9:16',
  },
  {
    id: 'tpl_short_video_script',
    category: 'script',
    title: '15秒短视频带货脚本',
    prompt: '3秒痛点钩子 + 6秒核心卖点演示 + 4秒场景对比 + 2秒行动引导',
    aspectRatio: '9:16',
  },
  {
    id: 'tpl_drama_opening',
    category: 'drama',
    title: '漫剧开篇悬疑三镜头',
    prompt: '雨夜霓虹远景切人物特写再推关键道具，建立强烈情绪与故事悬念',
    aspectRatio: '16:9',
  },
  {
    id: 'tpl_brand_narration',
    category: 'audio',
    title: '企业品牌温暖口播稿',
    prompt: '沉稳真诚的叙事节奏，每句控制在 15 字内，适合品牌宣传片配音',
  },
]

const STEP_LABELS: Record<StepKey, string> = {
  copy: '生成营销文案',
  image: '提交主视觉生图',
  audio: '合成旁白配音',
  editor: '创建剪辑工程',
}

export function WorkflowsStudioPage() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const outletContext = useOutletContext<{ activeWorkspace?: { id: string } } | null>()
  const storeWorkspaceId = useShellStore((state) => state.workspaceId)
  const workspaceId = outletContext?.activeWorkspace?.id ?? storeWorkspaceId ?? 'ws_default'

  const [tab, setTab] = useState<WorkflowTab>('templates')
  const [category, setCategory] = useState<TemplateCategory>('all')
  const [query, setQuery] = useState('')
  const [error, setError] = useState<unknown>(undefined)
  const [notice, setNotice] = useState('')

  const [customTemplates, setCustomTemplates] = useState<CreativeTemplateRecord[]>([])
  const [tplTitle, setTplTitle] = useState('')
  const [tplCat, setTplCat] = useState<Exclude<TemplateCategory, 'all'>>('image')
  const [tplPrompt, setTplPrompt] = useState('')

  const [productName, setProductName] = useState('')
  const [sellingPoints, setSellingPoints] = useState('')
  const [aspectRatio, setAspectRatio] = useState('9:16')
  const [enabledSteps, setEnabledSteps] = useState<Record<StepKey, boolean>>({
    copy: true,
    image: true,
    audio: true,
    editor: true,
  })
  const [runningPipeline, setRunningPipeline] = useState(false)
  const [runs, setRuns] = useState<WorkflowRunRecord[]>([])
  const [batchText, setBatchText] = useState('')

  const loadTemplates = useCallback(async () => {
    try {
      const items = await listCreativeTemplates(workspaceId)
      setCustomTemplates(items)
    } catch {
      // ignore initial offline error
    }
  }, [workspaceId])

  const loadRuns = useCallback(async () => {
    try {
      const items = await listWorkflowRuns(workspaceId)
      setRuns(items)
    } catch {
      // ignore initial offline error
    }
  }, [workspaceId])

  useEffect(() => {
    void loadTemplates()
    void loadRuns()
  }, [loadTemplates, loadRuns])

  const hasActiveRuns = useMemo(
    () => runs.some((r) => r.status === 'queued' || r.status === 'running'),
    [runs],
  )

  useEffect(() => {
    if (!hasActiveRuns) return
    const timer = window.setInterval(() => {
      void loadRuns()
    }, 3000)
    return () => window.clearInterval(timer)
  }, [hasActiveRuns, loadRuns])

  const allTemplates = useMemo<TemplateView[]>(() => {
    const serverTpls: TemplateView[] = customTemplates.map((item) => ({
      id: item.id,
      category: (item.category as Exclude<TemplateCategory, 'all'>) || 'image',
      title: item.title,
      prompt: item.prompt,
      aspectRatio: item.aspect_ratio,
      custom: true,
    }))
    return [...serverTpls, ...BUILTIN_TEMPLATES]
  }, [customTemplates])

  const filteredTemplates = useMemo(() => {
    const q = query.trim().toLowerCase()
    return allTemplates.filter((item) => {
      if (category !== 'all' && item.category !== category) return false
      if (q && !item.title.toLowerCase().includes(q) && !item.prompt.toLowerCase().includes(q)) return false
      return true
    })
  }, [allTemplates, category, query])

  const handleSaveTemplate = async () => {
    if (!tplTitle.trim() || !tplPrompt.trim()) return
    setError(undefined)
    try {
      const created = await createCreativeTemplate({
        workspace_id: workspaceId,
        category: tplCat,
        title: tplTitle.trim(),
        prompt: tplPrompt.trim(),
        aspect_ratio: aspectRatio,
      })
      setCustomTemplates((prev) => [created, ...prev])
      setTplTitle('')
      setTplPrompt('')
      setNotice(`${t('已保存模板')}: ${created.title}`)
    } catch (err) {
      setError(err)
    }
  }

  const handleDeleteTemplate = async (id: string) => {
    setError(undefined)
    try {
      await deleteCreativeTemplate(id)
      setCustomTemplates((prev) => prev.filter((item) => item.id !== id))
      setNotice(t('已删除模板'))
    } catch (err) {
      setError(err)
    }
  }

  const handleApplyTemplate = (tpl: TemplateView) => {
    setProductName(tpl.title)
    setSellingPoints(tpl.prompt)
    if (tpl.aspectRatio) setAspectRatio(tpl.aspectRatio)
    if (tpl.category === 'drama') {
      try {
        window.sessionStorage.setItem('studio.drama.prefillScript', tpl.prompt)
      } catch {
        // ignore unavailable sessionStorage
      }
      navigate('/studio/drama')
      return
    }
    setTab('pipeline')
    setNotice(`${t('已载入模板至工作流')}: ${tpl.title}`)
  }

  const selectedStepList = () =>
    (Object.keys(enabledSteps) as StepKey[]).filter((k) => enabledSteps[k])

  const handleRunPipeline = async () => {
    if (!productName.trim()) return
    setRunningPipeline(true)
    setError(undefined)
    setNotice('')
    try {
      const run = await startWorkflowRun({
        workspace_id: workspaceId,
        title: productName.trim(),
        brief: sellingPoints.trim() || productName.trim(),
        aspect_ratio: aspectRatio,
        steps: selectedStepList(),
      })
      setRuns((prev) => [run, ...prev])
      setNotice(t('工作流已提交至后台队列执行'))
    } catch (err) {
      setError(err)
    } finally {
      setRunningPipeline(false)
    }
  }

  const handleRunBatch = async () => {
    const lines = batchText
      .split(/\r?\n/)
      .map((line) => line.trim())
      .filter(Boolean)
    if (lines.length === 0) return
    const items = lines.map((line) => {
      const sep = line.indexOf(',') >= 0 ? ',' : line.indexOf('，') >= 0 ? '，' : ''
      if (!sep) return { title: line.slice(0, 24), brief: line }
      const [first, ...rest] = line.split(sep)
      return { title: first.trim(), brief: rest.join(sep).trim() || first.trim() }
    })
    setRunningPipeline(true)
    setError(undefined)
    setNotice('')
    try {
      const res = await startBatchWorkflowRuns({
        workspace_id: workspaceId,
        aspect_ratio: aspectRatio,
        steps: selectedStepList(),
        items,
      })
      setRuns((prev) => [...res.items, ...prev])
      setBatchText('')
      setNotice(`${t('已批量提交工作流任务')}: ${res.count}`)
      setTab('pipeline')
    } catch (err) {
      setError(err)
    } finally {
      setRunningPipeline(false)
    }
  }

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
      <header className="studio-page-header">
        <div>
          <h1>{t('创作模板与自动化工作流')}</h1>
          <p>{t('服务端持久化模板与后台队列流水线，支持批量 CSV 矩阵生成并直连剪辑工程。')}</p>
        </div>
        <div style={{ flexShrink: 0 }}>
          <StudioSegmented<WorkflowTab>
            value={tab}
            onChange={setTab}
            options={[
              { label: t('创作模板中心'), value: 'templates' },
              { label: t('持久化工作流'), value: 'pipeline' },
              { label: t('批量矩阵'), value: 'batch' },
            ]}
          />
        </div>
      </header>

      {error !== undefined && <StudioError error={error} />}
      {notice && (
        <div>
          <StudioTag tone="success">{notice}</StudioTag>
        </div>
      )}

      {tab === 'templates' && (
        <div style={{ display: 'grid', gridTemplateColumns: 'minmax(280px, 340px) minmax(0, 1fr)', gap: 16, alignItems: 'start' }}>
          <StudioCard title={t('保存自定义模板')}>
            <div className="studio-form-stack">
              <StudioField label={t('模板名称')} required>
                {(props) => <StudioInput {...props} value={tplTitle} onChange={setTplTitle} placeholder={t('例如：新品主图光影模板')} />}
              </StudioField>
              <StudioField label={t('模板分类')}>
                {(props) => (
                  <StudioSelect
                    {...props}
                    aria-label={t('模板分类')}
                    value={tplCat}
                    onChange={(v) => setTplCat(v as Exclude<TemplateCategory, 'all'>)}
                    options={[
                      { label: t('图像提示词'), value: 'image' },
                      { label: t('电商海报'), value: 'poster' },
                      { label: t('短视频脚本'), value: 'script' },
                      { label: t('漫剧分镜'), value: 'drama' },
                      { label: t('口播配音'), value: 'audio' },
                    ]}
                  />
                )}
              </StudioField>
              <StudioField label={t('模板内容')} required>
                {(props) => <StudioTextArea {...props} rows={4} value={tplPrompt} onChange={setTplPrompt} placeholder={t('输入可复用的提示词、脚本结构或创作约束')} />}
              </StudioField>
              <StudioButton variant="primary" disabled={!tplTitle.trim() || !tplPrompt.trim()} onClick={() => void handleSaveTemplate()}>
                {t('保存模板')}
              </StudioButton>
            </div>
          </StudioCard>

          <StudioCard title={t('模板库')}>
            <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', marginBottom: 12 }}>
              <div style={{ flex: '1 1 200px', minWidth: 160 }}>
                <StudioInput aria-label={t('搜索模板')} placeholder={t('搜索模板名称或内容')} value={query} onChange={setQuery} />
              </div>
              <div style={{ maxWidth: '100%', overflowX: 'auto' }}>
                <StudioSegmented<TemplateCategory>
                  size="small"
                  value={category}
                  onChange={setCategory}
                  options={[
                    { label: t('全部类型'), value: 'all' },
                    { label: t('图像提示词'), value: 'image' },
                    { label: t('电商海报'), value: 'poster' },
                    { label: t('短视频脚本'), value: 'script' },
                    { label: t('漫剧分镜'), value: 'drama' },
                    { label: t('口播配音'), value: 'audio' },
                  ]}
                />
              </div>
            </div>

            {filteredTemplates.length === 0 ? (
              <StudioEmpty title={t('暂无匹配模板')} />
            ) : (
              <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fill, minmax(240px, 1fr))', gap: 12 }}>
                {filteredTemplates.map((tpl) => (
                  <div
                    key={tpl.id}
                    style={{
                      minWidth: 0,
                      border: '1px solid var(--studio-hairline)',
                      borderRadius: 8,
                      padding: 12,
                      display: 'flex',
                      flexDirection: 'column',
                      gap: 8,
                    }}
                  >
                    <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 6 }}>
                      <strong style={{ minWidth: 0, flex: 1, fontSize: 13 }}>{tpl.custom ? tpl.title : t(tpl.title)}</strong>
                      <StudioTag className="studio-tag-nowrap">{tpl.custom ? t('自定义') : t('内置')}</StudioTag>
                    </div>
                    <p style={{ margin: 0, fontSize: 12, color: 'var(--studio-muted)' }}>
                      {tpl.custom ? tpl.prompt : t(tpl.prompt)}
                    </p>
                    <div style={{ display: 'flex', gap: 6, marginTop: 'auto' }}>
                      <StudioButton size="small" variant="primary" onClick={() => handleApplyTemplate(tpl)}>
                        {t('应用模板')}
                      </StudioButton>
                      {tpl.custom && (
                        <StudioButton size="small" variant="text" onClick={() => void handleDeleteTemplate(tpl.id)}>
                          {t('删除')}
                        </StudioButton>
                      )}
                    </div>
                  </div>
                ))}
              </div>
            )}
          </StudioCard>
        </div>
      )}

      {tab === 'pipeline' && (
        <div style={{ display: 'grid', gridTemplateColumns: 'minmax(280px, 360px) minmax(0, 1fr)', gap: 16, alignItems: 'start' }}>
          <StudioCard title={t('工作流输入')}>
            <div className="studio-form-stack">
              <StudioField label={t('产品或主题名称')} required>
                {(props) => (
                  <StudioInput
                    {...props}
                    value={productName}
                    onChange={setProductName}
                    placeholder={t('例如：便携式蓝牙咖啡机')}
                  />
                )}
              </StudioField>
              <StudioField label={t('核心卖点与创作要求')}>
                {(props) => (
                  <StudioTextArea
                    {...props}
                    rows={4}
                    value={sellingPoints}
                    onChange={setSellingPoints}
                    placeholder={t('描述目标受众、卖点与视觉风格')}
                  />
                )}
              </StudioField>
              <StudioField label={t('目标画幅')}>
                {(props) => (
                  <StudioSelect
                    {...props}
                    aria-label={t('目标画幅')}
                    value={aspectRatio}
                    onChange={setAspectRatio}
                    options={[
                      { label: '9:16', value: '9:16' },
                      { label: '16:9', value: '16:9' },
                      { label: '1:1', value: '1:1' },
                    ]}
                  />
                )}
              </StudioField>
              <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                {(Object.keys(STEP_LABELS) as StepKey[]).map((key) => (
                  <StudioButton
                    key={key}
                    size="small"
                    variant={enabledSteps[key] ? 'primary' : 'default'}
                    onClick={() => setEnabledSteps((prev) => ({ ...prev, [key]: !prev[key] }))}
                  >
                    {t(STEP_LABELS[key])}
                  </StudioButton>
                ))}
              </div>
              <StudioButton
                variant="primary"
                loading={runningPipeline}
                disabled={!productName.trim()}
                onClick={() => void handleRunPipeline()}
              >
                {t('提交后台工作流')}
              </StudioButton>
            </div>
          </StudioCard>

          <StudioCard
            title={t('执行记录与进度')}
            extra={
              <StudioButton size="small" onClick={() => void loadRuns()}>
                {t('刷新')}
              </StudioButton>
            }
          >
            {runs.length === 0 ? (
              <StudioEmpty title={t('暂无工作流记录')} description={t('提交后将由 Worker 队列持久化执行')} />
            ) : (
              <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
                {runs.map((run) => {
                  const tone =
                    run.status === 'succeeded'
                      ? 'success'
                      : run.status === 'failed'
                        ? 'error'
                        : run.status === 'running'
                          ? 'warning'
                          : undefined
                  const editorProjectId = typeof run.result?.editor_project_id === 'string' ? run.result.editor_project_id : ''
                  return (
                    <div
                      key={run.id}
                      style={{
                        border: '1px solid var(--studio-hairline)',
                        borderRadius: 8,
                        padding: 12,
                        display: 'flex',
                        flexDirection: 'column',
                        gap: 8,
                      }}
                    >
                      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                        <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                          <strong style={{ fontSize: 13 }}>{run.title}</strong>
                          <StudioTag tone={tone} className="studio-tag-nowrap">{run.status}</StudioTag>
                          <StudioTag className="studio-tag-nowrap">{run.aspect_ratio}</StudioTag>
                        </div>
                        {editorProjectId && (
                          <Link to={`/studio/editor?project=${encodeURIComponent(editorProjectId)}`}>
                            <StudioButton size="small" variant="primary">{t('打开剪辑工程')}</StudioButton>
                          </Link>
                        )}
                      </div>
                      <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                        {run.steps.map((st) => (
                          <StudioTag
                            key={st.key}
                            tone={
                              st.status === 'succeeded'
                                ? 'success'
                                : st.status === 'failed'
                                  ? 'error'
                                  : st.status === 'running'
                                    ? 'warning'
                                    : undefined
                            }
                          >
                            {`${t(st.label)}: ${st.status}`}
                          </StudioTag>
                        ))}
                      </div>
                      {run.error_message && (
                        <div style={{ fontSize: 12, color: 'var(--studio-danger)' }}>{run.error_message}</div>
                      )}
                    </div>
                  )
                })}
              </div>
            )}
          </StudioCard>
        </div>
      )}

      {tab === 'batch' && (
        <StudioCard title={t('批量矩阵生成')}>
          <div className="studio-form-stack">
            <StudioField label={t('批量任务清单（每行一条：主题, 卖点描述）')}>
              {(props) => (
                <StudioTextArea
                  {...props}
                  rows={8}
                  value={batchText}
                  onChange={setBatchText}
                  placeholder={t('例如：\n无线降噪耳机, 40小时续航 通勤安静\n便携咖啡机, 30秒萃取 户外露营')}
                />
              )}
            </StudioField>
            <div style={{ display: 'flex', gap: 8, alignItems: 'center', flexWrap: 'wrap' }}>
              <StudioButton
                variant="primary"
                loading={runningPipeline}
                disabled={!batchText.trim()}
                onClick={() => void handleRunBatch()}
              >
                {t('批量提交至队列')}
              </StudioButton>
            </div>
          </div>
        </StudioCard>
      )}
    </div>
  )
}
