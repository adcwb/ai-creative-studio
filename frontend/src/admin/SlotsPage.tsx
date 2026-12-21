import { Alert, Select, Table } from 'antd'
import { useCallback, useMemo, useState } from 'react'
import { StudioButton } from '../design-system/components/StudioButton'
import { StudioCard } from '../design-system/components/StudioCard'
import { StudioError } from '../design-system/components/StudioError'
import { StudioSelect } from '../design-system/components/StudioSelect'
import { StudioSkeleton } from '../design-system/components/StudioSkeleton'
import { StudioTag } from '../design-system/components/StudioTag'
import { useLoad } from '../hooks/useLoad'
import { useI18n } from '../i18n'
import {
  listAdminSlots,
  listModels,
  updateSlotBinding,
  type ModelCapability,
  type ResolvedSlotView,
} from '../services/catalog'

export function SlotsPage() {
  const { t } = useI18n()
  const loadAll = useCallback(async () => {
    const [slots, models] = await Promise.all([listAdminSlots(), listModels()])
    return { slots, models }
  }, [])
  const { data, error, loading, reload } = useLoad(loadAll)

  const [busySlot, setBusySlot] = useState<string | null>(null)
  const [actionError, setActionError] = useState<unknown>(undefined)
  const [notice, setNotice] = useState('')

  const capsByModality = useMemo(() => {
    const map = new Map<string, Array<{ value: string; label: string }>>()
    for (const m of data?.models ?? []) {
      for (const c of m.capabilities) {
        const list = map.get(c.modality) ?? []
        list.push({ value: c.id, label: `${m.display_name} (${m.model_code})` })
        map.set(c.modality, list)
      }
    }
    return map
  }, [data?.models])

  async function saveSlot(
    row: ResolvedSlotView,
    patch: {
      primary?: string
      candidates?: string[]
      fallback?: string
    },
  ) {
    setBusySlot(row.binding.slot_code)
    setActionError(undefined)
    setNotice('')
    try {
      const nextPrimary =
        patch.primary !== undefined ? patch.primary || null : (row.binding.primary_capability_id ?? null)
      const nextCandidates = patch.candidates ?? row.binding.candidate_capability_ids ?? []
      const nextFallback =
        patch.fallback !== undefined ? patch.fallback || null : (row.binding.fallback_capability_id ?? null)
      await updateSlotBinding(row.binding.slot_code, {
        primary_capability_id: nextPrimary,
        candidate_capability_ids: nextCandidates,
        fallback_capability_id: nextFallback,
      })
      setNotice(`${row.binding.slot_code}: ${t('槽位热切换已生效')}`)
      await reload()
    } catch (err) {
      setActionError(err)
    } finally {
      setBusySlot(null)
    }
  }

  function capabilityOptionsFor(row: ResolvedSlotView, includeEmptyLabel?: string) {
    const specific: Array<{ value: string; label: string }> = [
      ...(capsByModality.get(row.binding.modality) ?? []),
    ]
    const fallbackCap: ModelCapability | null | undefined = row.primary
    if (fallbackCap && !specific.some((o) => o.value === fallbackCap.id)) {
      specific.push({ value: fallbackCap.id, label: fallbackCap.id })
    }
    if (includeEmptyLabel) {
      return [{ value: '', label: includeEmptyLabel }, ...specific]
    }
    return specific
  }

  return (
    <div className="studio-admin-grid" style={{ maxWidth: 1400, margin: '0 auto' }}>
      <header className="studio-page-header">
        <div>
          <h1>{t('业务槽位路由绑定')}</h1>
          <p>{t('将语义业务槽位热绑定至具体模型能力，切换底层供应商或权重对创作端与任务队列零停机生效。')}</p>
        </div>
        <StudioButton onClick={reload}>{t('刷新')}</StudioButton>
      </header>

      {error !== undefined && <StudioError error={error} />}
      {actionError !== undefined && <StudioError error={actionError} />}
      {notice && <Alert type="success" showIcon title={notice} />}
      {loading && !data && <StudioSkeleton shape="card" rows={5} />}

      {data && (
        <StudioCard title={t('语义业务槽位清单')} eyebrow={`${data.slots.length}`}>
          <div
            tabIndex={0}
            role="region"
            aria-label={t('语义业务槽位清单')}
            className="studio-table-scroll"
          >
            <Table<ResolvedSlotView>
              rowKey={(r) => r.binding.slot_code}
              size="small"
              pagination={false}
              scroll={{ x: 1060 }}
              dataSource={data.slots}
              columns={[
                {
                  title: t('槽位编码'),
                  key: 'code',
                  width: 190,
                  fixed: 'left',
                  render: (_, r) => <code className="studio-tabular studio-slot-code">{r.binding.slot_code}</code>,
                },
                {
                  title: t('业务用途'),
                  key: 'name',
                  width: 150,
                  render: (_, r) => (
                    <div style={{ display: 'flex', alignItems: 'center', gap: 6, flexWrap: 'wrap' }}>
                      <span>{r.binding.display_name}</span>
                      {r.async_supported === false && <StudioTag tone="warning">{t('异步任务不可用')}</StudioTag>}
                    </div>
                  ),
                },
                {
                  title: t('模态'),
                  key: 'modality',
                  width: 110,
                  render: (_, r) => <StudioTag>{r.binding.modality}</StudioTag>,
                },
                {
                  title: t('主模型能力绑定'),
                  key: 'primary',
                  width: 210,
                  render: (_, r) => (
                    <StudioSelect
                      aria-label={r.binding.slot_code}
                      popupMatchSelectWidth={false}
                      value={r.binding.primary_capability_id ?? ''}
                      disabled={busySlot === r.binding.slot_code}
                      options={capabilityOptionsFor(r, t('未绑定（留空）'))}
                      onChange={(next) => void saveSlot(r, { primary: next })}
                    />
                  ),
                },
                {
                  title: t('候选切换能力（多选）'),
                  key: 'candidates',
                  width: 210,
                  render: (_, r) => (
                    <Select<string[]>
                      mode="multiple"
                      popupMatchSelectWidth={false}
                      maxTagCount="responsive"
                      style={{ width: '100%' }}
                      value={r.binding.candidate_capability_ids ?? []}
                      disabled={busySlot === r.binding.slot_code}
                      options={capabilityOptionsFor(r)}
                      onChange={(next) => void saveSlot(r, { candidates: next })}
                    />
                  ),
                },
                {
                  title: t('降级备选能力'),
                  key: 'fallback',
                  width: 190,
                  render: (_, r) => (
                    <StudioSelect
                      aria-label={`${r.binding.slot_code}-fallback`}
                      popupMatchSelectWidth={false}
                      value={r.binding.fallback_capability_id ?? ''}
                      disabled={busySlot === r.binding.slot_code}
                      options={capabilityOptionsFor(r, t('无降级备选'))}
                      onChange={(next) => void saveSlot(r, { fallback: next })}
                    />
                  ),
                },
              ]}
            />
          </div>
        </StudioCard>
      )}
    </div>
  )
}
