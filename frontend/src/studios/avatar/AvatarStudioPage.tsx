import { useCallback, useEffect, useRef, useState } from 'react'
import { useOutletContext } from 'react-router-dom'
import { isLegacyS3Url, isRenderableMediaUrl, resolveMediaUrl } from '../../api'
import { MediaUploadButton } from '../../components/MediaUploadButton'
import { StudioButton } from '../../design-system/components/StudioButton'
import { StudioCard } from '../../design-system/components/StudioCard'
import { StudioDialog } from '../../design-system/components/StudioDialog'
import { StudioEmpty } from '../../design-system/components/StudioEmpty'
import { StudioError } from '../../design-system/components/StudioError'
import { StudioField } from '../../design-system/components/StudioField'
import { StudioInput, StudioTextArea } from '../../design-system/components/StudioInput'
import { StudioSegmented } from '../../design-system/components/StudioSegmented'
import { StudioSelect } from '../../design-system/components/StudioSelect'
import { StudioTag } from '../../design-system/components/StudioTag'
import { StudioShellEmpty } from '../../design-system/StudioShellEmpty'
import { useI18n } from '../../i18n'
import { canAccessAvatarStudio } from '../../permissions'
import {
  createAvatarJob,
  createAvatarProfile,
  enqueueLiveDanmaku,
  listAvatarJobs,
  listAvatarProfiles,
  listLiveSessions,
  negotiateAvatarWebRTC,
  startLiveSession,
  switchLiveState,
  type AvatarJob,
  type AvatarProfile,
  type EngineMode,
  type LiveSession,
  type OutputMode,
  type WebRTCSignalResponse,
} from '../../services/avatar'
import { useSessionStore } from '../../stores/session'
import { useShellStore } from '../../stores/shell'
import '../canvas/canvas.css'

type AvatarTab = 'science' | 'webrtc' | 'live'

const AVATAR_JOBS_PAGE_SIZE = 6

