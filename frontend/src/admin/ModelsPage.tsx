import { Alert, Checkbox, Table } from 'antd'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { StudioButton } from '../design-system/components/StudioButton'
import { StudioCard } from '../design-system/components/StudioCard'
import { StudioDialog } from '../design-system/components/StudioDialog'
import { StudioError } from '../design-system/components/StudioError'
import { StudioField } from '../design-system/components/StudioField'
import { StudioInput } from '../design-system/components/StudioInput'
import { StudioSelect } from '../design-system/components/StudioSelect'
import { StudioSkeleton } from '../design-system/components/StudioSkeleton'
import { StudioTag } from '../design-system/components/StudioTag'
import { useLoad } from '../hooks/useLoad'
import { useI18n } from '../i18n'
import {
  createModel,
  discoverProviderModels,
  listModels,
  listProviders,
  syncProviderModels,
  updateModel,
  upsertCapability,
  type ModelItem,
  type ModelModality,
  type ProviderItem,
  type UpstreamModelItem,
} from '../services/catalog'

export function ModelsPage() {
  const { t } = useI18n()
  const loadAll = useCallback(async () => {
    const [models, providers] = await Promise.all([listModels(), listProviders()])
    return { models, providers }
  }, [])
  const { data, error, loading, reload } = useLoad(loadAll)

  const [createOpen, setCreateOpen] = useState(false)
  const [providerID, setProviderID] = useState('')
  const [modelCode, setModelCode] = useState('')
  const [displayName, setDisplayName] = useState('')
  const [upstreamModels, setUpstreamModels] = useState<UpstreamModelItem[]>([])
  const [upstreamLoading, setUpstreamLoading] = useState(false)
  const [upstreamError, setUpstreamError] = useState<string | null>(null)
  const [selectedUpstreamID, setSelectedUpstreamID] = useState('')
  const discoverSeqRef = useRef(0)

  const [capTargetModel, setCapTargetModel] = useState<ModelItem | null>(null)
  const [modality, setModality] = useState<ModelModality>('image_generation')
  const [aspectRatios, setAspectRatios] = useState('1:1, 16:9, 9:16')
  const [resolutions, setResolutions] = useState('1K, 2K')
  const [durationsText, setDurationsText] = useState('')
  const [maxRefs, setMaxRefs] = useState('4')
  const [maxPromptChars, setMaxPromptChars] = useState('4000')
  const [requiredEngine, setRequiredEngine] = useState('')
  const [supportsInpaint, setSupportsInpaint] = useState(false)
  const [supportsFirstLastFrame, setSupportsFirstLastFrame] = useState(false)
  const [supportsStreaming, setSupportsStreaming] = useState(false)
  const [supportsToolCalling, setSupportsToolCalling] = useState(false)
  const [capEnabled, setCapEnabled] = useState(true)
  const [busy, setBusy] = useState(false)
  const [actionError, setActionError] = useState<unknown>(undefined)
  const [syncOpen, setSyncOpen] = useState(false)
  const [syncProviderID, setSyncProviderID] = useState('')
  const [syncNotice, setSyncNotice] = useState('')

  const loadUpstreamModels = useCallback(async (targetProviderID: string) => {
    const seq = ++discoverSeqRef.current
    if (!targetProviderID) {
      setUpstreamModels([])
      setUpstreamError(null)
      setUpstreamLoading(false)
      return
    }
    setUpstreamLoading(true)
    setUpstreamError(null)
    try {
      const items = await discoverProviderModels(targetProviderID)
      if (discoverSeqRef.current !== seq) return
      setUpstreamModels(items)
    } catch (err) {
      if (discoverSeqRef.current !== seq) return
      setUpstreamModels([])
      setUpstreamError(err instanceof Error ? err.message : String(err))
    } finally {
      if (discoverSeqRef.current === seq) {
        setUpstreamLoading(false)
      }
    }
  }, [])

  useEffect(() => {
    if (!createOpen) {
      discoverSeqRef.current++
      setUpstreamModels([])
      setUpstreamError(null)
      setUpstreamLoading(false)
      setSelectedUpstreamID('')
      return
    }
    if (providerID) {
      void loadUpstreamModels(providerID)
    } else {
      setUpstreamModels([])
      setUpstreamError(null)
    }
  }, [createOpen, providerID, loadUpstreamModels])

  const providerByID = useMemo(() => {
    const map = new Map<string, ProviderItem>()
    for (const p of data?.providers ?? []) {
      map.set(p.id, p)
    }
    return map
  }, [data?.providers])

  const existingCodesForProvider = useMemo(() => {
    const set = new Set<string>()
    for (const m of data?.models ?? []) {
      if (m.provider_id === providerID) {
        set.add(m.model_code)
      }
    }
    return set
  }, [data?.models, providerID])

  const upstreamOptions = useMemo(
    () =>
      upstreamModels.map((item) => {
        const baseLabel =
          item.display_name && item.display_name !== item.id
            ? `${item.id} · ${item.display_name}`
            : item.id
        const added = existingCodesForProvider.has(item.id)
        return {
          value: item.id,
          label: added ? `${baseLabel}${t('（已添加）')}` : baseLabel,
          disabled: added,
        }
      }),
    [upstreamModels, existingCodesForProvider, t],
  )

  function onSelectProvider(nextProviderID: string) {
    setProviderID(nextProviderID)
    setSelectedUpstreamID('')
    setModelCode('')
    setDisplayName('')
  }

  function onSelectUpstreamModel(nextID: string) {
    setSelectedUpstreamID(nextID)
    const found = upstreamModels.find((item) => item.id === nextID)
    setModelCode(nextID)
    setDisplayName(found?.display_name || nextID)
  }

  async function onCreateModel() {
    setBusy(true)
    setActionError(undefined)
    try {
      await createModel({
        provider_id: providerID,
        model_code: modelCode.trim(),
        display_name: displayName.trim(),
      })
      setCreateOpen(false)
      setSelectedUpstreamID('')
      setModelCode('')
      setDisplayName('')
      await reload()
    } catch (err) {
      setActionError(err)
    } finally {
      setBusy(false)
    }
  }

  async function onToggleStatus(m: ModelItem) {
    setBusy(true)
    setActionError(undefined)
    try {
      await updateModel(m.id, { status: m.status === 'active' ? 'disabled' : 'active' })
      await reload()
    } catch (err) {
      setActionError(err)
    } finally {
      setBusy(false)
    }
  }

  function populateCapabilityForm(model: ModelItem, targetModality: ModelModality) {
    setModality(targetModality)
    const existing = model.capabilities.find((c) => c.modality === targetModality)
    if (existing) {
      const spec = existing.capability_spec
      setAspectRatios((spec.aspectRatios ?? []).join(', '))
      setResolutions((spec.resolutions ?? []).join(', '))
      setDurationsText((spec.durations ?? []).join(', '))
      setMaxRefs(String(spec.maxReferenceImages ?? 0))
      setMaxPromptChars(String(spec.maxPromptChars ?? 0))
      setRequiredEngine(spec.requiredEngine ?? '')
      setSupportsInpaint(Boolean(spec.supportsInpaintMask))
      setSupportsFirstLastFrame(Boolean(spec.supportsFirstLastFrame))
      setSupportsStreaming(Boolean(spec.supportsStreaming))
      setSupportsToolCalling(Boolean(spec.supportsToolCalling))
      setCapEnabled(existing.enabled)
      return
    }
    setAspectRatios('1:1, 16:9, 9:16')
    setResolutions('1K, 2K')
    setDurationsText(targetModality === 'video_generation' ? '5, 10' : '')
    setMaxRefs(
      targetModality === 'text_chat' || targetModality === 'audio_tts' || targetModality === 'audio_asr'
        ? '0'
        : '4',
    )
    setMaxPromptChars(targetModality === 'text_chat' ? '32000' : '4000')
    setRequiredEngine('')
    setSupportsInpaint(targetModality === 'image_inpaint')
    setSupportsFirstLastFrame(false)
    setSupportsStreaming(targetModality === 'text_chat')
    setSupportsToolCalling(targetModality === 'text_chat')
    setCapEnabled(true)
  }

  async function onSaveCapability() {
    if (!capTargetModel) return
    setBusy(true)
    setActionError(undefined)
    try {
      const durations = durationsText
        .split(',')
        .map((s) => Number.parseInt(s.trim(), 10))
        .filter((n) => Number.isFinite(n) && n > 0)
      await upsertCapability(capTargetModel.id, {
        modality,
        enabled: capEnabled,
        capability_spec: {
          modality,
          aspectRatios: aspectRatios
            .split(',')
            .map((s) => s.trim())
            .filter(Boolean),
          resolutions: resolutions
            .split(',')
            .map((s) => s.trim())
            .filter(Boolean),
          durations: durations.length > 0 ? durations : undefined,
          maxReferenceImages: Number.parseInt(maxRefs, 10) || 0,
          maxPromptChars: Number.parseInt(maxPromptChars, 10) || 0,
          supportsInpaintMask: supportsInpaint,
          supportsFirstLastFrame,
          supportsStreaming,
          supportsToolCalling,
          requiredEngine: requiredEngine.trim() || undefined,
        },
      })
      setCapTargetModel(null)
      await reload()
    } catch (err) {
      setActionError(err)
    } finally {
      setBusy(false)
    }
  }

  async function onSyncModels() {
    if (!syncProviderID) return
    setBusy(true)
    setActionError(undefined)
    setSyncNotice('')
    try {
      const res = await syncProviderModels(syncProviderID)
      setSyncOpen(false)
      setSyncNotice(
        `${t('上游模型同步完成')} · ${res.provider_name}（${t('共发现')} ${res.total}，${t('新增')} ${res.created}，${t('跳过')} ${res.skipped}）`,
      )
      await reload()
    } catch (err) {
      setActionError(err)
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="studio-admin-grid" style={{ maxWidth: 1360, margin: '0 auto' }}>
      <header className="studio-page-header">
        <div>
          <h1>{t('模型能力目录')}</h1>
          <p>{t('为底层模型声明严格的 capability_spec 物理边界契约，入队前严格校验比例、参考图数量与字数上限。')}</p>
        </div>
        <div className="studio-header-actions">
          <StudioButton onClick={reload}>{t('刷新')}</StudioButton>
          <StudioButton
            onClick={() => {
              setSyncProviderID(data?.providers[0]?.id ?? '')
              setSyncOpen(true)
            }}
          >
            {t('同步上游模型')}
          </StudioButton>
          <StudioButton
            variant="primary"
            onClick={() => {
              setProviderID(data?.providers[0]?.id ?? '')
              setCreateOpen(true)
            }}
          >
            {t('新增模型')}
          </StudioButton>
        </div>
      </header>

      {error !== undefined && <StudioError error={error} />}
      {actionError !== undefined && <StudioError error={actionError} />}
      {syncNotice && <Alert type="success" showIcon title={syncNotice} />}
      {loading && !data && <StudioSkeleton shape="card" rows={5} />}

      {data && (
        <StudioCard title={t('模型与能力契约')} eyebrow={`${data.models.length}`}>
          <Table<ModelItem>
            rowKey="id"
            size="small"
            pagination={false}
            scroll={{ x: 1220 }}
            dataSource={data.models}
            columns={[
              {
                title: t('所属厂商'),
                key: 'provider',
                width: 170,
                render: (_, r) => {
                  const p = providerByID.get(r.provider_id)
                  if (!p) return <span className="studio-muted">{r.provider_id}</span>
                  return (
                    <div style={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
                      <span>{p.display_name}</span>
                      <code className="studio-muted" style={{ fontSize: 11 }}>{p.provider_code}</code>
                    </div>
                  )
                },
              },
              {
                title: t('协议'),
                key: 'protocol',
                width: 168,
                render: (_, r) => {
                  const p = providerByID.get(r.provider_id)
                  return (
                    <span style={{ whiteSpace: 'nowrap', display: 'inline-block' }}>
                      <StudioTag>{p?.protocol ?? '—'}</StudioTag>
                    </span>
                  )
                },
              },
              {
                title: t('模型标识'),
                dataIndex: 'model_code',
                width: 200,
                render: (val: string) => <code className="studio-tabular studio-slot-code">{val}</code>,
              },
              { title: t('展示名称'), dataIndex: 'display_name', width: 170 },
              {
                title: t('已声明能力契约'),
                key: 'caps',
                width: 240,
                render: (_, r) => (
                  <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                    {r.capabilities.map((c) => (
                      <StudioTag key={c.id} tone={c.enabled ? 'success' : 'default'}>
                        {c.modality}
                      </StudioTag>
                    ))}
                  </div>
                ),
              },
              {
                title: t('状态'),
                dataIndex: 'status',
                width: 90,
                render: (val: string) => <StudioTag tone={val === 'active' ? 'success' : 'default'}>{val}</StudioTag>,
              },
              {
                title: t('操作'),
                key: 'actions',
                width: 200,
                render: (_, r) => (
                  <div style={{ display: 'flex', gap: 8 }}>
                    <StudioButton
                      size="small"
                      onClick={() => {
                        setCapTargetModel(r)
                        populateCapabilityForm(r, r.capabilities[0]?.modality ?? 'image_generation')
                      }}
                    >
                      {t('配置能力契约')}
                    </StudioButton>
                    <StudioButton size="small" disabled={busy} onClick={() => void onToggleStatus(r)}>
                      {r.status === 'active' ? t('禁用') : t('启用')}
                    </StudioButton>
                  </div>
                ),
              },
            ]}
          />
        </StudioCard>
      )}

      {createOpen && (
        <StudioDialog title={t('新增模型')} onClose={() => setCreateOpen(false)} busy={busy} width={540}>
          <div className="studio-dialog-body studio-form-stack">
            <StudioField label={t('所属供应商')}>
              {(p) => (
                <StudioSelect
                  {...p}
                  value={providerID}
                  onChange={onSelectProvider}
                  options={(data?.providers ?? []).map((item) => ({
                    value: item.id,
                    label: `${item.display_name} (${item.provider_code})`,
                  }))}
                />
              )}
            </StudioField>
            <StudioField
              label={t('上游可用模型')}
              hint={
                upstreamLoading
                  ? t('正在从上游接口拉取可用模型...')
                  : upstreamError
                    ? `${t('拉取上游模型失败，您仍可手动填写模型标识')}（${upstreamError}）`
                    : upstreamModels.length > 0
                      ? `已拉取 ${upstreamModels.length} 个上游模型，选择后将自动填充模型标识与展示名称`
                      : t('上游接口未返回可用模型，请手动填写模型标识')
              }
            >
              {(p) => (
                <div style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
                  <div style={{ flex: 1, minWidth: 0 }}>
                    <StudioSelect
                      {...p}
                      value={selectedUpstreamID}
                      onChange={onSelectUpstreamModel}
                      loading={upstreamLoading}
                      disabled={upstreamLoading || upstreamOptions.length === 0}
                      placeholder={t('选择上游模型自动填充（支持搜索）')}
                      options={upstreamOptions}
                    />
                  </div>
                  <StudioButton
                    disabled={upstreamLoading || !providerID}
                    onClick={() => void loadUpstreamModels(providerID)}
                  >
                    {t('重新拉取')}
                  </StudioButton>
                </div>
              )}
            </StudioField>
            <StudioField label={t('模型标识')}>
              {(p) => <StudioInput {...p} value={modelCode} onChange={setModelCode} placeholder="flux-pro-1.1" />}
            </StudioField>
            <StudioField label={t('展示名称')}>
              {(p) => <StudioInput {...p} value={displayName} onChange={setDisplayName} placeholder="Flux Pro 1.1" />}
            </StudioField>
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 10 }}>
              <StudioButton onClick={() => setCreateOpen(false)}>{t('取消')}</StudioButton>
              <StudioButton variant="primary" disabled={busy} onClick={() => void onCreateModel()}>
                {t('保存')}
              </StudioButton>
            </div>
          </div>
        </StudioDialog>
      )}

      {capTargetModel && (
        <StudioDialog
          title={`${t('配置能力契约')} · ${capTargetModel.display_name}`}
          onClose={() => setCapTargetModel(null)}
          busy={busy}
          width={560}
        >
          <div className="studio-dialog-body studio-form-stack">
            <StudioField label={t('能力模态')}>
              {(p) => (
                <StudioSelect
                  {...p}
                  value={modality}
                  onChange={(val) => {
                    const nextModality = val as ModelModality
                    if (capTargetModel) {
                      populateCapabilityForm(capTargetModel, nextModality)
                    } else {
                      setModality(nextModality)
                    }
                  }}
                  options={[
                    { value: 'text_chat', label: 'text_chat' },
                    { value: 'image_generation', label: 'image_generation' },
                    { value: 'image_inpaint', label: 'image_inpaint' },
                    { value: 'image_cutout', label: 'image_cutout' },
                    { value: 'video_generation', label: 'video_generation' },
                    { value: 'audio_tts', label: 'audio_tts' },
                    { value: 'audio_asr', label: 'audio_asr' },
                    { value: 'avatar_lipsync', label: 'avatar_lipsync' },
                    { value: 'avatar_rtc', label: 'avatar_rtc' },
                  ]}
                />
              )}
            </StudioField>
            <StudioField label={t('允许画幅比例（逗号分隔）')}>
              {(p) => <StudioInput {...p} value={aspectRatios} onChange={setAspectRatios} />}
            </StudioField>
            <StudioField label={t('允许分辨率档位（逗号分隔）')}>
              {(p) => <StudioInput {...p} value={resolutions} onChange={setResolutions} />}
            </StudioField>
            <StudioField label={t('允许时长枚举（秒，逗号分隔）')}>
              {(p) => <StudioInput {...p} value={durationsText} onChange={setDurationsText} placeholder="5, 10" />}
            </StudioField>
            <StudioField label={t('最大参考图张数')}>
              {(p) => <StudioInput {...p} value={maxRefs} onChange={setMaxRefs} />}
            </StudioField>
            <StudioField label={t('提示词最大字符数')}>
              {(p) => <StudioInput {...p} value={maxPromptChars} onChange={setMaxPromptChars} />}
            </StudioField>
            <StudioField label={t('绑定内网算力引擎（可选，如 comfyui / cosyvoice_2）')}>
              {(p) => <StudioInput {...p} value={requiredEngine} onChange={setRequiredEngine} />}
            </StudioField>
            <Checkbox checked={supportsInpaint} onChange={(e) => setSupportsInpaint(e.target.checked)}>
              {t('支持局部重绘蒙版 (supportsInpaintMask)')}
            </Checkbox>
            <Checkbox
              checked={supportsFirstLastFrame}
              onChange={(e) => setSupportsFirstLastFrame(e.target.checked)}
            >
              {t('支持首尾帧控制 (supportsFirstLastFrame)')}
            </Checkbox>
            <Checkbox checked={supportsStreaming} onChange={(e) => setSupportsStreaming(e.target.checked)}>
              {t('支持流式输出 (supportsStreaming)')}
            </Checkbox>
            <Checkbox
              checked={supportsToolCalling}
              onChange={(e) => setSupportsToolCalling(e.target.checked)}
            >
              {t('支持工具调用 (supportsToolCalling)')}
            </Checkbox>
            <Checkbox checked={capEnabled} onChange={(e) => setCapEnabled(e.target.checked)}>
              {t('启用该能力契约')}
            </Checkbox>
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 10 }}>
              <StudioButton onClick={() => setCapTargetModel(null)}>{t('取消')}</StudioButton>
              <StudioButton variant="primary" disabled={busy} onClick={() => void onSaveCapability()}>
                {t('保存')}
              </StudioButton>
            </div>
          </div>
        </StudioDialog>
      )}

      {syncOpen && (
        <StudioDialog title={t('同步上游模型')} onClose={() => setSyncOpen(false)} busy={busy} width={480}>
          <div className="studio-dialog-body studio-form-stack">
            <StudioField
              label={t('所属供应商')}
              hint={t('请选择所属供应商，一键从上游接口拉取全部可用模型并自动生成默认能力契约（已存在的模型将自动跳过）。')}
            >
              {(p) => (
                <StudioSelect
                  {...p}
                  value={syncProviderID}
                  onChange={setSyncProviderID}
                  options={(data?.providers ?? []).map((item) => ({
                    value: item.id,
                    label: `${item.display_name} (${item.provider_code})`,
                  }))}
                />
              )}
            </StudioField>
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 10 }}>
              <StudioButton onClick={() => setSyncOpen(false)}>{t('取消')}</StudioButton>
              <StudioButton
                variant="primary"
                loading={busy}
                disabled={busy || !syncProviderID}
                onClick={() => void onSyncModels()}
              >
                {t('立即同步')}
              </StudioButton>
            </div>
          </div>
        </StudioDialog>
      )}
    </div>
  )
}
