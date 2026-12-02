import { getLocale, translate } from './i18n'

export const baseURL = (import.meta.env.VITE_API_BASE_URL ?? 'http://localhost:8080').replace(
  /\/$/,
  '',
)

export function isLegacyS3Url(rawUrl?: string | null): boolean {
  return /^s3:\/\//i.test((rawUrl ?? '').trim())
}

export function resolveMediaUrl(rawUrl?: string | null): string {
  const trimmed = (rawUrl ?? '').trim()
  if (!trimmed) return ''
  if (/^(https?:\/\/|blob:|data:)/i.test(trimmed)) return trimmed
  if (trimmed.startsWith('/')) return `${baseURL}${trimmed}`
  return trimmed
}

export function isRenderableMediaUrl(rawUrl?: string | null): boolean {
  const trimmed = (rawUrl ?? '').trim()
  if (!trimmed || isLegacyS3Url(trimmed)) return false
  return /^(https?:\/\/|blob:|data:|\/)/i.test(trimmed)
}

export interface ErrorDiagnostic {
  category?: string
  suggestion?: string
  requestId?: string
  correlationId?: string
  causeKnown?: boolean
  upstream?: { http_status?: number; error_code?: string; request_id?: string }
}

export class ApiError extends Error {
  constructor(
    message: string,
    readonly status: number,
    readonly code?: string,
    readonly field?: string,
    readonly diagnostic: ErrorDiagnostic = {},
  ) {
    super(message)
    this.name = 'ApiError'
  }
}

let csrfToken = ''

export function setCSRFToken(token: string) {
  csrfToken = token
}

export function getCSRFToken(): string {
  return csrfToken
}

export async function request<T>(
  path: string,
  init?: RequestInit & { timeoutMs?: number },
): Promise<T> {
  const headers = new Headers(init?.headers)
  if (
    csrfToken &&
    !['GET', 'HEAD', 'OPTIONS'].includes((init?.method ?? 'GET').toUpperCase())
  ) {
    headers.set('X-CSRF-Token', csrfToken)
  }
  const { timeoutMs, ...options } = init ?? {}
  const timeout = AbortSignal.timeout(
    timeoutMs ?? (init?.body instanceof Blob ? 300000 : 30000),
  )
  const response = await fetch(`${baseURL}/api/v1${path}`, {
    ...options,
    headers,
    credentials: 'include',
    signal: init?.signal ? AbortSignal.any([init.signal, timeout]) : timeout,
  })
  if (!response.ok) {
    if (
      response.status === 401 &&
      !path.startsWith('/auth/') &&
      typeof window !== 'undefined'
    ) {
      window.dispatchEvent(new Event('studio-session-expired'))
    }
    const body = (await response.json().catch(() => null)) as {
      error?: {
        message?: string
        code?: string
        field?: string
        category?: string
        suggestion?: string
        request_id?: string
        correlation_id?: string
        cause_known?: boolean
        upstream?: ErrorDiagnostic['upstream']
      }
    } | null
    const detail = body?.error
    throw new ApiError(
      localizedError(detail?.message, detail?.code ?? String(response.status)),
      response.status,
      detail?.code,
      detail?.field,
      {
        category: detail?.category,
        suggestion: detail?.suggestion,
        requestId: detail?.request_id || response.headers.get('X-Request-ID') || undefined,
        correlationId:
          detail?.correlation_id || response.headers.get('X-Correlation-ID') || undefined,
        causeKnown: detail?.cause_known,
        upstream: detail?.upstream,
      },
    )
  }
  return (await response.json()) as T
}

export function errorMessage(error: unknown, fallback: string) {
  return error instanceof Error
    ? localizedError(error.message, error instanceof ApiError ? error.code : undefined)
    : fallback
}

export function localizedError(message?: string, code?: string) {
  if (getLocale() === 'zh-CN') {
    return message && /[\u3400-\u9fff]/.test(message)
      ? message
      : code
        ? translate('服务拒绝了请求（{p0}）。请检查输入与当前配置。', { p0: code })
        : translate('网络或服务暂时不可用，请稍后再试。')
  }
  if (message && !/[\u3400-\u9fff]/.test(message)) return message
  const translated = message ? translate(message) : ''
  if (translated && !/[\u3400-\u9fff]/.test(translated)) return translated
  return code
    ? translate('服务拒绝了请求（{p0}）。请检查输入与当前配置。', { p0: code })
    : translate('网络或服务暂时不可用，请稍后再试。')
}
