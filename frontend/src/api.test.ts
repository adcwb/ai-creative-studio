import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError, baseURL, localizedError, request, setCSRFToken } from './api'
import { loadLocale, setActiveLocale } from './i18n'

afterEach(() => {
  vi.unstubAllGlobals()
  vi.unstubAllEnvs()
  setCSRFToken('')
  setActiveLocale('zh-CN')
})

describe('core API transport and error normalization', () => {
  it('surfaces structured API failures with diagnostics', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        new Response(
          JSON.stringify({
            error: {
              message: '没有权限',
              code: 'avatar_admin_required',
              category: 'access',
              request_id: 'req-123',
              correlation_id: 'corr-456',
            },
          }),
          { status: 403 },
        ),
      ),
    )

    await expect(request('/avatars')).rejects.toMatchObject({
      name: 'ApiError',
      message: '没有权限',
      status: 403,
      code: 'avatar_admin_required',
      diagnostic: {
        category: 'access',
        requestId: 'req-123',
        correlationId: 'corr-456',
      },
    })
  })

  it('handles non-JSON server failures cleanly', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(new Response('unavailable', { status: 503 })),
    )
    await expect(request('/healthz')).rejects.toBeInstanceOf(ApiError)
  })

  it('preserves mutation body and idempotency key while combining caller cancellation', async () => {
    const fetch = vi
      .fn()
      .mockResolvedValue(new Response(JSON.stringify({ ok: true })))
    vi.stubGlobal('fetch', fetch)
    const controller = new AbortController()
    const body = JSON.stringify({ email: 'alice@corp.local' })

    const result = await request('/auth/login', {
      method: 'POST',
      signal: controller.signal,
      headers: {
        'Content-Type': 'application/json',
        'Idempotency-Key': 'stable-attempt-key',
      },
      body,
    })

    expect(result).toEqual({ ok: true })
    const [, options] = fetch.mock.calls[0] as [string, RequestInit]
    expect(options.body).toBe(body)
    expect(new Headers(options.headers).get('Idempotency-Key')).toBe('stable-attempt-key')
    expect(new Headers(options.headers).get('Content-Type')).toBe('application/json')
    expect(options.credentials).toBe('include')
    expect(options.signal?.aborted).toBe(false)
    controller.abort()
    expect(options.signal?.aborted).toBe(true)
  })

  it('sends in-memory CSRF only with mutations and preserves caller headers', async () => {
    const fetch = vi
      .fn()
      .mockImplementation(() => Promise.resolve(new Response('{}')))
    vi.stubGlobal('fetch', fetch)
    setCSRFToken('test-csrf')

    await request('/admin/iam/departments', {
      method: 'POST',
      headers: { 'Idempotency-Key': 'test-key' },
    })
    await request('/admin/iam/departments')

    expect(new Headers(fetch.mock.calls[0][1].headers).get('X-CSRF-Token')).toBe(
      'test-csrf',
    )
    expect(new Headers(fetch.mock.calls[0][1].headers).get('Idempotency-Key')).toBe(
      'test-key',
    )
    expect(new Headers(fetch.mock.calls[1][1].headers).has('X-CSRF-Token')).toBe(false)
  })

  it('localizes fallback error codes in both zh-CN and en without raw Chinese leaks', async () => {
    expect(localizedError(undefined, '403')).toContain('403')
    await loadLocale('en')
    setActiveLocale('en')
    const enFallback = localizedError(undefined, '403')
    expect(enFallback).toContain('403')
    expect(/[\u3400-\u9fff]/.test(enFallback)).toBe(false)
    const enNetwork = localizedError(undefined, undefined)
    expect(/[\u3400-\u9fff]/.test(enNetwork)).toBe(false)
  })

  it('preserves empty VITE_API_BASE_URL for same-origin proxy while stripping trailing slash', async () => {
    expect(baseURL).toBe('http://localhost:8080')

    vi.resetModules()
    vi.stubEnv('VITE_API_BASE_URL', '')
    const emptyEnvApi = await import('./api')
    expect(emptyEnvApi.baseURL).toBe('')

    vi.resetModules()
    vi.stubEnv('VITE_API_BASE_URL', 'https://studio.corp.local/')
    const trailingSlashApi = await import('./api')
    expect(trailingSlashApi.baseURL).toBe('https://studio.corp.local')
  })
})
