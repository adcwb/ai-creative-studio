import type { SessionPayload } from './services/iam'

export const PERM_ADMIN_CONSOLE = 'menu:admin:console'
export const PERM_AVATAR_MENU = 'menu:studio:avatar'

type SessionLike = Pick<SessionPayload, 'authenticated' | 'permissions' | 'is_super_admin'>

/** UI affordance only: the server enforces every permission independently. */
export function hasPermission(session: SessionLike | null | undefined, code: string): boolean {
  return session?.authenticated === true && session.permissions.includes(code)
}

export function hasAnyPermission(
  session: SessionLike | null | undefined,
  codes: readonly string[],
): boolean {
  return codes.some((code) => hasPermission(session, code))
}

/** Digital-human studio is administrator-only in this phase: both the flag and the menu grant are required. */
export function canAccessAvatarStudio(session: SessionLike | null | undefined): boolean {
  return (
    session?.authenticated === true &&
    session.is_super_admin === true &&
    hasPermission(session, PERM_AVATAR_MENU)
  )
}

export function canOpenAdminConsole(session: SessionLike | null | undefined): boolean {
  return hasPermission(session, PERM_ADMIN_CONSOLE)
}
