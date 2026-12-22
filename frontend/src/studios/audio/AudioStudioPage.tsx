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
import { SendToTargetDialog, type HandoffSelection } from '../../design-system/components/SendToTargetDialog'
import { StudioTag } from '../../design-system/components/StudioTag'
import { useI18n } from '../../i18n'
import { startCopilotRun } from '../../services/agent'
import {
  cloneVoice,
  createDubbingProject,
  createTranscript,
  deleteDubbingProject,
  deleteVoice,
  exportDubbingBundle,
  exportSubtitles,
  generateSoundFX,
  listDubbingProjects,
  listTranscripts,
  listVoices,
  synthesizeDubbingLine,
  updateDubbingProject,
  updateTranscriptSegments,
  type DubbingLine,
  type DubbingProject,
  type Transcript,
  type TranscriptSegment,
  type VoiceProfile,
  type VoiceScope,
} from '../../services/audio'
import { createLibraryAsset } from '../../services/assets'
import { getTask, onTaskRetried, retryTask, listPublicSlots, type ResolvedSlotView } from '../../services/catalog'
import { type TimelineTrack } from '../../services/editor'
import { handoffClipsToEditor } from '../../services/handoff'
import { normalizeDurationMS, resolveAudioDurationMS } from '../../utils/mediaDuration'
import { useShellStore } from '../../stores/shell'
import '../canvas/canvas.css'
import { downloadBlob } from '../download'
import { WaveformPreview } from './WaveformPreview'

type AudioLabTab = 'voices' | 'dubbing' | 'sfx' | 'realtime' | 'asr'

interface SoundFXGenerationItem {
  id: string
  kind: 'bgm' | 'sfx'
  style: string
  prompt: string
  durationSec: number
  status: 'queued' | 'running' | 'succeeded' | 'failed'
  outputUrl?: string
  mode?: string
  error?: string
}

interface RealtimeTurn {
  id: string
  role: 'user' | 'assistant'
  text: string
  createdAt: string
}

interface SpeechRecognitionAlternativeLike {
  transcript?: string
}
interface SpeechRecognitionResultLike {
  0?: SpeechRecognitionAlternativeLike
}
interface SpeechRecognitionEventLike {
  results?: ArrayLike<SpeechRecognitionResultLike>
}
interface SpeechRecognitionLike {
  lang: string
  interimResults: boolean
  maxAlternatives: number
  onresult: ((ev: SpeechRecognitionEventLike) => void) | null
  onerror: (() => void) | null
  onend: (() => void) | null
  start: () => void
  stop: () => void
}

