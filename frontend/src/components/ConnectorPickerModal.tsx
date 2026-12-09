import { Alert, QRCode } from 'antd'
import { useCallback, useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { StudioButton } from '../design-system/components/StudioButton'
import { StudioDialog } from '../design-system/components/StudioDialog'
import { StudioError } from '../design-system/components/StudioError'
import { StudioField } from '../design-system/components/StudioField'
import { StudioInput, StudioTextArea } from '../design-system/components/StudioInput'
import { StudioSegmented } from '../design-system/components/StudioSegmented'
import { StudioSkeleton } from '../design-system/components/StudioSkeleton'
import { StudioTag } from '../design-system/components/StudioTag'
import { useI18n } from '../i18n'
import { canOpenAdminConsole } from '../permissions'
import {
  beginConnectorAuth,
  completeConnectorAuth,
  listConnectorResources,
  listUserConnectors,
  logoutConnectorAuth,
  prepareConnectorPublish,
  readConnectorResource,
  type ConnectorAuthBeginResult,
  type ConnectorPublishPrepPlan,
  type ConnectorResourceItem,
  type ConnectorStatusReport,
} from '../services/connectors'
import { useSessionStore } from '../stores/session'
import './connectors.css'

export type ConnectorPickerTab = 'auth' | 'resources' | 'publish'

export interface ConnectorImportMeta {
  connector: string
  title?: string
  imageUrls?: string[]
}

export interface ConnectorPickerModalProps {
  open: boolean
  onClose: () => void
  initialConnector?: string
  initialTab?: ConnectorPickerTab
  onImportText?: (text: string, meta?: ConnectorImportMeta) => void
  publishDefaults?: {
    projectId?: string
    title?: string
    width?: number
    height?: number
    durationSec?: number
  }
  onExportJianYing?: () => void
  onRenderMP4?: () => void
}

const KIND_LABELS: Record<string, string> = {
  videos: '我的作品',
  favorites: '收藏视频',
  docs: '飞书云文档',
  drive: '云盘文件',
  notes: '小红书笔记',
  topics: '热门话题',
}

function authModeLabel(mode: string, oauthConfigured?: boolean): string {
  if (mode === 'qr_oauth') return '抖音扫码授权'
  if (mode === 'oauth_device_url') {
    return oauthConfigured ? '飞书个人扫码 OAuth（免自建应用）' : '飞书 OAuth 扫码 / 链接授权'
  }
  if (mode === 'qr_or_cookie') return '二维码 / Cookie'
  return mode || 'CLI 鉴权'
}

function authReadyTitle(code: string): string {
  if (code === 'feishu') return '飞书扫码授权已就绪'
  if (code === 'xiaohongshu') return '小红书扫码授权已就绪'
  if (code === 'douyin') return '抖音扫码授权已就绪'
  return '平台授权链接已生成'
}

export function ConnectorPickerModal({
  open,
  onClose,
  initialConnector,
  initialTab = 'auth',
  onImportText,
  publishDefaults,
  onExportJianYing,
  onRenderMP4,
}: ConnectorPickerModalProps) {
  const { t, formatDate } = useI18n()
  const session = useSessionStore((s) => s.session)
  const showAdminLink = canOpenAdminConsole(session)

  const [connectors, setConnectors] = useState<ConnectorStatusReport[]>([])
  const [loadingList, setLoadingList] = useState(false)
  const [selectedCode, setSelectedCode] = useState(initialConnector ?? 'douyin')
  const [tab, setTab] = useState<ConnectorPickerTab>(initialTab)

  const [authBegin, setAuthBegin] = useState<ConnectorAuthBeginResult | null>(null)
  const [feishuAppId, setFeishuAppId] = useState('')
  const [feishuAppSecret, setFeishuAppSecret] = useState('')
  const [cookieInput, setCookieInput] = useState('')

  const [resourceKind, setResourceKind] = useState('')
  const [resourceQuery, setResourceQuery] = useState('')
  const [resources, setResources] = useState<ConnectorResourceItem[]>([])
  const [itemIdInput, setItemIdInput] = useState('')
  const [extractedText, setExtractedText] = useState('')
  const [extractedTitle, setExtractedTitle] = useState('')
  const [extractedImages, setExtractedImages] = useState<string[]>([])

  const [pubTitle, setPubTitle] = useState(publishDefaults?.title ?? '')
  const [pubDesc, setPubDesc] = useState('')
  const [pubTags, setPubTags] = useState('AI创作, 映创Studio')
  const [pubPlan, setPubPlan] = useState<ConnectorPublishPrepPlan | null>(null)

  const [busy, setBusy] = useState(false)
  const [notice, setNotice] = useState('')
  const [error, setError] = useState<unknown>(undefined)

  const active = useMemo(
    () =>
      connectors.find((c) => c.code === selectedCode) ??
      connectors[0] ??
      null,
    [connectors, selectedCode],
  )

  const loadConnectors = useCallback(async () => {
    setLoadingList(true)
    setError(undefined)
    try {
      const items = await listUserConnectors()
      setConnectors(items)
      setSelectedCode((prev) => {
        if (items.some((item) => item.code === prev)) return prev
        if (initialConnector && items.some((item) => item.code === initialConnector)) {
          return initialConnector
        }
        return items[0]?.code ?? prev
      })
    } catch (err) {
      setError(err)
    } finally {
      setLoadingList(false)
    }
  }, [initialConnector])

  useEffect(() => {
    if (!open) return
    if (initialConnector) {
      setSelectedCode(initialConnector)
    }
    setTab(initialTab)
    if (publishDefaults?.title) {
      setPubTitle(publishDefaults.title)
    }
    setNotice('')
    setError(undefined)
    void loadConnectors()
  }, [initialConnector, initialTab, loadConnectors, open, publishDefaults?.title])

  useEffect(() => {
    if (!active) return
    const firstKind = active.resource_kinds[0] ?? ''
    setResourceKind((prev) =>
      active.resource_kinds.includes(prev) ? prev : firstKind,
    )
    if (tab === 'publish' && !active.capabilities.includes('editor.jianying_publish_prep')) {
      setTab('resources')
    }
  }, [active, tab])

  useEffect(() => {
    if (!open || !active || active.logged_in || authBegin?.status !== 'pending') {
      return
    }
    if (active.code !== 'feishu' && active.code !== 'douyin') {
      return
    }
    let cancelled = false
    const timer = window.setInterval(async () => {
      try {
        const res = await completeConnectorAuth(active.code)
        if (!cancelled && res.logged_in) {
          setAuthBegin(null)
          setNotice(res.message || t('平台授权状态已确认生效'))
          await loadConnectors()
        }
      } catch {
        // Polling silently retries until auth succeeds or modal closes.
      }
    }, 3000)
    return () => {
      cancelled = true
      window.clearInterval(timer)
    }
  }, [active, authBegin?.status, loadConnectors, open, t])

  if (!open) return null

  const switchConnector = (nextCode: string) => {
    setSelectedCode(nextCode)
    setAuthBegin(null)
    setResources([])
    setItemIdInput('')
    setExtractedText('')
    setExtractedTitle('')
    setExtractedImages([])
    setPubPlan(null)
    setNotice('')
    setError(undefined)
  }

  const canBeginAuth =
    Boolean(active?.enabled) &&
    (Boolean(active?.installed) || active?.auth_mode === 'qr_or_cookie')

  async function handleBeginAuth(opts?: { cookie?: string }) {
    if (!active) return
    setBusy(true)
    setError(undefined)
    setNotice('')
    try {
      const payload =
        active.auth_mode === 'oauth_device_url'
          ? {
              force: true,
              app_id: feishuAppId.trim() || undefined,
              app_secret: feishuAppSecret.trim() || undefined,
            }
          : active.auth_mode === 'qr_or_cookie'
            ? {
                force: true,
                cookie: opts?.cookie?.trim() || undefined,
              }
            : { force: false }

      const res = await beginConnectorAuth(active.code, payload)
      setAuthBegin(res)
      if (res.status === 'success') {
        setNotice(res.instructions || t('已完成当前平台账号授权'))
        await loadConnectors()
      } else if (res.instructions) {
        setNotice(res.instructions)
      }
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  async function handleCompleteAuth() {
    if (!active) return
    setBusy(true)
    setError(undefined)
    setNotice('')
    try {
      const res = await completeConnectorAuth(active.code)
      if (res.logged_in) {
        setAuthBegin(null)
        setNotice(res.message || t('平台授权状态已确认生效'))
        await loadConnectors()
      } else {
        setNotice(res.message || t('尚未检测到授权完成，请在确认后重试'))
      }
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  async function handleLogout() {
    if (!active) return
    setBusy(true)
    setError(undefined)
    setNotice('')
    try {
      await logoutConnectorAuth(active.code)
      setAuthBegin(null)
      setResources([])
      setExtractedText('')
      setCookieInput('')
      setNotice(t('已清除当前账号在该连接器上的凭据目录'))
      await loadConnectors()
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  async function handleLoadResources(overrideKind?: string) {
    if (!active) return
    const nextKind = overrideKind ?? resourceKind
    setBusy(true)
    setError(undefined)
    setNotice('')
    try {
      const res = await listConnectorResources(active.code, {
        kind: nextKind,
        query: resourceQuery.trim() || undefined,
        count: 10,
      })
      setResources(res.items ?? [])
      if (res.message) {
        setNotice(res.message)
      } else if ((res.items ?? []).length === 0) {
        setNotice(t('未检索到匹配条目，请更换关键词或先完成平台授权'))
      }
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  async function handleReadResource(targetId?: string, kindHint?: string, prefilled?: ConnectorResourceItem) {
    if (!active) return
    if (prefilled?.text?.trim()) {
      setExtractedText(prefilled.text.trim())
      setExtractedTitle(prefilled.title || prefilled.id)
      setExtractedImages(prefilled.image_urls ?? [])
      return
    }
    const id = (targetId ?? itemIdInput).trim()
    if (!id) return
    setItemIdInput(id)
    setBusy(true)
    setError(undefined)
    setNotice('')
    try {
      const content = await readConnectorResource(active.code, id, kindHint ?? resourceKind)
      setExtractedText(content.text || '')
      setExtractedTitle(content.title || prefilled?.title || content.id)
      setExtractedImages(content.image_urls ?? prefilled?.image_urls ?? [])
      if (!content.text) {
        setNotice(t('该条目暂未返回可提取的正文文本'))
      }
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  async function handlePreparePublish() {
    if (!active) return
    setBusy(true)
    setError(undefined)
    setNotice('')
    try {
      const plan = await prepareConnectorPublish(active.code, {
        project_id: publishDefaults?.projectId,
        title: pubTitle,
        description: pubDesc,
        hashtags: pubTags
          .split(/[,，\s]+/)
          .map((s) => s.trim())
          .filter(Boolean),
        width: publishDefaults?.width,
        height: publishDefaults?.height,
        duration_sec: publishDefaults?.durationSec,
      })
      setPubPlan(plan)
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const supportsPublish = Boolean(
    active?.capabilities.includes('editor.jianying_publish_prep'),
  )
  const tabOptions: Array<{ label: string; value: ConnectorPickerTab }> = [
    { label: t('账号授权'), value: 'auth' },
    { label: t('素材检索与提取'), value: 'resources' },
  ]
  if (supportsPublish) {
    tabOptions.push({ label: t('成片发布衔接'), value: 'publish' })
  }

  return (
    <StudioDialog
      title={t('生态连接器与素材桥接')}
      onClose={onClose}
      width={800}
    >
      <div className="studio-dialog-body studio-form-stack" data-testid="connector-picker-modal">
        {loadingList && connectors.length === 0 ? (
          <StudioSkeleton shape="card" rows={4} />
        ) : (
          <>
            {connectors.length > 0 && (
              <div className="connector-modal-header-bar">
                <StudioSegmented<string>
                  aria-label={t('选择连接器平台')}
                  value={active?.code ?? selectedCode}
                  onChange={switchConnector}
                  options={connectors.map((c) => ({
                    label: t(c.name),
                    value: c.code,
                  }))}
                />
                {active && (
                  <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                    {!active.enabled && <StudioTag tone="error">{t('已停用')}</StudioTag>}
                    <StudioTag tone={active.installed ? 'success' : 'warning'}>
                      {active.installed
                        ? `${t('CLI 就绪')} ${active.version ?? ''}`.trim()
                        : t('CLI 未安装')}
                    </StudioTag>
                    <StudioTag tone={active.logged_in ? 'success' : 'default'}>
                      {active.logged_in ? t('已授权') : t('未授权')}
                    </StudioTag>
                  </div>
                )}
              </div>
            )}

            {active && (
              <div className="connector-modal-subbar">
                <StudioSegmented<ConnectorPickerTab>
                  aria-label={t('连接器操作模式')}
                  value={tab}
                  onChange={setTab}
                  options={tabOptions}
                />
                {active.skill_slug && (
                  <span className="studio-tabular" style={{ fontSize: 12, color: 'var(--studio-muted)' }}>
                    Agent Skill: @{active.skill_slug}
                  </span>
                )}
              </div>
            )}

            {error !== undefined && <StudioError error={error} />}
            {notice && <Alert type="info" showIcon title={notice} />}

            {active && !active.enabled && (
              <Alert
                type="warning"
                showIcon
                title={t('该连接器已被管理员停用')}
                description={t('请联系超级管理员在后台重新启用此平台连接器。')}
              />
            )}

            {active && active.enabled && !active.installed && (
              <Alert
                type="warning"
                showIcon
                title={`${t(active.name)} · ${t('尚未部署底层 CLI')}`}
                description={
                  <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
                    <span>
                      {active.message || active.prereq_hint || t('请先在管理后台完成 CLI 安装与检测。')}
                    </span>
                    {showAdminLink && (
                      <div>
                        <Link to="/admin/agent/connectors" onClick={onClose}>
                          <StudioButton size="small" variant="primary">
                            {t('前往管理后台安装配置')}
                          </StudioButton>
                        </Link>
                      </div>
                    )}
                  </div>
                }
              />
            )}

            {active && tab === 'auth' && (
              <div className="studio-form-stack">
                <dl className="studio-detail-kv">
                  <div className="studio-detail-kv-item">
                    <dt>{t('认证方式')}</dt>
                    <dd>{t(authModeLabel(active.auth_mode, active.oauth_configured))}</dd>
                  </div>
                  <div className="studio-detail-kv-item">
                    <dt>{t('当前绑定账号')}</dt>
                    <dd className="studio-tabular">{active.account_label || '—'}</dd>
                  </div>
                  <div className="studio-detail-kv-item">
                    <dt>{t('凭据隔离策略')}</dt>
                    <dd className="studio-tabular">{active.auth_isolation_mode}</dd>
                  </div>
                  <div className="studio-detail-kv-item">
                    <dt>{t('授权有效期')}</dt>
                    <dd className="studio-tabular">
                      {active.expires_at ? formatDate(active.expires_at) : '—'}
                    </dd>
                  </div>
                </dl>

                {active.auth_mode === 'oauth_device_url' && (
                  active.oauth_configured ? (
                    <details className="connector-advanced-details">
                      <summary>{t('高级：使用自定义飞书自建应用凭据覆盖（个人用户无需填写）')}</summary>
                      <div style={{ display: 'grid', gridTemplateColumns: 'repeat(2, minmax(0, 1fr))', gap: 10, marginTop: 8 }}>
                        <StudioField label={t('飞书应用 App ID（企业自建应用可选）')}>
                          {(p) => (
                            <StudioInput
                              {...p}
                              name="connector_feishu_app_id"
                              autoComplete="off"
                              value={feishuAppId}
                              onChange={setFeishuAppId}
                              placeholder="cli_xxxxxxxxxx"
                            />
                          )}
                        </StudioField>
                        <StudioField label={t('飞书应用 App Secret（可选）')}>
                          {(p) => (
                            <StudioInput
                              {...p}
                              name="connector_feishu_app_secret"
                              type="password"
                              autoComplete="new-password"
                              value={feishuAppSecret}
                              onChange={setFeishuAppSecret}
                              placeholder={t('仅用于覆盖平台默认 OAuth 应用')}
                            />
                          )}
                        </StudioField>
                      </div>
                    </details>
                  ) : (
                    <div style={{ display: 'grid', gridTemplateColumns: 'repeat(2, minmax(0, 1fr))', gap: 10 }}>
                      <StudioField label={t('飞书应用 App ID（企业自建应用可选）')}>
                        {(p) => (
                          <StudioInput
                            {...p}
                            name="connector_feishu_app_id"
                            autoComplete="off"
                            value={feishuAppId}
                            onChange={setFeishuAppId}
                            placeholder="cli_xxxxxxxxxx"
                          />
                        )}
                      </StudioField>
                      <StudioField label={t('飞书应用 App Secret（可选）')}>
                        {(p) => (
                          <StudioInput
                            {...p}
                            name="connector_feishu_app_secret"
                            type="password"
                            autoComplete="new-password"
                            value={feishuAppSecret}
                            onChange={setFeishuAppSecret}
                            placeholder={t('仅用于初次初始化飞书 OAuth 配置')}
                          />
                        )}
                      </StudioField>
                    </div>
                  )
                )}

                {active.auth_mode === 'qr_or_cookie' && (
                  <StudioField
                    label={t('小红书 Cookie 凭据（按当前账号隔离保存为 0600 私有文件）')}
                    hint={t('可粘贴浏览器 Cookie 或直接点击下方按钮通过 CLI 扫码登录。')}
                  >
                    {(p) => (
                      <StudioTextArea
                        {...p}
                        value={cookieInput}
                        onChange={setCookieInput}
                        rows={2}
                        placeholder="a1=...; web_session=...; webId=..."
                      />
                    )}
                  </StudioField>
                )}

                <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
                  <StudioButton
                    variant="primary"
                    disabled={busy || !canBeginAuth}
                    loading={busy}
                    data-testid="connector-auth-begin-btn"
                    onClick={() => void handleBeginAuth()}
                  >
                    {active.auth_mode === 'oauth_device_url'
                      ? t('生成飞书扫码授权二维码')
                      : active.logged_in
                        ? t('检查 / 刷新扫码授权')
                        : t('生成扫码授权二维码')}
                  </StudioButton>

                  {active.auth_mode === 'qr_or_cookie' && cookieInput.trim() && (
                    <StudioButton
                      disabled={busy || !active.enabled}
                      data-testid="connector-save-cookie-btn"
                      onClick={() => void handleBeginAuth({ cookie: cookieInput })}
                    >
                      {t('保存隔离 Cookie')}
                    </StudioButton>
                  )}

                  {(authBegin?.status === 'pending' || active.auth_mode !== 'qr_oauth') && (
                    <StudioButton
                      disabled={busy || !active.enabled}
                      data-testid="connector-auth-complete-btn"
                      onClick={() => void handleCompleteAuth()}
                    >
                      {t('核对授权状态')}
                    </StudioButton>
                  )}

                  {active.logged_in && (
                    <StudioButton
                      variant="danger"
                      disabled={busy}
                      onClick={() => void handleLogout()}
                    >
                      {t('退出当前授权')}
                    </StudioButton>
                  )}
                </div>

                {authBegin?.qr_data_uri && (
                  <div className="connector-qr-box">
                    <img
                      src={authBegin.qr_data_uri}
                      alt={t('平台扫码登录二维码')}
                      width={156}
                      height={156}
                    />
                    <div style={{ display: 'flex', flexDirection: 'column', gap: 6, fontSize: 13 }}>
                      <strong>{t('请使用对应平台手机 App 扫码确认授权')}</strong>
                      {authBegin.instructions && (
                        <p style={{ margin: 0, color: 'var(--studio-muted)' }}>
                          {authBegin.instructions}
                        </p>
                      )}
                      {authBegin.expires_at && (
                        <span className="studio-tabular" style={{ fontSize: 12, color: 'var(--studio-muted)' }}>
                          {t('二维码有效期至')}: {formatDate(authBegin.expires_at)}
                        </span>
                      )}
                    </div>
                  </div>
                )}

                {authBegin?.auth_url && (
                  <div className="connector-qr-box" data-testid="connector-auth-url-qr-box">
                    <div className="connector-qr-svg-wrap">
                      <QRCode
                        type="svg"
                        value={authBegin.auth_url}
                        size={148}
                        bordered={false}
                        bgColor="#ffffff"
                        color="#111215"
                      />
                    </div>
                    <div style={{ display: 'flex', flexDirection: 'column', gap: 6, fontSize: 13, minWidth: 0 }}>
                      <strong>{t(authReadyTitle(active.code))}</strong>
                      <p style={{ margin: 0, color: 'var(--studio-muted)' }}>
                        {authBegin.instructions || t('使用对应平台手机 App 扫描左侧二维码，或点击下方链接在浏览器完成授权。')}
                      </p>
                      <div style={{ overflowWrap: 'anywhere' }}>
                        <a href={authBegin.auth_url} target="_blank" rel="noreferrer">
                          {authBegin.auth_url}
                        </a>
                      </div>
                      {authBegin.expires_at && (
                        <span className="studio-tabular" style={{ fontSize: 12, color: 'var(--studio-muted)' }}>
                          {t('二维码有效期至')}: {formatDate(authBegin.expires_at)}
                        </span>
                      )}
                    </div>
                  </div>
                )}

                {authBegin?.status === 'manual_required' && !authBegin.auth_url && !authBegin.qr_data_uri && (
                  <Alert
                    type="warning"
                    showIcon
                    title={t('当前环境需改用手工 / 管理员配置完成授权')}
                    description={authBegin.instructions}
                  />
                )}
              </div>
            )}

            {active && tab === 'resources' && (
              <div className="studio-form-stack">
                <div className="connector-resource-toolbar">
                  {active.resource_kinds.length > 0 && (
                    <StudioSegmented<string>
                      aria-label={t('素材来源类型')}
                      value={resourceKind}
                      onChange={(next) => {
                        setResourceKind(next)
                        setResources([])
                      }}
                      options={active.resource_kinds.map((k) => ({
                        label: t(KIND_LABELS[k] ?? k),
                        value: k,
                      }))}
                    />
                  )}
                  <div className="connector-resource-search">
                    <StudioInput
                      value={resourceQuery}
                      onChange={setResourceQuery}
                      placeholder={t('输入关键词检索（如选题、人物或笔记关键字）')}
                    />
                    <StudioButton
                      variant="primary"
                      disabled={busy || !active.enabled || !active.installed}
                      loading={busy}
                      data-testid="connector-search-btn"
                      onClick={() => void handleLoadResources()}
                    >
                      {t('检索素材')}
                    </StudioButton>
                  </div>
                </div>

                {resources.length > 0 && (
                  <div className="studio-scroll-panel connector-resource-list">
                    {resources.map((item) => (
                      <div key={item.id} className="connector-resource-row">
                        <div style={{ minWidth: 0 }}>
                          <div className="studio-ellipsis-1" style={{ fontSize: 13, fontWeight: 500 }}>
                            {item.title || item.id}
                          </div>
                          <div className="studio-tabular" style={{ fontSize: 11.5, color: 'var(--studio-muted)' }}>
                            ID: {item.id}
                            {item.author ? ` · ${item.author}` : ''}
                            {item.summary ? ` · ${item.summary}` : ''}
                          </div>
                        </div>
                        <StudioButton
                          size="small"
                          disabled={busy}
                          onClick={() => void handleReadResource(item.id, item.kind, item)}
                        >
                          {t('读取正文')}
                        </StudioButton>
                      </div>
                    ))}
                  </div>
                )}

                <div style={{ display: 'flex', gap: 8, alignItems: 'flex-end' }}>
                  <div style={{ flex: 1 }}>
                    <StudioField label={t('按资源 ID 直接读取正文')}>
                      {(p) => (
                        <StudioInput
                          {...p}
                          value={itemIdInput}
                          onChange={setItemIdInput}
                          placeholder={t('输入作品 ID、云文档 Token 或笔记 ID')}
                        />
                      )}
                    </StudioField>
                  </div>
                  <StudioButton
                    variant="primary"
                    disabled={busy || !itemIdInput.trim() || !active.enabled || !active.installed}
                    data-testid="connector-read-btn"
                    onClick={() => void handleReadResource()}
                  >
                    {t('读取详情')}
                  </StudioButton>
                </div>

                {extractedText && (
                  <div className="studio-form-stack">
                    <StudioField
                      label={extractedTitle ? `${t('已提取正文内容')} · ${extractedTitle}` : t('已提取正文内容')}
                    >
                      {(p) => (
                        <StudioTextArea
                          {...p}
                          value={extractedText}
                          onChange={setExtractedText}
                          rows={5}
                        />
                      )}
                    </StudioField>
                    <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 8 }}>
                      <span style={{ fontSize: 12, color: 'var(--studio-muted)' }}>
                        {extractedImages.length > 0
                          ? `${t('包含参考配图')}: ${extractedImages.length}`
                          : ''}
                      </span>
                      {onImportText && (
                        <StudioButton
                          variant="primary"
                          data-testid="connector-import-text-btn"
                          onClick={() => {
                            onImportText(extractedText, {
                              connector: active.code,
                              title: extractedTitle || undefined,
                              imageUrls: extractedImages.length ? extractedImages : undefined,
                            })
                            onClose()
                          }}
                        >
                          {t('导入当前工作台')}
                        </StudioButton>
                      )}
                    </div>
                  </div>
                )}
              </div>
            )}

            {active && tab === 'publish' && supportsPublish && (
              <div className="studio-form-stack">
                <StudioField label={t('抖音投稿标题')} required>
                  {(p) => (
                    <StudioInput
                      {...p}
                      value={pubTitle}
                      onChange={setPubTitle}
                      placeholder={t('例如：赛博都市奇谭 · 第 1 集抢先看')}
                    />
                  )}
                </StudioField>
                <StudioField label={t('作品正文引导文案')}>
                  {(p) => (
                    <StudioTextArea
                      {...p}
                      value={pubDesc}
                      onChange={setPubDesc}
                      rows={2}
                      placeholder={t('补充剧情看点或互动引导语')}
                    />
                  )}
                </StudioField>
                <StudioField label={t('话题标签（逗号或空格分隔）')}>
                  {(p) => <StudioInput {...p} value={pubTags} onChange={setPubTags} />}
                </StudioField>

                <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
                  <StudioButton
                    variant="primary"
                    disabled={busy || !pubTitle.trim()}
                    loading={busy}
                    onClick={() => void handlePreparePublish()}
                  >
                    {t('生成发布校验方案')}
                  </StudioButton>
                  {onExportJianYing && (
                    <StudioButton onClick={onExportJianYing}>{t('导出剪映草稿包')}</StudioButton>
                  )}
                  {onRenderMP4 && <StudioButton onClick={onRenderMP4}>{t('流式渲染 MP4')}</StudioButton>}
                </div>

                {pubPlan && (
                  <div
                    className="studio-form-stack"
                    style={{
                      padding: 12,
                      borderRadius: 10,
                      border: '1px solid var(--studio-hairline)',
                      background: 'var(--studio-surface-1)',
                    }}
                  >
                    <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap', alignItems: 'center' }}>
                      <StudioTag tone={pubPlan.spec_compatible ? 'success' : 'warning'}>
                        {pubPlan.aspect_ratio} · {pubPlan.spec_compatible ? t('画质规格通过') : t('需调整分辨率')}
                      </StudioTag>
                      <StudioTag>{pubPlan.cli_capability_mode}</StudioTag>
                    </div>
                    {pubPlan.warnings.map((w, i) => (
                      <Alert key={i} type="warning" showIcon title={w} />
                    ))}
                    <div className="studio-detail-prompt-box">{pubPlan.formatted_caption}</div>
                    <ul style={{ margin: 0, paddingLeft: 18, fontSize: 12.5, color: 'var(--studio-muted)', lineHeight: 1.7 }}>
                      {pubPlan.recommended_flow.map((step, i) => (
                        <li key={i}>{step}</li>
                      ))}
                    </ul>
                  </div>
                )}
              </div>
            )}
          </>
        )}
      </div>
    </StudioDialog>
  )
}
