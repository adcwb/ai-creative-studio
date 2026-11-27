import {usePolling} from '../../hooks/usePolling'
import {StudioEmpty} from '../../ui/StudioEmpty'
import {StudioButton} from '../../ui/StudioButton'
import {StudioError} from '../../ui/StudioError'
import {StudioInput, StudioTextArea} from '../../ui/StudioInput'
import {StudioSelect} from '../../ui/StudioSelect'
import {StudioStatusTag} from '../../ui/StudioTag'
import {DirectorDirection,DirectorSupport,ShotNeighbours,DirectorSource} from './DirectorWorkspace'
import type {DirectorMode} from '../../director'
import {LibraryInputPicker} from '../library/LibraryInputPicker'
import {libraryInputPayload,type LibraryInputSelection} from '../library/inputSelection'
import {MediaLineage} from '../library/MediaLineage'
import {creationPath, creationReady, gatewayCreationRequired} from '../../creationGateway'
import { useCallback, useEffect, useRef, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import {ShotBatchWorkspace} from './ShotBatchWorkspace'
import { ApiError, baseURL, errorMessage, request, kindLabels, type TaskInput } from '../../api'
import type { DramaProject } from '../../drama'
import { useI18n } from '../../i18n'
import { MaskEditor } from '../../components/MaskEditor'
import { RuntimeModelPicker } from '../../components/RuntimeModelPicker'
import {ResumableMediaUpload} from '../uploads/ResumableMediaUpload'
import {uploadMediaBlob} from '../uploads/uploadBlob'
import {ProjectPromptPicker} from '../prompts/ProjectPromptPicker'
import { runtimeFields, runtimeReady, type RuntimeChoice } from '../../runtimeSelection'

interface Asset {id: string; kind: 'image' | 'video' | 'audio'; name: string; role: string; shot_id: string; file_url: string; duration: number}
interface Selection {id: string; shot_id: string; asset_id: string; note: string; created_at: string}
interface Review {assignee_id?: string; priority?: string; created_by?: string; updated_by?: string;id: string; asset_id: string; shot_id: string; time: number; text: string; resolved: boolean}
interface Media {uploaded_asset_id?: string; version: number; assets: Asset[]; selections?: Selection[]; reviews?: Review[]}
interface Job {director_source_version?:number;director_source_sha256?:string;library_inputs?:{choice:LibraryInputSelection;name:string;kind:string;version_number:number;omitted_fields:string[]}[];library_input_context?:string;prompt_source?: TaskInput['prompt_source']; image_parameters?: Pick<TaskInput,'kind'|'ratio'|'style'>;reference_asset_ids?: string[]; first_frame_asset_id?: string; last_frame_asset_id?: string; motion_reference_asset_id?: string;id: string; kind: string; status: string; asset_id?: string; reference_asset_id?: string; shot_id?: string; prompt: string; error?: string; analysis?: {summary: string; questions: string[]; suggestions: string[]; provider: string; source_version: number}}
interface Capability {provider: string; model?: string; mode: string; ready: boolean; message?: string}
interface Attempt {path: string; body: BodyInit; mime: string; key: string; purpose: string}

export function ProductionBoard({project, space, onDirtyChange, disabled = false, showBatch = false}: {project: DramaProject; space: string; onDirtyChange: (dirty: boolean) => void; disabled?: boolean; showBatch?: boolean}) {
  const {t, formatDate} = useI18n()
  const imageOnly = project.kind === 'image'
  const [media, setMedia] = useState<Media | null>(null)
  const [jobs, setJobs] = useState<Job[]>([])
  const [caps, setCaps] = useState<Record<string, Capability>>({})
  const [useDirector,setUseDirector]=useState(false)
  const [params] = useSearchParams()
  const [shot, setShot] = useState(() => {
    const id = params.get('shot') ?? ''
    return project.storyboard?.shots.some(value => value.id === id) ? id : ''
  })
  const [batchPending, setBatchPending] = useState(false)
  const singleEditor = useRef<HTMLDivElement>(null)
  const [kind, setKind] = useState('image')
  const [prompt, setPrompt] = useState('')
  const [promptSource, setPromptSource] = useState<TaskInput['prompt_source']>(undefined)
  const [imageParameters, setImageParameters] = useState<Pick<TaskInput,'kind'|'ratio'|'style'>>({kind:'general',ratio:'16:9',style:'natural'})
  const [reference, setReference] = useState('')
  const [mask, setMask] = useState('')
  const [comparison, setComparison] = useState('')
  const [audio, setAudio] = useState('')
  const [character, setCharacter] = useState('')
  const [references, setReferences] = useState<string[]>([])
  const [firstFrame, setFirstFrame] = useState('')
  const [lastFrame, setLastFrame] = useState('')
  const [motion, setMotion] = useState('')
  const [controls, setControls] = useState<{max_references: number; frames: boolean; motion_reference: boolean; library_inputs?:Record<string,string[]>;library_reference_limit?:number; director_controls?:Record<string,DirectorMode>;key: string} | null>(null)
  const [controlsRevision,setControlsRevision]=useState(0)
  const [members, setMembers] = useState<{id: string; name: string}[]>([])
  const [assignee, setAssignee] = useState('')
  const [priority, setPriority] = useState('normal')
  const [reviewFilter, setReviewFilter] = useState('all')
  const [maskOpen, setMaskOpen] = useState(false)
  const [focus, setFocus] = useState('')
  const [compare, setCompare] = useState('')
  const [note, setNote] = useState('')
  const [reviewTime, setReviewTime] = useState(0)
  const [choice, setChoice] = useState<RuntimeChoice | null>(null)
  const [libraryInputs,setLibraryInputs]=useState<LibraryInputSelection[]>([])
  const [libraryInputsValid,setLibraryInputsValid]=useState(true)
  const nativeVoice=libraryInputs.find(v=>v.mode==='native_preset')?.nativePreset
  const effectiveChoice=choice&&nativeVoice?{...choice,voice:nativeVoice.voice}:choice
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [busy, setBusy] = useState(false)
  const [uploadBusy,setUploadBusy]=useState(false)
  const [uncertain, setUncertain] = useState(false)
  const pending = useRef<Attempt | null>(null)
  const flight = useRef(false)
  const alive = useRef(true)
  const readEpoch = useRef(0)
  const invalidateReads = useCallback(() => {readEpoch.current++}, [])
  const path = `/projects/${encodeURIComponent(project.id)}`
  const query = new URLSearchParams({space_id: space}).toString()
  const storageKey = `production.pending:${space}:${project.id}`
  const locked = disabled || busy || uncertain || uploadBusy
  const assets = media?.assets ?? []
  const selectedShot = project.storyboard?.shots.find(s => s.id === shot)
  const focused = assets.find(a => a.id === focus)
  const compared = assets.find(a => a.id === compare)
  const referenceAsset = assets.find(a => a.id === reference)
  const selections = (media?.selections ?? []).filter(s => s.shot_id === shot)
  const adopted = selections.at(-1)?.asset_id
  const advanced = references.length>0 || !!firstFrame || !!lastFrame || !!motion
  const creativeInput = {...(useDirector?{use_director_context:true}:{}),...(libraryInputs.length?{library_inputs:libraryInputPayload(libraryInputs)}:{}),...(kind === 'image' ? {image_parameters: imageParameters, ...(promptSource ? {prompt_source: promptSource} : {})} : {}), kind, expected_version: project.version, prompt: prompt.trim(), shot_id: shot, character, ...(references.length ? {reference_asset_ids: references} : {}), ...(firstFrame ? {first_frame_asset_id: firstFrame} : {}), ...(lastFrame ? {last_frame_asset_id: lastFrame} : {}), ...(motion ? {motion_reference_asset_id: motion} : {}), ...(kind === 'consistency' ? {comparison_asset_id: comparison} : {}), ...(kind === 'lip_sync' ? {audio_asset_id: audio} : {}), ...(reference ? {reference_asset_id: reference} : {}), ...(kind === 'image' && mask ? {mask_asset_id: mask} : {})}
  const preview = {operation: 'creative' as const, project_id: project.id, input: creativeInput}
  const requiresGateway = gatewayCreationRequired && ['image', 'video', 'speech', 'vision', 'consistency'].includes(kind)
  const cap: Capability | undefined = choice ? {provider: choice.model.provider, model: choice.model.model, mode: 'real', ready: requiresGateway ? creationReady(effectiveChoice, preview) : runtimeReady(effectiveChoice, preview)} : requiresGateway ? undefined : caps[kind]
  const provider = cap?.provider ?? '', model = cap?.model ?? ''
  const controlsKey = `${provider}:${model}:${kind}:${choice?.model.id ?? ""}:${choice?.model.version ?? 0}`
  const controlsCurrent = controls?.key === controlsKey ? controls : null
  const controlsValid = !advanced || (!!controlsCurrent && references.length<=controlsCurrent.max_references && (!firstFrame || controlsCurrent.frames) && (!lastFrame || (!!firstFrame && controlsCurrent.frames)) && (!motion || controlsCurrent.motion_reference) && !reference && !mask)
  const directorValid=!useDirector || (!!selectedShot&&!project.storyboard_stale&&controlsCurrent?.director_controls?.purpose==='prompt_only'&&['image','video'].includes(kind))
  const canGenerate = directorValid && libraryInputsValid && controlsValid && !!cap?.ready && (requiresGateway ? creationReady(effectiveChoice, preview) : runtimeReady(effectiveChoice, preview)) && prompt.trim().length >= 3 && (!mask || !!reference) && (!['vision', 'consistency', 'lip_sync'].includes(kind) || !!reference) && (kind !== 'consistency' || (!!comparison && comparison !== reference)) && (kind !== 'lip_sync' || !!audio)
  useEffect(() => {
    const controller = new AbortController()
    const params = new URLSearchParams({space_id: space, provider, model, kind, ...(choice ? {model_config_id:choice.model.id, model_config_version:String(choice.model.version)} : {})})
    void request<{max_references: number; frames: boolean; motion_reference: boolean}>(`${path}/creative-controls?${params}`, {signal: controller.signal}).then(value => {if (!controller.signal.aborted) setControls({...value, key: controlsKey})}).catch(() => {if (!controller.signal.aborted) setControls(null)})
    return () => controller.abort()
  }, [path, space, provider, model, kind, controlsKey, choice,controlsRevision])
  useEffect(() => {const controller=new AbortController(); void request<{id:string;name:string}[]>(`${path}/media/review-members?${query}`, {signal:controller.signal}).then(setMembers).catch(() => {}); return () => controller.abort()}, [path,query])
  const load = useCallback(async (signal?: AbortSignal) => {
    const epoch = ++readEpoch.current
    const [next, nextJobs] = await Promise.all([request<Media>(`${path}/media?${query}`, {signal}), request<Job[]>(`${path}/creative-jobs?${query}`, {signal})])
    if (alive.current && !signal?.aborted && epoch === readEpoch.current && (!signal || !flight.current)) {setMedia(next); setJobs(nextJobs)}
  }, [path, query])
  useEffect(() => {
    alive.current = true
    const controller = new AbortController()
    void request<Record<string, Capability>>('/creative-media-capabilities', {signal: controller.signal}).then(setCaps).catch(() => {})
    try {const saved = sessionStorage.getItem(storageKey); if (saved) {pending.current = JSON.parse(saved) as Attempt; setUncertain(true)}} catch { /* Recovery remains available during this mount. */ }
    return () => {alive.current = false; invalidateReads(); controller.abort()}
  }, [load, storageKey, t, invalidateReads])
  usePolling(async signal => {
    if (flight.current) return
    try {await load(signal)} catch (failure) {
      if (!signal.aborted) setError(errorMessage(failure, t('素材读取失败')))
      throw failure
    }
  }, 2500, `${path}?${query}`)
  useEffect(() => {onDirtyChange(batchPending || uploadBusy || busy || uncertain || !!prompt.trim() || !!note.trim() || maskOpen || advanced || useDirector); return () => onDirtyChange(false)}, [batchPending, uploadBusy, busy, uncertain, prompt, note, maskOpen, advanced, useDirector, onDirtyChange])
  async function execute(attempt: Attempt) {
    if (flight.current) return
    // Old persisted synthetic attempts must not create new mock work after an upgrade.
    if (gatewayCreationRequired && attempt.purpose === 'generate' && typeof attempt.body === 'string') {
      try {if (['image', 'video', 'speech', 'vision', 'consistency'].includes(JSON.parse(attempt.body).kind)) attempt = {...attempt, path: creationPath(attempt.path)}} catch { /* The server rejects invalid payloads. */ }
    }
    pending.current = attempt
    if (typeof attempt.body === 'string') try {sessionStorage.setItem(storageKey, JSON.stringify(attempt))} catch { /* In-memory idempotency still applies. */ }
    flight.current = true; setBusy(true); setError(''); setNotice('')
    try {
      let result:Media|Job
      if(attempt.body instanceof Blob && attempt.path.startsWith(`${path}/media/uploads?`)) {
        const fields=new URLSearchParams(attempt.path.split('?')[1])
        const uploaded=await uploadMediaBlob(space,project.id,attempt.body,fields.get('filename')??'',fields.get('role')??'',attempt.key,fields.get('character')??'',fields.get('shot_id')??'')
        result={...await request<Media>(`${path}/media?${query}`),uploaded_asset_id:uploaded.uploaded_asset_id}
      } else result = await request<Media | Job>(attempt.path, {method: 'POST', headers: {'Content-Type': attempt.mime, 'Idempotency-Key': attempt.key}, body: attempt.body})
      if (!alive.current) return
      pending.current = null; setUncertain(false)
      try {sessionStorage.removeItem(storageKey)} catch { /* No stored recovery. */ }
      if ('assets' in result) {
        setMedia(result)
        if (attempt.purpose === 'mask') setMask(result.uploaded_asset_id ?? '')
        if (attempt.purpose === 'upload') {const asset = result.assets.find(a => a.id === result.uploaded_asset_id); if (asset) {setFocus(asset.id); if (asset.kind === 'image') setReference(asset.id)}}
      }
      if (attempt.purpose === 'generate') setPrompt('')
      if (attempt.purpose === 'review' || attempt.purpose === 'select') setNote('')
      setNotice(t(attempt.purpose === 'select' ? '已采用此版本，剪辑保持不变。' : '操作已保存。'))
      await load()
    } catch (e) {
      if (!alive.current) return
      const unknown = pending.current !== null && (!(e instanceof ApiError) || e.status >= 500)
      setUncertain(unknown); setError(errorMessage(e, t('操作失败')))
      if (!unknown) {pending.current = null; try {sessionStorage.removeItem(storageKey)} catch { /* Optional storage. */ }}
    } finally {flight.current = false; if (alive.current) setBusy(false)}
  }
  function mutate(suffix: string, data: unknown, purpose: string) {
    if (locked || purpose === 'generate' && !canGenerate) return
    void execute({path: purpose === 'generate' && requiresGateway ? creationPath(`${path}${suffix}?${query}`) : `${path}${suffix}?${query}`, body: JSON.stringify(data), mime: 'application/json', key: crypto.randomUUID(), purpose})
  }
  function upload(file: Blob, name: string, purpose = 'upload') {
    if (locked) return
    const mime = file.type === 'audio/x-wav' ? 'audio/wav' : file.type
    if (!['image/png', 'image/jpeg', 'video/mp4', 'audio/wav', 'audio/mpeg'].includes(mime)) {setError(t('请选择有效的PNG、JPEG、MP4、WAV或MP3文件')); return}
    const params = new URLSearchParams({space_id: space, filename: name, role: purpose === 'mask' ? 'mask' : 'shot', shot_id: shot})
    void execute({path: `${path}/media/uploads?${params}`, body: file, mime, key: crypto.randomUUID(), purpose})
  }
  function decision(action: string, extra: Record<string, unknown> = {}) {
    mutate('/media/decisions', {expected_version: media?.version, action, asset_id: focus, shot_id: shot, text: note.trim(), time: focused?.kind === 'image' ? 0 : reviewTime, review_id: '', resolved: false, ...(action === 'review' ? {assignee_id: assignee, priority} : {}), ...extra}, action)
  }
  function renderAsset(asset: Asset) {
    const url = `${baseURL}${asset.file_url}`
    return asset.kind === 'image' ? <img src={url} alt={asset.name} /> : asset.kind === 'video' ? <video controls preload="metadata" src={url} /> : <audio controls src={url} />
  }
  function openShot(id: string, content: 'image' | 'video', assetId?: string) {
    setShot(id); setFocus(assetId ?? ''); setCompare(''); setUseDirector(false)
    setKind(content); setChoice(null)
    setReference(''); setMask(''); setReferences([]); setFirstFrame(''); setLastFrame(''); setMotion('')
    setLibraryInputs([]); setPromptSource(undefined); setPrompt('')
    singleEditor.current?.focus({preventScroll: true})
    singleEditor.current?.scrollIntoView({block:'start'})
  }
  const visible = assets.filter(a => a.role !== 'mask' && (!shot || a.shot_id === shot))
  return <section className="production-board">
    <div className="production-toolbar"><div><h2>{t(imageOnly ? '图像编辑工作区' : '镜头制作')}</h2><p>{t('选择画面，继续修改、比较或采用。原始素材始终保留。')}</p></div>{!imageOnly && <Link className="button-link" to={`/projects/${project.id}/media`}>{t('进入剪辑与声音')}</Link>}</div>
    {error && <StudioError message={error} action={<StudioButton disabled={busy} onClick={() => void (uncertain && pending.current ? execute(pending.current) : load().catch(e => setError(errorMessage(e, t('素材读取失败')))))}>{t(uncertain ? '重试同一请求' : '刷新素材')}</StudioButton>} />}
    {uncertain && !error && <div role="alert" className="editing-note">{t('上次请求结果尚未确认。')}<StudioButton size="small" disabled={busy} onClick={() => pending.current && void execute(pending.current)}>{t('重试同一请求')}</StudioButton></div>}
    {notice && <p className="notice" role="status">{notice}</p>}
    {showBatch && gatewayCreationRequired && !imageOnly && <ShotBatchWorkspace project={project} space={space} assets={assets} jobs={jobs} selections={media?.selections ?? []} currentShot={shot} disabled={locked || !media} onOpenShot={openShot} onQueued={() => void load().catch(failure => setError(errorMessage(failure, t('素材读取失败'))))} onPendingChange={setBatchPending} />}
    <div ref={singleEditor} tabIndex={-1} />
    <div className="production-layout"><aside className="production-controls"><ProjectPromptPicker space={space} projectId={project.id} mediaVersion={media?.version ?? 1} disabled={locked || !media} currentPrompt={prompt} onApplied={value => {setKind('image'); setPrompt(value.prompt); setImageParameters({kind:value.kind,ratio:value.ratio,style:value.style}); setPromptSource(value.prompt_source); setChoice(null); setReference(value.reference_asset_ids.length === 1 ? value.reference_asset_ids[0] : ''); setReferences(value.reference_asset_ids.length > 1 ? value.reference_asset_ids : []); setMask(''); setFirstFrame(''); setLastFrame(''); setMotion(''); void load()}} />{promptSource && <p className="prompt-source-note">{t('已固定配方版本与参考图。修改参考组合前请解除来源关联。')} <StudioButton variant="text" size="small" onClick={() => setPromptSource(undefined)}>{t('解除来源关联')}</StudioButton></p>}<fieldset disabled={disabled||busy||uncertain}>
      {kind === 'image' && <div className="storyboard-fields"><label>{t('创作类型')}<StudioSelect aria-label={t('项目图像类型')} value={imageParameters.kind} onChange={val => setImageParameters(value => ({...value,kind:val as TaskInput['kind']}))} options={(['poster','portrait','general'] as const).map(k => ({value: k, label: t(kindLabels[k])}))} /></label><label>{t('画面比例')}<StudioSelect aria-label={t('项目图像比例')} value={imageParameters.ratio} onChange={val => setImageParameters(value => ({...value,ratio:val as TaskInput['ratio']}))} options={['1:1','4:5','16:9','9:16'].map(r => ({value: r, label: r}))} /></label><label>{t('视觉风格')}<StudioSelect aria-label={t('项目图像风格')} value={imageParameters.style} onChange={val => setImageParameters(value => ({...value,style:val as TaskInput['style']}))} options={[{value: 'natural', label: t('自然')}, {value: 'studio', label: t('影棚')}, {value: 'illustration', label: t('插画')}]} /></label></div>}

      {!imageOnly && <label>{t('当前镜头')}<StudioSelect aria-label={t('当前镜头')} value={shot} onChange={val => {setUseDirector(false);setShot(val); setFocus(''); setCompare(''); setReference(''); setMask(''); setReferences([]); setFirstFrame(''); setLastFrame(''); setMotion('')}} options={[{value: '', label: t('全部素材 / 自由创作')}, ...(project.storyboard?.shots.map((s, i) => ({value: s.id, label: `${i + 1}. ${s.description.slice(0, 35)}`})) ?? [])]} /></label>}
      {selectedShot && <div className="shot-context"><p>{selectedShot.description}</p>{selectedShot.purpose && <p>{t('叙事目的')}：{selectedShot.purpose}</p>}{selectedShot.performance && <p>{t('表演要求')}：{selectedShot.performance}</p>}<DirectorDirection shot={selectedShot}/><StudioButton size="small" onClick={() => setPrompt([selectedShot.description, selectedShot.purpose, selectedShot.performance, selectedShot.continuity].filter(Boolean).join('\n'))}>{t('使用镜头说明')}</StudioButton></div>}
      {selectedShot&&['image','video'].includes(kind)&&<label className="reference-choice"><input type="checkbox" checked={useDirector} disabled={locked||(!useDirector&&(project.storyboard_stale||controlsCurrent?.director_controls?.purpose!=='prompt_only'))} onChange={e=>setUseDirector(e.target.checked)}/>{t('本次附带已保存的镜头意图与前后镜头')}</label>}
      {useDirector&&<p role="status">{t(directorValid?'生成时固定本镜和相邻镜头资料，仅作为画面提示；后续改稿保留旧候选，声音与对白另行制作。':'导演资料当前不可用。请核对已保存分镜、模型能力和制作内容，或取消附带后继续自由创作。')}</p>}
      <ResumableMediaUpload key={`${space}:${project.id}`} space={space} project={project.id} inputID="production-media-file" label={t('上传素材')} role="shot" shotID={shot} accept={imageOnly ? 'image/png,image/jpeg' : 'image/png,image/jpeg,video/mp4,audio/wav,audio/mpeg'} disabled={disabled||busy||uncertain} onBusy={setUploadBusy} onComplete={async result=>{await load();setFocus(result.uploaded_asset_id??'');if(result.mime_type.startsWith('image/'))setReference(result.uploaded_asset_id??'');setNotice(t('素材已上传并保存'))}} />
      {!imageOnly && <label>{t('制作内容')}<StudioSelect aria-label={t('制作内容')} value={kind} onChange={val => {setUseDirector(false);setKind(val); setPromptSource(undefined); setReferences([]); setFirstFrame(''); setLastFrame(''); setMotion(''); setChoice(null); setMask(''); setReference(''); setComparison(''); setAudio('')}} options={[{value: 'image', label: t('分镜图片')}, {value: 'video', label: t('镜头视频')}, {value: 'speech', label: t('配音')}, {value: 'music', label: t('器乐音乐')}, {value: 'sound_effect', label: t('生成音效')}, {value: 'lip_sync', label: t('口型同步')}, {value: 'vision', label: t('图片创作分析')}, {value: 'consistency', label: t('跨镜头外观检查')}]} /></label>}
      {(['image', 'video', 'vision', 'consistency', 'lip_sync'].includes(kind)) && <label>{t('参考画面')}<StudioSelect disabled={advanced} aria-label={t('参考画面')} value={reference} onChange={val => {setReference(val); setMask('')}} options={[{value: '', label: t('不使用参考图片')}, ...assets.filter(a => a.role !== 'mask' && (kind === 'lip_sync' ? a.kind === 'video' : a.kind === 'image' || (kind === 'video' && cap?.provider === 'gemini-video' && a.kind === 'video'))).map(a => ({value: a.id, label: a.name}))]} /></label>}
      {!imageOnly && !!project.script?.characters.length && <label>{t('生成角色关联')}<StudioSelect aria-label={t('生成角色关联')} value={character} onChange={val => setCharacter(val)} options={[{value: '', label: t('不关联角色')}, ...project.script.characters.map(c => ({value: c.name, label: c.name}))]} /></label>}
      {kind === 'consistency' && <label>{t('待比较镜头图片')}<StudioSelect aria-label={t('待比较镜头图片')} value={comparison} onChange={val => setComparison(val)} options={[{value: '', label: t('选择另一张图片')}, ...assets.filter(a => a.kind === 'image' && a.role !== 'mask' && a.id !== reference).map(a => ({value: a.id, label: a.name}))]} /></label>}
      {kind === 'lip_sync' && <label>{t('同步音频')}<StudioSelect aria-label={t('同步音频')} value={audio} onChange={val => setAudio(val)} options={[{value: '', label: t('选择音频')}, ...assets.filter(a => a.kind === 'audio').map(a => ({value: a.id, label: a.name}))]} /></label>}
      {(kind === 'image' || kind === 'video') && <details className="reference-controls"><summary>{t('多参考与帧控制')}</summary><p>{t('参考图片按所选顺序传入；画面一致性仍需逐镜审核。')}</p>
        {!controlsCurrent?.max_references && <p>{t('当前模型尚未提供这些控制。')}</p>}
        {!!controlsCurrent?.max_references && <fieldset disabled={!!reference || !!mask}><legend>{t('多张参考图片')}</legend>{assets.filter(a => a.kind === 'image' && a.role !== 'mask').map(a => <label className="reference-choice" key={a.id}><input type="checkbox" checked={references.includes(a.id)} disabled={!references.includes(a.id) && references.length >= controlsCurrent.max_references} onChange={e => setReferences(previous => e.target.checked ? [...previous, a.id] : previous.filter(id => id !== a.id))} />{a.name}{references.includes(a.id) && <small>{references.indexOf(a.id)+1}</small>}</label>)}</fieldset>}
        {controlsCurrent?.frames && <><label>{t('首帧图片')}<StudioSelect aria-label={t('首帧图片')} disabled={!!reference || !!mask} value={firstFrame} onChange={val => setFirstFrame(val)} options={[{value: '', label: t('不使用')}, ...assets.filter(a=>a.kind==='image' && a.role!=='mask').map(a=>({value: a.id, label: a.name}))]} /></label><label>{t('尾帧图片')}<StudioSelect aria-label={t('尾帧图片')} disabled={!!reference || !!mask} value={lastFrame} onChange={val => setLastFrame(val)} options={[{value: '', label: t('不使用')}, ...assets.filter(a=>a.kind==='image' && a.role!=='mask').map(a=>({value: a.id, label: a.name}))]} /></label></>}
        {controlsCurrent?.motion_reference && <label>{t('动作与外观参考视频')}<StudioSelect aria-label={t('动作与外观参考视频')} disabled={!!reference || !!mask} value={motion} onChange={val => setMotion(val)} options={[{value: '', label: t('不使用')}, ...assets.filter(a=>a.kind==='video').map(a=>({value: a.id, label: a.name}))]} /></label>}
        {advanced && <StudioButton size="small" onClick={()=>{setReferences([]);setFirstFrame('');setLastFrame('');setMotion('')}}>{t('清除高级参考')}</StudioButton>}
        {!controlsValid && <p role="status">{t('参考组合不可用：请检查当前模型、首尾帧与单参考设置。')}</p>}
      </details>}
      {referenceAsset && <div className="reference-thumbnail">{renderAsset(referenceAsset)}{kind === 'image' && <StudioButton size="small" onClick={() => setMaskOpen(true)}>{t('圈选修改区域')}</StudioButton>}{mask && <StudioButton size="small" onClick={() => setMask('')}>{t('清除修改区域')}</StudioButton>}</div>}
      <label>{t('创作或修改要求')}<StudioTextArea value={prompt} maxLength={2000} rows={4} onChange={val => setPrompt(val)} placeholder={t('描述需要保留的内容，以及本次要改变的部分。')} /></label>
    </fieldset><details className="production-model" open={requiresGateway || undefined}><summary>{t('生成模型')}</summary><RuntimeModelPicker gatewayOnly={requiresGateway} space={space} capability={kind === 'consistency' ? 'vision' : kind} preview={preview} value={effectiveChoice} onChange={setChoice} fixedVoice={!!nativeVoice} disabled={locked} /></details>
    <DirectorSupport controls={controlsCurrent?.director_controls}/>
    <LibraryInputPicker space={space} projectId={project.id} shot={shot} value={libraryInputs} onChange={setLibraryInputs} onValid={setLibraryInputsValid} onRefreshCapabilities={()=>setControlsRevision(v=>v+1)} model={choice?.model} modes={controlsCurrent?.library_inputs} referenceLimit={controlsCurrent?.library_reference_limit??0} manualReferences={references.length} conflictingReference={!!reference||!!mask} assets={assets} disabled={locked}/>
    <StudioButton variant="primary" block disabled={locked || !canGenerate} onClick={() => mutate('/creative-jobs', {...creativeInput, ...runtimeFields(effectiveChoice), expected_provider: cap?.provider, expected_model: cap?.model ?? ''}, 'generate')}>{t(kind === 'vision' ? '图片创作分析' : kind === 'consistency' ? '跨镜头外观检查' : kind === 'lip_sync' ? '口型同步' : reference ? '生成修改版本' : '生成候选')}</StudioButton>
    {cap?.ready && <p className="drama-help">{t(cap.mode === 'mock' ? '当前为本地合成演示，不是AI生成。' : '已接入生成服务，提交可能产生模型费用。')}</p>}
    {!cap?.ready && <p className="drama-help">{t('生成能力尚未就绪，可以先上传、比较和整理素材。')}</p>}
    <p className="drama-help">{t('每次生成一个候选。参考与局部编辑由所选模型能力决定，不支持的输入会被拒绝。')}</p>
    </aside><div className="production-stage">
      {selectedShot&&project.storyboard&&<ShotNeighbours board={project.storyboard} shot={shot} assets={assets} selections={media?.selections??[]} onCompare={id=>{setCompare(id);if(!focus&&adopted)setFocus(adopted)}}/>}
      <div className={`candidate-view ${compared && compared.id !== focused?.id ? 'is-comparing' : ''}`}>{focused ? <figure>{renderAsset(focused)}<figcaption>{focused.name}{adopted === focused.id && <strong>{t('已采用')}</strong>}</figcaption></figure> : <StudioEmpty icon="image" title={t('选择一个画面开始工作')} description={t('上传素材或生成候选，然后在这里比较和修改。')} />}{compared && compared.id !== focused?.id && <figure>{renderAsset(compared)}<figcaption>{compared.name}<StudioButton size="small" onClick={() => setCompare('')}>{t('结束比较')}</StudioButton></figcaption></figure>}</div>
      {focused && <div className="production-actions"><StudioButton disabled={locked || focused.kind !== 'image'} onClick={() => {setReferences([]);setFirstFrame('');setLastFrame('');setMotion('');setReference(focused.id); setMask(''); setKind('image'); setChoice(null)}}>{t('继续编辑此图')}</StudioButton><StudioButton variant="primary" disabled={locked || focused.kind === 'audio' || adopted === focused.id} onClick={() => decision('select')}>{t('采用此版本')}</StudioButton><StudioButton disabled={locked} onClick={() => setCompare(focused.id)}>{t('设为比较基准')}</StudioButton><a className="button-link" href={`${baseURL}${focused.file_url}`} download>{t('下载素材')}</a></div>}
      {focused && <MediaLineage key={`${space}:${project.id}:${focused.id}`} space={space} project={project.id} asset={focused.id}/>}
      {maskOpen && referenceAsset && <MaskEditor key={referenceAsset.id} url={`${baseURL}${referenceAsset.file_url}`} name={referenceAsset.name} disabled={locked} onSave={(blob, name) => upload(blob, name, 'mask')} onClose={() => setMaskOpen(false)} />}
      <div className="candidate-strip" aria-label={t('候选素材')}>{visible.map(a => <button type="button" className={focus === a.id ? 'is-selected' : ''} key={a.id} onClick={() => {setFocus(a.id); setReviewTime(0)}}>{a.kind === 'image' ? <img loading="lazy" decoding="async" width="96" height="72" src={`${baseURL}${a.file_url}`} alt="" /> : <span>{t(a.kind === 'video' ? '视频' : '音频')}</span>}<span>{a.name}</span>{adopted === a.id && <strong>{t('已采用')}</strong>}</button>)}</div>
      {focused && <section className="production-review"><h3>{t('审片与返修')}</h3><fieldset disabled={locked}><label>{t('负责人')}<StudioSelect aria-label={t('负责人')} value={assignee} onChange={val=>setAssignee(val)} options={[{value: '', label: t('未分配')}, ...members.map(m=>({value: m.id, label: m.name}))]} /></label><label>{t('优先级')}<StudioSelect aria-label={t('优先级')} value={priority} onChange={val=>setPriority(val)} options={[{value: 'normal', label: t('普通')}, {value: 'high', label: t('高')}, {value: 'low', label: t('低')}]} /></label><label>{t('批注或采用理由')}<StudioTextArea value={note} maxLength={2000} rows={3} onChange={val => setNote(val)} /></label>{focused.kind !== 'image' && <label>{t('素材时间点（秒）')}<StudioInput value={String(reviewTime)} onChange={val => setReviewTime(Number(val) || 0)} /></label>}<StudioButton disabled={!note.trim() || !Number.isFinite(reviewTime)} onClick={() => decision('review')}>{t('添加返修批注')}</StudioButton></fieldset><label>{t('批注筛选')}<StudioSelect aria-label={t('批注筛选')} value={reviewFilter} onChange={val=>setReviewFilter(val)} options={[{value: 'all', label: t('全部')}, {value: 'open', label: t('待返修')}, {value: 'resolved', label: t('已处理')}, {value: 'unassigned', label: t('未分配')}, ...members.map(m=>({value: m.id, label: m.name}))]} /></label><ul>{media?.reviews?.filter(r => r.asset_id === focused.id && (reviewFilter==='all' || (reviewFilter==='open' && !r.resolved) || (reviewFilter==='resolved' && r.resolved) || (reviewFilter==='unassigned' && !r.assignee_id) || r.assignee_id===reviewFilter)).map(r => <li key={r.id}><span>{r.time}s · {r.text}<small>{t('记录人')}：{members.find(m=>m.id===r.created_by)?.name ?? r.created_by ?? t('旧记录')} · {t(r.priority==='high'?'高':r.priority==='low'?'低':'普通')}</small></span><StudioSelect aria-label={t('批注负责人')} disabled={locked} value={r.assignee_id ?? ''} onChange={val=>decision('assign',{review_id:r.id,assignee_id:val,priority:r.priority ?? 'normal'})} options={[{value: '', label: t('未分配')}, ...(r.assignee_id && !members.some(m=>m.id===r.assignee_id) ? [{value: r.assignee_id, label: r.assignee_id}] : []), ...members.map(m=>({value: m.id, label: m.name}))]} /><StudioSelect aria-label={t('批注优先级')} disabled={locked} value={r.priority ?? 'normal'} onChange={val=>decision('assign',{review_id:r.id,assignee_id:r.assignee_id ?? '',priority:val})} options={[{value: 'normal', label: t('普通')}, {value: 'high', label: t('高')}, {value: 'low', label: t('低')}]} /><StudioButton size="small" disabled={locked} onClick={() => decision('resolve', {review_id: r.id, resolved: !r.resolved})}>{t(r.resolved ? '重新打开批注' : '标记已处理')}</StudioButton><StudioStatusTag status={r.resolved ? 'succeeded' : 'queued'} label={t(r.resolved ? '已处理' : '待返修')} /></li>)}</ul></section>}
      <details><summary>{t('采用与生成记录')}</summary><ul>{[...selections].reverse().map(s => <li key={s.id}>{assets.find(a => a.id === s.asset_id)?.name} · {s.note} · {formatDate(s.created_at)}</li>)}</ul><ul>{jobs.filter(j => !shot || j.shot_id === shot).map(j => <li key={j.id}><StudioStatusTag status={j.status === 'succeeded' ? 'succeeded' : j.status === 'failed' ? 'failed' : j.status === 'running' ? 'running' : j.status === 'cancelled' || j.status === 'canceled' ? 'cancelled' : 'queued'} label={t(({queued:'等待生成',running:'正在生成',succeeded:'已完成',failed:'生成失败',cancelled:'已取消',canceled:'已取消'} as Record<string,string>)[j.status]??'状态待核对')} /> · {j.prompt}{j.reference_asset_id && <span> · {t('源素材')}：{assets.find(a => a.id === j.reference_asset_id)?.name}</span>}{(j.library_inputs?.length || j.reference_asset_ids?.length || j.first_frame_asset_id || j.motion_reference_asset_id) ? <StudioButton size="small" disabled={locked} onClick={()=>{const libraryMedia=new Set(j.library_inputs?.flatMap(pin=>pin.choice.media_asset_ids??[])??[]);setLibraryInputs(j.library_inputs?.map(pin=>pin.choice)??[]);setKind(j.kind);setShot(j.shot_id??'');setChoice(null);setReference(j.reference_asset_id&&!libraryMedia.has(j.reference_asset_id)?j.reference_asset_id:'');setMask('');setReferences(j.reference_asset_ids?.filter(id=>!libraryMedia.has(id))??[]);setFirstFrame(j.first_frame_asset_id ?? '');setLastFrame(j.last_frame_asset_id ?? '');setMotion(j.motion_reference_asset_id ?? '');setPrompt(j.prompt);setImageParameters(j.image_parameters ?? {kind:'general',ratio:'16:9',style:'natural'});setPromptSource(j.prompt_source ? {template_id:j.prompt_source.template_id,version_id:j.prompt_source.version_id,variables:j.prompt_source.variables,application_id:j.prompt_source.application_id,edited:true} : undefined)}}>{t('复用参考与提示')}</StudioButton> : null}{j.director_source_version&&<DirectorSource key={j.id} space={space} project={project.id} job={j.id} version={j.director_source_version}/>}
{j.library_inputs?.length&&<details><summary>{t('本次创作资产')}</summary>{j.library_inputs.map(pin=><p key={pin.choice.binding_id}>{pin.name} · {t('版本')} {pin.version_number} · {t(({prompt_only:'只传入文字意图',reference:'参考图与文字意图',native_preset:'原生音色（仅音色标识）'} as Record<string,string>)[pin.choice.mode]??pin.choice.mode)}{pin.omitted_fields.length>0&&` · ${t('未作为模型参数发送：{p0}',{p0:pin.omitted_fields.map(field=>t(({voice_notes:'声音描述',timbre:'音色意图',performance:'表演与情绪',pace:'语速与停顿',pronunciation:'发音与专名',description:'描述',prohibited_changes:'禁止变化项'} as Record<string,string>)[field]??field)).join('、')})}`}</p>)}</details>}{j.analysis && <details><summary>{j.analysis.summary}</summary><p>{j.analysis.provider}</p><ul>{j.analysis.questions.map((q, i) => <li key={i}>{q}</li>)}{j.analysis.suggestions.map((q, i) => <li key={i}>{q}</li>)}</ul></details>}{j.error && <StudioError message={j.error} />}</li>)}</ul></details>
    </div></div>
  </section>
}
