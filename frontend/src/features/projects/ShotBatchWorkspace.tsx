import {useEffect, useMemo, useRef, useState} from 'react'
import {Link, useSearchParams} from 'react-router-dom'
import {ApiError, baseURL, errorMessage, request, type TaskInput} from '../../api'
import {RuntimeModelPicker} from '../../components/RuntimeModelPicker'
import {creationReady} from '../../creationGateway'
import type {DramaProject} from '../../drama'
import {useI18n} from '../../i18n'
import {runtimeFields, type RuntimeChoice, type RuntimePreview} from '../../runtimeSelection'
import {StudioButton} from '../../ui/StudioButton'
import {StudioDialog} from '../../ui/StudioDialog'
import {StudioSelect} from '../../ui/StudioSelect'
import {StudioStatusTag, type StudioTaskStatus} from '../../ui/StudioTag'
import './shot-batch.css'

interface ShotAsset {id: string; kind: string; role: string; shot_id: string; file_url: string}
interface ShotJob {id: string; kind: string; status: string; shot_id?: string; asset_id?: string; error?: string}
interface ShotSelection {shot_id: string; asset_id: string}
interface Quote {currency: string; maximum_minor: number; minor_units: number}
interface BatchItem {shot_id: string; references?: string[]; image_references?: string[]; warnings?: string[]; reference_asset_id?: string; error?: string; job_id?: string; quote?: Quote}
interface BatchResult {plan_digest: string; model: string; items: BatchItem[]}
interface Attempt {key: string; body: string}
const active = (job?: ShotJob) => job?.status === 'queued' || job?.status === 'running'
const statuses: StudioTaskStatus[] = ['queued', 'running', 'succeeded', 'failed', 'cancelled']

