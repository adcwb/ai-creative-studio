import { useEffect, useMemo, useState } from 'react'
import { Link, useInRouterContext } from 'react-router-dom'
import { StudioButton } from '../design-system/components/StudioButton'
import { StudioEmpty } from '../design-system/components/StudioEmpty'
import { StudioSegmented } from '../design-system/components/StudioSegmented'
import { StudioSelect } from '../design-system/components/StudioSelect'
import { StudioTag } from '../design-system/components/StudioTag'
import { useI18n } from '../i18n'
import { canOpenAdminConsole } from '../permissions'
import { listPublicSlots, type ResolvedSlotView } from '../services/catalog'
import { useSessionStore } from '../stores/session'
import { useShellStore } from '../stores/shell'

const DOMAIN_SLOT_PREFIXES: Record<string, string[]> = {
  editor: ['editor', 'video', 'drama', 'audio'],
  drama: ['drama', 'storyboard', 'video', 'image'],
  canvas: ['canvas', 'image'],
  image: ['image', 'canvas'],
  video: ['video', 'drama'],
  audio: ['audio', 'voice', 'tts', 'asr'],
  avatar: ['avatar', 'video'],
  home: ['image', 'video', 'copilot'],
}

function matchesStudioDomain(slot: ResolvedSlotView, studioDomain: string): boolean {
  const code = slot.binding.slot_code.toLowerCase()
  const prefixes = DOMAIN_SLOT_PREFIXES[studioDomain] ?? [studioDomain]
  return prefixes.some((p) => code.startsWith(p) || code.includes(`.${p}`) || slot.binding.modality.startsWith(p))
}

function resolvePreferredSlot(items: ResolvedSlotView[], studioDomain: string): ResolvedSlotView | undefined {
  const prefixes = DOMAIN_SLOT_PREFIXES[studioDomain] ?? [studioDomain]
  for (const prefix of prefixes) {
    const exact = items.find((s) => s.binding.slot_code.toLowerCase().startsWith(prefix))
    if (exact) return exact
  }
  return items.find((s) => matchesStudioDomain(s, studioDomain)) ?? items[0]
}

function formatDurationCompact(ms: number): string {
  const totalSec = Math.max(0, Math.floor(ms / 1000))
  const min = Math.floor(totalSec / 60)
  const sec = totalSec % 60
  return `${String(min).padStart(2, '0')}:${String(sec).padStart(2, '0')}`
}