export function AvatarStudioPage() {
  const { t, formatDate } = useI18n()
  const session = useSessionStore((state) => state.session)
  const allowed = canAccessAvatarStudio(session)
  const outletContext = useOutletContext<{ activeWorkspace?: { id: string } } | null>()
  const storeWorkspaceId = useShellStore((state) => state.workspaceId)
  const workspaceId = outletContext?.activeWorkspace?.id ?? storeWorkspaceId ?? 'ws_default'

  const [tab, setTab] = useState<AvatarTab>('science')
  const [profiles, setProfiles] = useState<AvatarProfile[]>([])
  const [jobs, setJobs] = useState<AvatarJob[]>([])
  const [jobsPage, setJobsPage] = useState(1)
  const [detailJob, setDetailJob] = useState<AvatarJob | null>(null)
  const [liveSessions, setLiveSessions] = useState<LiveSession[]>([])
  const [selectedProfileId, setSelectedProfileId] = useState('')
  const [activeLiveId, setActiveLiveId] = useState('')
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)

  // Profile creation state
  const [profileName, setProfileName] = useState('')
  const [portraitUrl, setPortraitUrl] = useState('')
  const [baseVideoUrl, setBaseVideoUrl] = useState('')
  const [voiceId, setVoiceId] = useState('voice_corp_narrator')
  const [preferredEngine, setPreferredEngine] = useState<EngineMode>('musetalk_1_5')

  // Science explainer synthesis state
  const [scriptText, setScriptText] = useState('')

  // WebRTC full-duplex conversation state
  const [bargeInEnabled, setBargeInEnabled] = useState(true)
  const [rtcState, setRtcState] = useState<WebRTCSignalResponse | null>(null)
  const [rtcConnState, setRtcConnState] = useState<'idle' | 'connecting' | 'connected' | 'closed'>('idle')
  const rtcPeerRef = useRef<RTCPeerConnection | null>(null)

  // Live broadcast director state
  const [liveTitle, setLiveTitle] = useState('')
  const [outputMode, setOutputMode] = useState<OutputMode>('obs_clean')
  const [rtmpUrl, setRtmpUrl] = useState('')
  const [danmakuAuthor, setDanmakuAuthor] = useState('观众')
  const [danmakuText, setDanmakuText] = useState('')

  useEffect(() => {
    if (!allowed) return
    const controller = new AbortController()
    const { signal } = controller

    async function loadWorkspace() {
      try {
        const [nextProfiles, nextJobs, nextLiveSessions] = await Promise.all([
          listAvatarProfiles(workspaceId, signal),
          listAvatarJobs(workspaceId, signal),
          listLiveSessions(workspaceId, signal),
        ])
        if (signal.aborted) return
        setError(null)
        setProfiles(nextProfiles)
        setJobs(nextJobs)
        setLiveSessions(nextLiveSessions)
        setSelectedProfileId((current) =>
          nextProfiles.some((profile) => profile.id === current) ? current : (nextProfiles[0]?.id ?? ''),
        )
        setActiveLiveId((current) =>
          nextLiveSessions.some((session) => session.id === current) ? current : (nextLiveSessions[0]?.id ?? ''),
        )
      } catch (err) {
        if (!signal.aborted) setError(err)
      }
    }
    void loadWorkspace()
    return () => controller.abort()
  }, [allowed, workspaceId])

  useEffect(() => {
    return () => {
      rtcPeerRef.current?.close()
      rtcPeerRef.current = null
    }
  }, [])

  const [portraitQualityHint, setPortraitQualityHint] = useState('')
  const broadcastObsState = useCallback(
    (session: LiveSession, takeover: boolean) => {
      const profile = profiles.find((p) => p.id === session.avatar_profile_id)
      const payload = {
        portraitUrl: profile?.portrait_image_url ?? '',
        scriptText: session.script_queue?.[session.script_queue.length - 1] ?? '',
        takeover,
        updatedAt: new Date().toISOString(),
      }
      try {
        window.localStorage.setItem(`studio.obs.state.${session.id}`, JSON.stringify(payload))
      } catch {
        // ignore unavailable localStorage
      }
      try {
        if (typeof BroadcastChannel !== 'undefined') {
          const ch = new BroadcastChannel(`studio-obs-${session.id}`)
          ch.postMessage(payload)
          ch.close()
        }
      } catch {
        // ignore BroadcastChannel restrictions
      }
    },
    [profiles],
  )

  useEffect(() => {
    if (!allowed || !portraitUrl || !isRenderableMediaUrl(portraitUrl) || typeof Image === 'undefined') {
      return
    }
    let active = true
    const img = new Image()
    img.onload = () => {
      if (!active) return
      if (img.naturalWidth < 512 || img.naturalHeight < 512) {
        setPortraitQualityHint(`${img.naturalWidth}×${img.naturalHeight} · ${t('建议使用 512px 以上清晰正脸图')}`)
      } else {
        setPortraitQualityHint(`${img.naturalWidth}×${img.naturalHeight}`)
      }
    }
    img.onerror = () => {
      if (active) setPortraitQualityHint('')
    }
    img.src = resolveMediaUrl(portraitUrl)
    return () => {
      active = false
    }
  }, [allowed, portraitUrl, t])

  if (!allowed) {
    return (
      <StudioShellEmpty
        kind="no-access"
        badge="403"
        icon="shield"
        title={t('当前账户无权访问数字人演播厅')}
        description={t('仅系统管理员可在当前阶段访问该工作台。')}
      />
    )
  }

  const activeLive = liveSessions.find((s) => s.id === activeLiveId) ?? liveSessions[0] ?? null

  const handleCreateProfile = async () => {
    if (!profileName.trim() || (!portraitUrl.trim() && !baseVideoUrl.trim())) return
    setBusy(true)
    setError(null)
    try {
      const created = await createAvatarProfile({
        workspace_id: workspaceId,
        name: profileName.trim(),
        portrait_image_url: portraitUrl.trim() || undefined,
        base_video_url: baseVideoUrl.trim() || undefined,
        voice_id: voiceId.trim() || 'voice_corp_narrator',
        preferred_engine: preferredEngine,
      })
      setProfiles((prev) => [created, ...prev])
      setSelectedProfileId(created.id)
      setProfileName('')
      setPortraitUrl('')
      setBaseVideoUrl('')
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleCreateScienceJob = async () => {
    const profId = selectedProfileId || profiles[0]?.id
    if (!profId || !scriptText.trim()) return
    setBusy(true)
    setError(null)
    try {
      const created = await createAvatarJob({
        workspace_id: workspaceId,
        avatar_profile_id: profId,
        engine_mode: preferredEngine,
        script_text: scriptText.trim(),
        resolution: '1080p',
        fps: 25,
      })
      setJobs((prev) => [created, ...prev])
      setScriptText('')
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleConnectWebRTC = async () => {
    const profId = selectedProfileId || profiles[0]?.id
    if (!profId) return
    setBusy(true)
    setError(null)
    setRtcConnState('connecting')
    try {
      rtcPeerRef.current?.close()
      rtcPeerRef.current = null

      if (typeof RTCPeerConnection === 'undefined') throw new Error(t('浏览器不支持实时对话'))
      const peer = new RTCPeerConnection({ iceServers: [{ urls: 'stun:stun.l.google.com:19302' }] })
      rtcPeerRef.current = peer
      peer.createDataChannel('studio-control')
      const offer = await peer.createOffer()
      await peer.setLocalDescription(offer)
      const sdpOffer = offer.sdp ?? ''
      const res = await negotiateAvatarWebRTC({
        avatar_profile_id: profId,
        sdp_offer: sdpOffer,
        barge_in_enabled: bargeInEnabled,
      })

      if (peer !== rtcPeerRef.current) return
      const syncConnection = () => {
        if (peer !== rtcPeerRef.current) return
        const state = peer.connectionState
        setRtcConnState(state === 'connected' ? 'connected' :
          state === 'new' || state === 'connecting' ? 'connecting' : 'closed')
      }
      peer.onconnectionstatechange = syncConnection
      await peer.setRemoteDescription({ type: 'answer', sdp: res.sdp_answer })
      setRtcState(res)
      syncConnection()
    } catch (err) {
      rtcPeerRef.current?.close()
      rtcPeerRef.current = null
      setRtcState(null)
      setRtcConnState('closed')
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleDisconnectWebRTC = () => {
    rtcPeerRef.current?.close()
    rtcPeerRef.current = null
    setRtcConnState('closed')
    setRtcState(null)
  }

  const handleOpenObsWindow = () => {
    if (!activeLive || typeof window === 'undefined') return
    broadcastObsState(activeLive, activeLive.state === 'human_takeover')
    window.open(
      `/obs/live/${encodeURIComponent(activeLive.id)}`,
      '_blank',
      'noopener,noreferrer,width=1280,height=720',
    )
  }

  const handleStartLive = async () => {
    const profId = selectedProfileId || profiles[0]?.id
    if (!profId || !liveTitle.trim()) return
    setBusy(true)
    setError(null)
    try {
      const created = await startLiveSession({
        workspace_id: workspaceId,
        avatar_profile_id: profId,
        title: liveTitle.trim(),
        output_mode: outputMode,
        rtmp_target_url: outputMode === 'rtmp_push' ? rtmpUrl.trim() : undefined,
        script_queue: [t('欢迎进入企业私有合规科普直播间')],
      })
      setLiveSessions((prev) => [created, ...prev])
      setActiveLiveId(created.id)
      setLiveTitle('')
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleEnqueueDanmaku = async () => {
    if (!activeLive || !danmakuText.trim()) return
    setBusy(true)
    setError(null)
    try {
      const updated = await enqueueLiveDanmaku(activeLive.id, {
        author: danmakuAuthor.trim() || '观众',
        content: danmakuText.trim(),
        priority: 10,
      })
      setLiveSessions((prev) => prev.map((s) => (s.id === updated.id ? updated : s)))
      setDanmakuText('')
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleSwitchLiveState = async (targetState: LiveSession['state']) => {
    if (!activeLive) return
    setBusy(true)
    setError(null)
    try {
      const updated = await switchLiveState(activeLive.id, targetState)
      setLiveSessions((prev) => prev.map((s) => (s.id === updated.id ? updated : s)))
      broadcastObsState(updated, targetState === 'human_takeover')
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="studio-audio-page">
      <header className="studio-page-header">
        <div>
          <h1>{t('自研数字人演播厅')}</h1>
          <p>{t('仅管理员可见 · 支持企业形象建档、科普口播成片、实时对话与防风控直播导播。')}</p>
        </div>
        <div className="studio-header-actions">
          <StudioTag tone="warning">{t('管理员专控 · AI 水印')}</StudioTag>
          {portraitQualityHint && <StudioTag>{portraitQualityHint}</StudioTag>}
          <StudioSegmented<AvatarTab>
            value={tab}
            onChange={setTab}
            options={[
              { label: t('形象建档与科普成片'), value: 'science' },
              { label: t('WebRTC 全双工实时对话'), value: 'webrtc' },
              { label: t('防风控直播导播台'), value: 'live' },
            ]}
          />
        </div>
      </header>

      {error ? <StudioError error={error} /> : null}

      {tab === 'science' && (
        <div className="studio-audio-grid">
          <StudioCard title={t('数字人形象与声纹建档')} eyebrow={t('形象与声纹')}>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
              <StudioField label={t('形象名称')} required>
                {(props) => (
                  <StudioInput {...props} value={profileName} onChange={setProfileName} />
                )}
              </StudioField>
              <StudioField label={t('正脸参考图地址')}>
                {(props) => (
                  <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                    <StudioInput
                      {...props}
                      value={portraitUrl}
                      onChange={setPortraitUrl}
                      placeholder={t('上传本地文件或粘贴媒体链接')}
                    />
                    <MediaUploadButton
                      workspaceId={workspaceId}
                      kind="image"
                      accept="image/*"
                      testId="avatar-portrait-upload"
                      onError={setError}
                      onUploaded={(asset) => setPortraitUrl(asset.media_url)}
                    />
                    {isLegacyS3Url(portraitUrl) && (
                      <div style={{ fontSize: 12, color: 'var(--studio-muted)' }}>
                        {t('旧版 s3:// 地址无法在浏览器直接预览，可重新上传本地文件')}
                      </div>
                    )}
                    {isRenderableMediaUrl(portraitUrl) && (
                      <img
                        src={resolveMediaUrl(portraitUrl)}
                        alt={t('媒体预览')}
                        style={{
                          maxWidth: 160,
                          maxHeight: 120,
                          objectFit: 'cover',
                          borderRadius: 6,
                          border: '1px solid var(--studio-hairline)',
                        }}
                      />
                    )}
                  </div>
                )}
              </StudioField>
              <StudioField label={t('30s 坐姿底板视频（MuseTalk 用）')}>
                {(props) => (
                  <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                    <StudioInput
                      {...props}
                      value={baseVideoUrl}
                      onChange={setBaseVideoUrl}
                      placeholder={t('上传本地文件或粘贴媒体链接')}
                    />
                    <MediaUploadButton
                      workspaceId={workspaceId}
                      kind="video"
                      accept="video/*"
                      testId="avatar-video-upload"
                      onError={setError}
                      onUploaded={(asset) => setBaseVideoUrl(asset.media_url)}
                    />
                    {isLegacyS3Url(baseVideoUrl) && (
                      <div style={{ fontSize: 12, color: 'var(--studio-muted)' }}>
                        {t('旧版 s3:// 地址无法在浏览器直接预览，可重新上传本地文件')}
                      </div>
                    )}
                    {isRenderableMediaUrl(baseVideoUrl) && (
                      <video
                        controls
                        crossOrigin="use-credentials"
                        src={resolveMediaUrl(baseVideoUrl)}
                        style={{ maxWidth: 240, maxHeight: 140, borderRadius: 6 }}
                      />
                    )}
                  </div>
                )}
              </StudioField>
              <StudioField label={t('绑定声纹 ID')} required>
                {(props) => <StudioInput {...props} value={voiceId} onChange={setVoiceId} />}
              </StudioField>
              <StudioField label={t('首选驱动引擎')}>
                {(props) => (
                  <StudioSelect
                    id={props.id}
                    value={preferredEngine}
                    options={[
                      { label: 'MuseTalk 1.5 (1080p/25fps)', value: 'musetalk_1_5' },
                      { label: 'EchoMimicV2 (Single Portrait)', value: 'echomimic_v2' },
                      { label: 'SoulX-FlashHead RTC', value: 'flashhead_rtc' },
                    ]}
                    onChange={(val) => setPreferredEngine(val as EngineMode)}
                  />
                )}
              </StudioField>
              <StudioButton variant="primary" loading={busy} onClick={() => void handleCreateProfile()}>
                {t('创建数字人档案')}
              </StudioButton>
            </div>
          </StudioCard>

          <StudioCard title={t('1080p 科普成片合成队列')} eyebrow={`${profiles.length} ${t('个形象档案')}`}>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
              <StudioField label={t('选择数字人档案')}>
                {(props) => (
                  <StudioSelect
                    id={props.id}
                    value={selectedProfileId}
                    options={profiles.map((p) => ({ label: p.name, value: p.id }))}
                    onChange={setSelectedProfileId}
                  />
                )}
              </StudioField>
              <StudioField label={t('科普口播文稿')} required>
                {(props) => (
                  <StudioTextArea {...props} rows={3} value={scriptText} onChange={setScriptText} />
                )}
              </StudioField>
              <StudioButton
                variant="primary"
                disabled={profiles.length === 0}
                loading={busy}
                onClick={() => void handleCreateScienceJob()}
              >
                {t('生成 1080p 科普成片')}
              </StudioButton>

              {jobs.length === 0 ? (
                <StudioEmpty title={t('暂无成片合成任务')} />
              ) : (
                <>
                  <div
                    className="studio-scroll-panel"
                    role="region"
                    tabIndex={0}
                    aria-label={t('1080p 科普成片合成队列')}
                    style={{
                      maxBlockSize: 'min(440px, calc(100dvh - 380px))',
                      display: 'flex',
                      flexDirection: 'column',
                      gap: 10,
                      paddingInlineEnd: 4,
                    }}
                  >
                    {jobs
                      .slice(
                        (Math.min(jobsPage, Math.max(1, Math.ceil(jobs.length / AVATAR_JOBS_PAGE_SIZE))) - 1) *
                          AVATAR_JOBS_PAGE_SIZE,
                        Math.min(jobsPage, Math.max(1, Math.ceil(jobs.length / AVATAR_JOBS_PAGE_SIZE))) *
                          AVATAR_JOBS_PAGE_SIZE,
                      )
                      .map((job) => (
                        <div
                          key={job.id}
                          data-testid={`avatar-job-card-${job.id}`}
                          style={{
                            padding: 10,
                            border: '1px solid var(--studio-hairline)',
                            borderRadius: 8,
                            background: 'var(--studio-canvas)',
                            display: 'flex',
                            flexDirection: 'column',
                            gap: 6,
                          }}
                        >
                          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 6, flexWrap: 'wrap' }}>
                            <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                              <StudioTag tone="success">{job.engine_mode}</StudioTag>
                              <StudioTag>{`${job.resolution} / ${job.fps}fps`}</StudioTag>
                              {job.ai_watermark_applied && <StudioTag tone="warning">{t('强制 AI 生成水印')}</StudioTag>}
                              <StudioTag>{job.status}</StudioTag>
                            </div>
                            <StudioButton
                              size="small"
                              data-testid={`avatar-job-detail-${job.id}`}
                              onClick={() => setDetailJob(job)}
                            >
                              {t('查看详情')}
                            </StudioButton>
                          </div>
                          <div className="studio-line-clamp-2" style={{ fontSize: 13 }} title={job.script_text}>
                            {job.script_text}
                          </div>
                        </div>
                      ))}
                  </div>
                  {jobs.length > AVATAR_JOBS_PAGE_SIZE && (
                    <div
                      data-testid="avatar-jobs-pagination"
                      style={{
                        display: 'flex',
                        justifyContent: 'space-between',
                        alignItems: 'center',
                        gap: 8,
                        paddingTop: 8,
                        borderTop: '1px solid var(--studio-hairline)',
                      }}
                    >
                      <span style={{ fontSize: 12, color: 'var(--studio-muted)' }}>
                        {`${t('共')} ${jobs.length} ${t('条记录')} · ${t('页码')} ${Math.min(
                          jobsPage,
                          Math.ceil(jobs.length / AVATAR_JOBS_PAGE_SIZE),
                        )} / ${Math.ceil(jobs.length / AVATAR_JOBS_PAGE_SIZE)}`}
                      </span>
                      <div style={{ display: 'flex', gap: 6 }}>
                        <StudioButton
                          size="small"
                          disabled={jobsPage <= 1}
                          onClick={() => setJobsPage((p) => Math.max(1, p - 1))}
                        >
                          {t('上一页')}
                        </StudioButton>
                        <StudioButton
                          size="small"
                          disabled={jobsPage >= Math.ceil(jobs.length / AVATAR_JOBS_PAGE_SIZE)}
                          onClick={() =>
                            setJobsPage((p) => Math.min(Math.ceil(jobs.length / AVATAR_JOBS_PAGE_SIZE), p + 1))
                          }
                        >
                          {t('下一页')}
                        </StudioButton>
                      </div>
                    </div>
                  )}
                </>
              )}
            </div>
          </StudioCard>
        </div>
      )}

      {tab === 'webrtc' && (
        <StudioCard title={t('WebRTC 全双工实时对话 · SoulX-FlashHead + Silero VAD')}>
          <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
            <div style={{ display: 'flex', gap: 10, alignItems: 'center', flexWrap: 'wrap' }}>
              <StudioSelect
                value={selectedProfileId}
                aria-label={t('选择数字人档案')}
                options={profiles.map((p) => ({ label: p.name, value: p.id }))}
                onChange={setSelectedProfileId}
              />
              <StudioButton
                variant={bargeInEnabled ? 'primary' : 'default'}
                active={bargeInEnabled}
                onClick={() => setBargeInEnabled((prev) => !prev)}
              >
                {bargeInEnabled ? t('Silero VAD 语音打断: 开启') : t('Silero VAD 语音打断: 关闭')}
              </StudioButton>
              <StudioButton
                variant="primary"
                disabled={profiles.length === 0}
                loading={busy}
                onClick={() => void handleConnectWebRTC()}
              >
                {t('发起 WebRTC 信令协商')}
              </StudioButton>
              {rtcConnState === 'connected' && (
                <StudioButton variant="danger" onClick={handleDisconnectWebRTC}>
                  {t('断开 WebRTC')}
                </StudioButton>
              )}
              <StudioTag>{`${t('Peer 状态')}: ${rtcConnState}`}</StudioTag>
            </div>
            {rtcState && (
              <div style={{ padding: 12, border: '1px solid var(--studio-hairline)', borderRadius: 8 }}>
                <div style={{ display: 'flex', gap: 8, marginBottom: 8 }}>
                  <StudioTag tone="success">{`${t('已协商通道')}: ${rtcState.session_id}`}</StudioTag>
                  <StudioTag>{rtcState.vad}</StudioTag>
                  {rtcState.ai_watermark_applied && <StudioTag tone="warning">{t('强制 AI 生成水印')}</StudioTag>}
                </div>
                <pre className="studio-mono" style={{ fontSize: 12, margin: 0 }}>{rtcState.sdp_answer}</pre>
              </div>
            )}
          </div>
        </StudioCard>
      )}

      {tab === 'live' && (
        <div className="studio-audio-grid">
          <StudioCard title={t('开播设置 · OBS 纯净源 / RTMP 双输出')}>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
              <StudioField label={t('直播间标题')} required>
                {(props) => <StudioInput {...props} value={liveTitle} onChange={setLiveTitle} />}
              </StudioField>
              <StudioField label={t('输出模式')}>
                {(props) => (
                  <StudioSelect
                    id={props.id}
                    value={outputMode}
                    options={[
                      { label: t('OBS 浏览器纯净源 (防风控推荐)'), value: 'obs_clean' },
                      { label: t('自建 RTMP 推流'), value: 'rtmp_push' },
                    ]}
                    onChange={(v) => setOutputMode(v as OutputMode)}
                  />
                )}
              </StudioField>
              {outputMode === 'rtmp_push' && (
                <StudioField label={t('目标 RTMP 推流地址')} required>
                  {(props) => <StudioInput {...props} value={rtmpUrl} onChange={setRtmpUrl} />}
                </StudioField>
              )}
              <StudioButton
                variant="primary"
                disabled={profiles.length === 0}
                loading={busy}
                onClick={() => void handleStartLive()}
              >
                {t('开启 AI 脚本巡航直播')}
              </StudioButton>
            </div>
          </StudioCard>

          <StudioCard title={t('实时导播控制 · 弹幕插播与真人接管')}>
            {!activeLive ? (
              <StudioEmpty title={t('暂无运行中的直播场次')} />
            ) : (
              <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
                <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', alignItems: 'center' }}>
                  <strong>{activeLive.title}</strong>
                  <StudioTag tone="success">{`${t('当前导播状态')}: ${activeLive.state}`}</StudioTag>
                  {activeLive.human_takeover_active && (
                    <StudioTag tone="error">{t('真人麦克风接管中')}</StudioTag>
                  )}
                  <StudioTag tone="warning">{activeLive.output_mode}</StudioTag>
                </div>

                <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
                  <StudioButton
                    variant="danger"
                    loading={busy}
                    onClick={() => void handleSwitchLiveState('human_takeover')}
                  >
                    {t('真人麦克风一键接管')}
                  </StudioButton>
                  <StudioButton
                    loading={busy}
                    onClick={() => void handleSwitchLiveState('script_cruise')}
                  >
                    {t('恢复 AI 脚本巡航')}
                  </StudioButton>
                  <StudioButton
                    loading={busy}
                    onClick={() => void handleSwitchLiveState('stopped')}
                  >
                    {t('结束直播')}
                  </StudioButton>
                  <StudioButton variant="primary" onClick={handleOpenObsWindow}>
                    {t('打开 OBS 纯净源窗口')}
                  </StudioButton>
                </div>

                <div className="studio-mono" style={{ fontSize: 12, color: 'var(--studio-muted)' }}>
                  {`${t('OBS 浏览器源路径')}: /obs/live/${activeLive.id}`}
                </div>

                <div style={{ display: 'grid', gridTemplateColumns: '120px 1fr auto', gap: 8 }}>
                  <StudioInput
                    value={danmakuAuthor}
                    aria-label={t('弹幕观众昵称')}
                    onChange={setDanmakuAuthor}
                  />
                  <StudioInput
                    value={danmakuText}
                    aria-label={t('高优弹幕插播内容')}
                    placeholder={t('输入观众弹幕触发 Agent 优先插播回复')}
                    onChange={setDanmakuText}
                  />
                  <StudioButton variant="primary" loading={busy} onClick={() => void handleEnqueueDanmaku()}>
                    {t('触发弹幕插播')}
                  </StudioButton>
                </div>

                {activeLive.danmaku_queue.length > 0 && (
                  <div
                    className="studio-scroll-panel"
                    role="region"
                    tabIndex={0}
                    aria-label={t('高优弹幕插播内容')}
                    style={{
                      maxBlockSize: 220,
                      display: 'flex',
                      flexDirection: 'column',
                      gap: 6,
                      paddingInlineEnd: 4,
                    }}
                  >
                    {activeLive.danmaku_queue.map((dm) => (
                      <div key={dm.id} style={{ fontSize: 12, color: 'var(--studio-muted)' }}>
                        {`[P${dm.priority}] ${dm.author}: ${dm.content}`}
                      </div>
                    ))}
                  </div>
                )}
              </div>
            )}
          </StudioCard>
        </div>
      )}

      {detailJob && (
        <StudioDialog
          title={`${t('成片任务详情')} · ${detailJob.id}`}
          width={720}
          onClose={() => setDetailJob(null)}
        >
          <div data-testid="avatar-job-detail-dialog">
            <div className="studio-dialog-body" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
              <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                <StudioTag tone="success">{detailJob.engine_mode}</StudioTag>
                <StudioTag>{`${detailJob.resolution} / ${detailJob.fps}fps`}</StudioTag>
                <StudioTag>{detailJob.status}</StudioTag>
                {detailJob.ai_watermark_applied && <StudioTag tone="warning">{t('强制 AI 生成水印')}</StudioTag>}
              </div>
              <dl className="studio-detail-kv">
                <div className="studio-detail-kv-item">
                  <dt>{t('任务编号')}</dt>
                  <dd className="studio-mono">{detailJob.id}</dd>
                </div>
                <div className="studio-detail-kv-item">
                  <dt>{t('创建时间')}</dt>
                  <dd className="studio-tabular">
                    {detailJob.created_at ? formatDate(detailJob.created_at) : '—'}
                  </dd>
                </div>
              </dl>
              <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                <span style={{ fontSize: 12, fontWeight: 600, color: 'var(--studio-muted)' }}>
                  {t('完整口播文稿')}
                </span>
                <div className="studio-detail-prompt-box" data-testid="avatar-job-detail-script">
                  {detailJob.script_text}
                </div>
              </div>
              {detailJob.output_url && isRenderableMediaUrl(detailJob.output_url) && (
                <video
                  controls
                  crossOrigin="use-credentials"
                  src={resolveMediaUrl(detailJob.output_url)}
                  style={{ width: '100%', maxHeight: 280, borderRadius: 8 }}
                />
              )}
            </div>
            <div className="studio-dialog-actions">
              <StudioButton size="small" onClick={() => setDetailJob(null)}>
                {t('关闭')}
              </StudioButton>
            </div>
          </div>
        </StudioDialog>
      )}
    </div>
  )
}
