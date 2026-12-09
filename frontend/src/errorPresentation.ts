import { translate } from './i18n'

// The backend classifies failures into semantic categories and codes.
// Map categories and specific error codes into clear guidance without dropping codes/IDs.
export type ErrorCategory =
  | 'internal'
  | 'interrupted'
  | 'upstream'
  | 'storage'
  | 'configuration'
  | 'access'
  | 'authentication'
  | 'session_expired'
  | 'rate_limit'
  | 'conflict'
  | 'input'

export type ErrorAction = 'retry' | 'fix' | 'settings' | 'refresh' | 'verify' | 'contact' | 'login'

export interface ErrorGuidance {
  title: string
  next: string
  action: ErrorAction
  mayBill: boolean
}

const uncertainCodes = new Set([
  'provider_timeout',
  'execution_interrupted',
  'execution_outcome_unknown',
  'provider_error',
  'invalid_provider_response',
])

const guidance: Record<ErrorCategory, { title: string; next: string; action: ErrorAction }> = {
  input: { title: '参数有问题', next: '按提示修正标红字段后重新提交。', action: 'fix' },
  authentication: {
    title: '账号或密码错误',
    next: '请检查企业邮箱或密码后重试。',
    action: 'fix',
  },
  session_expired: {
    title: '登录会话已失效',
    next: '当前登录凭证已过期或退出，请重新登录。',
    action: 'login',
  },
  rate_limit: {
    title: '登录尝试过于频繁',
    next: '请稍候片刻再试，避免触发安全限流。',
    action: 'retry',
  },
  access: { title: '没有权限', next: '确认当前空间与角色，或请管理员授权。', action: 'contact' },
  conflict: {
    title: '内容已被更新',
    next: '刷新取得最新版本后再提交，避免覆盖他人改动。',
    action: 'refresh',
  },
  upstream: { title: '模型服务返回错误', next: '稍后重试；若持续失败可换一个模型。', action: 'retry' },
  configuration: { title: '配置未就绪', next: '前往设置补齐网关与模型绑定。', action: 'settings' },
  storage: { title: '存储暂时不可用', next: '稍后重试；内容未丢失。', action: 'retry' },
  interrupted: {
    title: '本次结果尚未确认',
    next: '先核对记录再决定是否重试，避免重复提交。',
    action: 'verify',
  },
  internal: { title: '服务内部错误', next: '复制诊断编号反馈，便于定位。', action: 'contact' },
}

const codeCategoryOverride: Record<string, ErrorCategory> = {
  authentication_failed: 'authentication',
  authentication_required: 'session_expired',
  csrf_denied: 'session_expired',
  auth_rate_limit: 'rate_limit',
  permission_denied: 'access',
  avatar_admin_required: 'access',
  deployment_admin_required: 'access',
  user_disabled: 'access',
  connector_install_failed: 'configuration',
  douyin_install_failed: 'configuration',
}

export function errorGuidance(category?: string, code?: string): ErrorGuidance {
  const fromCode = code && code in codeCategoryOverride ? codeCategoryOverride[code] : undefined
  const resolvedCategory: ErrorCategory | undefined =
    fromCode ?? (category && category in guidance ? (category as ErrorCategory) : undefined)
  const base = resolvedCategory ? guidance[resolvedCategory] : code ? guidance.upstream : guidance.internal
  return {
    title: translate(base.title),
    next: translate(base.next),
    action: base.action,
    mayBill: resolvedCategory === 'interrupted' || (code ? uncertainCodes.has(code) : false),
  }
}
