import { useMemo, useState } from 'react'
import { useNavigate, useOutletContext } from 'react-router-dom'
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
import { startCopilotRun } from '../../services/agent'
import { createDubbingProject, listVoices } from '../../services/audio'
import { listPublicSlots, submitTask } from '../../services/catalog'
import { createEditorProject } from '../../services/editor'
import { useShellStore } from '../../stores/shell'

type WorkflowTab = 'templates' | 'pipeline'
type TemplateCategory = 'all' | 'image' | 'poster' | 'script' | 'drama' | 'audio'
type StepKey = 'copy' | 'image' | 'audio' | 'editor'
type StepStatus = 'idle' | 'running' | 'succeeded' | 'failed'

interface CreativeTemplate {
  id: string
  category: Exclude<TemplateCategory, 'all'>
  title: string
  prompt: string
  aspectRatio?: string
  custom?: boolean
}

interface StepState {
  status: StepStatus
  output: string
  error?: string
}

const BUILTIN_TEMPLATES: CreativeTemplate[] = [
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

const STEP_ORDER: Array<{ key: StepKey; label: string }> = [
  { key: 'copy', label: '生成营销文案' },
  { key: 'image', label: '提交主视觉生图' },
  { key: 'audio', label: '创建配音工程' },
  { key: 'editor', label: '创建剪辑工程' },
]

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

  // Custom templates stored in localStorage
  const [customTemplates, setCustomTemplates] = useState<CreativeTemplate[]>(() => {
    try {
      const raw = window.localStorage.getItem(`studio.templates.custom.${workspaceId}`)
      if (raw) return JSON.parse(raw) as CreativeTemplate[]
    } catch {
      // ignore unavailable localStorage
    }
    return []
  })
  const [tplTitle, setTplTitle] = useState('')
  const [tplCat, setTplCat] = useState<Exclude<TemplateCategory, 'all'>>('image')
  const [tplPrompt, setTplPrompt] = useState('')

  // Automated workflow pipeline state
  const [productName, setProductName] = useState('')
  const [sellingPoints, setSellingPoints] = useState('')
  const [aspectRatio, setAspectRatio] = useState('9:16')
  const [enabledSteps, setEnabledSteps] = useState<Record<StepKey, boolean>>({
    copy: true,
    image: true,
    audio: true,
    editor: true,
  })
  const [generatedCopy, setGeneratedCopy] = useState('')
  const [runningPipeline, setRunningPipeline] = useState(false)
  const [steps, setSteps] = useState<Record<StepKey, StepState>>({
    copy: { status: 'idle', output: '' },
    image: { status: 'idle', output: '' },
    audio: { status: 'idle', output: '' },
    editor: { status: 'idle', output: '' },
  })

  const allTemplates = useMemo(() => [...customTemplates, ...BUILTIN_TEMPLATES], [customTemplates])
  const filteredTemplates = useMemo(() => {
    const q = query.trim().toLowerCase()
    return allTemplates.filter((item) => {
      if (category !== 'all' && item.category !== category) return false
      if (q && !item.title.toLowerCase().includes(q) && !item.prompt.toLowerCase().includes(q)) return false
      return true
    })
  }, [allTemplates, category, query])

  const saveCustomTemplates = (next: CreativeTemplate[]) => {
    setCustomTemplates(next)
    try {
      window.localStorage.setItem(`studio.templates.custom.${workspaceId}`, JSON.stringify(next))
    } catch {
      // ignore storage quota errors
    }
  }

  const handleSaveTemplate = () => {
    if (!tplTitle.trim() || !tplPrompt.trim()) return
    const created: CreativeTemplate = {
      id: `tpl_custom_${Date.now()}`,
      category: tplCat,
      title: tplTitle.trim(),
      prompt: tplPrompt.trim(),
      aspectRatio: '16:9',
      custom: true,
    }
    saveCustomTemplates([created, ...customTemplates].slice(0, 30))
    setTplTitle('')
    setTplPrompt('')
    setNotice(`${t('已保存模板')}: ${created.title}`)
  }

  const handleApplyTemplate = (tpl: CreativeTemplate) => {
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

  const updateStep = (key: StepKey, patch: StepState) => {
    setSteps((prev) => ({ ...prev, [key]: patch }))
  }

  const executeSingleStep = async (key: StepKey, copyTextOverride?: string): Promise<string> => {
    const title = productName.trim() || t('自动化创作项目')
    const brief = sellingPoints.trim() || title
    updateStep(key, { status: 'running', output: '' })
    try {
      if (key === 'copy') {
        const res = await startCopilotRun({
          workspace_id: workspaceId,
          studio_domain: 'copywriting',
          prompt: `请为「${title}」创作一段适合配音和短视频分镜的精炼文案。\n核心卖点与要求：${brief}`,
        })
        const text = (res.output_text ?? '').trim()
        if (!text) throw new Error(t('未返回有效文案内容'))
        setGeneratedCopy(text)
        updateStep('copy', { status: 'succeeded', output: text.slice(0, 120) })
        return text
      }

      if (key === 'image') {
        const slots = await listPublicSlots()
        const imageSlot = slots.find(
          (s) =>
            (s.binding.modality === 'image_generation' || s.binding.slot_code.startsWith('image.')) &&
            s.async_supported !== false &&
            Boolean(s.model_code),
        )
        if (!imageSlot) {
          throw new Error(t('未绑定可用的异步生图模型槽位'))
        }
        const task = await submitTask({
          idempotency_key: `wf_img_${Date.now()}`,
          workspace_id: workspaceId,
          slot_code: imageSlot.binding.slot_code,
          params: {
            prompt: `${title}，${brief}`,
            aspect_ratio: aspectRatio,
            resolution: '1K',
          },
        })
        updateStep('image', { status: 'succeeded', output: `${imageSlot.binding.slot_code} · ${task.id}` })
        return task.id
      }

      const sourceCopy = (copyTextOverride ?? generatedCopy).trim() || brief
      const lines = sourceCopy
        .split(/\r?\n/)
        .map((line) => line.trim())
        .filter(Boolean)
        .slice(0, 12)

      if (key === 'audio') {
        const voices = await listVoices(workspaceId).catch(() => [])
        const voiceId = voices[0]?.id ?? 'voice_corp_narrator'
        const dub = await createDubbingProject({
          workspace_id: workspaceId,
          title: `${title} · ${t('配音')}`,
          lines_json: lines.map((text, idx) => ({
            id: `wf_line_${Date.now()}_${idx}`,
            character_name: t('旁白'),
            voice_id: voiceId,
            text,
            emotion: 'neutral',
            speed: 1,
            pause_ms: 200,
          })),
        })
        updateStep('audio', { status: 'succeeded', output: `${dub.title} (${lines.length})` })
        return dub.id
      }

      const editorProj = await createEditorProject({
        workspace_id: workspaceId,
        title: `${title} · ${t('剪辑')}`,
      })
      updateStep('editor', { status: 'succeeded', output: editorProj.title })
      return editorProj.id
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err)
      updateStep(key, { status: 'failed', output: '', error: msg })
      throw err
    }
  }

  const handleRunPipeline = async () => {
    if (!productName.trim()) return
    setRunningPipeline(true)
    setError(undefined)
    setNotice('')
    let latestCopy = generatedCopy
    try {
      for (const { key } of STEP_ORDER) {
        if (!enabledSteps[key]) continue
        const out = await executeSingleStep(key, latestCopy)
        if (key === 'copy') latestCopy = out
      }
      setNotice(t('自动化工作流执行完成'))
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
          <p>{t('复用成熟创作模板，一键串行执行文案、生图、配音与剪辑工程创建。')}</p>
        </div>
        <div style={{ flexShrink: 0 }}>
          <StudioSegmented<WorkflowTab>
            value={tab}
            onChange={setTab}
            options={[
              { label: t('创作模板中心'), value: 'templates' },
              { label: t('自动化创作工作流'), value: 'pipeline' },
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
              <StudioButton variant="primary" disabled={!tplTitle.trim() || !tplPrompt.trim()} onClick={handleSaveTemplate}>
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
                        <StudioButton
                          size="small"
                          variant="text"
                          onClick={() => saveCustomTemplates(customTemplates.filter((c) => c.id !== tpl.id))}
                        >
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
              <StudioButton
                variant="primary"
                loading={runningPipeline}
                disabled={!productName.trim()}
                onClick={() => void handleRunPipeline()}
              >
                {t('一键执行工作流')}
              </StudioButton>
            </div>
          </StudioCard>

          <StudioCard title={t('多步骤执行管线')}>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
              {STEP_ORDER.map(({ key, label }, idx) => {
                const state = steps[key]
                const tone =
                  state.status === 'succeeded'
                    ? 'success'
                    : state.status === 'failed'
                      ? 'error'
                      : state.status === 'running'
                        ? 'warning'
                        : undefined
                const statusLabel =
                  state.status === 'succeeded'
                    ? t('已完成')
                    : state.status === 'failed'
                      ? t('已失败')
                      : state.status === 'running'
                        ? t('进行中')
                        : t('待执行')
                return (
                  <div
                    key={key}
                    style={{
                      border: '1px solid var(--studio-hairline)',
                      borderRadius: 8,
                      padding: 12,
                      display: 'flex',
                      flexDirection: 'column',
                      gap: 6,
                    }}
                  >
                    <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                      <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                        <span className="studio-tabular" style={{ fontSize: 12, color: 'var(--studio-muted)' }}>
                          {idx + 1}
                        </span>
                        <strong style={{ fontSize: 13 }}>{t(label)}</strong>
                        <StudioTag tone={tone} className="studio-tag-nowrap">{statusLabel}</StudioTag>
                      </div>
                      <div style={{ display: 'flex', gap: 6 }}>
                        <StudioButton
                          size="small"
                          variant={enabledSteps[key] ? 'default' : 'text'}
                          onClick={() => setEnabledSteps((prev) => ({ ...prev, [key]: !prev[key] }))}
                        >
                          {enabledSteps[key] ? t('已启用') : t('已跳过')}
                        </StudioButton>
                        <StudioButton
                          size="small"
                          disabled={runningPipeline || !productName.trim()}
                          onClick={() => void executeSingleStep(key).catch(setError)}
                        >
                          {t('单步执行')}
                        </StudioButton>
                      </div>
                    </div>
                    {state.output && (
                      <div style={{ fontSize: 12, color: 'var(--studio-muted)', overflowWrap: 'anywhere' }}>
                        {state.output}
                      </div>
                    )}
                    {state.error && (
                      <div style={{ fontSize: 12, color: 'var(--studio-danger)' }}>{state.error}</div>
                    )}
                  </div>
                )
              })}
            </div>
          </StudioCard>
        </div>
      )}
    </div>
  )
}
