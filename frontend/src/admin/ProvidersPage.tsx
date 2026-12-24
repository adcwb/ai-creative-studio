import { Alert, Table } from 'antd'
import { useCallback, useState } from 'react'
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
  createComputeNode,
  createProvider,
  deleteProvider,
  listComputeNodes,
  listProviders,
  probeComputeNode,
  probeProvider,
  syncProviderModels,
  updateComputeNode,
  updateProvider,
  type ComputeNodeItem,
  type ComputeNodeStatus,
  type ComputeNodeType,
  type ProviderItem,
  type ProviderProtocol,
} from '../services/catalog'

export function ProvidersPage() {
  const { t } = useI18n()

  const loadAll = useCallback(async () => {
    const [providers, nodes] = await Promise.all([listProviders(), listComputeNodes()])
    return { providers, nodes }
  }, [])
  const { data, error, loading, reload } = useLoad(loadAll)

  const [provModal, setProvModal] = useState<{ mode: 'create' | 'edit'; item?: ProviderItem } | null>(null)
  const [provCode, setProvCode] = useState('')
  const [provName, setProvName] = useState('')
  const [protocol, setProtocol] = useState<ProviderProtocol>('openai_chat')
  const [baseURL, setBaseURL] = useState('')
  const [apiKey, setApiKey] = useState('')
  const [maxConcurrency, setMaxConcurrency] = useState('10')
  const [timeoutMS, setTimeoutMS] = useState('300000')
  const [provStatus, setProvStatus] = useState<'active' | 'disabled'>('active')

  const [nodeModal, setNodeModal] = useState<{ mode: 'create' | 'edit'; item?: ComputeNodeItem } | null>(null)
  const [nodeCode, setNodeCode] = useState('')
  const [nodeName, setNodeName] = useState('')
  const [nodeType, setNodeType] = useState<ComputeNodeType>('comfyui')
  const [endpointURL, setEndpointURL] = useState('')
  const [webrtcURL, setWebrtcURL] = useState('')
  const [enginesText, setEnginesText] = useState('comfyui')
  const [maxSlots, setMaxSlots] = useState('2')
  const [nodeStatus, setNodeStatus] = useState<ComputeNodeStatus>('online')

  const [busy, setBusy] = useState(false)
  const [syncingProviderID, setSyncingProviderID] = useState<string | null>(null)
  const [actionError, setActionError] = useState<unknown>(undefined)
  const [notice, setNotice] = useState('')

  function openCreateProvider() {
    setProvCode('')
    setProvName('')
    setProtocol('openai_chat')
    setBaseURL('')
    setApiKey('')
    setMaxConcurrency('10')
    setTimeoutMS('300000')
    setProvStatus('active')
    setProvModal({ mode: 'create' })
  }

  function openEditProvider(item: ProviderItem) {
    setProvCode(item.provider_code)
    setProvName(item.display_name)
    setProtocol(item.protocol)
    setBaseURL(item.base_url)
    setApiKey('')
    setMaxConcurrency(String(item.max_concurrency))
    setTimeoutMS(String(item.timeout_ms))
    setProvStatus(item.status)
    setProvModal({ mode: 'edit', item })
  }

  function openCreateNode() {
    setNodeCode('')
    setNodeName('')
    setNodeType('comfyui')
    setEndpointURL('')
    setWebrtcURL('')
    setEnginesText('comfyui')
    setMaxSlots('2')
    setNodeStatus('online')
    setNodeModal({ mode: 'create' })
  }

  function openEditNode(item: ComputeNodeItem) {
    setNodeCode(item.node_code)
    setNodeName(item.display_name)
    setNodeType(item.node_type)
    setEndpointURL(item.endpoint_url)
    setWebrtcURL(item.webrtc_url ?? '')
    setEnginesText(item.supported_engines.join(', '))
    setMaxSlots(String(item.max_slots))
    setNodeStatus(item.status)
    setNodeModal({ mode: 'edit', item })
  }

  async function onSaveProvider() {
    if (!provModal) return
    setBusy(true)
    setActionError(undefined)
    try {
      const parsedConc = Number.parseInt(maxConcurrency, 10) || 10
      const parsedTimeout = Number.parseInt(timeoutMS, 10) || 300000
      if (provModal.mode === 'create') {
        await createProvider({
          provider_code: provCode.trim(),
          display_name: provName.trim(),
          protocol,
          base_url: baseURL.trim(),
          api_key: apiKey.trim() || undefined,
          max_concurrency: parsedConc,
          timeout_ms: parsedTimeout,
        })
      } else if (provModal.item) {
        await updateProvider(provModal.item.id, {
          display_name: provName.trim(),
          protocol,
          base_url: baseURL.trim(),
          max_concurrency: parsedConc,
          timeout_ms: parsedTimeout,
          status: provStatus,
          ...(apiKey.trim() ? { api_key: apiKey.trim() } : {}),
        })
      }
      setProvModal(null)
      await reload()
    } catch (err) {
      setActionError(err)
    } finally {
      setBusy(false)
    }
  }

  async function onSaveNode() {
    if (!nodeModal) return
    setBusy(true)
    setActionError(undefined)
    try {
      const engines = enginesText
        .split(',')
        .map((s) => s.trim())
        .filter(Boolean)
      if (nodeModal.mode === 'create') {
        await createComputeNode({
          node_code: nodeCode.trim(),
          display_name: nodeName.trim(),
          node_type: nodeType,
          endpoint_url: endpointURL.trim(),
          webrtc_url: webrtcURL.trim() || undefined,
          supported_engines: engines,
          max_slots: Number.parseInt(maxSlots, 10) || 1,
        })
      } else if (nodeModal.item) {
        await updateComputeNode(nodeModal.item.id, {
          display_name: nodeName.trim(),
          endpoint_url: endpointURL.trim(),
          webrtc_url: webrtcURL.trim(),
          supported_engines: engines,
          max_slots: Number.parseInt(maxSlots, 10) || 1,
          status: nodeStatus,
        })
      }
      setNodeModal(null)
      await reload()
    } catch (err) {
      setActionError(err)
    } finally {
      setBusy(false)
    }
  }

  async function onProbeProvider(id: string) {
    setBusy(true)
    setNotice('')
    setActionError(undefined)
    try {
      const p = await probeProvider(id)
      setNotice(`${p.display_name}: ${p.last_probe_status}`)
      await reload()
    } catch (err) {
      setActionError(err)
    } finally {
      setBusy(false)
    }
  }

  async function onProbeNode(id: string) {
    setBusy(true)
    setNotice('')
    setActionError(undefined)
    try {
      const n = await probeComputeNode(id)
      setNotice(`${n.display_name}: ${n.status}`)
      await reload()
    } catch (err) {
      setActionError(err)
    } finally {
      setBusy(false)
    }
  }

  async function onDeleteProvider(id: string) {
    setBusy(true)
    setActionError(undefined)
    try {
      await deleteProvider(id)
      await reload()
    } catch (err) {
      setActionError(err)
    } finally {
      setBusy(false)
    }
  }

  async function onSyncProviderModels(id: string) {
    setBusy(true)
    setSyncingProviderID(id)
    setNotice('')
    setActionError(undefined)
    try {
      const res = await syncProviderModels(id)
      setNotice(
        `${t('上游模型同步完成')} · ${res.provider_name}（${t('共发现')} ${res.total}，${t('新增')} ${res.created}，${t('刷新规格')} ${res.updated ?? 0}，${t('跳过')} ${res.skipped}）`,
      )
      await reload()
    } catch (err) {
      setActionError(err)
    } finally {
      setBusy(false)
      setSyncingProviderID(null)
    }
  }

  return (
    <div className="studio-admin-grid" style={{ maxWidth: 1360, margin: '0 auto' }}>
      <header className="studio-page-header">
        <div>
          <h1>{t('供应商与 GPU 算力节点')}</h1>
          <p>{t('管理云端/内网兼容模型网关凭据（KEK 信封加密）与自建 GPU 算力节点池并发槽位。')}</p>
        </div>
        <div className="studio-header-actions">
          <StudioButton onClick={reload}>{t('刷新')}</StudioButton>
          <StudioButton onClick={openCreateNode}>{t('注册 GPU 节点')}</StudioButton>
          <StudioButton variant="primary" onClick={openCreateProvider}>
            {t('新增供应商')}
          </StudioButton>
        </div>
      </header>

      {error !== undefined && <StudioError error={error} />}
      {actionError !== undefined && <StudioError error={actionError} />}
      {notice && <Alert type="info" showIcon title={notice} />}
      {loading && !data && <StudioSkeleton shape="card" rows={5} />}

      {data && (
        <>
          <section className="studio-stat-strip" aria-label={t('算力与供应商概览')}>
            <div className="studio-stat-cell">
              <span className="studio-stat-label">{t('云端模型供应商')}</span>
              <strong className="studio-stat-value studio-tabular">{data.providers.length}</strong>
            </div>
            <div className="studio-stat-cell">
              <span className="studio-stat-label">{t('活跃网关')}</span>
              <strong className="studio-stat-value studio-tabular">
                {data.providers.filter((p) => p.status === 'active').length}
              </strong>
            </div>
            <div className="studio-stat-cell">
              <span className="studio-stat-label">{t('GPU 算力节点')}</span>
              <strong className="studio-stat-value studio-tabular">{data.nodes.length}</strong>
            </div>
            <div className="studio-stat-cell">
              <span className="studio-stat-label">{t('可用槽位并发')}</span>
              <strong className="studio-stat-value studio-tabular">
                {data.nodes.reduce((sum, n) => sum + (n.status === 'online' ? n.max_slots : 0), 0)}
              </strong>
            </div>
          </section>

          <StudioCard title={t('模型供应商连接池')} eyebrow={`${data.providers.length}`}>
            <Table<ProviderItem>
              rowKey="id"
              size="small"
              pagination={false}
              scroll={{ x: 1020 }}
              dataSource={data.providers}
              columns={[
                { title: t('编码'), dataIndex: 'provider_code', width: 110 },
                { title: t('名称'), dataIndex: 'display_name', width: 130 },
                {
                  title: t('协议'),
                  dataIndex: 'protocol',
                  width: 168,
                  render: (val: string) => (
                    <span style={{ whiteSpace: 'nowrap', display: 'inline-block' }}>
                      <StudioTag>{val}</StudioTag>
                    </span>
                  ),
                },
                { title: t('基地址'), dataIndex: 'base_url', width: 200, ellipsis: true },
                {
                  title: t('加密凭据'),
                  key: 'cred',
                  width: 110,
                  render: (_, r) => (
                    <StudioTag tone={r.has_credential ? 'success' : 'warning'} className="studio-slot-code">
                      {r.has_credential ? t('KEK 已加密') : t('未配置')}
                    </StudioTag>
                  ),
                },
                {
                  title: t('连通状态'),
                  dataIndex: 'last_probe_status',
                  width: 100,
                  render: (val: string) => (
                    <StudioTag tone={val === 'healthy' ? 'success' : val === 'unreachable' ? 'error' : 'default'}>
                      {val}
                    </StudioTag>
                  ),
                },
                {
                  title: t('操作'),
                  key: 'actions',
                  width: 250,
                  render: (_, r) => (
                    <div style={{ display: 'flex', gap: 8 }}>
                      <StudioButton size="small" disabled={busy} onClick={() => openEditProvider(r)}>
                        {t('编辑')}
                      </StudioButton>
                      <StudioButton size="small" disabled={busy} onClick={() => void onProbeProvider(r.id)}>
                        {t('连通测试')}
                      </StudioButton>
                      <StudioButton
                        size="small"
                        variant="primary"
                        loading={syncingProviderID === r.id}
                        disabled={busy}
                        onClick={() => void onSyncProviderModels(r.id)}
                      >
                        {t('同步模型')}
                      </StudioButton>
                      <StudioButton size="small" disabled={busy} onClick={() => void onDeleteProvider(r.id)}>
                        {t('删除')}
                      </StudioButton>
                    </div>
                  ),
                },
              ]}
            />
          </StudioCard>

          <StudioCard title={t('内网 GPU 算力节点池')} eyebrow={`${data.nodes.length}`}>
            <Table<ComputeNodeItem>
              rowKey="id"
              size="small"
              pagination={false}
              scroll={{ x: 860 }}
              dataSource={data.nodes}
              columns={[
                { title: t('编码'), dataIndex: 'node_code', width: 110 },
                { title: t('名称'), dataIndex: 'display_name', width: 130 },
                {
                  title: t('节点类型'),
                  dataIndex: 'node_type',
                  width: 110,
                  render: (val: string) => <StudioTag>{val}</StudioTag>,
                },
                { title: t('端点地址'), dataIndex: 'endpoint_url', width: 200, ellipsis: true },
                {
                  title: t('并发租约'),
                  key: 'leases',
                  width: 100,
                  render: (_, r) => (
                    <span className="studio-tabular">
                      {r.active_leases} / {r.max_slots}
                    </span>
                  ),
                },
                {
                  title: t('支持引擎'),
                  key: 'engines',
                  width: 130,
                  render: (_, r) => (
                    <div style={{ display: 'flex', gap: 4, flexWrap: 'wrap' }}>
                      {r.supported_engines.map((eng) => (
                        <StudioTag key={eng}>{eng}</StudioTag>
                      ))}
                    </div>
                  ),
                },
                {
                  title: t('状态'),
                  dataIndex: 'status',
                  width: 90,
                  render: (val: string) => (
                    <StudioTag tone={val === 'online' ? 'success' : val === 'draining' ? 'warning' : 'default'}>
                      {val}
                    </StudioTag>
                  ),
                },
                {
                  title: t('操作'),
                  key: 'actions',
                  width: 130,
                  render: (_, r) => (
                    <div style={{ display: 'flex', gap: 8 }}>
                      <StudioButton size="small" disabled={busy} onClick={() => openEditNode(r)}>
                        {t('编辑')}
                      </StudioButton>
                      <StudioButton size="small" disabled={busy} onClick={() => void onProbeNode(r.id)}>
                        {t('探活')}
                      </StudioButton>
                    </div>
                  ),
                },
              ]}
            />
          </StudioCard>
        </>
      )}

      {provModal && (
        <StudioDialog
          title={provModal.mode === 'create' ? t('新增供应商') : t('编辑供应商')}
          onClose={() => setProvModal(null)}
          busy={busy}
          width={520}
        >
          <div className="studio-dialog-body studio-form-stack">
            {provModal.mode === 'create' && (
              <StudioField label={t('编码')}>
                {(p) => <StudioInput {...p} value={provCode} onChange={setProvCode} placeholder="openai-corp" />}
              </StudioField>
            )}
            <StudioField label={t('名称')}>
              {(p) => <StudioInput {...p} value={provName} onChange={setProvName} placeholder="Corporate LLM Gateway" />}
            </StudioField>
            <StudioField label={t('协议')}>
              {(p) => (
                <StudioSelect
                  {...p}
                  value={protocol}
                  onChange={(val) => setProtocol(val as ProviderProtocol)}
                  options={[
                    { value: 'openai_chat', label: 'openai_chat' },
                    { value: 'anthropic_messages', label: 'anthropic_messages' },
                    { value: 'gemini_native', label: 'gemini_native' },
                    { value: 'ark_visual', label: 'ark_visual' },
                    { value: 'minimax_video', label: 'minimax_video' },
                    { value: 'kling_video', label: 'kling_video' },
                    { value: 'comfyui_http', label: 'comfyui_http' },
                    { value: 'autodl_comfyui', label: 'autodl_comfyui' },
                  ]}
                />
              )}
            </StudioField>
            <StudioField label={t('基地址')}>
              {(p) => <StudioInput {...p} value={baseURL} onChange={setBaseURL} placeholder="https://api.example.com/v1" />}
            </StudioField>
            <StudioField label={t('API 密钥（仅服务端 KEK 加密存储）')}>
              {(p) => (
                <StudioInput
                  {...p}
                  type="password"
                  value={apiKey}
                  onChange={setApiKey}
                  placeholder={provModal.mode === 'edit' ? t('留空保持原密钥不变') : 'sk-...'}
                />
              )}
            </StudioField>
            <StudioField label={t('最大并发数')}>
              {(p) => <StudioInput {...p} value={maxConcurrency} onChange={setMaxConcurrency} placeholder="10" />}
            </StudioField>
            <StudioField label={t('请求超时（毫秒）')}>
              {(p) => <StudioInput {...p} value={timeoutMS} onChange={setTimeoutMS} placeholder="300000" />}
            </StudioField>
            {provModal.mode === 'edit' && (
              <StudioField label={t('服务状态开关')}>
                {(p) => (
                  <StudioSelect
                    {...p}
                    value={provStatus}
                    onChange={(val) => setProvStatus(val as 'active' | 'disabled')}
                    options={[
                      { value: 'active', label: t('已启用') },
                      { value: 'disabled', label: t('已禁用') },
                    ]}
                  />
                )}
              </StudioField>
            )}
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 10 }}>
              <StudioButton onClick={() => setProvModal(null)}>{t('取消')}</StudioButton>
              <StudioButton variant="primary" disabled={busy} onClick={() => void onSaveProvider()}>
                {t('保存')}
              </StudioButton>
            </div>
          </div>
        </StudioDialog>
      )}

      {nodeModal && (
        <StudioDialog
          title={nodeModal.mode === 'create' ? t('注册 GPU 节点') : t('编辑 GPU 节点')}
          onClose={() => setNodeModal(null)}
          busy={busy}
          width={520}
        >
          <div className="studio-dialog-body studio-form-stack">
            {nodeModal.mode === 'create' && (
              <>
                <StudioField label={t('编码')}>
                  {(p) => <StudioInput {...p} value={nodeCode} onChange={setNodeCode} placeholder="gpu-comfy-01" />}
                </StudioField>
                <StudioField label={t('节点类型')}>
                  {(p) => (
                    <StudioSelect
                      {...p}
                      value={nodeType}
                      onChange={(val) => setNodeType(val as ComputeNodeType)}
                      options={[
                        { value: 'comfyui', label: 'comfyui' },
                        { value: 'voice_worker', label: 'voice_worker' },
                        { value: 'avatar_worker', label: 'avatar_worker' },
                      ]}
                    />
                  )}
                </StudioField>
              </>
            )}
            <StudioField label={t('名称')}>
              {(p) => <StudioInput {...p} value={nodeName} onChange={setNodeName} placeholder="A100 ComfyUI Worker 01" />}
            </StudioField>
            <StudioField label={t('端点地址')}>
              {(p) => <StudioInput {...p} value={endpointURL} onChange={setEndpointURL} placeholder="http://10.0.0.12:8188" />}
            </StudioField>
            <StudioField label={t('WebRTC 信令地址（可选，数字人实时节点）')}>
              {(p) => <StudioInput {...p} value={webrtcURL} onChange={setWebrtcURL} placeholder="wss://rtc.internal/signal" />}
            </StudioField>
            <StudioField label={t('支持引擎（逗号分隔）')}>
              {(p) => <StudioInput {...p} value={enginesText} onChange={setEnginesText} placeholder="comfyui,cosyvoice_2" />}
            </StudioField>
            <StudioField label={t('最大并发槽位')}>
              {(p) => <StudioInput {...p} value={maxSlots} onChange={setMaxSlots} />}
            </StudioField>
            {nodeModal.mode === 'edit' && (
              <StudioField label={t('服务状态开关')}>
                {(p) => (
                  <StudioSelect
                    {...p}
                    value={nodeStatus}
                    onChange={(val) => setNodeStatus(val as ComputeNodeStatus)}
                    options={[
                      { value: 'online', label: 'online' },
                      { value: 'draining', label: 'draining' },
                      { value: 'offline', label: 'offline' },
                    ]}
                  />
                )}
              </StudioField>
            )}
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 10 }}>
              <StudioButton onClick={() => setNodeModal(null)}>{t('取消')}</StudioButton>
              <StudioButton variant="primary" disabled={busy} onClick={() => void onSaveNode()}>
                {t('保存')}
              </StudioButton>
            </div>
          </div>
        </StudioDialog>
      )}
    </div>
  )
}
