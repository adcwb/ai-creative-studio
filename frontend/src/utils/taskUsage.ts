export interface TaskUsageSummary {
  inputTokens?: number
  outputTokens?: number
  totalTokens?: number
  imageCount?: number
  durationSeconds?: number
  characters?: number
  width?: number
  height?: number
}

function readPositiveNumber(v: unknown): number | undefined {
  if (typeof v !== 'number' || !Number.isFinite(v) || v <= 0) return undefined
  return v
}

export function extractTaskUsage(result?: Record<string, unknown> | null): TaskUsageSummary | null {
  if (!result || typeof result !== 'object') return null
  const raw = result.usage
  if (!raw || typeof raw !== 'object') return null
  const obj = raw as Record<string, unknown>

  const inputTokens = readPositiveNumber(obj.input_tokens) ?? readPositiveNumber(obj.prompt_tokens)
  const outputTokens = readPositiveNumber(obj.output_tokens) ?? readPositiveNumber(obj.completion_tokens)
  const totalTokens =
    readPositiveNumber(obj.total_tokens) ??
    (inputTokens !== undefined || outputTokens !== undefined
      ? (inputTokens ?? 0) + (outputTokens ?? 0)
      : undefined)
  const imageCount = readPositiveNumber(obj.image_count)
  const durationSeconds =
    readPositiveNumber(obj.duration_seconds) ??
    readPositiveNumber(obj.video_duration) ??
    readPositiveNumber(obj.duration)
  const characters = readPositiveNumber(obj.characters)
  const width = readPositiveNumber(obj.width)
  const height = readPositiveNumber(obj.height)

  if (
    inputTokens === undefined &&
    outputTokens === undefined &&
    totalTokens === undefined &&
    imageCount === undefined &&
    durationSeconds === undefined &&
    characters === undefined &&
    width === undefined &&
    height === undefined
  ) {
    return null
  }
  return {
    inputTokens,
    outputTokens,
    totalTokens,
    imageCount,
    durationSeconds,
    characters,
    width,
    height,
  }
}

export function formatTaskUsageSummary(
  usage: TaskUsageSummary | null,
  t: (text: string) => string,
  status?: string,
): string {
  if (status === 'queued' || status === 'leased' || status === 'running') {
    return t('生成完成后统计')
  }
  if (!usage) return t('上游未返回')

  const parts: string[] = []
  if (
    usage.inputTokens !== undefined ||
    usage.outputTokens !== undefined ||
    usage.totalTokens !== undefined
  ) {
    const inVal = usage.inputTokens ?? 0
    const outVal = usage.outputTokens ?? 0
    const totVal = usage.totalTokens ?? inVal + outVal
    parts.push(`${t('输入')} ${inVal} / ${t('输出')} ${outVal}（${t('合计')} ${totVal}）`)
  }
  if (usage.imageCount !== undefined) {
    const dims =
      usage.width !== undefined && usage.height !== undefined
        ? ` (${usage.width}×${usage.height})`
        : ''
    parts.push(`${usage.imageCount} ${t('张')}${dims}`)
  } else if (usage.width !== undefined && usage.height !== undefined) {
    parts.push(`${usage.width}×${usage.height}`)
  }
  if (usage.durationSeconds !== undefined) {
    parts.push(`${usage.durationSeconds.toFixed(1)}s`)
  }
  if (usage.characters !== undefined) {
    parts.push(`${usage.characters} ${t('字')}`)
  }
  return parts.length > 0 ? parts.join(' · ') : t('上游未返回')
}

export function extractTaskLatencyMs(result?: Record<string, unknown> | null): number | undefined {
  if (!result || typeof result !== 'object') return undefined
  return readPositiveNumber(result.latency_ms)
}

export function formatLatency(latencyMs?: number): string {
  if (latencyMs === undefined || !Number.isFinite(latencyMs) || latencyMs <= 0) return '—'
  if (latencyMs < 1000) return `${Math.round(latencyMs)} ms`
  return `${(latencyMs / 1000).toFixed(1)} s`
}
