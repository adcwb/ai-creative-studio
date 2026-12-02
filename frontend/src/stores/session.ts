import { create } from 'zustand'
import {
  getSession,
  loginUser,
  logoutUser,
  normalizeSession,
  registerUser,
  type LoginRequest,
  type RegisterRequest,
  type SessionPayload,
} from '../services/iam'

export type SessionStatus = 'loading' | 'ready' | 'error'

interface SessionState {
  status: SessionStatus
  session: SessionPayload | null
  error: unknown
  expiredReason: string | null
  load: () => Promise<void>
  apply: (payload: SessionPayload) => void
  login: (input: LoginRequest) => Promise<SessionPayload>
  register: (input: RegisterRequest) => Promise<SessionPayload>
  logout: () => Promise<void>
  expire: (reason?: string) => void
  clearExpiredReason: () => void
}

export const useSessionStore = create<SessionState>()((set, get) => ({
  status: 'loading',
  session: null,
  error: undefined,
  expiredReason: null,
  async load() {
    try {
      const session = await getSession()
      set({ status: 'ready', session, error: undefined })
    } catch (error) {
      set({ status: 'error', error })
    }
  },
  apply(payload) {
    set({ status: 'ready', session: payload, error: undefined, expiredReason: null })
  },
  async login(input) {
    const payload = await loginUser(input)
    get().apply(payload)
    return payload
  },
  async register(input) {
    const payload = await registerUser(input)
    get().apply(payload)
    return payload
  },
  async logout() {
    await logoutUser()
    // Fetch a fresh anonymous session so the auth page gets a new CSRF token and registration policy.
    await get().load()
  },
  expire(reason) {
    const previous = get().session
    set({
      status: 'ready',
      expiredReason: reason ?? '当前账号登录会话已过期，请重新登录以继续工作。',
      session: normalizeSession({
        authenticated: false,
        registration_enabled: previous?.registration_enabled,
        allowed_email_domains: previous?.allowed_email_domains,
      }),
    })
  },
  clearExpiredReason() {
    set({ expiredReason: null })
  },
}))
