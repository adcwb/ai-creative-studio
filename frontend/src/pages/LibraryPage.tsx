import {hasPermission} from '../permissions'
import {StudioSkeleton} from '../ui/StudioSkeleton'
import {StudioEmpty} from '../ui/StudioEmpty'
import {StudioButton} from '../ui/StudioButton'
import {StudioError} from '../ui/StudioError'
import {StudioSelect} from '../ui/StudioSelect'
import {StudioTag} from '../ui/StudioTag'
import { useEffect, useRef, useState } from 'react'
import { useAppWorkspace } from '../app/workspace'
import { ApiError, errorMessage, request } from '../api'
import { useI18n } from '../i18n'
import { LibraryEditor } from '../features/library/LibraryEditor'
import { kindLabels, type LibraryAsset, type LibraryKind, type LibraryResult, type Page } from '../features/library/types'
import '../features/library/library.css'
import { readPendingLibrary, clearPendingLibrary } from '../features/library/pending'
import { useNavigationTask } from '../app/navigationGuard'

export function LibraryPage() {
  const {space, requestLeave} = useAppWorkspace()
  const {t, formatDate} = useI18n()
  const [kind, setKind] = useState<LibraryKind>('character')
  const [status, setStatus] = useState('active')
  const [items, setItems] = useState<LibraryAsset[]>([])
  const [cursor, setCursor] = useState('')
  const [next, setNext] = useState('')
  const [revision, setRevision] = useState(0)
  const [loaded, setLoaded] = useState('')
  const [error, setError] = useState('')
  const [editor, setEditor] = useState<{initial: LibraryResult | null; key: string} | null>(null)
  const [opening, setOpening] = useState(false)
  const [recovery, setRecovery] = useState(() => readPendingLibrary(space!.id))
  const mounted = useRef(true)
  useEffect(() => {mounted.current = true; return () => {mounted.current = false}}, [])
  useNavigationTask(opening || !!recovery)
  const query = new URLSearchParams({space_id: space!.id, kind, status, ...(cursor ? {cursor} : {})}).toString()
  const loadKey = `${query}:${revision}`
  useEffect(() => {
    const abort = new AbortController()
    void request<Page<LibraryAsset>>(`/library/assets?${query}`, {signal: abort.signal}).then(result => {if (!abort.signal.aborted) {setItems(result.items); setNext(result.next_cursor); setLoaded(loadKey); setError('')}}).catch(reason => {if (!abort.signal.aborted) {setError(errorMessage(reason, t('资产读取失败'))); setLoaded(loadKey)}})
    return () => abort.abort()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [query, loadKey])
  async function open(asset: LibraryAsset) {
    setOpening(true); setError('')
    try {const result = await request<LibraryResult>(`/library/assets/${asset.id}?${new URLSearchParams({space_id: space!.id})}`); if (mounted.current) setEditor({initial: result, key: `${asset.id}:${result.asset.head_version_id}`})} catch (reason) {if (mounted.current) setError(errorMessage(reason, t('资产读取失败')))} finally {if (mounted.current) setOpening(false)}
  }
  async function recover() {
    if (!recovery || opening || !hasPermission(space,'workspace.write')) return
    setOpening(true); setError('')
    try {
      const result = await request<LibraryResult>(`${recovery.path}?${new URLSearchParams({space_id: space!.id})}`, {method: 'POST', headers: {'Content-Type': 'application/json', 'Idempotency-Key': recovery.key}, body: recovery.body})
      clearPendingLibrary(space!.id)
      if (mounted.current) {setRecovery(null); setEditor({initial: result, key: `${result.asset.id}:${result.asset.head_version_id}:${result.asset.status}`}); setRevision(v => v + 1)}
    } catch (reason) {if (mounted.current) {setError(errorMessage(reason, t('资产保存失败'))); if (reason instanceof ApiError && reason.status < 500 && reason.status !== 401 && reason.status !== 403) {clearPendingLibrary(space!.id); setRecovery(null)}}} finally {if (mounted.current) setOpening(false)}
  }
  return <div className="library-page"><header className="page-heading"><div><h1>{t('创作资产库')}</h1><p>{t('整理角色、商品、道具、场景、风格与声音意图，保留每一次版本选择。')}</p></div></header>
    {recovery && <div className="editing-note"><p>{t('发现未确认的资产保存请求，请先核对结果。')}</p><StudioButton disabled={opening || !hasPermission(space,'workspace.write')} onClick={() => void recover()}>{t('使用原请求核对结果')}</StudioButton></div>}
    {editor ? <LibraryEditor key={editor.key} space={space!.id} initial={editor.initial} kind={editor.initial?.asset.kind ?? kind} readOnly={!hasPermission(space,'workspace.write')} onClose={() => requestLeave(() => setEditor(null))} onSaved={result => {setEditor({initial: result, key: `${result.asset.id}:${result.asset.head_version_id}:${result.asset.status}`}); setRevision(v => v + 1)}} /> : <>
      <div className="library-toolbar"><label htmlFor="library-kind-filter">{t('资产类型')}<StudioSelect aria-label={t('资产类型')} id="library-kind-filter" value={kind} onChange={val => {setKind(val as LibraryKind); setCursor('')}} options={Object.entries(kindLabels).map(([value, label]) => ({value, label: t(label)}))} /></label><label htmlFor="library-status-filter">{t('状态')}<StudioSelect aria-label={t('状态')} id="library-status-filter" value={status} onChange={val => {setStatus(val); setCursor('')}} options={[{value: 'active', label: t('可用')}, {value: 'archived', label: t('已归档')}]} /></label><StudioButton variant="primary" disabled={!!recovery || !hasPermission(space,'workspace.write')} onClick={() => setEditor({initial: null, key: 'new'})}>{t('建立资产卡')}</StudioButton></div>
      {loaded !== loadKey && <div className="project-grid" aria-busy="true">{[0,1,2].map(index => <StudioSkeleton key={index} shape="card" rows={2} />)}</div>}{error && <StudioError message={error} action={<StudioButton onClick={() => setRevision(v => v + 1)}>{t('重试')}</StudioButton>} />}
      {loaded === loadKey && !error && <><div className="project-grid">{items.map(asset => <button type="button" className="project-card library-identity" key={asset.id} disabled={opening || !!recovery} onClick={() => void open(asset)}><StudioTag>{t(kindLabels[asset.kind])}</StudioTag><h2>{asset.name}</h2><p><StudioTag tone={asset.status === 'archived' ? 'default' : 'success'}>{t(asset.status === 'archived' ? '已归档' : '可用')}</StudioTag></p><time>{formatDate(asset.updated_at)}</time></button>)}</div>{items.length === 0 && <StudioEmpty icon="layers" title={t('还没有此类资产')} description={t(kind==='voice'?'先写下角色的音色与表演意图，后续版本可继续细化。':kind==='style'?'先保存这部作品的色彩、线条和构图方向。':'先建立资产卡，再添加项目中的多角度参考图。')} />}<div className="media-actions">{cursor && <StudioButton onClick={() => setCursor('')}>{t('返回第一页')}</StudioButton>}{next && <StudioButton onClick={() => setCursor(next)}>{t('下一页')}</StudioButton>}</div></>}
    </>}
  </div>
}
