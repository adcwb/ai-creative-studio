import { Alert } from 'antd'
import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { StudioButton } from '../design-system/components/StudioButton'
import { StudioDialog } from '../design-system/components/StudioDialog'
import { StudioError } from '../design-system/components/StudioError'
import { StudioField } from '../design-system/components/StudioField'
import { StudioInput, StudioTextArea } from '../design-system/components/StudioInput'
import { StudioSegmented } from '../design-system/components/StudioSegmented'
import { StudioTag } from '../design-system/components/StudioTag'
import { useI18n } from '../i18n'
import { canOpenAdminConsole } from '../permissions'
import {
  beginDouyinAuth,
  completeDouyinAuth,
  extractDouyinVideoText,
  getDouyinUserStatus,
  listDouyinFavorites,
  listDouyinVideos,
  logoutDouyinAuth,
  prepareDouyinPublish,
  type DouyinAuthBeginResult,
  type DouyinPublishPrepPlan,
  type DouyinStatusReport,
  type DouyinVideoItem,
} from '../services/douyin'
import { useSessionStore } from '../stores/session'

export type DouyinBridgeTab = 'auth' | 'content' | 'publish'

export interface DouyinBridgeModalProps {
  open: boolean
  onClose: () => void
  initialTab?: DouyinBridgeTab
  onImportText?: (text: string, sourceTitle?: string) => void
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

export function DouyinBridgeModal({
  open,
  onClose,
  initialTab = 'auth',
  onImportText,
  publishDefaults,
  onExportJianYing,
  onRenderMP4,
}: DouyinBridgeModalProps) {
  const { t, formatDate } = useI18n()
  const session = useSessionStore((s) => s.session)
  const showAdminLink = canOpenAdminConsole(session)

  const [tab, setTab] = useState<DouyinBridgeTab>(initialTab)
  const [status, setStatus] = useState<DouyinStatusReport | null>(null)
  const [authBegin, setAuthBegin] = useState<DouyinAuthBeginResult | null>(null)
  const [videos, setVideos] = useState<DouyinVideoItem[]>([])
  const [favorites, setFavorites] = useState<DouyinVideoItem[]>([])
  const [sourceList, setSourceList] = useState<'videos' | 'favorites'>('videos')
  const [itemIdInput, setItemIdInput] = useState('')
  const [extractedText, setExtractedText] = useState('')

  const [pubTitle, setPubTitle] = useState(publishDefaults?.title ?? '')
  const [pubDesc, setPubDesc] = useState('')
  const [pubTags, setPubTags] = useState('AI创作, 映创Studio')
  const [pubPlan, setPubPlan] = useState<DouyinPublishPrepPlan | null>(null)

  const [busy, setBusy] = useState(false)
  const [notice, setNotice] = useState('')
  const [error, setError] = useState<unknown>(undefined)

  useEffect(() => {
    if (!open) return
    setTab(initialTab)
    if (publishDefaults?.title) {
      setPubTitle(publishDefaults.title)
    }
  }, [initialTab, open, publishDefaults?.title])

  const loadStatus = useCallback(async () => {
    setError(undefined)
    try {
      const next = await getDouyinUserStatus()
      setStatus(next)
    } catch (err) {
      setError(err)
    }
  }, [])

  useEffect(() => {
    if (!open) return
    void loadStatus()
  }, [loadStatus, open])

  if (!open) return null

  const activeItems = sourceList === 'videos' ? videos : favorites

  async function handleBeginQR(force = false) {
    setBusy(true)
    setError(undefined)
    setNotice('')
    try {
      const res = await beginDouyinAuth(force)
      setAuthBegin(res)
      if (res.status === 'success') {
        setNotice(t('已复用当前有效的抖音授权状态'))
        await loadStatus()
      }
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  async function handleCompleteQR() {
    setBusy(true)
    setError(undefined)
    setNotice('')
    try {
      const res = await completeDouyinAuth()
      if (res.logged_in) {
        setAuthBegin(null)
        setNotice(t('抖音扫码授权已确认生效'))
        await loadStatus()
      } else {
        setNotice(res.message || t('尚未完成扫码确认，请在手机抖音确认后重试'))
      }
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  async function handleLogout() {
    setBusy(true)
    setError(undefined)
    setNotice('')
    try {
      await logoutDouyinAuth()
      setAuthBegin(null)
      setVideos([])
      setFavorites([])
      setNotice(t('已清除当前账号的抖音 CLI 登录态'))
      await loadStatus()
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  async function handleLoadList(kind: 'videos' | 'favorites') {
    setBusy(true)
    setError(undefined)
    setSourceList(kind)
    try {
      const res = kind === 'videos' ? await listDouyinVideos(10) : await listDouyinFavorites(10)
      if (kind === 'videos') {
        setVideos(res.items ?? [])
      } else {
        setFavorites(res.items ?? [])
      }
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  async function handleExtractText(targetId?: string, prefilled?: string) {
    if (prefilled?.trim()) {
      setExtractedText(prefilled.trim())
      return
    }
    const id = (targetId ?? itemIdInput).trim()
    if (!id) return
    setItemIdInput(id)
    setBusy(true)
    setError(undefined)
    try {
      const res = await extractDouyinVideoText(id)
      setExtractedText(res.high_quality_text || '')
      if (!res.high_quality_text) {
        setNotice(t('该作品暂未返回可提取的口播逐字稿'))
      }
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  async function handlePreparePublish() {
    setBusy(true)
    setError(undefined)
    setNotice('')
    try {
      const plan = await prepareDouyinPublish({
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

  return (
    <StudioDialog
      title={t('抖音生态衔接 · douyin-open-cli')}
      onClose={onClose}
      width={760}
    >
      <div className="studio-dialog-body studio-form-stack" data-testid="douyin-bridge-modal">
        <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 12, flexWrap: 'wrap' }}>
          <StudioSegmented<DouyinBridgeTab>
            value={tab}
            onChange={setTab}
            options={[
              { label: t('扫码授权'), value: 'auth' },
              { label: t('作品与收藏文案提取'), value: 'content' },
              { label: t('成片发布衔接'), value: 'publish' },
            ]}
          />
          <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
            <StudioTag tone={status?.installed ? 'success' : 'warning'}>
              {status?.installed ? `${t('CLI 就绪')} ${status.version ?? ''}`.trim() : t('CLI 未安装')}
            </StudioTag>
            <StudioTag tone={status?.logged_in ? 'success' : 'default'}>
              {status?.logged_in ? t('已扫码授权') : t('未授权')}
            </StudioTag>
          </div>
        </div>

        {error !== undefined && <StudioError error={error} />}
        {notice && <Alert type="info" showIcon title={notice} />}

        {status && !status.installed && (
          <Alert
            type="warning"
            showIcon
            title={t('服务端尚未部署内置 douyin-open-cli')}
            description={
              <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
                <span>{status.message || t('需先由管理员安装官方 SHA-256 校验后的 douyin-open-cli 二进制文件，才可启用扫码授权与文案拉取；成片发布衔接仍可生成剪映草稿包。')}</span>
                {showAdminLink && (
                  <div>
                    <Link to="/admin/agent/douyin" onClick={onClose}>
                      <StudioButton size="small" variant="primary">
                        {t('前往管理后台一键安装')}
                      </StudioButton>
                    </Link>
                  </div>
                )}
              </div>
            }
          />
        )}

        {tab === 'auth' && (
          <div className="studio-form-stack">
            <dl className="studio-detail-kv">
              <div className="studio-detail-kv-item">
                <dt>{t('凭据隔离策略')}</dt>
                <dd className="studio-tabular">{status?.auth_isolation_mode || 'per_user_auth_dir'}</dd>
              </div>
              <div className="studio-detail-kv-item">
                <dt>{t('当前授权 OpenID')}</dt>
                <dd className="studio-tabular">{status?.open_id || '—'}</dd>
              </div>
              <div className="studio-detail-kv-item">
                <dt>{t('授权有效期')}</dt>
                <dd className="studio-tabular">{status?.expires_at ? formatDate(status.expires_at) : '—'}</dd>
              </div>
              <div className="studio-detail-kv-item">
                <dt>{t('CLI 写发布支持')}</dt>
                <dd>{status?.write_publish_ready ? t('支持直接投稿') : t('只读 + 剪映草稿桥接')}</dd>
              </div>
            </dl>

            <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
              <StudioButton
                variant="primary"
                disabled={busy || !status?.installed}
                loading={busy}
                data-testid="douyin-auth-begin-btn"
                onClick={() => void handleBeginQR(false)}
              >
                {status?.logged_in ? t('检查 / 刷新二维码') : t('生成抖音扫码二维码')}
              </StudioButton>
              {authBegin?.status === 'pending' && (
                <StudioButton
                  variant="primary"
                  disabled={busy}
                  data-testid="douyin-auth-complete-btn"
                  onClick={() => void handleCompleteQR()}
                >
                  {t('完成扫码，核对状态')}
                </StudioButton>
              )}
              {status?.logged_in && (
                <StudioButton variant="danger" disabled={busy} onClick={() => void handleLogout()}>
                  {t('退出抖音授权')}
                </StudioButton>
              )}
            </div>

            {authBegin?.qr_data_uri && (
              <div
                style={{
                  display: 'flex',
                  gap: 16,
                  alignItems: 'center',
                  padding: 14,
                  borderRadius: 10,
                  border: '1px solid var(--studio-hairline)',
                  background: 'var(--studio-canvas)',
                }}
              >
                <img
                  src={authBegin.qr_data_uri}
                  alt={t('抖音登录二维码')}
                  width={156}
                  height={156}
                  style={{ borderRadius: 8, background: '#fff', padding: 6, flexShrink: 0 }}
                />
                <div style={{ display: 'flex', flexDirection: 'column', gap: 6, fontSize: 13 }}>
                  <strong>{t('请使用手机抖音 App「扫一扫」完成授权')}</strong>
                  <p style={{ margin: 0, color: 'var(--studio-muted)' }}>{authBegin.instructions}</p>
                  {authBegin.expires_at && (
                    <span className="studio-tabular" style={{ fontSize: 12, color: 'var(--studio-muted)' }}>
                      {t('二维码到期时间')}: {formatDate(authBegin.expires_at)}
                    </span>
                  )}
                </div>
              </div>
            )}
          </div>
        )}

        {tab === 'content' && (
          <div className="studio-form-stack">
            <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', alignItems: 'center' }}>
              <StudioButton
                variant={sourceList === 'videos' ? 'primary' : 'default'}
                disabled={busy || !status?.installed}
                onClick={() => void handleLoadList('videos')}
              >
                {t('拉取我的抖音作品')}
              </StudioButton>
              <StudioButton
                variant={sourceList === 'favorites' ? 'primary' : 'default'}
                disabled={busy || !status?.installed}
                onClick={() => void handleLoadList('favorites')}
              >
                {t('拉取收藏对标视频')}
              </StudioButton>
            </div>

            {activeItems.length > 0 && (
              <div className="studio-scroll-panel" style={{ maxBlockSize: 190, display: 'grid', gap: 8 }}>
                {activeItems.map((item) => (
                  <div
                    key={item.item_id}
                    style={{
                      display: 'flex',
                      justifyContent: 'space-between',
                      alignItems: 'center',
                      gap: 10,
                      padding: '8px 10px',
                      borderRadius: 8,
                      border: '1px solid var(--studio-hairline)',
                      background: 'var(--studio-canvas)',
                    }}
                  >
                    <div style={{ minWidth: 0 }}>
                      <div className="studio-ellipsis-1" style={{ fontSize: 13, fontWeight: 500 }}>
                        {item.title || item.item_id}
                      </div>
                      <div className="studio-tabular" style={{ fontSize: 11, color: 'var(--studio-muted)' }}>
                        ID: {item.item_id}
                        {typeof item.play_count === 'number' && item.play_count > 0 ? ` · 播放 ${item.play_count}` : ''}
                        {typeof item.digg_count === 'number' && item.digg_count > 0 ? ` · 点赞 ${item.digg_count}` : ''}
                      </div>
                    </div>
                    <StudioButton
                      size="small"
                      disabled={busy}
                      onClick={() => void handleExtractText(item.item_id, item.high_quality_text)}
                    >
                      {t('提取逐字稿')}
                    </StudioButton>
                  </div>
                ))}
              </div>
            )}

            <div style={{ display: 'flex', gap: 8, alignItems: 'flex-end' }}>
              <div style={{ flex: 1 }}>
                <StudioField label={t('按作品 ID 提取逐字稿 (item_id)')}>
                  {(p) => (
                    <StudioInput
                      {...p}
                      value={itemIdInput}
                      onChange={setItemIdInput}
                      placeholder={t('输入抖音作品 item_id')}
                    />
                  )}
                </StudioField>
              </div>
              <StudioButton
                variant="primary"
                disabled={busy || !itemIdInput.trim() || !status?.installed}
                onClick={() => void handleExtractText()}
              >
                {t('提取文案')}
              </StudioButton>
            </div>

            {extractedText && (
              <div className="studio-form-stack">
                <StudioField label={t('已提取逐字稿内容')}>
                  {(p) => (
                    <StudioTextArea
                      {...p}
                      value={extractedText}
                      onChange={setExtractedText}
                      rows={5}
                    />
                  )}
                </StudioField>
                <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8 }}>
                  {onImportText && (
                    <StudioButton
                      variant="primary"
                      data-testid="douyin-import-text-btn"
                      onClick={() => {
                        onImportText(extractedText)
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

        {tab === 'publish' && (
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
              <div className="studio-form-stack" style={{ padding: 12, borderRadius: 10, border: '1px solid var(--studio-hairline)', background: 'var(--studio-canvas)' }}>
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
      </div>
    </StudioDialog>
  )
}