export function ShotBatchWorkspace({project, space, assets, jobs, selections, currentShot, disabled, onOpenShot, onQueued, onPendingChange}: {
  project: DramaProject; space: string; assets: ShotAsset[]; jobs: ShotJob[]; selections: ShotSelection[]; currentShot: string; disabled: boolean
  onOpenShot: (id: string, kind: 'image' | 'video', assetId?: string) => void; onQueued: () => void; onPendingChange: (value: boolean) => void
}) {
  const {t, locale} = useI18n()
  const [params] = useSearchParams()
  const kind = params.get('mode') === 'video' ? 'video' : 'image'
  const [mode, setMode] = useState<'text' | 'adopted_image'>('text')
  const [withReferences, setWithReferences] = useState(false)
  const [ratio, setRatio] = useState<TaskInput['ratio']>('16:9')
  const [style, setStyle] = useState<TaskInput['style']>('natural')
  const [checked, setChecked] = useState<string[]>([])
  const [imageChoice, setImageChoice] = useState<RuntimeChoice | null>(null)
  const [referenceChoice, setReferenceChoice] = useState<RuntimeChoice | null>(null)
  const [videoChoice, setVideoChoice] = useState<RuntimeChoice | null>(null)
  const imageReferences = kind === 'image' && withReferences
  const [choice, setChoice] = kind === 'video' ? [videoChoice, setVideoChoice] : imageReferences ? [referenceChoice, setReferenceChoice] : [imageChoice, setImageChoice]
  const [review, setReview] = useState<string[] | null>(null)
  const [plan, setPlan] = useState<{result: BatchResult; body: Record<string, unknown>} | null>(null)
  const [results, setResults] = useState<Partial<Record<'image' | 'video', BatchItem[]>>>({})
  const items = results[kind] ?? []
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [uncertain, setUncertain] = useState<Attempt | null>(null)
  const pending = useRef(false)
  const storageKey = `shot-batch:${space}:${project.id}`
  const endpoint = `/projects/${encodeURIComponent(project.id)}/gateway-shot-batches?${new URLSearchParams({space_id: space})}`
  const preview: RuntimePreview = {operation: 'creative', project_id: project.id, input: {kind, shot_id: 'shot', ...(imageReferences ? {reference_asset_id:'bound'} : {})}}
  const shots = project.storyboard?.shots
  useEffect(() => {
    try {const entry = sessionStorage.getItem(storageKey); if (entry) setUncertain(JSON.parse(entry) as Attempt)} catch { /* Storage can be unavailable. */ }
  }, [storageKey])
  useEffect(() => {onPendingChange(busy || !!uncertain); return () => onPendingChange(false)}, [busy, uncertain, onPendingChange])

  const assetById = useMemo(() => new Map(assets.map(asset => [asset.id, asset])), [assets])
  const adopted = new Map<string, ShotAsset>()
  for (const selection of selections) {
    const asset = assetById.get(selection.asset_id)
    if (asset?.kind === kind) adopted.set(selection.shot_id, asset)
  }
  const latest = new Map<string, ShotJob>()
  for (const job of jobs) {
    if (job.kind === kind && job.shot_id && !latest.has(job.shot_id)) latest.set(job.shot_id, job)
  }
  const failedToQueue = new Map(items.filter(item => item.error && !item.job_id).map(item => [item.shot_id, item.error!]))
  const localJobIds = new Set(jobs.map(job => job.id))
  const pendingIds = new Set(items.filter(item => item.job_id && !localJobIds.has(item.job_id)).map(item => item.shot_id))
  const candidates = new Map<string, ShotAsset>()
  for (const asset of assets) {
    if (asset.kind === kind && asset.role !== 'mask') candidates.set(asset.shot_id, asset)
  }

  if (!shots?.length) return <p className="editing-note">{t('保存分镜后即可批量生成镜头。')}</p>
  const current = shots.find(shot => shot.id === currentShot) ?? shots[0]
  const groups = new Map<number, typeof shots>()
  for (const shot of shots) {
    const group = groups.get(shot.scene_index) ?? []
    group.push(shot)
    groups.set(shot.scene_index, group)
  }
  const numbers = new Map(shots.map((shot, index) => [shot.id, index+1]))
  const rows = shots.filter(shot => !active(latest.get(shot.id)) && !pendingIds.has(shot.id))
  const failed = rows.filter(shot => latest.get(shot.id)?.status === 'failed' || failedToQueue.has(shot.id))
  const selection = rows.filter(shot => checked.includes(shot.id)).map(shot => shot.id)
  const blocked = disabled || project.storyboard_stale || busy || !!uncertain

  function toggle(id: string) {
    setChecked(previous => previous.includes(id) ? previous.filter(value => value !== id) : [...previous, id])
  }
  function open(ids: string[]) {
    setError(''); setPlan(null); setReview(ids)
  }
  function kindLink(next: 'image' | 'video') {
    const nextParams = new URLSearchParams(params)
    if (next === 'video') nextParams.set('mode', 'video')
    else nextParams.delete('mode')
    return `?${nextParams}`
  }
  async function prepare() {
    if (!review || !choice || pending.current || !creationReady(choice, preview)) return
    const body = {kind, expected_version: project.version, shot_ids: review, ...runtimeFields(choice), ...(kind === 'video' ? {mode} : {ratio, style, ...(imageReferences ? {mode:'references'} : {})})}
    pending.current = true
    setBusy(true); setError('')
    try {
      const result = await request<BatchResult>(endpoint, {method:'POST', headers:{'Content-Type':'application/json', 'Idempotency-Key':crypto.randomUUID()}, body:JSON.stringify(body)})
      setPlan({result, body})
    } catch (failure) {setError(errorMessage(failure, t('无法读取批量生成预览')))}
    finally {pending.current = false; setBusy(false)}
  }
  async function submit(recovery?: Attempt) {
    if (pending.current || (!recovery && !plan)) return
    const attempt = recovery ?? {key:crypto.randomUUID(), body:JSON.stringify({...plan!.body, plan_digest:plan!.result.plan_digest})}
    pending.current = true
    setBusy(true); setError('')
    try {sessionStorage.setItem(storageKey,JSON.stringify(attempt))} catch { /* In-memory recovery remains available. */ }
    try {
      const result = await request<BatchResult>(endpoint, {method:'POST', headers:{'Content-Type':'application/json', 'Idempotency-Key':attempt.key}, body:attempt.body, timeoutMs:60_000})
      const submittedKind = (JSON.parse(attempt.body) as {kind: 'image' | 'video'}).kind
      setResults(previous => ({...previous, [submittedKind]: result.items}));setReview(null);setPlan(null);setChecked([]);setUncertain(null);onQueued()
      try {sessionStorage.removeItem(storageKey)} catch { /* The submission has been confirmed. */ }
    } catch (failure) {
      setError(errorMessage(failure, t('无法确认批量提交结果')))
      if (!(failure instanceof ApiError) || failure.status >= 500 || failure.status === 429 || recovery) setUncertain(attempt)
      else {
        setPlan(null)
        try {sessionStorage.removeItem(storageKey)} catch { /* The validation failure is already visible. */ }
      }
    } finally {pending.current = false; setBusy(false)}
  }

  const planItems = plan?.result.items ?? []
  const eligible = planItems.filter(item => !item.error)
  const quotes = new Map<string, bigint>()
  for (const {quote} of eligible) {
    if (quote) {
      const key = `${quote.currency}:${quote.minor_units}`
      quotes.set(key, (quotes.get(key) ?? 0n) + BigInt(quote.maximum_minor))
    }
  }
  return <section className="panel shot-batch" aria-label={t('镜头任务')}>
    <div className="section-heading"><h2>{t(kind === 'video' ? '一键生成视频' : '镜头制作清单')}</h2>
      <nav className="shot-batch-actions" aria-label={t('镜头生成方式')}>
        <Link className="button-link" aria-current={kind === 'image' ? 'page' : undefined} to={kindLink('image')}>{t('镜头图像')}</Link>
        <Link className="button-link" aria-current={kind === 'video' ? 'page' : undefined} to={kindLink('video')}>{t('镜头视频')}</Link>
      </nav>
    </div>
    {kind === 'video' && <p>{t('可直接文生视频，或用已采用的镜头图生成视频。可用方式取决于模型。')}</p>}
    {project.storyboard_stale && <p role="alert">{t('当前分镜已过期，请核对剧本并更新分镜后再批量生成')}</p>}
    {error && !review && <p role="alert" className="error">{error}</p>}
    {uncertain && <div className="editing-note"><StudioButton disabled={busy} onClick={() => void submit(uncertain)}>{t('核对批量提交结果')}</StudioButton><StudioButton disabled={busy} onClick={() => {
      try {sessionStorage.removeItem(storageKey)} catch { /* Clear in-memory recovery as well. */ }
      setUncertain(null);setReview(null);setPlan(null);onQueued()
    }}>{t('停止核对并刷新任务')}</StudioButton></div>}
    <div className="shot-batch-actions">
      <StudioButton disabled={blocked} onClick={() => setChecked(rows.filter(shot => shot.scene_index === current.scene_index).map(shot => shot.id))}>{t('选择当前场')}</StudioButton>
      <StudioButton disabled={blocked} onClick={() => setChecked(rows.filter(shot => !adopted.has(shot.id) && !candidates.has(shot.id)).map(shot => shot.id))}>{t(kind === 'video' ? '选择所有缺视频镜头' : '选择所有缺图镜头')}</StudioButton>
      <StudioButton disabled={blocked || !checked.length} onClick={() => setChecked([])}>{t('清除选择')}</StudioButton>
      <StudioButton variant="primary" disabled={blocked || !selection.length} onClick={() => open(selection)}>{t(kind === 'video' ? '一键生成视频' : '批量生成镜头图')}</StudioButton>
      <StudioButton disabled={blocked || !failed.length} onClick={() => open(failed.map(shot => shot.id))}>{t('仅重试失败镜头')}</StudioButton>
    </div>
    <p role="status">{t('已选 {p0} 镜，共 {p1} 镜', {p0:selection.length,p1:shots.length})}{items.length > 0 && <> · {t('本次已入队 {p0} 镜', {p0:items.filter(item => item.job_id).length})}</>}</p>
    <div className="shot-batch-table" tabIndex={0} role="region" aria-label={t('按场次排列的镜头表')}>
      <table>
        <thead><tr><th scope="col">{t('选择')}</th><th scope="col">{t('镜头')}</th><th scope="col">{t('状态')}</th><th scope="col">{t('操作')}</th></tr></thead>
        {[...groups].map(([index, group]) => <tbody key={index}>
          <tr className="shot-batch-group"><th scope="rowgroup" colSpan={4}>{index === 0 ? t('独立镜头') : t('第 {p0} 场', {p0:index})}{!project.storyboard_stale && index > 0 && project.script?.scenes[index-1]?.heading && ` · ${project.script.scenes[index-1].heading}`}</th></tr>
          {group.map(shot => {
            const job = latest.get(shot.id)
            const failure = failedToQueue.get(shot.id)
            const retained = adopted.get(shot.id)
            const candidate = (job?.asset_id ? assetById.get(job.asset_id) : undefined) ?? candidates.get(shot.id)
            const latestAsset = candidate ?? retained
            const status = failure ? 'failed' : pendingIds.has(shot.id) ? 'queued' : job?.status === 'canceled' ? 'cancelled' : job?.status
            const number = numbers.get(shot.id) ?? shot.id
            const label = t('第 {p0} 镜', {p0:number})
            return <tr key={shot.id}>
              <td><input aria-label={t('选择第 {p0} 镜', {p0:number})} type="checkbox" disabled={blocked || active(job) || pendingIds.has(shot.id)} checked={selection.includes(shot.id)} onChange={() => toggle(shot.id)} /></td>
              <th scope="row"><strong>{label}</strong><p>{shot.description}</p></th>
              <td>{status && statuses.includes(status as StudioTaskStatus) ? <StudioStatusTag status={status as StudioTaskStatus} /> : !latestAsset && <span>{t('待生成')}</span>}
                <div className="shot-batch-results">
                  {retained && <figure>{retained.kind === 'image' && <img src={baseURL + retained.file_url} width={72} height={48} loading="lazy" alt="" />}<figcaption>{t('已采用')}</figcaption></figure>}
                  {candidate && candidate.id !== retained?.id && <figure>{candidate.kind === 'image' && <img src={baseURL + candidate.file_url} width={72} height={48} loading="lazy" alt="" />}<figcaption>{t('已有候选')}</figcaption></figure>}
                </div>
                {(failure || job?.error) && <small>{failure ?? job?.error}</small>}
              </td>
              <td><div className="shot-batch-actions">
                <StudioButton size="small" onClick={() => onOpenShot(shot.id, kind, latestAsset?.id)}>{t('查看或更换候选')}</StudioButton>
                <StudioButton size="small" disabled={blocked || active(job) || pendingIds.has(shot.id)} onClick={() => open([shot.id])}>{t(latestAsset || job ? '重新生成此镜' : '生成此镜')}</StudioButton>
              </div></td>
            </tr>
          })}
        </tbody>)}
      </table>
    </div>
    {review && <StudioDialog title={t(kind === 'video' ? '确认批量生成视频' : '确认批量生成镜头图')} busy={busy} onClose={() => {setReview(null);setPlan(null)}} initialFocus="cancel">
      <div className="studio-dialog-body">
      <p>{t('本次选择 {p0} 个镜头', {p0:review.length})}</p>
      {!plan && <>
        {kind === 'image' && <label><input type="checkbox" checked={withReferences} disabled={busy} onChange={event => setWithReferences(event.target.checked)} /> {t('使用已绑定的参考图')}</label>}
        <RuntimeModelPicker key={imageReferences ? 'image-edit' : kind} space={space} capability={kind} preview={preview} value={choice} onChange={setChoice} disabled={busy} gatewayOnly compact />
        {kind === 'video' ? <label>{t('视频输入方式')}<StudioSelect aria-label={t('视频输入方式')} value={mode} disabled={busy} onChange={value => setMode(value as typeof mode)} options={[{value:'text',label:t('直接文生视频')},{value:'adopted_image',label:t('使用已采用的镜头图')}]} /></label> :
          <div className="shot-batch-actions"><label>{t('画面比例')}<StudioSelect aria-label={t('画面比例')} value={ratio} disabled={busy} onChange={value => setRatio(value as typeof ratio)} options={['16:9','9:16','1:1','4:5'].map(value => ({value,label:value}))} /></label>
            <label>{t('视觉风格')}<StudioSelect aria-label={t('视觉风格')} value={style} disabled={busy} onChange={value => setStyle(value as typeof style)} options={[{value:'natural',label:t('自然')},{value:'studio',label:t('棚拍')},{value:'illustration',label:t('插画')}]} /></label></div>}
      </>}
      {plan && <>
        <p><strong>{plan.result.model}</strong> · {t('可提交 {p0} 镜，需检查 {p1} 镜', {p0:eligible.length,p1:planItems.length-eligible.length})}</p>
        {quotes.size > 0 && <p>{t('有报价镜头的费用上限')} · {[...quotes].map(([key, value]) => {
          const [currency, units] = key.split(':')
          const decimals = Number(units)
          const factor = 10n ** BigInt(decimals)
          const fraction = new Intl.NumberFormat(locale, {useGrouping:false, minimumIntegerDigits:Math.max(decimals, 1)}).format(value % factor)
          return new Intl.NumberFormat(locale, {style:'currency',currency,minimumFractionDigits:decimals,maximumFractionDigits:decimals})
            .formatToParts(value / factor).map(part => part.type === 'fraction' ? fraction : part.value).join('')
        }).join(' · ')}</p>}
        {eligible.some(item => !item.quote) && <p>{t('部分镜头暂无费用预估，模型执行可能计费。')}</p>}
        <ul className="shot-batch-preview">{planItems.map(item => <li key={item.shot_id}>
          <strong>{t('第 {p0} 镜', {p0:numbers.get(item.shot_id) ?? item.shot_id})}</strong> · {item.error ?? (item.reference_asset_id ? t('使用已采用的镜头图') : t('使用分镜和项目文字'))}
          {!!item.references?.length && <div>{t('参考资产文字')} · {item.references.join('、')}</div>}
          {!!item.image_references?.length && <div>{t('传入模型的参考图')} · {item.image_references.join('、')}</div>}
          {item.warnings?.map((warning,index) => <div key={index}>{warning}</div>)}
        </li>)}</ul>
      </>}
      {error && <p role="alert" className="error">{error}</p>}
      </div>
      <div className="studio-dialog-actions">
        <button type="button" data-dialog-cancel disabled={busy} onClick={() => {setReview(null);setPlan(null)}}>{t('取消')}</button>
        {plan ? <><StudioButton disabled={busy} onClick={() => setPlan(null)}>{t('返回设置')}</StudioButton><StudioButton variant="primary" disabled={busy || !!uncertain || !eligible.length} onClick={() => void submit()}>{t('确认生成 {p0} 镜', {p0:eligible.length})}</StudioButton></>
          : <StudioButton variant="primary" disabled={busy || !choice || !creationReady(choice, preview)} onClick={() => void prepare()}>{t('检查镜头与费用')}</StudioButton>}
      </div>
    </StudioDialog>}
  </section>
}