export function CapabilityInspector({ studioDomain }: { studioDomain: string }) {
  const { t } = useI18n()
  const inRouter = useInRouterContext()
  const session = useSessionStore((s) => s.session)
  const editorContext = useShellStore((s) => s.editorContext)
  const selectedSpecPreset = useShellStore((s) => s.selectedSpecPreset)
  const setSelectedSpecPreset = useShellStore((s) => s.setSelectedSpecPreset)

  const [slots, setSlots] = useState<ResolvedSlotView[]>([])
  const [slotScope, setSlotScope] = useState<'domain' | 'all'>('domain')
  const [selectedSlotCode, setSelectedSlotCode] = useState('')
  const [selectedAspect, setSelectedAspect] = useState('')
  const [selectedRes, setSelectedRes] = useState('')
  const [selectedDur, setSelectedDur] = useState<number | undefined>(undefined)
  const [copiedSpec, setCopiedSpec] = useState(false)
  const [loaded, setLoaded] = useState(false)

  useEffect(() => {
    let active = true
    listPublicSlots()
      .then((items) => {
        if (!active) return
        const safeItems = items ?? []
        setSlots(safeItems)
        const domainMatch = resolvePreferredSlot(safeItems, studioDomain)
        if (domainMatch) {
          setSelectedSlotCode(domainMatch.binding.slot_code)
          const spec = domainMatch.primary?.capability_spec
          const ratio = spec?.aspectRatios?.[0] ?? ''
          const res = spec?.resolutions?.[0] ?? ''
          const dur = spec?.durations?.[0]
          setSelectedAspect(ratio)
          setSelectedRes(res)
          setSelectedDur(dur)
        }
        setLoaded(true)
      })
      .catch(() => {
        if (active) setLoaded(true)
      })
    return () => {
      active = false
    }
  }, [studioDomain])

  const effectiveSlotCode = useMemo(
    () =>
      selectedSpecPreset.slotCode &&
      slots.some((s) => s.binding.slot_code === selectedSpecPreset.slotCode)
        ? selectedSpecPreset.slotCode
        : selectedSlotCode,
    [selectedSlotCode, selectedSpecPreset.slotCode, slots],
  )
  const effectiveAspect = selectedSpecPreset.aspectRatio || selectedAspect
  const effectiveRes = selectedSpecPreset.resolution || selectedRes

  const domainSlots = useMemo(
    () => slots.filter((s) => matchesStudioDomain(s, studioDomain)),
    [slots, studioDomain],
  )

  const visibleSlots = useMemo(
    () => (slotScope === 'domain' && domainSlots.length > 0 ? domainSlots : slots),
    [domainSlots, slotScope, slots],
  )

  const activeSlot = useMemo(
    () =>
      visibleSlots.find((s) => s.binding.slot_code === effectiveSlotCode) ??
      slots.find((s) => s.binding.slot_code === effectiveSlotCode) ??
      visibleSlots[0] ??
      slots[0] ??
      null,
    [effectiveSlotCode, slots, visibleSlots],
  )
  const spec = activeSlot?.primary?.capability_spec
  const candidateCount =
    (activeSlot?.candidates?.length ?? 0) ||
    (activeSlot?.binding.candidate_capability_ids?.length ?? 0)
  const hasFallback = Boolean(activeSlot?.fallback || activeSlot?.binding.fallback_capability_id)

  const handleCopySpec = async () => {
    if (!activeSlot) return
    const payload = JSON.stringify(
      {
        slot_code: activeSlot.binding.slot_code,
        provider: activeSlot.provider_code,
        model: activeSlot.model_code,
        selected_preset: {
          aspectRatio: effectiveAspect || undefined,
          resolution: effectiveRes || undefined,
          durationSec: selectedDur,
        },
        capability_spec: spec ?? {},
      },
      null,
      2,
    )
    try {
      await navigator.clipboard?.writeText(payload)
      setCopiedSpec(true)
      window.setTimeout(() => setCopiedSpec(false), 1800)
    } catch {
      setCopiedSpec(false)
    }
  }

  if (loaded && slots.length === 0 && !(studioDomain === 'editor' && editorContext)) {
    return (
      <StudioEmpty
        icon="settings"
        title={t('参数检查器')}
        description={t('选中画布节点或时间轴片段后，在此动态调整模型能力参数。')}
      />
    )
  }

  const editorExportReady =
    editorContext !== null &&
    editorContext.renderableVideoClips > 0 &&
    editorContext.legacyMediaClips === 0

  return (
    <div
      data-testid="capability-inspector"
      className="studio-cap-inspector"
    >
      {studioDomain === 'editor' && editorContext && (
        <section className="studio-inspector-card" data-testid="inspector-editor-context">
          <div className="studio-inspector-card-head">
            <span className="studio-inspector-section-title">{t('当前剪辑工程上下文')}</span>
            <StudioTag tone={editorExportReady ? 'success' : 'warning'}>
              {editorExportReady
                ? t('可渲染导出')
                : editorContext.legacyMediaClips > 0
                  ? t('含旧版不可解码媒体')
                  : t('待补充主轨画面')}
            </StudioTag>
          </div>
          <div className="studio-inspector-project-title">{editorContext.title}</div>
          <dl className="studio-inspector-kv-grid">
            <div>
              <dt>{t('画布规格')}</dt>
              <dd className="studio-tabular">
                {editorContext.width}×{editorContext.height} · {editorContext.fps}fps
              </dd>
            </div>
            <div>
              <dt>{t('时间轴总长')}</dt>
              <dd className="studio-tabular">
                {formatDurationCompact(editorContext.playheadMs)} / {formatDurationCompact(editorContext.totalMs)}
              </dd>
            </div>
            <div>
              <dt>{t('轨道 / 片段')}</dt>
              <dd className="studio-tabular">
                {editorContext.trackCount} / {editorContext.clipCount}
              </dd>
            </div>
            <div>
              <dt>{t('BGM 闪避增益')}</dt>
              <dd className="studio-tabular">
                {editorContext.duckingEnabled
                  ? `${Math.round(editorContext.bgmGain * 100)}%${editorContext.ducked ? ` (${t('闪避中')})` : ''}`
                  : t('已关闭')}
              </dd>
            </div>
          </dl>
          {editorContext.selectedClip && (
            <div className="studio-inspector-subcard">
              <div className="studio-inspector-subcard-head">
                <strong>{editorContext.selectedClip.label}</strong>
                <StudioTag>{editorContext.selectedClip.trackKind}</StudioTag>
              </div>
              <div className="studio-tabular" style={{ fontSize: 11.5, color: 'var(--studio-muted)' }}>
                {`${editorContext.selectedClip.trackName} · ${editorContext.selectedClip.startMs}–${editorContext.selectedClip.startMs + editorContext.selectedClip.durationMs}ms · ${Math.round(editorContext.selectedClip.volume * 100)}%`}
              </div>
            </div>
          )}
        </section>
      )}

      {slots.length > 0 && (
        <section className="studio-inspector-card">
          <div className="studio-inspector-card-head">
            <span className="studio-inspector-section-title">{t('当前业务槽位')}</span>
            {domainSlots.length > 0 && domainSlots.length < slots.length && (
              <StudioSegmented<'domain' | 'all'>
                size="small"
                aria-label={t('槽位过滤范围')}
                value={slotScope}
                onChange={(next) => {
                  setSlotScope(next)
                  if (next === 'domain' && !matchesStudioDomain(activeSlot, studioDomain)) {
                    const preferred = resolvePreferredSlot(domainSlots, studioDomain)
                    if (preferred) setSelectedSlotCode(preferred.binding.slot_code)
                  }
                }}
                options={[
                  { label: `${t('当前域')} (${domainSlots.length})`, value: 'domain' },
                  { label: `${t('全部')} (${slots.length})`, value: 'all' },
                ]}
              />
            )}
          </div>

          <StudioSelect
            value={activeSlot?.binding.slot_code ?? ''}
            aria-label={t('当前业务槽位')}
            options={visibleSlots.map((s) => ({
              label: `${s.binding.display_name} (${s.model_code ?? s.binding.slot_code})`,
              value: s.binding.slot_code,
            }))}
            onChange={(code) => {
              setSelectedSlotCode(code)
              const next = slots.find((s) => s.binding.slot_code === code)?.primary?.capability_spec
              const nextAspect = next?.aspectRatios?.[0] ?? ''
              const nextRes = next?.resolutions?.[0] ?? ''
              setSelectedAspect(nextAspect)
              setSelectedRes(nextRes)
              setSelectedDur(next?.durations?.[0])
              setSelectedSpecPreset({ slotCode: code, aspectRatio: nextAspect, resolution: nextRes })
            }}
          />

          {activeSlot && (
            <>
              <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                <StudioTag tone="success">{activeSlot.provider_code || 'gateway'}</StudioTag>
                <StudioTag>{activeSlot.model_code || activeSlot.binding.modality}</StudioTag>
                {hasFallback && <StudioTag tone="warning">{t('已配容灾回退')}</StudioTag>}
              </div>

              <dl className="studio-inspector-kv-grid">
                <div>
                  <dt>{t('能力模态')}</dt>
                  <dd className="studio-tabular">{activeSlot.binding.modality}</dd>
                </div>
                <div>
                  <dt>{t('候选回退模型')}</dt>
                  <dd className="studio-tabular">{candidateCount}</dd>
                </div>
                {typeof spec?.maxPromptChars === 'number' && (
                  <div>
                    <dt>{t('提示词上限')}</dt>
                    <dd className="studio-tabular">{spec.maxPromptChars}</dd>
                  </div>
                )}
                {typeof spec?.maxReferenceImages === 'number' && (
                  <div>
                    <dt>{t('参考图上限')}</dt>
                    <dd className="studio-tabular">{spec.maxReferenceImages}</dd>
                  </div>
                )}
              </dl>
            </>
          )}
        </section>
      )}

      {spec?.aspectRatios && spec.aspectRatios.length > 0 && (
        <section className="studio-inspector-card">
          <div className="studio-inspector-section-title" style={{ marginBottom: 6 }}>
            {t('可用画幅比例 (Schema 白名单)')}
          </div>
          <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
            {spec.aspectRatios.map((ratio) => (
              <StudioButton
                key={ratio}
                size="small"
                variant={effectiveAspect === ratio ? 'primary' : 'default'}
                active={effectiveAspect === ratio}
                onClick={() => {
                  setSelectedAspect(ratio)
                  setSelectedSpecPreset({ aspectRatio: ratio })
                }}
              >
                {ratio}
              </StudioButton>
            ))}
          </div>
        </section>
      )}

      {spec?.resolutions && spec.resolutions.length > 0 && (
        <section className="studio-inspector-card">
          <div className="studio-inspector-section-title" style={{ marginBottom: 6 }}>
            {t('输出分辨率规格')}
          </div>
          <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
            {spec.resolutions.map((res) => (
              <StudioButton
                key={res}
                size="small"
                variant={effectiveRes === res ? 'primary' : 'default'}
                active={effectiveRes === res}
                onClick={() => {
                  setSelectedRes(res)
                  setSelectedSpecPreset({ resolution: res })
                }}
              >
                {res}
              </StudioButton>
            ))}
          </div>
        </section>
      )}

      {spec?.durations && spec.durations.length > 0 && (
        <section className="studio-inspector-card">
          <div className="studio-inspector-section-title" style={{ marginBottom: 6 }}>
            {t('支持生成时长 (秒)')}
          </div>
          <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
            {spec.durations.map((dur) => (
              <StudioButton
                key={dur}
                size="small"
                variant={selectedDur === dur ? 'primary' : 'default'}
                active={selectedDur === dur}
                onClick={() => {
                  setSelectedDur(dur)
                  setSelectedSpecPreset({ durationSec: dur })
                }}
              >
                {`${dur}s`}
              </StudioButton>
            ))}
          </div>
        </section>
      )}

      {spec && (
        <section className="studio-inspector-card">
          <div className="studio-inspector-card-head">
            <span className="studio-inspector-section-title">{t('能力边界与合规约束')}</span>
            {(selectedSpecPreset.aspectRatio || selectedSpecPreset.resolution) && (
              <span className="studio-tabular" style={{ fontSize: 11, color: 'var(--studio-accent)' }}>
                {[selectedSpecPreset.aspectRatio, selectedSpecPreset.resolution, selectedSpecPreset.durationSec ? `${selectedSpecPreset.durationSec}s` : '']
                  .filter(Boolean)
                  .join(' · ')}
              </span>
            )}
          </div>
          <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
            {typeof spec.maxReferenceImages === 'number' && (
              <StudioTag tone="warning">
                {`${t('参考图上限')}: ${spec.maxReferenceImages}`}
              </StudioTag>
            )}
            {spec.supportsInpaintMask && (
              <StudioTag tone="success">{t('支持蒙版局部重绘')}</StudioTag>
            )}
            {spec.supportsFirstLastFrame && (
              <StudioTag tone="success">{t('支持首尾帧控制')}</StudioTag>
            )}
            {spec.supportsStreaming && (
              <StudioTag tone="success">{t('支持流式输出')}</StudioTag>
            )}
            {spec.supportsToolCalling && (
              <StudioTag tone="success">{t('支持工具调用')}</StudioTag>
            )}
            {typeof spec.maxPromptChars === 'number' && (
              <StudioTag>{`${t('提示词上限')}: ${spec.maxPromptChars}`}</StudioTag>
            )}
          </div>
        </section>
      )}

      {activeSlot && (
        <section className="studio-inspector-card">
          <div className="studio-inspector-card-head">
            <StudioButton
              size="small"
              data-testid="copy-capability-spec-btn"
              onClick={() => void handleCopySpec()}
            >
              {copiedSpec ? t('已复制规格 JSON') : t('复制规格 JSON')}
            </StudioButton>
            {inRouter && canOpenAdminConsole(session) && (
              <Link to="/admin/catalog/slots" style={{ fontSize: 12 }}>
                {t('调整槽位绑定 →')}
              </Link>
            )}
          </div>
          <details className="studio-inspector-raw-json">
            <summary>{t('查看原始 Capability Schema JSON')}</summary>
            <pre>{JSON.stringify(spec ?? {}, null, 2)}</pre>
          </details>
        </section>
      )}
    </div>
  )
}
