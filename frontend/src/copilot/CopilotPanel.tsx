import { Alert } from 'antd'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { resolveMediaUrl } from '../api'
import { STUDIO_ASSET_DRAG_MIME, type StudioAssetItem } from '../asset-drawer/AssetDrawer'
import { StudioButton } from '../design-system/components/StudioButton'
import { StudioCard } from '../design-system/components/StudioCard'
import { StudioError } from '../design-system/components/StudioError'
import { StudioField } from '../design-system/components/StudioField'
import { StudioInput, StudioTextArea } from '../design-system/components/StudioInput'
import { StudioSelect } from '../design-system/components/StudioSelect'
import { StudioTag } from '../design-system/components/StudioTag'
import { useI18n } from '../i18n'
import {
  deleteCopilotThread,
  getCopilotThread,
  listCopilotRuns,
  listCopilotThreads,
  listVisibleMCPServers,
  listVisibleSkills,
  rejectCopilotRun,
  renameCopilotThread,
  resumeCopilotRun,
  startCopilotRun,
  type CopilotEvent,
  type CopilotImageAttachment,
  type CopilotRun,
  type CopilotThread,
  type CopilotTokenUsage,
  type MCPServerItem,
  type SkillItem,
} from '../services/agent'
import { uploadFileChunked } from '../services/uploads'
import { useShellStore, type StudioUIAction, type StudioUIActionKind } from '../stores/shell'
import { DirectorMarkdown } from './DirectorMarkdown'

const VALID_ACTION_KINDS = new Set<StudioUIActionKind>([
  'navigate',
  'create_image',
  'canvas_generate',
  'create_drama',
  'editor_action',
  'audio_generate',
])

const QUICK_STARTERS = [
  '帮我画一张国风二十四节气竖版海报',
  '跳到漫剧工坊写一集 3 镜赛博茶馆短剧',
  '打开剪辑合成台',
] as const

const MAX_COPILOT_IMAGES = 4
const MAX_COPILOT_IMAGE_BYTES = 16 * 1024 * 1024
const IMAGE_NAME_RE = /\.(png|jpe?g|webp|gif|bmp)$/i

function extractRunImages(run: CopilotRun): CopilotImageAttachment[] {
  const raw = run.inputs_json?.images
  if (!Array.isArray(raw)) return []
  return raw
    .filter((item): item is Record<string, unknown> => Boolean(item) && typeof item === 'object')
    .map((item) => ({
      url: typeof item.url === 'string' ? item.url.trim() : '',
      name: typeof item.name === 'string' ? item.name.trim() : undefined,
      mime_type: typeof item.mime_type === 'string' ? item.mime_type.trim() : undefined,
    }))
    .filter((item) => item.url !== '')
}

function extractRunTokenUsage(run: CopilotRun): CopilotTokenUsage | null {
  const events = Array.isArray(run.events_json) ? run.events_json : []
  for (let i = events.length - 1; i >= 0; i -= 1) {
    const u = events[i]?.usage
    if (u && ((u.input_tokens ?? 0) > 0 || (u.output_tokens ?? 0) > 0 || (u.total_tokens ?? 0) > 0)) {
      return u
    }
  }
  return null
}

function extractUiAction(ev: CopilotEvent): Omit<StudioUIAction, 'id' | 'createdAt'> | null {
  if (ev.type !== 'tool_result' || !ev.tool_result) return null
  const raw = ev.tool_result.ui_action
  if (!raw || typeof raw !== 'object') return null
  const obj = raw as Record<string, unknown>
  const kind = String(obj.kind ?? '') as StudioUIActionKind
  const route = String(obj.route ?? '')
  if (!VALID_ACTION_KINDS.has(kind) || !route.startsWith('/studio')) return null
  return {
    kind,
    route,
    label: typeof obj.label === 'string' && obj.label.trim() ? obj.label.trim() : route,
    params:
      obj.params && typeof obj.params === 'object' ? (obj.params as Record<string, unknown>) : {},
  }
}

