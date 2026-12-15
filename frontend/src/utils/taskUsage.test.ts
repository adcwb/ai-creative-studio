import { describe, expect, it } from 'vitest'
import {
  extractTaskLatencyMs,
  extractTaskUsage,
  formatLatency,
  formatTaskUsageSummary,
} from './taskUsage'

const identityT = (s: string) => s

describe('taskUsage helpers', () => {
  it('extracts and formats token usage, media dimensions, and latency', () => {
    const res = {
      latency_ms: 2450,
      usage: {
        input_tokens: 180,
        output_tokens: 420,
        total_tokens: 600,
        image_count: 1,
        width: 1920,
        height: 1080,
      },
    }
    const usage = extractTaskUsage(res)
    expect(usage).toEqual({
      inputTokens: 180,
      outputTokens: 420,
      totalTokens: 600,
      imageCount: 1,
      width: 1920,
      height: 1080,
      durationSeconds: undefined,
      characters: undefined,
    })
    expect(formatTaskUsageSummary(usage, identityT, 'succeeded')).toBe(
      '输入 180 / 输出 420（合计 600） · 1 张 (1920×1080)',
    )
    expect(extractTaskLatencyMs(res)).toBe(2450)
    expect(formatLatency(2450)).toBe('2.5 s')
    expect(formatLatency(480)).toBe('480 ms')
  })

  it('handles active tasks and missing upstream usage cleanly', () => {
    expect(formatTaskUsageSummary(null, identityT, 'running')).toBe('生成完成后统计')
    expect(formatTaskUsageSummary(null, identityT, 'succeeded')).toBe('上游未返回')
    expect(
      formatTaskUsageSummary(extractTaskUsage({ usage: { duration_seconds: 5 } }), identityT, 'succeeded'),
    ).toBe('5.0s')
  })
})
