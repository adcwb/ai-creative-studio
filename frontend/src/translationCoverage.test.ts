import { readdirSync, readFileSync } from 'node:fs'
import path from 'node:path'
import { afterEach, expect, test } from 'vitest'
import { localizedError } from './api'
import { errorGuidance, type ErrorCategory } from './errorPresentation'
import { loadLocale, setActiveLocale, translate } from './i18n'
import englishDictionary from './i18n/englishDictionary'
import {
  creativeJobStatusView,
  taskStatusView,
  workflowRunStatusView,
  type WorkflowRunStatus,
} from './jobStatus'
import adminLocale from './locales/admin'
import appearanceLocale from './locales/appearance'
import coreLocale from './locales/core'
import shellsLocale from './locales/shells'
import studiosLocale from './locales/studios'

const categories: ErrorCategory[] = [
  'internal',
  'interrupted',
  'upstream',
  'storage',
  'configuration',
  'access',
  'conflict',
  'input',
]
const runStatuses: WorkflowRunStatus[] = [
  'queued',
  'running',
  'succeeded',
  'failed',
  'cancelled',
  'waiting_review',
  'unknown',
]

function hasChinese(value: string) {
  return /[\u3400-\u9fff]/.test(value)
}

afterEach(() => {
  setActiveLocale('zh-CN')
})

test('every error guidance string has an English translation', async () => {
  await loadLocale('en')
  setActiveLocale('en')
  for (const category of categories) {
    const guidance = errorGuidance(category)
    for (const value of [guidance.title, guidance.next]) {
      expect(hasChinese(value), `${category}: ${value}`).toBe(false)
      expect(value.length).toBeGreaterThan(0)
    }
  }
})

test('every job status label has an English translation', async () => {
  await loadLocale('en')
  setActiveLocale('en')
  for (const status of runStatuses) {
    expect(hasChinese(workflowRunStatusView(status).label), status).toBe(false)
  }
  for (const status of ['queued', 'running', 'succeeded', 'failed'] as const) {
    expect(hasChinese(taskStatusView(status).label), status).toBe(false)
  }
  expect(hasChinese(creativeJobStatusView('cancelled').label)).toBe(false)
})

test('runtime stage, dialog close, and API fallback wording are translated to English', async () => {
  await loadLocale('en')
  setActiveLocale('en')
  for (const key of [
    '已接单',
    '生成中',
    '已完成',
    '已完成。',
    '阶段进度，非模型生成百分比。',
    '本次未返回结果，内容已保留。',
    '关闭',
    '继续编辑',
    '操作未能完成',
    '诊断编号',
    '上游可能已接收本次请求，重试前请先核对记录。',
  ]) {
    const translated = translate(key)
    expect(hasChinese(translated), key).toBe(false)
    expect(translated.length).toBeGreaterThan(0)
  }
  expect(hasChinese(localizedError('没有权限', '403'))).toBe(false)
  expect(hasChinese(localizedError(undefined, '500'))).toBe(false)
  expect(hasChinese(localizedError(undefined, undefined))).toBe(false)
})

test('every v2 locale dictionary contains valid non-Chinese English values', () => {
  for (const [name, dict] of Object.entries({
    core: coreLocale,
    appearance: appearanceLocale,
    shells: shellsLocale,
    studios: studiosLocale,
    admin: adminLocale,
  })) {
    const entries = Object.entries(dict)
    expect(entries.length, `${name} should not be empty`).toBeGreaterThan(0)
    for (const [zh, en] of entries) {
      expect(typeof en).toBe('string')
      expect(en.trim().length, `${name}[${zh}] empty`).toBeGreaterThan(0)
      expect(hasChinese(en), `${name}[${zh}] leaked CJK into English: ${en}`).toBe(false)
    }
  }
})

test('v2 locale dictionaries have zero duplicate keys across files', () => {
  const seen = new Map<string, string>()
  const duplicates: string[] = []
  for (const [name, dict] of Object.entries({
    core: coreLocale,
    appearance: appearanceLocale,
    shells: shellsLocale,
    studios: studiosLocale,
    admin: adminLocale,
  })) {
    for (const key of Object.keys(dict)) {
      const prev = seen.get(key)
      if (prev) {
        duplicates.push(`${key} (${prev} vs ${name})`)
      } else {
        seen.set(key, name)
      }
    }
  }
  expect(duplicates).toEqual([])
})

test('englishDictionary.ts merges every locale file in src/locales/*.ts', () => {
  const localeFiles = readdirSync(path.resolve(__dirname, './locales'))
    .filter((file) => file.endsWith('.ts'))
    .map((file) => file.replace(/\.ts$/, ''))
    .sort()

  expect(localeFiles).toEqual(['admin', 'appearance', 'core', 'shells', 'studios'])

  const dictSource = readFileSync(path.resolve(__dirname, './i18n/englishDictionary.ts'), 'utf8')
  for (const name of localeFiles) {
    expect(dictSource).toContain(`../locales/${name}`)
  }

  for (const dict of [
    coreLocale,
    appearanceLocale,
    shellsLocale,
    studiosLocale,
    adminLocale,
  ]) {
    for (const [zh, en] of Object.entries(dict)) {
      expect(englishDictionary[zh]).toBe(en)
    }
  }
})
