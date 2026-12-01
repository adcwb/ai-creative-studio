import { useEffect, useMemo, useState } from 'react'
import { StudioButton } from '../design-system/components/StudioButton'
import { StudioEmpty } from '../design-system/components/StudioEmpty'
import { StudioSelect } from '../design-system/components/StudioSelect'
import { StudioTag } from '../design-system/components/StudioTag'
import { useI18n } from '../i18n'
import { listPublicSlots, type ResolvedSlotView } from '../services/catalog'

export function CapabilityInspector({ studioDomain }: { studioDomain: string }) {
  const { t } = useI18n()
  const [slots, setSlots] = useState<ResolvedSlotView[]>([])
  const [selectedSlotCode, setSelectedSlotCode] = useState('')
  const [selectedAspect, setSelectedAspect] = useState('')
  const [selectedRes, setSelectedRes] = useState('')
  const [loaded, setLoaded] = useState(false)

  useEffect(() => {
    let active = true
    listPublicSlots()
      .then((items) => {
        if (!active) return
        setSlots(items ?? [])
        const domainMatch =
          items.find((s) => s.binding.slot_code.startsWith(studioDomain)) ?? items[0]
        if (domainMatch) {
          setSelectedSlotCode(domainMatch.binding.slot_code)
          const spec = domainMatch.primary?.capability_spec
          setSelectedAspect(spec?.aspectRatios?.[0] ?? '')
          setSelectedRes(spec?.resolutions?.[0] ?? '')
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

  const activeSlot = useMemo(
    () => slots.find((s) => s.binding.slot_code === selectedSlotCode) ?? slots[0] ?? null,
    [selectedSlotCode, slots],
  )
  const spec = activeSlot?.primary?.capability_spec

  if (loaded && slots.length === 0) {
    return (
      <StudioEmpty
        icon="settings"
        title={t('参数检查器')}
        description={t('选中画布节点或时间轴片段后，在此动态调整模型能力参数。')}
      />
    )
  }

  return (
    <div
      data-testid="capability-inspector"
      style={{ display: 'flex', flexDirection: 'column', gap: 12 }}
    >
      <div>
        <div style={{ fontSize: 12, color: 'var(--studio-muted)', marginBottom: 6 }}>
          {t('当前业务槽位')}
        </div>
        <StudioSelect
          value={activeSlot?.binding.slot_code ?? ''}
          aria-label={t('当前业务槽位')}
          options={slots.map((s) => ({
            label: `${s.binding.display_name} (${s.model_code ?? s.binding.slot_code})`,
            value: s.binding.slot_code,
          }))}
          onChange={(code) => {
            setSelectedSlotCode(code)
            const next = slots.find((s) => s.binding.slot_code === code)?.primary?.capability_spec
            setSelectedAspect(next?.aspectRatios?.[0] ?? '')
            setSelectedRes(next?.resolutions?.[0] ?? '')
          }}
        />
      </div>

      {activeSlot && (
        <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
          <StudioTag tone="success">{activeSlot.provider_code || 'gateway'}</StudioTag>
          <StudioTag>{activeSlot.model_code || activeSlot.binding.modality}</StudioTag>
        </div>
      )}

      {spec?.aspectRatios && spec.aspectRatios.length > 0 && (
        <div>
          <div style={{ fontSize: 12, color: 'var(--studio-muted)', marginBottom: 6 }}>
            {t('可用画幅比例 (Schema 白名单)')}
          </div>
          <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
            {spec.aspectRatios.map((ratio) => (
              <StudioButton
                key={ratio}
                size="small"
                variant={selectedAspect === ratio ? 'primary' : 'default'}
                active={selectedAspect === ratio}
                onClick={() => setSelectedAspect(ratio)}
              >
                {ratio}
              </StudioButton>
            ))}
          </div>
        </div>
      )}

      {spec?.resolutions && spec.resolutions.length > 0 && (
        <div>
          <div style={{ fontSize: 12, color: 'var(--studio-muted)', marginBottom: 6 }}>
            {t('输出分辨率规格')}
          </div>
          <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
            {spec.resolutions.map((res) => (
              <StudioButton
                key={res}
                size="small"
                variant={selectedRes === res ? 'primary' : 'default'}
                active={selectedRes === res}
                onClick={() => setSelectedRes(res)}
              >
                {res}
              </StudioButton>
            ))}
          </div>
        </div>
      )}

      {spec && (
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
      )}
    </div>
  )
}