export function AudioStudioPage() {
  const { t, formatDate } = useI18n()
  const outletContext = useOutletContext<{ activeWorkspace?: { id: string } } | null>()
  const storeWorkspaceId = useShellStore((state) => state.workspaceId)
  const pendingUiAction = useShellStore((state) => state.pendingUiAction)
  const consumeUiAction = useShellStore((state) => state.consumeUiAction)
  const workspaceId = outletContext?.activeWorkspace?.id ?? storeWorkspaceId ?? 'ws_default'

  const [tab, setTab] = useState<AudioLabTab>('voices')
  const [error, setError] = useState<unknown>(null)
  const [notice, setNotice] = useState('')
  const [busy, setBusy] = useState(false)
  const [pushingLineId, setPushingLineId] = useState<string | null>(null)
  const [pushingAsr, setPushingAsr] = useState(false)

  // Voice Workshop state
  const [voices, setVoices] = useState<VoiceProfile[]>([])
  const [detailVoice, setDetailVoice] = useState<VoiceProfile | null>(null)
  const [voiceName, setVoiceName] = useState('')
  const [voiceScope, setVoiceScope] = useState<VoiceScope>('self')
  const [voiceLang, setVoiceLang] = useState('zh-CN')
  const [refAudioUrl, setRefAudioUrl] = useState('')
  const [refDuration, setRefDuration] = useState('8')
  const [refTranscript, setRefTranscript] = useState('')

  // Dubbing Studio state
  const [dubbingProjects, setDubbingProjects] = useState<DubbingProject[]>([])
  const [selectedDubbingId, setSelectedDubbingId] = useState('')
  const [newDubbingTitle, setNewDubbingTitle] = useState('')
  const [draftLines, setDraftLines] = useState<DubbingLine[]>([])
  const [savingLineId, setSavingLineId] = useState<string | null>(null)
  const [resolvedTaskIds, setResolvedTaskIds] = useState<Record<string, boolean>>({})
  const [lineTaskErrors, setLineTaskErrors] = useState<Record<string, string>>({})
  const [lineDurations, setLineDurations] = useState<Record<string, number>>({})
  const [handoffReq, setHandoffReq] = useState<
    | { kind: 'sfx'; item: SoundFXGenerationItem; trackKind: TimelineTrack['kind'] }
    | { kind: 'line'; line: DubbingLine; trackKind: 'voice' }
    | { kind: 'transcript'; trackKind: 'subtitle' }
    | null
  >(null)

  // BGM / SFX Studio state
  const [sfxKind, setSfxKind] = useState<'bgm' | 'sfx'>('bgm')
  const [sfxStyle, setSfxStyle] = useState('guofeng')
  const [sfxDuration, setSfxDuration] = useState('5')
  const [sfxPrompt, setSfxPrompt] = useState('')
  const [sfxItems, setSfxItems] = useState<SoundFXGenerationItem[]>([])
  const [pushingSfxId, setPushingSfxId] = useState<string | null>(null)

  // Realtime Voice Conversation state
  const [audioSlots, setAudioSlots] = useState<ResolvedSlotView[]>([])
  const [realtimeTurns, setRealtimeTurns] = useState<RealtimeTurn[]>([])
  const [realtimeInput, setRealtimeInput] = useState('')
  const [realtimeBusy, setRealtimeBusy] = useState(false)
  const [listening, setListening] = useState(false)
  const [autoSpeakReply, setAutoSpeakReply] = useState(true)
  const recognitionRef = useRef<SpeechRecognitionLike | null>(null)

  // ASR Transcription state
  const [transcripts, setTranscripts] = useState<Transcript[]>([])
  const [selectedTranscriptId, setSelectedTranscriptId] = useState('')
  const [asrTitle, setAsrTitle] = useState('')
  const [asrMediaUrl, setAsrMediaUrl] = useState('')
  const [asrHotwords, setAsrHotwords] = useState('映创,AI工作台')
  const [asrDiarization, setAsrDiarization] = useState(true)
  const [draftSegments, setDraftSegments] = useState<TranscriptSegment[]>([])
  const [subtitleOffsetMs, setSubtitleOffsetMs] = useState('0')
  const [batchDubbing, setBatchDubbing] = useState(false)
  const [subtitlePreview, setSubtitlePreview] = useState<{ format: 'srt' | 'vtt'; text: string } | null>(null)

  const refreshAll = useCallback(async () => {
    setError(null)
    try {
      const [vList, dList, tList] = await Promise.all([
        listVoices(workspaceId),
        listDubbingProjects(workspaceId),
        listTranscripts(workspaceId),
      ])
      setVoices(vList)
      setDubbingProjects(dList)
      setSelectedDubbingId((prev) => {
        if (prev || !dList[0]) return prev
        setDraftLines(dList[0].lines_json ?? [])
        return dList[0].id
      })
      setTranscripts(tList)
      setSelectedTranscriptId((prev) => {
        if (prev || !tList[0]) return prev
        setDraftSegments(tList[0].segments_json ?? [])
        return tList[0].id
      })
    } catch (err) {
      setError(err)
    }
  }, [workspaceId])

  useEffect(() => {
    void refreshAll()
    listPublicSlots()
      .then((items) => setAudioSlots(items ?? []))
      .catch(() => setAudioSlots([]))
  }, [refreshAll])

  const handleCloneVoice = async () => {
    const duration = Number(refDuration)
    if (!voiceName.trim() || !refAudioUrl.trim() || Number.isNaN(duration)) return
    setBusy(true)
    setError(null)
    try {
      const created = await cloneVoice({
        workspace_id: workspaceId,
        scope: voiceScope,
        name: voiceName.trim(),
        language: voiceLang,
        engine: 'cosyvoice_2',
        reference_audio_url: refAudioUrl.trim(),
        reference_duration_sec: duration,
        reference_transcript: refTranscript.trim() || undefined,
      })
      setVoices((prev) => [created, ...prev])
      setVoiceName('')
      setRefAudioUrl('')
      setRefTranscript('')
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleDeleteVoice = async (voiceId: string) => {
    setError(null)
    try {
      await deleteVoice(voiceId)
      setVoices((prev) => prev.filter((v) => v.id !== voiceId))
    } catch (err) {
      setError(err)
    }
  }

  const handleCreateDubbing = async () => {
    if (!newDubbingTitle.trim()) return
    setBusy(true)
    setError(null)
    try {
      const defaultVoiceId = voices[0]?.id ?? 'voice_corp_narrator'
      const created = await createDubbingProject({
        workspace_id: workspaceId,
        title: newDubbingTitle.trim(),
        lines_json: [
          {
            id: `line_${Date.now()}`,
            character_name: t('旁白'),
            voice_id: defaultVoiceId,
            text: t('欢迎收看本期企业科普内容。'),
            emotion: 'neutral',
            speed: 1,
            pause_ms: 250,
          },
        ],
      })
      setDubbingProjects((prev) => [created, ...prev])
      setSelectedDubbingId(created.id)
      setDraftLines(created.lines_json ?? [])
      setNewDubbingTitle('')
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleSaveDubbing = async () => {
    if (!selectedDubbingId) return
    setBusy(true)
    setError(null)
    try {
      const updated = await updateDubbingProject(selectedDubbingId, { lines_json: draftLines })
      setDubbingProjects((prev) => prev.map((p) => (p.id === updated.id ? updated : p)))
      setDraftLines(updated.lines_json ?? [])
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleSynthesizeLine = async (lineId: string) => {
    if (!selectedDubbingId) return
    setBusy(true)
    setError(null)
    try {
      const res = await synthesizeDubbingLine(selectedDubbingId, lineId)
      setLineTaskErrors((prev) => ({ ...prev, [lineId]: '' }))
      setDubbingProjects((prev) => prev.map((p) => (p.id === res.project.id ? res.project : p)))
      setDraftLines(res.project.lines_json ?? [])
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  useEffect(() => {
    const pending = draftLines.filter(
      (line) =>
        Boolean(line.output_task_id) &&
        !isRenderableMediaUrl(line.output_url) &&
        !resolvedTaskIds[line.output_task_id!],
    )
    if (pending.length === 0) return undefined
    let cancelled = false
    const poll = async () => {
      for (const line of pending) {
        const taskId = line.output_task_id
        if (!taskId || cancelled) continue
        try {
          const task = await getTask(taskId)
          if (cancelled) return
          if (!task || !task.status) {
            setResolvedTaskIds((prev) => ({ ...prev, [taskId]: true }))
            continue
          }
          if (task.status === 'succeeded') {
            const url = String(task.result_json?.output_url ?? task.result_json?.media_url ?? '').trim()
            const durMS = normalizeDurationMS(task.result_json?.duration_ms)
            if (durMS !== undefined) {
              setLineDurations((prev) => ({ ...prev, [line.id]: durMS }))
            }
            setResolvedTaskIds((prev) => ({ ...prev, [taskId]: true }))
            if (url) {
              setDraftLines((prev) =>
                prev.map((item) => (item.id === line.id ? { ...item, output_url: url } : item)),
              )
              setDubbingProjects((prev) =>
                prev.map((proj) =>
                  proj.id === selectedDubbingId
                    ? {
                        ...proj,
                        lines_json: (proj.lines_json ?? []).map((item) =>
                          item.id === line.id ? { ...item, output_url: url } : item,
                        ),
                      }
                    : proj,
                ),
              )
              setNotice(`${t('配音合成完成')}: ${line.character_name || line.id}`)
            }
          } else if (task.status === 'failed' || task.status === 'cancelled') {
            setResolvedTaskIds((prev) => ({ ...prev, [taskId]: true }))
            const errMsg = task.error_message || t('配音合成失败')
            setLineTaskErrors((prev) => ({ ...prev, [line.id]: errMsg }))
          }
        } catch {
          // ignore transient poll error
        }
      }
    }
    void poll()
    const timer = window.setInterval(() => {
      void poll()
    }, 2500)
    return () => {
      cancelled = true
      window.clearInterval(timer)
    }
  }, [draftLines, resolvedTaskIds, selectedDubbingId, t])

  const handleSaveLineToAssets = async (line: DubbingLine) => {
    if (!line.output_url || !isRenderableMediaUrl(line.output_url)) return
    setSavingLineId(line.id)
    setError(null)
    try {
      await createLibraryAsset({
        workspace_id: workspaceId,
        scope: 'self',
        kind: 'audio',
        name: `${line.character_name || t('配音台词')} · ${line.text.slice(0, 16) || line.id}`,
        media_url: line.output_url,
        meta: line.voice_id,
      })
      window.dispatchEvent(new CustomEvent('studio-assets-updated'))
      setNotice(`${t('已保存音频至企业素材库')}: ${line.character_name || line.id}`)
    } catch (err) {
      setError(err)
    } finally {
      setSavingLineId(null)
    }
  }

  const handleGenerateSoundFX = async () => {
    if (!sfxPrompt.trim()) return
    setBusy(true)
    setError(null)
    try {
      const dur = Math.min(30, Math.max(2, Number(sfxDuration) || 5))
      const res = await generateSoundFX({
        workspace_id: workspaceId,
        kind: sfxKind,
        style: sfxStyle,
        prompt: sfxPrompt.trim(),
        duration_sec: dur,
      })
      setSfxItems((prev) => [
        {
          id: res.task_id,
          kind: sfxKind,
          style: sfxStyle,
          prompt: sfxPrompt.trim(),
          durationSec: dur,
          status: 'queued',
        },
        ...prev,
      ])
      setNotice(`${t('已提交音频生成任务')}: ${res.task_id}`)
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  useEffect(() => {
    if (!pendingUiAction || pendingUiAction.kind !== 'audio_generate') return
    const action = pendingUiAction
    consumeUiAction(action.id)
    const p = action.params ?? {}
    const mode = String(p.mode ?? 'bgm').trim().toLowerCase()
    if (mode === 'dubbing' || mode === 'voices' || mode === 'realtime' || mode === 'asr') {
      setTab(mode)
      setNotice(t('AI 导演已切换至对应音频工作台'))
      return
    }
    setTab('sfx')
    const nextKind: 'bgm' | 'sfx' = mode === 'sfx' ? 'sfx' : 'bgm'
    const nextStyle = String(p.style ?? '').trim() || sfxStyle
    const nextDur = Math.min(30, Math.max(2, Number(p.duration_sec) || 5))
    const reqPrompt = String(p.prompt ?? '').trim()
    setSfxKind(nextKind)
    setSfxStyle(nextStyle)
    setSfxDuration(String(nextDur))
    if (reqPrompt) setSfxPrompt(reqPrompt)
    if (reqPrompt && p.auto_submit !== false) {
      setBusy(true)
      setError(null)
      void generateSoundFX({
        workspace_id: workspaceId,
        kind: nextKind,
        style: nextStyle,
        prompt: reqPrompt,
        duration_sec: nextDur,
      })
        .then((res) => {
          setSfxItems((prev) => [
            {
              id: res.task_id,
              kind: nextKind,
              style: nextStyle,
              prompt: reqPrompt,
              durationSec: nextDur,
              status: 'queued',
            },
            ...prev,
          ])
          setNotice(`${t('AI 导演已提交音频生成任务')}: ${res.task_id}`)
        })
        .catch((err) => setError(err))
        .finally(() => setBusy(false))
    }
  }, [consumeUiAction, pendingUiAction, sfxStyle, t, workspaceId])

  useEffect(() => {
    const pending = sfxItems.filter((item) => item.status === 'queued' || item.status === 'running')
    if (pending.length === 0) return undefined
    let cancelled = false
    const poll = async () => {
      for (const item of pending) {
        if (cancelled) continue
        try {
          const task = await getTask(item.id)
          if (cancelled || !task || !task.status) continue
          if (task.status === 'succeeded') {
            const url = String(task.result_json?.output_url ?? task.result_json?.media_url ?? '').trim()
            const mode = typeof task.result_json?.mode === 'string' ? task.result_json.mode : undefined
            setSfxItems((prev) =>
              prev.map((s) => (s.id === item.id ? { ...s, status: 'succeeded', outputUrl: url, mode } : s)),
            )
            setNotice(`${t('音频生成完成')}: ${item.prompt.slice(0, 18)}`)
          } else if (task.status === 'failed' || task.status === 'cancelled') {
            setSfxItems((prev) =>
              prev.map((s) =>
                s.id === item.id
                  ? { ...s, status: 'failed', error: task.error_message || t('音频生成失败') }
                  : s,
              ),
            )
          } else if (task.status === 'running' && item.status !== 'running') {
            setSfxItems((prev) =>
              prev.map((s) => (s.id === item.id ? { ...s, status: 'running' } : s)),
            )
          }
        } catch {
          // keep polling resilient
        }
      }
    }
    void poll()
    const timer = window.setInterval(() => {
      void poll()
    }, 2000)
    return () => {
      cancelled = true
      window.clearInterval(timer)
    }
  }, [sfxItems, t])

  const handleSaveSfxToAssets = async (item: SoundFXGenerationItem) => {
    if (!item.outputUrl || !isRenderableMediaUrl(item.outputUrl)) return
    setBusy(true)
    setError(null)
    try {
      await createLibraryAsset({
        workspace_id: workspaceId,
        scope: 'self',
        kind: 'audio',
        name: `${item.kind.toUpperCase()} · ${item.prompt.slice(0, 20)}`,
        media_url: item.outputUrl,
        meta: `${item.style} · ${item.durationSec}s`,
      })
      window.dispatchEvent(new CustomEvent('studio-assets-updated'))
      setNotice(`${t('已保存音频至企业素材库')}: ${item.prompt.slice(0, 18)}`)
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleSynthesizeAllLines = async () => {
    if (!selectedDubbingId || draftLines.length === 0) return
    setBatchDubbing(true)
    setError(null)
    try {
      const saved = await updateDubbingProject(selectedDubbingId, { lines_json: draftLines })
      const lines = saved.lines_json ?? []
      setDubbingProjects((prev) => prev.map((p) => (p.id === saved.id ? saved : p)))
      setDraftLines(lines)
      const targets = lines.filter(
        (l) => l.text.trim() && l.voice_id && !isRenderableMediaUrl(l.output_url),
      )
      if (targets.length === 0) {
        setNotice(t('全部台词已合成'))
        return
      }
      let ok = 0
      let fail = 0
      for (const line of targets) {
        try {
          const res = await synthesizeDubbingLine(selectedDubbingId, line.id)
          setLineTaskErrors((prev) => ({ ...prev, [line.id]: '' }))
          setDubbingProjects((prev) => prev.map((p) => (p.id === res.project.id ? res.project : p)))
          setDraftLines(res.project.lines_json ?? [])
          ok++
        } catch (err) {
          fail++
          setLineTaskErrors((prev) => ({
            ...prev,
            [line.id]: err instanceof Error ? err.message : t('配音合成失败'),
          }))
        }
      }
      setNotice(`${t('批量配音提交完成')}: ${ok}/${targets.length}${fail > 0 ? ` (${t('已失败')} ${fail})` : ''}`)
    } catch (err) {
      setError(err)
    } finally {
      setBatchDubbing(false)
    }
  }

  const handleShiftSubtitles = () => {
    const delta = Math.round(Number(subtitleOffsetMs) || 0)
    if (delta === 0 || draftSegments.length === 0) return
    setDraftSegments((prev) =>
      prev.map((seg) => ({
        ...seg,
        start_ms: Math.max(0, seg.start_ms + delta),
        end_ms: Math.max(200, seg.end_ms + delta),
        words: seg.words?.map((w) => ({
          ...w,
          start_ms: Math.max(0, w.start_ms + delta),
          end_ms: Math.max(0, w.end_ms + delta),
        })),
      })),
    )
    setNotice(`${t('字幕时间已偏移')} ${delta > 0 ? `+${delta}` : delta}ms`)
  }

  const handlePushSfxToEditor = (item: SoundFXGenerationItem) => {
    if (!item.outputUrl || !isRenderableMediaUrl(item.outputUrl)) return
    setHandoffReq({ kind: 'sfx', item, trackKind: item.kind === 'bgm' ? 'bgm' : 'sfx' })
  }

  const executeHandoffToEditor = async (selection: HandoffSelection) => {
    if (!handoffReq) return
    setError(null)
    if (handoffReq.kind === 'sfx') {
      const { item, trackKind } = handoffReq
      setPushingSfxId(item.id)
      try {
        const durMs = Math.max(200, Math.round(item.durationSec * 1000))
        const updated = await handoffClipsToEditor({
          workspaceId,
          project: selection.project,
          newProjectTitle: selection.newTitle,
          fallbackProjectTitle: item.prompt.slice(0, 24) || t('配音快剪工程'),
          trackKind,
          trackId: selection.trackId,
          trackName: trackKind === 'bgm' ? t('背景音乐轨') : t('音效轨'),
          insertMode: selection.insertMode,
          customStartMs: selection.customStartMs,
          clips: [
            {
              id: `sfx_${item.id}_${Date.now()}`,
              label: item.prompt.slice(0, 24) || item.style,
              media_url: item.outputUrl,
              duration_ms: durMs,
              trim_in_ms: 0,
              trim_out_ms: durMs,
              volume: trackKind === 'bgm' ? 0.8 : 1,
            },
          ],
        })
        setHandoffReq(null)
        setNotice(`${t('已发送至快剪时间轴')}: ${updated.title}`)
      } catch (err) {
        setError(err)
        throw err
      } finally {
        setPushingSfxId(null)
      }
      return
    }

    if (handoffReq.kind === 'line') {
      const { line } = handoffReq
      setPushingLineId(line.id)
      try {
        const activeDubbing = dubbingProjects.find((p) => p.id === selectedDubbingId)
        const mediaUrl = line.output_url || `s3://studio/dubbing/${line.id}.wav`
        const durMs = await resolveAudioDurationMS(mediaUrl, lineDurations[line.id], 2500)
        const updated = await handoffClipsToEditor({
          workspaceId,
          project: selection.project,
          newProjectTitle: selection.newTitle,
          fallbackProjectTitle: activeDubbing?.title || t('配音快剪工程'),
          trackKind: 'voice',
          trackId: selection.trackId,
          trackName: t('配音轨'),
          insertMode: selection.insertMode,
          customStartMs: selection.customStartMs,
          clips: [
            {
              id: `dub_${line.id}_${Date.now()}`,
              label: line.character_name || t('配音角色'),
              media_url: mediaUrl,
              voice_id: line.voice_id,
              duration_ms: durMs,
              trim_in_ms: 0,
              trim_out_ms: durMs,
              volume: 1,
              text: line.text,
            },
          ],
          subtitleTrackName: t('字幕轨'),
          subtitleClips: line.text.trim()
            ? [
                {
                  id: `dub_sub_${line.id}_${Date.now()}`,
                  label: line.character_name || t('旁白'),
                  duration_ms: durMs,
                  trim_in_ms: 0,
                  trim_out_ms: durMs,
                  volume: 1,
                  text: line.text,
                },
              ]
            : undefined,
        })
        setHandoffReq(null)
        setNotice(`${t('已发送至快剪时间轴')}: ${updated.title}`)
      } catch (err) {
        setError(err)
        throw err
      } finally {
        setPushingLineId(null)
      }
      return
    }

    if (handoffReq.kind === 'transcript') {
      if (!selectedTranscriptId || draftSegments.length === 0) return
      setPushingAsr(true)
      try {
        const activeTranscript = transcripts.find((item) => item.id === selectedTranscriptId)
        const updated = await handoffClipsToEditor({
          workspaceId,
          project: selection.project,
          newProjectTitle: selection.newTitle,
          fallbackProjectTitle: activeTranscript?.title || t('配音快剪工程'),
          trackKind: 'subtitle',
          trackId: selection.trackId,
          trackName: t('字幕轨'),
          insertMode: selection.insertMode,
          customStartMs: selection.customStartMs,
          clips: draftSegments.map((seg, idx) => {
            const duration = Math.max(200, seg.end_ms - seg.start_ms)
            return {
              id: `asr_sub_${seg.id || idx}_${Date.now()}`,
              label: seg.speaker || t('旁白'),
              relative_start_ms: Math.max(0, seg.start_ms),
              duration_ms: duration,
              trim_in_ms: 0,
              trim_out_ms: duration,
              volume: 1,
              text: seg.text,
            }
          }),
        })
        setHandoffReq(null)
        setNotice(`${t('已将字幕推入剪辑台')}: ${updated.title}`)
      } catch (err) {
        setError(err)
        throw err
      } finally {
        setPushingAsr(false)
      }
    }
  }

  const speakRealtimeReply = useCallback((text: string) => {
    if (!autoSpeakReply || !text.trim() || typeof window === 'undefined' || !('speechSynthesis' in window)) {
      return
    }
    try {
      window.speechSynthesis.cancel()
      const utter = new SpeechSynthesisUtterance(text)
      utter.lang = 'zh-CN'
      window.speechSynthesis.speak(utter)
    } catch {
      // ignore speech synthesis restrictions
    }
  }, [autoSpeakReply])

  const handleSendRealtimeTurn = async (customText?: string) => {
    const content = (customText ?? realtimeInput).trim()
    if (!content || realtimeBusy) return
    setRealtimeBusy(true)
    setError(null)
    const userTurn: RealtimeTurn = {
      id: `rt_u_${Date.now()}`,
      role: 'user',
      text: content,
      createdAt: new Date().toISOString(),
    }
    setRealtimeTurns((prev) => [...prev, userTurn])
    if (!customText) setRealtimeInput('')
    try {
      let streamedText = ''
      const run = await startCopilotRun(
        {
          workspace_id: workspaceId,
          studio_domain: 'audio',
          prompt: content,
        },
        (eventType, data) => {
          if (eventType === 'token' && data && typeof data === 'object' && 'text' in data) {
            streamedText += String((data as { text?: string }).text ?? '')
          }
        },
      )
      const tokenEvents = (run.events_json ?? [])
        .filter((ev) => ev.type === 'token' && ev.text)
        .map((ev) => ev.text ?? '')
        .join('')
      const replyText =
        streamedText.trim() ||
        tokenEvents.trim() ||
        [...(run.events_json ?? [])].reverse().find((ev) => Boolean(ev.text))?.text?.trim() ||
        t('已完成语音对话响应')
      setRealtimeTurns((prev) => [
        ...prev,
        {
          id: `rt_a_${Date.now()}`,
          role: 'assistant',
          text: replyText,
          createdAt: new Date().toISOString(),
        },
      ])
      speakRealtimeReply(replyText)
    } catch (err) {
      setError(err)
    } finally {
      setRealtimeBusy(false)
    }
  }

  const handleToggleMic = () => {
    if (listening && recognitionRef.current) {
      recognitionRef.current.stop()
      setListening(false)
      return
    }
    if (typeof window === 'undefined') return
    const win = window as unknown as {
      SpeechRecognition?: new () => SpeechRecognitionLike
      webkitSpeechRecognition?: new () => SpeechRecognitionLike
    }
    const Ctor = win.SpeechRecognition || win.webkitSpeechRecognition
    if (!Ctor) {
      setNotice(t('当前浏览器不支持原生麦克风语音识别，请直接输入文本对话'))
      return
    }
    const rec = new Ctor()
    rec.lang = 'zh-CN'
    rec.interimResults = false
    rec.maxAlternatives = 1
    rec.onresult = (ev) => {
      const spoken = ev.results?.[0]?.[0]?.transcript?.trim() ?? ''
      setListening(false)
      if (spoken) {
        setRealtimeInput(spoken)
        void handleSendRealtimeTurn(spoken)
      }
    }
    rec.onerror = () => setListening(false)
    rec.onend = () => setListening(false)
    recognitionRef.current = rec
    setListening(true)
    rec.start()
  }

  const handlePushLineToEditor = (line: DubbingLine) => {
    setHandoffReq({ kind: 'line', line, trackKind: 'voice' })
  }

  useEffect(() => onTaskRetried((task) => {
    if (task.workspace_id !== workspaceId) return
    if (task.slot_code === 'audio.asr_transcribe') {
      setTranscripts((prev) => prev.map((item) => item.task_id === task.id
        ? { ...item, status: 'queued', error_message: '' } : item))
    }
    const line = draftLines.find((item) => item.output_task_id === task.id)
    if (line) {
      setResolvedTaskIds((prev) => ({ ...prev, [task.id]: false }))
      setLineTaskErrors((prev) => ({ ...prev, [line.id]: '' }))
    }
  }), [draftLines, workspaceId])

  const selectedTranscript = transcripts.find((item) => item.id === selectedTranscriptId)
  const pendingTranscript = selectedTranscript?.status === 'queued' || selectedTranscript?.status === 'processing'
  const canUseTranscript = selectedTranscript?.status === 'ready' && draftSegments.length > 0
  useEffect(() => {
    if (!pendingTranscript) return
    let stopped = false
    let timer: number
    const poll = async () => {
      try {
        const list = await listTranscripts(workspaceId)
        if (stopped) return
        const current = list.find((item) => item.id === selectedTranscriptId)
        if (current) {
          setTranscripts(list)
          if (current.status === 'ready') setDraftSegments(current.segments_json ?? [])
          if (current.status === 'ready' || current.status === 'failed') return
        }
      } catch (err) {
        if (!stopped) setError(err)
      }
      if (!stopped) timer = window.setTimeout(poll, 2500)
    }
    timer = window.setTimeout(poll, 1500)
    return () => { stopped = true; window.clearTimeout(timer) }
  }, [pendingTranscript, selectedTranscriptId, workspaceId])

  const retryTranscript = async () => {
    if (!selectedTranscript?.task_id) return
    setBusy(true)
    setError(null)
    try {
      await retryTask(selectedTranscript.task_id)
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleCreateTranscript = async () => {
    if (!asrTitle.trim() || !asrMediaUrl.trim()) return
    setBusy(true)
    setError(null)
    try {
      const res = await createTranscript({
        workspace_id: workspaceId,
        title: asrTitle.trim(),
        source_media_url: asrMediaUrl.trim(),
        language: 'zh-CN',
        hotwords: asrHotwords
          .split(',')
          .map((item) => item.trim())
          .filter(Boolean),
        diarization_enabled: asrDiarization,
      })
      setTranscripts((prev) => [res.transcript, ...prev])
      setSelectedTranscriptId(res.transcript.id)
      setDraftSegments(res.transcript.segments_json ?? [])
      setAsrTitle('')
      setAsrMediaUrl('')
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleSaveTranscriptSegments = async () => {
    if (!selectedTranscriptId) return
    setBusy(true)
    setError(null)
    try {
      const updated = await updateTranscriptSegments(selectedTranscriptId, draftSegments)
      setTranscripts((prev) => prev.map((item) => (item.id === updated.id ? updated : item)))
      setDraftSegments(updated.segments_json ?? [])
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleExportSubtitles = async (format: 'srt' | 'vtt') => {
    if (!selectedTranscriptId) return
    setError(null)
    try {
      const text = await exportSubtitles(selectedTranscriptId, format)
      setSubtitlePreview({ format, text })
      const activeTranscript = transcripts.find((item) => item.id === selectedTranscriptId)
      const baseName = (activeTranscript?.title || selectedTranscriptId).replace(/[\\/:*?"<>|]/g, '_')
      downloadBlob(new Blob([text], { type: 'text/plain;charset=utf-8' }), `${baseName}.${format}`)
    } catch (err) {
      setError(err)
    }
  }

  const handlePushTranscriptToEditor = () => {
    if (!selectedTranscriptId || draftSegments.length === 0) return
    setHandoffReq({ kind: 'transcript', trackKind: 'subtitle' })
  }

  return (
    <div className="studio-audio-page">
      <header className="studio-page-header">
        <div>
          <h1>{t('声音实验室 · 零样本克隆、配音与听写')}</h1>
          <p>{t('商业合规双引擎：CosyVoice 2/3 (Apache-2.0) 与 FunASR (MIT / Apache-2.0)')}</p>
        </div>
        <StudioSegmented<AudioLabTab>
          value={tab}
          onChange={setTab}
          options={[
            { label: t('音色工坊'), value: 'voices' },
            { label: t('多角色台词合成台'), value: 'dubbing' },
            { label: t('BGM / 音效工坊'), value: 'sfx' },
            { label: t('实时语音对话'), value: 'realtime' },
            { label: t('智能听写转录台'), value: 'asr' },
          ]}
        />
      </header>

      {error ? <StudioError error={error} /> : null}
      {notice && (
        <div>
          <StudioTag tone="success">{notice}</StudioTag>
        </div>
      )}

      {tab === 'voices' && (
        <div className="studio-audio-grid">
          <StudioCard title={t('5-15 秒零样本声音克隆')} eyebrow={t('零样本克隆')}>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
              <StudioTag>
                {(() => {
                  const ttsSlot = audioSlots.find((s) => s.binding.slot_code === 'audio.tts_clone')
                  const spec = (ttsSlot?.primary?.capability_spec ?? {}) as Record<string, unknown>
                  const minSec = Number(spec.min_clone_sec) || 5
                  const maxSec = Number(spec.max_clone_sec) || 15
                  const modelLabel = ttsSlot?.model_code || 'cosyvoice_2'
                  return `${modelLabel} · ${minSec}–${maxSec}s · WAV/MP3/M4A · 16–48kHz`
                })()}
              </StudioTag>
              <StudioField label={t('音色名称')} required>
                {(props) => (
                  <StudioInput
                    {...props}
                    value={voiceName}
                    onChange={setVoiceName}
                    placeholder={t('例如：企业技术布道师')}
                  />
                )}
              </StudioField>
              <StudioField label={t('参考干声地址 (5-15 秒)')} required>
                {(props) => (
                  <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                    <StudioInput
                      {...props}
                      value={refAudioUrl}
                      onChange={setRefAudioUrl}
                      placeholder={t('上传本地文件或粘贴媒体链接')}
                    />
                    <MediaUploadButton
                      workspaceId={workspaceId}
                      kind="audio"
                      scope={voiceScope}
                      accept="audio/*"
                      testId="voice-audio-upload"
                      onError={setError}
                      onUploaded={(asset, file) => {
                        setRefAudioUrl(asset.media_url)
                        setVoiceName((prev) => prev.trim() || asset.name)
                        if (
                          typeof Audio !== 'undefined' &&
                          typeof URL !== 'undefined' &&
                          typeof URL.createObjectURL === 'function'
                        ) {
                          const probeUrl = URL.createObjectURL(file)
                          const audio = new Audio(probeUrl)
                          audio.addEventListener('loadedmetadata', () => {
                            if (Number.isFinite(audio.duration) && audio.duration > 0) {
                              setRefDuration(String(Math.max(1, Math.min(30, Math.round(audio.duration)))))
                            }
                            URL.revokeObjectURL(probeUrl)
                          })
                          audio.addEventListener('error', () => URL.revokeObjectURL(probeUrl))
                        }
                      }}
                    />
                    {isLegacyS3Url(refAudioUrl) && (
                      <div style={{ fontSize: 12, color: 'var(--studio-muted)' }}>
                        {t('旧版 s3:// 地址无法在浏览器直接预览，可重新上传本地文件')}
                      </div>
                    )}
                    {isRenderableMediaUrl(refAudioUrl) && (
                      <WaveformPreview seed={voiceName || refAudioUrl} audioUrl={refAudioUrl} />
                    )}
                  </div>
                )}
              </StudioField>
              <StudioField label={t('参考音频时长（秒）')} required>
                {(props) => (
                  <StudioInput
                    {...props}
                    type="number"
                    value={refDuration}
                    onChange={setRefDuration}
                  />
                )}
              </StudioField>
              <StudioField label={t('共享层级')}>
                {(props) => (
                  <StudioSelect
                    id={props.id}
                    value={voiceScope}
                    options={[
                      { label: t('仅自己可用'), value: 'self' },
                      { label: t('小组内共享'), value: 'group' },
                      { label: t('部门级品牌音色'), value: 'dept' },
                      { label: t('全企业通用音色'), value: 'company' },
                    ]}
                    onChange={(v) => setVoiceScope(v as VoiceScope)}
                  />
                )}
              </StudioField>
              <StudioField label={t('语种')}>
                {(props) => (
                  <StudioSelect
                    id={props.id}
                    value={voiceLang}
                    options={[
                      { label: 'zh-CN', value: 'zh-CN' },
                      { label: 'en-US', value: 'en-US' },
                      { label: 'ja-JP', value: 'ja-JP' },
                    ]}
                    onChange={setVoiceLang}
                  />
                )}
              </StudioField>
              <StudioField label={t('参考台词文本（选填）')}>
                {(props) => (
                  <StudioTextArea
                    {...props}
                    rows={2}
                    value={refTranscript}
                    onChange={setRefTranscript}
                  />
                )}
              </StudioField>
              <StudioButton variant="primary" loading={busy} onClick={() => void handleCloneVoice()}>
                {t('提交零样本克隆')}
              </StudioButton>
            </div>
          </StudioCard>

          <StudioCard title={t('空间音色资产库')} eyebrow={`${voices.length} ${t('个可用音色')}`}>
            {voices.length === 0 ? (
              <StudioEmpty title={t('暂无音色记录')} description={t('在左侧填写 5-15 秒参考干声即可克隆专属企业音色')} />
            ) : (
              <div
                className="studio-scroll-panel"
                role="region"
                tabIndex={0}
                aria-label={t('空间音色资产库')}
                style={{
                  maxBlockSize: 'min(540px, calc(100dvh - 280px))',
                  display: 'flex',
                  flexDirection: 'column',
                  gap: 10,
                  paddingInlineEnd: 4,
                }}
              >
                {voices.map((v) => (
                  <div
                    key={v.id}
                    style={{
                      display: 'flex',
                      alignItems: 'center',
                      justifyContent: 'space-between',
                      gap: 10,
                      padding: 12,
                      border: '1px solid var(--studio-hairline)',
                      borderRadius: 8,
                      background: 'var(--studio-canvas)',
                    }}
                  >
                    <div style={{ minWidth: 0, flex: 1 }}>
                      <div className="studio-ellipsis-1" style={{ fontWeight: 600 }} title={v.name}>
                        {v.name}
                      </div>
                      <div style={{ display: 'flex', gap: 6, marginTop: 4, flexWrap: 'wrap' }}>
                        <StudioTag>{v.language}</StudioTag>
                        <StudioTag>{v.scope}</StudioTag>
                        <StudioTag tone="success">{v.engine}</StudioTag>
                        <StudioTag>{`${v.reference_duration_sec}s`}</StudioTag>
                        {v.is_builtin && <StudioTag tone="warning">{t('系统预置')}</StudioTag>}
                      </div>
                    </div>
                    <div style={{ display: 'flex', gap: 6, flexShrink: 0 }}>
                      <StudioButton size="small" onClick={() => setDetailVoice(v)}>
                        {t('查看详情')}
                      </StudioButton>
                      {!v.is_builtin && (
                        <StudioButton size="small" variant="danger" onClick={() => void handleDeleteVoice(v.id)}>
                          {t('删除')}
                        </StudioButton>
                      )}
                    </div>
                  </div>
                ))}
              </div>
            )}
          </StudioCard>
        </div>
      )}

      {tab === 'dubbing' && (
        <div className="studio-audio-grid">
          <StudioCard title={t('配音时间轴项目')}>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
              <StudioInput
                value={newDubbingTitle}
                onChange={setNewDubbingTitle}
                placeholder={t('输入配音剧本标题')}
                aria-label={t('输入配音剧本标题')}
              />
              <StudioButton variant="primary" loading={busy} onClick={() => void handleCreateDubbing()}>
                {t('新建配音时间轴')}
              </StudioButton>
              <div
                className="studio-scroll-panel"
                role="region"
                tabIndex={0}
                aria-label={t('配音时间轴项目')}
                style={{ maxBlockSize: 240, display: 'flex', flexDirection: 'column', gap: 8, paddingInlineEnd: 4 }}
              >
                {dubbingProjects.map((proj) => (
                  <StudioButton
                    key={proj.id}
                    variant={proj.id === selectedDubbingId ? 'primary' : 'default'}
                    onClick={() => {
                      setSelectedDubbingId(proj.id)
                      setDraftLines(proj.lines_json ?? [])
                    }}
                  >
                    {proj.title}
                  </StudioButton>
                ))}
              </div>
            </div>
          </StudioCard>

          <StudioCard
            title={t('多角色台词时间轴编辑器')}
            extra={
              <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
                <StudioButton
                  disabled={!selectedDubbingId || busy}
                  onClick={() => {
                    if (!selectedDubbingId) return
                    setError(null)
                    void exportDubbingBundle(selectedDubbingId)
                      .then((blob) => {
                        downloadBlob(blob, `dubbing-${selectedDubbingId}.zip`)
                        setNotice(t('已导出配音干声与字幕包'))
                      })
                      .catch(setError)
                  }}
                >
                  {t('导出干声与字幕')}
                </StudioButton>
                <StudioButton
                  variant="danger"
                  disabled={!selectedDubbingId || busy}
                  onClick={() => {
                    if (!selectedDubbingId) return
                    setError(null)
                    void deleteDubbingProject(selectedDubbingId)
                      .then(() => {
                        setDubbingProjects((prev) => {
                          const next = prev.filter((p) => p.id !== selectedDubbingId)
                          setSelectedDubbingId(next[0]?.id ?? '')
                          setDraftLines(next[0]?.lines_json ?? [])
                          return next
                        })
                        setNotice(t('已删除配音工程'))
                      })
                      .catch(setError)
                  }}
                >
                  {t('删除工程')}
                </StudioButton>
                <StudioButton
                  disabled={!selectedDubbingId || draftLines.length === 0 || busy}
                  loading={batchDubbing}
                  onClick={() => void handleSynthesizeAllLines()}
                >
                  {t('一键合成全部台词')}
                </StudioButton>
                <StudioButton
                  disabled={!selectedDubbingId}
                  onClick={() =>
                    setDraftLines((prev) => [
                      ...prev,
                      {
                        id: `line_${Date.now()}`,
                        character_name: t('配音角色'),
                        voice_id: voices[0]?.id ?? 'voice_corp_narrator',
                        text: '',
                        emotion: 'neutral',
                        speed: 1,
                        pause_ms: 200,
                      },
                    ])
                  }
                >
                  {t('新增台词行')}
                </StudioButton>
                <StudioButton
                  variant="primary"
                  disabled={!selectedDubbingId}
                  loading={busy}
                  onClick={() => void handleSaveDubbing()}
                >
                  {t('保存')}
                </StudioButton>
              </div>
            }
          >
            {!selectedDubbingId ? (
              <StudioEmpty title={t('请选择或新建配音项目')} />
            ) : (
              <div
                className="studio-scroll-panel"
                role="region"
                tabIndex={0}
                aria-label={t('多角色台词时间轴编辑器')}
                style={{
                  maxBlockSize: 'min(620px, calc(100dvh - 280px))',
                  display: 'flex',
                  flexDirection: 'column',
                  gap: 12,
                  paddingInlineEnd: 4,
                }}
              >
                {draftLines.map((line, index) => (
                  <div
                    key={line.id}
                    style={{
                      display: 'flex',
                      flexDirection: 'column',
                      gap: 8,
                      padding: 12,
                      border: '1px solid var(--studio-hairline)',
                      borderRadius: 8,
                    }}
                  >
                    <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(110px, 1fr))', gap: 8 }}>
                      <StudioInput
                        value={line.character_name}
                        aria-label={`${t('角色名')} ${index + 1}`}
                        onChange={(val) =>
                          setDraftLines((prev) =>
                            prev.map((l) => (l.id === line.id ? { ...l, character_name: val } : l)),
                          )
                        }
                      />
                      <StudioSelect
                        value={line.voice_id}
                        aria-label={t('选择音色')}
                        options={voices.map((v) => ({ label: v.name, value: v.id }))}
                        onChange={(val) =>
                          setDraftLines((prev) =>
                            prev.map((l) => (l.id === line.id ? { ...l, voice_id: val } : l)),
                          )
                        }
                      />
                      <StudioSelect
                        value={line.emotion ?? 'neutral'}
                        aria-label={t('情绪风格')}
                        options={[
                          { label: t('中性平稳'), value: 'neutral' },
                          { label: t('热情明快'), value: 'happy' },
                          { label: t('沉稳严肃'), value: 'calm' },
                        ]}
                        onChange={(val) =>
                          setDraftLines((prev) =>
                            prev.map((l) => (l.id === line.id ? { ...l, emotion: val } : l)),
                          )
                        }
                      />
                      <StudioInput
                        type="number"
                        value={String(line.pause_ms)}
                        aria-label={t('停顿毫秒')}
                        onChange={(val) =>
                          setDraftLines((prev) =>
                            prev.map((l) =>
                              l.id === line.id ? { ...l, pause_ms: Number(val) || 0 } : l,
                            ),
                          )
                        }
                      />
                      <input
                        type="number"
                        step={0.1}
                        min={0.5}
                        max={2}
                        className="studio-input"
                        value={String(line.speed ?? 1)}
                        aria-label={t('语速')}
                        onChange={(e) => {
                          const parsed = Number(e.target.value)
                          const clamped = Number.isNaN(parsed)
                            ? 1
                            : Math.min(2, Math.max(0.5, parsed))
                          setDraftLines((prev) =>
                            prev.map((l) => (l.id === line.id ? { ...l, speed: clamped } : l)),
                          )
                        }}
                      />
                    </div>
                    <StudioTextArea
                      rows={2}
                      value={line.text}
                      aria-label={`${t('台词内容')} ${index + 1}`}
                      onChange={(val) =>
                        setDraftLines((prev) =>
                          prev.map((l) => (l.id === line.id ? { ...l, text: val } : l)),
                        )
                      }
                    />
                    <WaveformPreview
                      seed={line.text || line.id}
                      audioUrl={line.output_url}
                    />
                    <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                      {isRenderableMediaUrl(line.output_url) ? (
                        <StudioTag tone="success">{t('音频已就绪')}</StudioTag>
                      ) : lineTaskErrors[line.id] ? (
                        <StudioTag tone="error">{`${t('合成失败')}: ${lineTaskErrors[line.id]}`}</StudioTag>
                      ) : line.output_task_id ? (
                        <StudioTag tone="warning">{`${t('已下发合成任务')}: ${line.output_task_id}`}</StudioTag>
                      ) : (
                        <span style={{ fontSize: 12, color: 'var(--studio-muted)' }}>{t('保存后可单行触发 TTS 合成')}</span>
                      )}
                      <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
                        {isRenderableMediaUrl(line.output_url) && (
                          <>
                            <a href={resolveMediaUrl(line.output_url)} download={`${line.id}.mp3`}>
                              <StudioButton size="small">{t('下载音频')}</StudioButton>
                            </a>
                            <StudioButton
                              size="small"
                              loading={savingLineId === line.id}
                              onClick={() => void handleSaveLineToAssets(line)}
                            >
                              {t('保存至素材库')}
                            </StudioButton>
                          </>
                        )}
                        <StudioButton
                          size="small"
                          loading={pushingLineId === line.id}
                          onClick={() => void handlePushLineToEditor(line)}
                        >
                          {t('发送至快剪时间轴')}
                        </StudioButton>
                        <StudioButton
                          size="small"
                          variant="primary"
                          loading={busy}
                          onClick={() => void handleSynthesizeLine(line.id)}
                        >
                          {t('合成该句配音')}
                        </StudioButton>
                      </div>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </StudioCard>
        </div>
      )}

      {tab === 'sfx' && (
        <div className="studio-audio-grid">
          <StudioCard title={t('BGM 与环境音效生成')} eyebrow={t('本地合成')}>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
              <StudioField label={t('生成类型')}>
                {(props) => (
                  <StudioSelect
                    id={props.id}
                    value={sfxKind}
                    onChange={(val) => setSfxKind(val as 'bgm' | 'sfx')}
                    options={[
                      { label: t('BGM 背景音乐'), value: 'bgm' },
                      { label: t('SFX 环境音效'), value: 'sfx' },
                    ]}
                  />
                )}
              </StudioField>
              <StudioField label={t('风格情绪预设')}>
                {(props) => (
                  <StudioSelect
                    id={props.id}
                    value={sfxStyle}
                    onChange={setSfxStyle}
                    options={[
                      { label: t('国风古韵'), value: 'guofeng' },
                      { label: t('赛博电子'), value: 'cyber' },
                      { label: t('悬疑低频'), value: 'suspense' },
                      { label: t('自然环境'), value: 'ambient' },
                    ]}
                  />
                )}
              </StudioField>
              <StudioField label={t('目标时长 (秒)')}>
                {(props) => (
                  <StudioSelect
                    id={props.id}
                    value={sfxDuration}
                    onChange={setSfxDuration}
                    options={[
                      { label: '3s', value: '3' },
                      { label: '5s', value: '5' },
                      { label: '8s', value: '8' },
                      { label: '12s', value: '12' },
                    ]}
                  />
                )}
              </StudioField>
              <small>{t('按风格和时长合成音频，文字仅用于改变旋律或音调。')}</small>
              <StudioField label={t('变化关键词')} required>
                {(props) => (
                  <StudioTextArea
                    {...props}
                    rows={3}
                    value={sfxPrompt}
                    onChange={setSfxPrompt}
                    placeholder={t('变化关键词')}
                  />
                )}
              </StudioField>
              <StudioButton
                variant="primary"
                loading={busy}
                disabled={!sfxPrompt.trim()}
                onClick={() => void handleGenerateSoundFX()}
              >
                {t('生成配乐 / 音效')}
              </StudioButton>
            </div>
          </StudioCard>

          <StudioCard title={t('音频生成产物列表')} eyebrow={`${sfxItems.length}`}>
            {sfxItems.length === 0 ? (
              <StudioEmpty
                title={t('暂无生成记录')}
                description={t('选择风格和时长后合成音频，可试听、入库或送入对应的背景音乐轨或音效轨')}
              />
            ) : (
              <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
                {sfxItems.map((item) => (
                  <div
                    key={item.id}
                    style={{
                      display: 'flex',
                      flexDirection: 'column',
                      gap: 8,
                      padding: 12,
                      border: '1px solid var(--studio-hairline)',
                      borderRadius: 8,
                    }}
                  >
                    <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                      <strong>{item.prompt}</strong>
                      <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                        <StudioTag>{item.kind.toUpperCase()}</StudioTag>
                        <StudioTag>{item.style}</StudioTag>
                        <StudioTag>{`${item.durationSec}s`}</StudioTag>
                        {item.mode && (
                          <StudioTag tone={item.mode === 'live_audio_model' ? 'success' : 'warning'}>
                            {item.mode === 'live_audio_model' ? t('AI 模型生成') : t('程序合成预览')}
                          </StudioTag>
                        )}
                        <StudioTag
                          tone={
                            item.status === 'succeeded'
                              ? 'success'
                              : item.status === 'failed'
                                ? 'error'
                                : 'warning'
                          }
                        >
                          {item.status}
                        </StudioTag>
                      </div>
                    </div>
                    <WaveformPreview seed={item.id} audioUrl={item.outputUrl} />
                    {item.error && <StudioTag tone="error">{item.error}</StudioTag>}
                    {isRenderableMediaUrl(item.outputUrl) && (
                      <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
                        <a href={resolveMediaUrl(item.outputUrl)} download={`${item.id}.wav`}>
                          <StudioButton size="small">{t('下载音频')}</StudioButton>
                        </a>
                        <StudioButton size="small" loading={busy} onClick={() => void handleSaveSfxToAssets(item)}>
                          {t('保存至素材库')}
                        </StudioButton>
                        <StudioButton
                          size="small"
                          variant="primary"
                          loading={pushingSfxId === item.id}
                          onClick={() => void handlePushSfxToEditor(item)}
                        >
                          {t('推入剪辑台')}
                        </StudioButton>
                      </div>
                    )}
                  </div>
                ))}
              </div>
            )}
          </StudioCard>
        </div>
      )}

      {tab === 'realtime' && (
        <div className="studio-audio-grid">
          <StudioCard title={t('实时语音对话控制台')} eyebrow="Realtime Audio">
            <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
              <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                {(() => {
                  const rtSlot = audioSlots.find(
                    (s) =>
                      s.model_code?.includes('realtime') ||
                      s.binding.slot_code === 'audio.tts_clone' ||
                      s.binding.slot_code === 'copilot.planner',
                  )
                  return (
                    <>
                      <StudioTag tone={rtSlot?.primary?.id ? 'success' : 'warning'}>
                        {rtSlot?.model_code || 'qwen-audio-3.0-realtime-plus'}
                      </StudioTag>
                      <StudioTag>{rtSlot ? rtSlot.binding.slot_code : 'copilot.planner'}</StudioTag>
                    </>
                  )
                })()}
              </div>
              <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
                <StudioButton
                  variant={listening ? 'danger' : 'primary'}
                  disabled={realtimeBusy}
                  onClick={handleToggleMic}
                >
                  {listening ? t('停止语音输入') : t('开启麦克风对话')}
                </StudioButton>
                <StudioButton
                  variant={autoSpeakReply ? 'primary' : 'default'}
                  onClick={() => setAutoSpeakReply((v) => !v)}
                >
                  {autoSpeakReply ? t('自动语音播报: 开') : t('自动语音播报: 关')}
                </StudioButton>
                <StudioButton
                  disabled={realtimeTurns.length === 0}
                  onClick={() => setRealtimeTurns([])}
                >
                  {t('清空对话')}
                </StudioButton>
              </div>
              <StudioField label={t('输入语音对话内容')}>
                {(props) => (
                  <StudioTextArea
                    {...props}
                    rows={3}
                    value={realtimeInput}
                    onChange={setRealtimeInput}
                    placeholder={t('点击上方麦克风说话，或直接输入问题测试实时音频创意对话')}
                  />
                )}
              </StudioField>
              <StudioButton
                variant="primary"
                loading={realtimeBusy}
                disabled={!realtimeInput.trim()}
                onClick={() => void handleSendRealtimeTurn()}
              >
                {t('发送对话')}
              </StudioButton>
            </div>
          </StudioCard>

          <StudioCard title={t('实时对话记录')} eyebrow={`${realtimeTurns.length}`}>
            {realtimeTurns.length === 0 ? (
              <StudioEmpty
                title={t('等待开始语音对话')}
                description={t('支持浏览器麦克风语音输入与文本交互，结合工作空间推理与语音播报能力')}
              />
            ) : (
              <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
                {realtimeTurns.map((turn) => (
                  <div
                    key={turn.id}
                    style={{
                      padding: 10,
                      borderRadius: 8,
                      border: '1px solid var(--studio-hairline)',
                      background:
                        turn.role === 'user' ? 'var(--studio-surface-2)' : 'var(--studio-canvas)',
                    }}
                  >
                    <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: 4 }}>
                      <StudioTag tone={turn.role === 'user' ? 'default' : 'success'}>
                        {turn.role === 'user' ? t('创作者') : t('AI 语音助手')}
                      </StudioTag>
                      <span className="studio-tabular" style={{ fontSize: 11, color: 'var(--studio-muted)' }}>
                        {formatDate(turn.createdAt)}
                      </span>
                    </div>
                    <div style={{ fontSize: 13, lineHeight: 1.55 }}>{turn.text}</div>
                  </div>
                ))}
              </div>
            )}
          </StudioCard>
        </div>
      )}

      {tab === 'asr' && (
        <div className="studio-audio-grid">
          <StudioCard title={t('智能听写提交 · FunASR')} eyebrow={t('语音转字幕')}>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
              <StudioField label={t('转录任务名称')} required>
                {(props) => (
                  <StudioInput
                    {...props}
                    value={asrTitle}
                    onChange={setAsrTitle}
                    placeholder={t('例如：新品发布会科普视频')}
                  />
                )}
              </StudioField>
              <StudioField label={t('音视频文件地址')} required>
                {(props) => (
                  <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                    <StudioInput
                      {...props}
                      value={asrMediaUrl}
                      onChange={setAsrMediaUrl}
                      placeholder={t('上传本地文件或粘贴媒体链接')}
                    />
                    <MediaUploadButton
                      workspaceId={workspaceId}
                      kind="audio"
                      accept="audio/*,video/*"
                      testId="asr-media-upload"
                      onError={setError}
                      onUploaded={(asset) => {
                        setAsrMediaUrl(asset.media_url)
                        setAsrTitle((prev) => prev.trim() || asset.name)
                      }}
                    />
                    {isLegacyS3Url(asrMediaUrl) && (
                      <div style={{ fontSize: 12, color: 'var(--studio-muted)' }}>
                        {t('旧版 s3:// 地址无法在浏览器直接预览，可重新上传本地文件')}
                      </div>
                    )}
                  </div>
                )}
              </StudioField>
              <StudioField label={t('热词词表（逗号分隔）')}>
                {(props) => (
                  <StudioInput {...props} value={asrHotwords} onChange={setAsrHotwords} />
                )}
              </StudioField>
              <StudioButton
                size="small"
                variant={asrDiarization ? 'primary' : 'default'}
                active={asrDiarization}
                onClick={() => setAsrDiarization((prev) => !prev)}
              >
                {asrDiarization ? t('已启用说话人分离') : t('关闭说话人分离')}
              </StudioButton>
              <StudioButton variant="primary" loading={busy} onClick={() => void handleCreateTranscript()}>
                {t('提交听写转录')}
              </StudioButton>

              <div
                className="studio-scroll-panel"
                role="region"
                tabIndex={0}
                aria-label={t('智能听写提交 · FunASR')}
                style={{ maxBlockSize: 240, display: 'flex', flexDirection: 'column', gap: 8, paddingInlineEnd: 4 }}
              >
                {transcripts.map((item) => (
                  <StudioButton
                    key={item.id}
                    variant={item.id === selectedTranscriptId ? 'primary' : 'default'}
                    onClick={() => {
                      setSelectedTranscriptId(item.id)
                      setDraftSegments(item.segments_json ?? [])
                    }}
                  >
                    {item.title}
                  </StudioButton>
                ))}
              </div>
            </div>
          </StudioCard>

          <StudioCard
            title={t('说话人与字级时间戳校对')}
            extra={
              <div style={{ display: 'flex', gap: 8 }}>
                <StudioButton
                  size="small"
                  disabled={!canUseTranscript}
                  onClick={() => void handleExportSubtitles('srt')}
                >
                  {`${t('导出')} SRT`}
                </StudioButton>
                <StudioButton
                  size="small"
                  disabled={!canUseTranscript}
                  onClick={() => void handleExportSubtitles('vtt')}
                >
                  {`${t('导出')} VTT`}
                </StudioButton>
                <div style={{ display: 'flex', gap: 6, alignItems: 'center' }}>
                  <div style={{ width: 88 }}>
                    <StudioInput
                      type="number"
                      aria-label={t('偏移 ms')}
                      value={subtitleOffsetMs}
                      onChange={setSubtitleOffsetMs}
                    />
                  </div>
                  <StudioButton size="small" disabled={!canUseTranscript} onClick={handleShiftSubtitles}>
                    {t('应用偏移')}
                  </StudioButton>
                </div>
                <StudioButton
                  size="small"
                  disabled={!canUseTranscript}
                  loading={pushingAsr}
                  onClick={() => void handlePushTranscriptToEditor()}
                >
                  {t('字幕推入剪辑台')}
                </StudioButton>
                <StudioButton
                  size="small"
                  variant="primary"
                  disabled={!canUseTranscript}
                  loading={busy}
                  onClick={() => void handleSaveTranscriptSegments()}
                >
                  {t('保存')}
                </StudioButton>
              </div>
            }
          >
            {pendingTranscript ? (
              <div
                role="status"
                style={{
                  padding: '12px 14px',
                  borderRadius: 8,
                  border: '1px solid var(--studio-hairline)',
                  color: 'var(--studio-muted)',
                  fontSize: 13,
                }}
              >
                {selectedTranscript?.status === 'queued' ? t('排队中') : t('处理中')}
              </div>
            ) : selectedTranscript?.status === 'failed' ? (
              <div
                role="alert"
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'space-between',
                  gap: 12,
                  flexWrap: 'wrap',
                  padding: '10px 12px',
                  borderRadius: 8,
                  border: '1px solid var(--studio-hairline)',
                  color: 'var(--studio-danger)',
                  fontSize: 13,
                }}
              >
                <span>{selectedTranscript.error_message || t('转写失败')}</span>
                {selectedTranscript.task_id && (
                  <StudioButton size="small" loading={busy} onClick={() => void retryTranscript()}>
                    {t('重试')}
                  </StudioButton>
                )}
              </div>
            ) : selectedTranscript && !draftSegments.length ? (
              <StudioEmpty title={t('未识别到人声')} />
            ) : !selectedTranscriptId ? (
              <StudioEmpty title={t('暂无听写记录')} description={t('在左侧提交音视频地址即可生成带字级时间戳与说话人标记的字幕稿')} />
            ) : (
              <div
                className="studio-scroll-panel"
                role="region"
                tabIndex={0}
                aria-label={t('说话人与字级时间戳校对')}
                style={{
                  maxBlockSize: 'min(620px, calc(100dvh - 280px))',
                  display: 'flex',
                  flexDirection: 'column',
                  gap: 12,
                  paddingInlineEnd: 4,
                }}
              >
                {draftSegments.map((seg, index) => (
                  <div
                    key={seg.id}
                    style={{
                      padding: 12,
                      border: '1px solid var(--studio-hairline)',
                      borderRadius: 8,
                    }}
                  >
                    <div style={{ display: 'grid', gridTemplateColumns: '140px 1fr 120px', gap: 8 }}>
                      <StudioInput
                        value={seg.speaker ?? ''}
                        aria-label={`${t('说话人')} ${index + 1}`}
                        onChange={(val) =>
                          setDraftSegments((prev) =>
                            prev.map((s) => (s.id === seg.id ? { ...s, speaker: val } : s)),
                          )
                        }
                      />
                      <StudioInput
                        value={seg.text}
                        aria-label={`${t('字幕正文')} ${index + 1}`}
                        onChange={(val) =>
                          setDraftSegments((prev) =>
                            prev.map((s) => (s.id === seg.id ? { ...s, text: val } : s)),
                          )
                        }
                      />
                      <StudioTag>{`${seg.start_ms}-${seg.end_ms} ms`}</StudioTag>
                    </div>
                    {Array.isArray(seg.words) && seg.words.length > 0 && (
                      <div className="studio-word-chips">
                        {seg.words.map((w, wi) => (
                          <span key={`${seg.id}-${wi}`} className="studio-word-chip studio-mono">
                            <span>{w.word}</span>
                            <span style={{ color: 'var(--studio-muted)' }}>
                              {`${w.start_ms}-${w.end_ms}ms`}
                            </span>
                          </span>
                        ))}
                      </div>
                    )}
                  </div>
                ))}
                {subtitlePreview && (
                  <pre className="studio-mono" style={{ padding: 12, border: '1px solid var(--studio-hairline)', borderRadius: 8 }}>
                    {subtitlePreview.text}
                  </pre>
                )}
              </div>
            )}
          </StudioCard>
        </div>
      )}

      {detailVoice && (
        <StudioDialog
          title={`${t('音色详情')} · ${detailVoice.name}`}
          width={640}
          onClose={() => setDetailVoice(null)}
        >
          <div data-testid="audio-voice-detail-dialog">
            <div className="studio-dialog-body" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
              <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                <StudioTag>{detailVoice.language}</StudioTag>
                <StudioTag>{detailVoice.scope}</StudioTag>
                <StudioTag tone="success">{detailVoice.engine}</StudioTag>
                <StudioTag>{`${detailVoice.reference_duration_sec}s`}</StudioTag>
                {detailVoice.is_builtin && <StudioTag tone="warning">{t('系统预置')}</StudioTag>}
              </div>
              <dl className="studio-detail-kv">
                <div className="studio-detail-kv-item">
                  <dt>{t('音色名称')}</dt>
                  <dd>{detailVoice.name}</dd>
                </div>
                <div className="studio-detail-kv-item">
                  <dt>{t('创建时间')}</dt>
                  <dd className="studio-tabular">
                    {detailVoice.created_at ? formatDate(detailVoice.created_at) : '—'}
                  </dd>
                </div>
              </dl>
              {detailVoice.reference_audio_url && (
                <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                  <span style={{ fontSize: 12, fontWeight: 600, color: 'var(--studio-muted)' }}>
                    {t('参考干声地址 (5-15 秒)')}
                  </span>
                  <div className="studio-detail-prompt-box studio-mono" style={{ fontSize: 12 }}>
                    {detailVoice.reference_audio_url}
                  </div>
                  {isRenderableMediaUrl(detailVoice.reference_audio_url) && (
                    <audio
                      controls
                      src={resolveMediaUrl(detailVoice.reference_audio_url)}
                      style={{ width: '100%' }}
                    />
                  )}
                </div>
              )}
              {detailVoice.reference_transcript && (
                <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                  <span style={{ fontSize: 12, fontWeight: 600, color: 'var(--studio-muted)' }}>
                    {t('参考台词文本（选填）')}
                  </span>
                  <div className="studio-detail-prompt-box">{detailVoice.reference_transcript}</div>
                </div>
              )}
            </div>
            <div className="studio-dialog-actions">
              <StudioButton size="small" onClick={() => setDetailVoice(null)}>
                {t('关闭')}
              </StudioButton>
            </div>
          </div>
        </StudioDialog>
      )}
      {handoffReq && (
        <SendToTargetDialog
          mode="editor"
          workspaceId={workspaceId}
          title={t('发送至剪辑台')}
          defaultNewTitle={
            handoffReq.kind === 'sfx'
              ? handoffReq.item.prompt.slice(0, 24) || t('配音快剪工程')
              : handoffReq.kind === 'line'
                ? dubbingProjects.find((p) => p.id === selectedDubbingId)?.title || t('配音快剪工程')
                : transcripts.find((item) => item.id === selectedTranscriptId)?.title || t('配音快剪工程')
          }
          defaultTrackKind={handoffReq.trackKind}
          busy={Boolean(pushingSfxId || pushingLineId || pushingAsr)}
          onConfirm={executeHandoffToEditor}
          onClose={() => setHandoffReq(null)}
        />
      )}
    </div>
  )
}