export function CopilotPanel({
  studioDomain,
  workspaceId,
  userId = '',
  onNavigate,
}: {
  studioDomain: string
  workspaceId: string
  userId?: string
  onNavigate?: (to: string) => void
}) {
  const { t } = useI18n()
  const selectedSkillSlug = useShellStore((s) => s.selectedSkillSlug)
  const setSelectedSkillSlug = useShellStore((s) => s.setSelectedSkillSlug)
  const enqueueUiAction = useShellStore((s) => s.enqueueUiAction)
  const setAutopilotStatus = useShellStore((s) => s.setAutopilotStatus)

  const [skills, setSkills] = useState<SkillItem[]>([])
  const [mcps, setMcps] = useState<MCPServerItem[]>([])
  const [prompt, setPrompt] = useState('')
  const promptRef = useRef('')
  useEffect(() => {
    promptRef.current = prompt
  }, [prompt])
  const [inputs, setInputs] = useState<Record<string, string>>({})
  const [attachments, setAttachments] = useState<CopilotImageAttachment[]>([])
  const [uploadingImages, setUploadingImages] = useState(false)
  const [dragActive, setDragActive] = useState(false)
  const [pendingTurn, setPendingTurn] = useState<{
    prompt: string
    images: CopilotImageAttachment[]
  } | null>(null)
  const [running, setRunning] = useState(false)
  const [streamEvents, setStreamEvents] = useState<CopilotEvent[]>([])
  const [runs, setRuns] = useState<CopilotRun[]>([])
  const [threads, setThreads] = useState<CopilotThread[]>([])
  const [activeThreadId, setActiveThreadId] = useState<string | null>(null)
  const [historyOpen, setHistoryOpen] = useState(false)
  const [historySearch, setHistorySearch] = useState('')
  const [renamingThreadId, setRenamingThreadId] = useState<string | null>(null)
  const [renameDraft, setRenameDraft] = useState('')
  const [confirmDeleteThreadId, setConfirmDeleteThreadId] = useState<string | null>(null)
  const freshSessionRef = useRef(false)
  const activeRun = runs.at(-1)
  const logEnd = useRef<HTMLDivElement>(null)
  const fileInputRef = useRef<HTMLInputElement>(null)
  const userPickedSkillRef = useRef(false)
  const bannerTimerRef = useRef<number | null>(null)
  const threadsSeqRef = useRef(0)
  const storageKey = `studio:director:${userId}:${workspaceId}`
  const threadStorageKey = `studio:director:thread:${userId}:${workspaceId}`

  const refreshThreads = useCallback(async () => {
    const seq = ++threadsSeqRef.current
    try {
      const items = await listCopilotThreads(workspaceId)
      const list = Array.isArray(items) ? items : []
      if (seq === threadsSeqRef.current) {
        setThreads(list)
      }
      return list
    } catch {
      return []
    }
  }, [workspaceId])

  const loadThread = useCallback(
    async (threadId: string) => {
      try {
        const res = await getCopilotThread(threadId)
        setActiveThreadId(res.thread.id)
        freshSessionRef.current = false
        try {
          localStorage.setItem(threadStorageKey, res.thread.id)
        } catch {
          /* ignore storage errors */
        }
        setRuns(Array.isArray(res.runs) ? res.runs : [])
        setStreamEvents([])
        setPendingTurn(null)
        setHistoryOpen(false)
      } catch (err) {
        setError(err)
      }
    },
    [threadStorageKey],
  )

  useEffect(() => {
    let mounted = true
    freshSessionRef.current = false
    let savedThreadId: string | null = null
    try {
      savedThreadId = localStorage.getItem(threadStorageKey)
    } catch {
      savedThreadId = null
    }
    void listCopilotThreads(workspaceId)
      .then((items) => {
        if (!mounted) return
        const list = Array.isArray(items) ? items : []
        setThreads(list)
        if (freshSessionRef.current) return
        const targetId =
          savedThreadId && list.some((th) => th.id === savedThreadId)
            ? savedThreadId
            : list[0]?.id ?? null
        if (targetId) {
          return getCopilotThread(targetId)
            .then((res) => {
              if (!mounted || freshSessionRef.current) return
              setActiveThreadId(res.thread.id)
              setRuns((current) => (current.length ? current : res.runs ?? []))
            })
            .catch(() => {})
        }
        const ids = sessionStorage.getItem(storageKey)?.split(',')
        if (!ids || ids.length === 0) return
        return listCopilotRuns()
          .then((runItems) => {
            if (!mounted) return
            const saved = ids.flatMap((id) =>
              runItems.filter((run) => run.id === id && run.workspace_id === workspaceId),
            )
            setRuns((current) => (current.length ? current : saved))
          })
          .catch(() => {})
      })
      .catch(() => {
        const ids = sessionStorage.getItem(storageKey)?.split(',')
        if (!ids) return
        void listCopilotRuns()
          .then((items) => {
            if (!mounted) return
            const saved = ids.flatMap((id) =>
              items.filter((run) => run.id === id && run.workspace_id === workspaceId),
            )
            setRuns((current) => (current.length ? current : saved))
          })
          .catch(() => {})
      })
    return () => {
      mounted = false
    }
  }, [storageKey, threadStorageKey, workspaceId])

  useEffect(() => {
    logEnd.current?.scrollIntoView?.({ block: 'nearest' })
  }, [runs, streamEvents])

  useEffect(() => {
    return () => {
      if (bannerTimerRef.current !== null) {
        window.clearTimeout(bannerTimerRef.current)
      }
    }
  }, [])

  const dispatchUiActionFromEvent = useCallback(
    (ev: CopilotEvent) => {
      const action = extractUiAction(ev)
      if (!action) return
      const id = `act_${Date.now()}_${Math.random().toString(36).slice(2, 7)}`
      enqueueUiAction({ ...action, id, createdAt: Date.now() })
      setAutopilotStatus(action.label)
      if (bannerTimerRef.current !== null) {
        window.clearTimeout(bannerTimerRef.current)
      }
      bannerTimerRef.current = window.setTimeout(() => {
        setAutopilotStatus(null)
      }, 8000)
      onNavigate?.(action.route)
    },
    [enqueueUiAction, onNavigate, setAutopilotStatus],
  )

  function recordRun(run: CopilotRun, streamedCount: number) {
    if (streamedCount === 0 && Array.isArray(run.events_json)) {
      for (const ev of run.events_json) {
        dispatchUiActionFromEvent(ev)
      }
    }
    const next = [...runs.filter((previous) => previous.id !== run.id), run]
    sessionStorage.setItem(storageKey, next.slice(-9).map((item) => item.id).join(','))
    if (run.thread_id) {
      setActiveThreadId(run.thread_id)
      freshSessionRef.current = false
      try {
        localStorage.setItem(threadStorageKey, run.thread_id)
      } catch {
        /* ignore storage errors */
      }
      void refreshThreads()
    }
    setRuns(next)
    setStreamEvents([])
  }
  const [error, setError] = useState<unknown>(undefined)

  useEffect(() => {
    let mounted = true
    void Promise.all([listVisibleSkills(), listVisibleMCPServers()])
      .then(([sk, mp]) => {
        if (!mounted) return
        const skillList = sk ?? []
        setSkills(skillList)
        setMcps(mp ?? [])
        if (
          !userPickedSkillRef.current &&
          !useShellStore.getState().selectedSkillSlug &&
          skillList.some((item) => item.slug === 'studio-autopilot')
        ) {
          setSelectedSkillSlug('studio-autopilot')
        }
      })
      .catch(() => {
        /* Safe fallback when running offline or in unit tests without mocked endpoints */
      })
    return () => {
      mounted = false
    }
  }, [setSelectedSkillSlug])

  const orderedSkills = [...skills].sort((a, b) => {
    if (a.slug === 'studio-autopilot' && b.slug !== 'studio-autopilot') return -1
    if (b.slug === 'studio-autopilot' && a.slug !== 'studio-autopilot') return 1
    return Number(b.studio_domain === studioDomain) - Number(a.studio_domain === studioDomain)
  })

  const activeSkill = useMemo(
    () => skills.find((s) => s.slug === selectedSkillSlug) ?? null,
    [selectedSkillSlug, skills],
  )

  const schemaFields = useMemo(() => {
    const props = activeSkill?.active_version?.input_schema_json?.properties ?? {}
    return Object.entries(props).map(([key, def]) => ({
      key,
      label: def.title || key,
    }))
  }, [activeSkill])

  function onSelectSkill(slug: string) {
    userPickedSkillRef.current = true
    setSelectedSkillSlug(slug || null)
    setInputs({})
  }

  const addImageFiles = useCallback(
    async (rawFiles: FileList | File[]) => {
      const files = Array.from(rawFiles)
      if (files.length === 0) return
      const imageFiles = files.filter(
        (file) => file.type.startsWith('image/') || IMAGE_NAME_RE.test(file.name),
      )
      if (imageFiles.length === 0) {
        setError(new Error(t('仅支持上传图片文件（PNG/JPG/WebP/GIF）')))
        return
      }
      const remaining = MAX_COPILOT_IMAGES - attachments.length
      if (remaining <= 0) {
        setError(new Error(t('单次对话最多附带 4 张图片')))
        return
      }
      const queue = imageFiles.slice(0, remaining)
      if (imageFiles.length > remaining) {
        setError(new Error(t('单次对话最多附带 4 张图片')))
      } else {
        setError(undefined)
      }
      setUploadingImages(true)
      try {
        const uploaded: CopilotImageAttachment[] = []
        for (const file of queue) {
          if (file.size > MAX_COPILOT_IMAGE_BYTES) {
            throw new Error(t('单张图片大小不能超过 16 MiB'))
          }
          const { asset } = await uploadFileChunked({
            file,
            workspaceId: workspaceId || 'ws_default',
            kind: 'image',
            scope: 'self',
            name: file.name || 'director-image.png',
          })
          if (asset.media_url) {
            uploaded.push({
              url: asset.media_url,
              name: asset.name || file.name,
              mime_type: file.type || undefined,
            })
          }
        }
        if (uploaded.length > 0) {
          setAttachments((prev) => {
            const next = [...prev]
            for (const item of uploaded) {
              if (next.length >= MAX_COPILOT_IMAGES) break
              if (!next.some((existing) => existing.url === item.url)) {
                next.push(item)
              }
            }
            return next
          })
        }
      } catch (err) {
        setError(err)
      } finally {
        setUploadingImages(false)
      }
    },
    [attachments.length, t, workspaceId],
  )

  async function onSend(overridePrompt?: string) {
    const draft = (overridePrompt ?? prompt).trim()
    const currentImages = overridePrompt ? [] : attachments
    if (
      running ||
      uploadingImages ||
      activeRun?.pending_interrupt ||
      (!draft && currentImages.length === 0 && (!selectedSkillSlug || runs.length > 0))
    ) {
      return
    }
    const requestPrompt =
      draft || (currentImages.length > 0 ? t('请分析这些图片并给出创作建议') : activeSkill?.description || '')
    setPendingTurn({ prompt: requestPrompt, images: currentImages })
    setRunning(true)
    setError(undefined)
    setStreamEvents([])
    if (!overridePrompt) {
      promptRef.current = ''
      setPrompt('')
      setAttachments([])
    }
    let streamedActionCount = 0
    try {
      const run = await startCopilotRun(
        {
          workspace_id: workspaceId || 'ws_default',
          thread_id: activeThreadId ?? undefined,
          studio_domain: studioDomain || 'home',
          skill_slug: selectedSkillSlug ?? undefined,
          prompt: requestPrompt,
          inputs_json: inputs,
          images: currentImages.length > 0 ? currentImages : undefined,
          history_run_ids: runs
            .filter((run) => run.status === 'completed' || run.status === 'rejected')
            .slice(-8)
            .map((run) => run.id),
        },
        (eventType, data) => {
          const ev = { ...(data as CopilotEvent), type: eventType as CopilotEvent['type'] }
          if (extractUiAction(ev)) {
            streamedActionCount += 1
            dispatchUiActionFromEvent(ev)
          }
          setStreamEvents((prev) => [...prev, ev])
        },
      )
      recordRun(run, streamedActionCount)
    } catch (err) {
      if (!overridePrompt && promptRef.current === '') {
        setPrompt(draft)
        setAttachments(currentImages)
      }
      setError(err)
    } finally {
      setPendingTurn(null)
      setRunning(false)
    }
  }

  async function onApproveInterrupt() {
    if (!activeRun?.pending_interrupt) return
    setRunning(true)
    setError(undefined)
    let streamedActionCount = 0
    try {
      const next = await resumeCopilotRun(
        activeRun.id,
        { checkpoint_id: activeRun.pending_interrupt.checkpoint_id },
        (eventType, data) => {
          const ev = { ...(data as CopilotEvent), type: eventType as CopilotEvent['type'] }
          if (extractUiAction(ev)) {
            streamedActionCount += 1
            dispatchUiActionFromEvent(ev)
          }
          setStreamEvents((prev) => [...prev, ev])
        },
      )
      recordRun(next, streamedActionCount)
    } catch (err) {
      setError(err)
      const refreshed = await listCopilotRuns().catch(() => [])
      const updated = refreshed?.find((run) => run.id === activeRun.id)
      if (updated) recordRun(updated, streamedActionCount)
    } finally {
      setRunning(false)
    }
  }

  async function onRejectInterrupt() {
    if (!activeRun?.pending_interrupt) return
    setRunning(true)
    setError(undefined)
    try {
      const next = await rejectCopilotRun(activeRun.id, {
        checkpoint_id: activeRun.pending_interrupt.checkpoint_id,
        note: 'user_rejected',
      })
      recordRun(next, 0)
    } catch (err) {
      setError(err)
    } finally {
      setRunning(false)
    }
  }

  const streamText = streamEvents
    .filter((ev) => ev.type === 'token')
    .map((ev) => ev.text ?? '')
    .join('')
  const streamActions = streamEvents
    .map(extractUiAction)
    .filter((act): act is NonNullable<typeof act> => act !== null)

  return (
    <div className="studio-director-shell" data-testid="ai-copilot-panel">
      <div className="studio-director-top">
        <div className="studio-director-badges">
          <StudioTag tone="success">{t('AI 导演就绪')}</StudioTag>
          {selectedSkillSlug === 'studio-autopilot' && (
            <StudioTag tone="success">{t('自动操盘开启')}</StudioTag>
          )}
          {mcps.map((m) => (
            <StudioTag key={m.id}>MCP: {m.server_code}</StudioTag>
          ))}
          <StudioButton
            size="small"
            disabled={running}
            onClick={() => {
              setHistoryOpen((open) => {
                const next = !open
                if (next) void refreshThreads()
                return next
              })
            }}
          >
            {threads.length > 0 ? `${t('历史对话')} (${threads.length})` : t('历史对话')}
          </StudioButton>
          {(runs.length > 0 || activeThreadId) && (
            <StudioButton
              size="small"
              disabled={running || !!activeRun?.pending_interrupt}
              onClick={() => {
                freshSessionRef.current = true
                sessionStorage.removeItem(storageKey)
                try {
                  localStorage.removeItem(threadStorageKey)
                } catch {
                  /* ignore storage errors */
                }
                setActiveThreadId(null)
                setRuns([])
                setPrompt('')
                setAttachments([])
                setPendingTurn(null)
                setStreamEvents([])
                setHistoryOpen(false)
                setError(undefined)
              }}
            >
              {t('新对话')}
            </StudioButton>
          )}
        </div>

        {historyOpen && (
          <div className="studio-director-history" data-testid="copilot-history-drawer">
            <StudioInput
              aria-label={t('搜索历史对话')}
              placeholder={t('搜索历史对话')}
              value={historySearch}
              onChange={setHistorySearch}
            />
            {threads.filter((th) => {
              const q = historySearch.trim().toLowerCase()
              return !q || th.title.toLowerCase().includes(q) || (th.last_prompt ?? '').toLowerCase().includes(q)
            }).length === 0 ? (
              <div className="studio-director-history-meta">{t('暂无历史对话')}</div>
            ) : (
              threads
                .filter((th) => {
                  const q = historySearch.trim().toLowerCase()
                  return !q || th.title.toLowerCase().includes(q) || (th.last_prompt ?? '').toLowerCase().includes(q)
                })
                .map((th) => (
                  <div
                    key={th.id}
                    className="studio-director-history-item"
                    data-active={th.id === activeThreadId}
                    onClick={() => {
                      if (renamingThreadId === th.id || confirmDeleteThreadId === th.id) return
                      void loadThread(th.id)
                    }}
                  >
                    {renamingThreadId === th.id ? (
                      <div className="studio-director-history-row" onClick={(e) => e.stopPropagation()}>
                        <StudioInput
                          aria-label={t('重命名对话')}
                          value={renameDraft}
                          onChange={setRenameDraft}
                        />
                        <StudioButton
                          size="small"
                          variant="primary"
                          onClick={() => {
                            const nextTitle = renameDraft.trim()
                            if (!nextTitle) return
                            void renameCopilotThread(th.id, nextTitle)
                              .then((updated) => {
                                threadsSeqRef.current += 1
                                setThreads((prev) => prev.map((item) => (item.id === updated.id ? updated : item)))
                                setRenamingThreadId(null)
                              })
                              .catch(setError)
                          }}
                        >
                          {t('保存')}
                        </StudioButton>
                        <StudioButton size="small" onClick={() => setRenamingThreadId(null)}>
                          {t('取消')}
                        </StudioButton>
                      </div>
                    ) : (
                      <>
                        <div className="studio-director-history-row">
                          <span className="studio-director-history-title" title={th.title}>
                            {th.title}
                          </span>
                          <div className="studio-director-history-actions" onClick={(e) => e.stopPropagation()}>
                            {confirmDeleteThreadId === th.id ? (
                              <>
                                <StudioButton
                                  size="small"
                                  variant="danger"
                                  onClick={() => {
                                    void deleteCopilotThread(th.id)
                                      .then(() => {
                                        threadsSeqRef.current += 1
                                        setThreads((prev) => prev.filter((item) => item.id !== th.id))
                                        setConfirmDeleteThreadId(null)
                                        if (activeThreadId === th.id) {
                                          setActiveThreadId(null)
                                          setRuns([])
                                          try {
                                            localStorage.removeItem(threadStorageKey)
                                          } catch {
                                            /* ignore */
                                          }
                                        }
                                      })
                                      .catch(setError)
                                  }}
                                >
                                  {t('确认删除')}
                                </StudioButton>
                                <StudioButton size="small" onClick={() => setConfirmDeleteThreadId(null)}>
                                  {t('取消')}
                                </StudioButton>
                              </>
                            ) : (
                              <>
                                <StudioButton
                                  size="small"
                                  onClick={() => {
                                    setRenamingThreadId(th.id)
                                    setRenameDraft(th.title)
                                  }}
                                >
                                  {t('重命名')}
                                </StudioButton>
                                <StudioButton
                                  size="small"
                                  variant="danger"
                                  onClick={() => setConfirmDeleteThreadId(th.id)}
                                >
                                  {t('删除')}
                                </StudioButton>
                              </>
                            )}
                          </div>
                        </div>
                        <div className="studio-director-history-meta studio-tabular">
                          {`${th.run_count} ${t('轮对话')}`}
                        </div>
                      </>
                    )}
                  </div>
                ))
            )}
          </div>
        )}

        <StudioField label={t('调用 @Skill 技能')}>
          {(p) => (
            <StudioSelect
              {...p}
              aria-label={t('调用 @Skill 技能')}
              value={selectedSkillSlug ?? ''}
              onChange={onSelectSkill}
              options={[
                { value: '', label: t('自由导演对话（不使用特定 Skill）') },
                ...orderedSkills.map((s) => ({ value: s.slug, label: `@${s.slug} · ${s.name}` })),
              ]}
            />
          )}
        </StudioField>

        {schemaFields.map((field) => (
          <StudioField key={field.key} label={field.label}>
            {(p) => (
              <StudioInput
                {...p}
                value={inputs[field.key] ?? ''}
                onChange={(val) => setInputs((prev) => ({ ...prev, [field.key]: val }))}
              />
            )}
          </StudioField>
        ))}
      </div>

      <div
        className="studio-scroll-panel studio-director-log"
        data-testid="copilot-output-log"
        role="log"
        aria-label={t('AI 导演')}
        tabIndex={0}
      >
        {runs.length === 0 && streamEvents.length === 0 && !pendingTurn && !running ? (
          <div className="studio-director-welcome">
            <div className="studio-director-welcome-title">
              {t('直接用自然语言告诉我你想做什么')}
            </div>
            <div className="studio-director-welcome-desc">
              {t('我可以自动帮你跳转工作台、填入提示词并开始生成，跨页面对话始终保留。')}
            </div>
            <div className="studio-director-starters">
              {QUICK_STARTERS.map((starter) => (
                <button
                  key={starter}
                  type="button"
                  className="studio-director-starter-btn"
                  disabled={running}
                  onClick={() => void onSend(starter)}
                >
                  {t(starter)}
                </button>
              ))}
            </div>
          </div>
        ) : (
          <div className="studio-director-messages">
            {runs.map((run) => {
              const runActions = (run.events_json ?? [])
                .map(extractUiAction)
                .filter((act): act is NonNullable<typeof act> => act !== null)
              const runImages = extractRunImages(run)
              const runUsage = extractRunTokenUsage(run)
              const runTotalTokens =
                runUsage?.total_tokens ??
                ((runUsage?.input_tokens ?? 0) + (runUsage?.output_tokens ?? 0))
              return (
                <div className="studio-director-turn" key={run.id}>
                  <div className="studio-director-bubble-user">
                    {runImages.length > 0 && (
                      <div className="studio-director-bubble-images">
                        {runImages.map((img, idx) => (
                          <a
                            key={`${run.id}-img-${idx}`}
                            href={resolveMediaUrl(img.url)}
                            target="_blank"
                            rel="noopener noreferrer"
                            title={img.name || t('附带图片')}
                          >
                            <img
                              className="studio-director-bubble-img"
                              src={resolveMediaUrl(img.url)}
                              alt={img.name || t('附带图片')}
                            />
                          </a>
                        ))}
                      </div>
                    )}
                    {run.prompt && <div>{run.prompt}</div>}
                  </div>
                  {(run.output_text || runActions.length > 0 || run.status === 'rejected') && (
                    <div className="studio-director-bubble-ai">
                      <div className="studio-director-role">{t('AI 导演')}</div>
                      {runActions.length > 0 && (
                        <div className="studio-director-action-chips">
                          {runActions.map((act, idx) => (
                            <StudioTag key={`${run.id}-act-${idx}`} tone="success">
                              {act.label}
                            </StudioTag>
                          ))}
                        </div>
                      )}
                      {run.output_text && <DirectorMarkdown text={run.output_text} />}
                      {run.status === 'rejected' && <StudioTag>{t('已取消执行')}</StudioTag>}
                      {runUsage && (
                        <div className="studio-director-usage-meta studio-tabular">
                          {`Token: ${t('输入')} ${runUsage.input_tokens ?? 0} / ${t('输出')} ${runUsage.output_tokens ?? 0}（${t('合计')} ${runTotalTokens}）`}
                        </div>
                      )}
                    </div>
                  )}
                </div>
              )
            })}
            {pendingTurn && (
              <div className="studio-director-turn">
                <div className="studio-director-bubble-user">
                  {pendingTurn.images.length > 0 && (
                    <div className="studio-director-bubble-images">
                      {pendingTurn.images.map((img, idx) => (
                        <img
                          key={`pending-img-${idx}`}
                          className="studio-director-bubble-img"
                          src={resolveMediaUrl(img.url)}
                          alt={img.name || t('附带图片')}
                        />
                      ))}
                    </div>
                  )}
                  {pendingTurn.prompt && <div>{pendingTurn.prompt}</div>}
                </div>
              </div>
            )}
            {(running || streamEvents.length > 0) && (
              <div className="studio-director-turn">
                <div className="studio-director-bubble-ai">
                  <div className="studio-director-role">{t('AI 导演')}</div>
                  {streamActions.length > 0 && (
                    <div className="studio-director-action-chips">
                      {streamActions.map((act, idx) => (
                        <StudioTag key={`stream-act-${idx}`} tone="success">
                          {act.label}
                        </StudioTag>
                      ))}
                    </div>
                  )}
                  {streamText ? (
                    <DirectorMarkdown text={streamText} />
                  ) : (
                    <span className="studio-director-thinking">{t('AI 导演思考中…')}</span>
                  )}
                </div>
              </div>
            )}
            <div ref={logEnd} />
          </div>
        )}
      </div>

      {activeRun?.pending_interrupt && (
        <StudioCard
          title={activeRun.pending_interrupt.title}
          eyebrow={activeRun.pending_interrupt.tool_name}
        >
          <div className="studio-form-stack" data-testid="copilot-interrupt-card">
            <Alert
              type="warning"
              showIcon
              title={t('写入/批量算力操作需人工确认')}
              description={activeRun.pending_interrupt.summary}
            />
            <div style={{ display: 'flex', gap: 8, justifyContent: 'flex-end' }}>
              <StudioButton size="small" disabled={running} onClick={() => void onRejectInterrupt()}>
                {t('拒绝执行')}
              </StudioButton>
              <StudioButton
                size="small"
                variant="primary"
                disabled={running}
                onClick={() => void onApproveInterrupt()}
              >
                {t('确认执行')}
              </StudioButton>
            </div>
          </div>
        </StudioCard>
      )}

      {error !== undefined && <StudioError error={error} />}

      <div
        className={dragActive ? 'studio-director-composer studio-director-composer-drag' : 'studio-director-composer'}
        onKeyDown={(e) => {
          if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
            e.preventDefault()
            void onSend()
          }
        }}
        onPaste={(e) => {
          const files = e.clipboardData?.files
          if (files && files.length > 0) {
            const hasImage = Array.from(files).some(
              (f) => f.type.startsWith('image/') || IMAGE_NAME_RE.test(f.name),
            )
            if (hasImage) {
              e.preventDefault()
              void addImageFiles(files)
            }
          }
        }}
        onDragOver={(e) => {
          const types = e.dataTransfer?.types
          if (types && (Array.from(types).includes('Files') || Array.from(types).includes(STUDIO_ASSET_DRAG_MIME))) {
            e.preventDefault()
            setDragActive(true)
          }
        }}
        onDragLeave={() => setDragActive(false)}
        onDrop={(e) => {
          e.preventDefault()
          setDragActive(false)
          const rawAsset = e.dataTransfer?.getData(STUDIO_ASSET_DRAG_MIME)
          if (rawAsset) {
            try {
              const asset = JSON.parse(rawAsset) as StudioAssetItem
              if (asset?.media_url) {
                if (attachments.length >= MAX_COPILOT_IMAGES) {
                  setError(new Error(t('单次对话最多附带 4 张图片')))
                  return
                }
                setAttachments((prev) =>
                  prev.some((item) => item.url === asset.media_url)
                    ? prev
                    : [...prev, { url: asset.media_url, name: asset.name }],
                )
              }
            } catch {
              /* ignore malformed dragged asset payload */
            }
            return
          }
          if (e.dataTransfer?.files?.length) {
            void addImageFiles(e.dataTransfer.files)
          }
        }}
      >
        <input
          ref={fileInputRef}
          data-testid="copilot-image-input"
          type="file"
          accept="image/png,image/jpeg,image/webp,image/gif"
          multiple
          hidden
          onChange={(e) => {
            if (e.target.files?.length) {
              void addImageFiles(e.target.files)
            }
            e.currentTarget.value = ''
          }}
        />
        {(attachments.length > 0 || uploadingImages) && (
          <div className="studio-director-attachments" data-testid="copilot-attachments">
            {attachments.map((img, idx) => (
              <div className="studio-director-attach-item" key={img.url}>
                <img src={resolveMediaUrl(img.url)} alt={img.name || t('附带图片')} />
                <button
                  type="button"
                  className="studio-director-attach-remove"
                  aria-label={t('移除图片')}
                  onClick={() =>
                    setAttachments((prev) => prev.filter((_, itemIdx) => itemIdx !== idx))
                  }
                >
                  ×
                </button>
              </div>
            ))}
            {uploadingImages && (
              <span className="studio-director-thinking">{t('上传图片中…')}</span>
            )}
          </div>
        )}
        <StudioField label={runs.length ? t('回复 AI 导演') : t('导演指令')}>
          {(p) => (
            <StudioTextArea
              {...p}
              value={prompt}
              onChange={setPrompt}
              rows={2}
              placeholder={t('输入创作要求、分镜拆解指令或批量修改要求…')}
            />
          )}
        </StudioField>

        <div className="studio-director-actions">
          <StudioButton
            size="small"
            disabled={running || uploadingImages || attachments.length >= MAX_COPILOT_IMAGES}
            onClick={() => fileInputRef.current?.click()}
          >
            {attachments.length > 0
              ? `${t('上传图片')} (${attachments.length}/${MAX_COPILOT_IMAGES})`
              : t('上传图片')}
          </StudioButton>
          <StudioButton
            variant="primary"
            disabled={
              running ||
              uploadingImages ||
              !!activeRun?.pending_interrupt ||
              (!prompt.trim() && attachments.length === 0 && (!selectedSkillSlug || runs.length > 0))
            }
            onClick={() => void onSend()}
          >
            {running ? t('AI 导演思考中…') : t('发送给 AI 导演')}
          </StudioButton>
        </div>
      </div>
    </div>
  )
}
