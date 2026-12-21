import type { IconName } from '../design-system/components/Icon'
import { canAccessAvatarStudio, hasPermission } from '../permissions'
import type { SessionPayload } from '../services/iam'

export interface StudioDomainNavItem {
  id: 'home' | 'image' | 'canvas' | 'drama' | 'editor' | 'audio' | 'copywriting' | 'workflows' | 'delivery' | 'connectors' | 'avatar'
  path: string
  label: string
  icon: IconName
  phase: string
  adminOnly?: boolean
}

export const STUDIO_DOMAINS: readonly StudioDomainNavItem[] = [
  { id: 'home', path: '/studio', label: '灵感首页', icon: 'spark', phase: 'Phase 1' },
  { id: 'image', path: '/studio/image', label: '图像创作', icon: 'image', phase: 'Phase 3' },
  { id: 'canvas', path: '/studio/canvas', label: '无限画布', icon: 'layers', phase: 'Phase 3' },
  { id: 'drama', path: '/studio/drama', label: '漫剧工坊', icon: 'clapper', phase: 'Phase 4' },
  { id: 'editor', path: '/studio/editor', label: '剪辑合成', icon: 'timeline', phase: 'Phase 4' },
  { id: 'audio', path: '/studio/audio', label: '声音实验室', icon: 'wave', phase: 'Phase 3' },
  { id: 'copywriting', path: '/studio/copywriting', label: '文案工坊', icon: 'script', phase: 'Phase 5' },
  { id: 'workflows', path: '/studio/workflows', label: '模板与工作流', icon: 'grid', phase: 'Phase 6' },
  { id: 'delivery', path: '/studio/delivery', label: '成品交付', icon: 'publish', phase: 'Phase 6' },
  { id: 'connectors', path: '/studio/connectors', label: '连接器中心', icon: 'plug', phase: 'Phase 5' },
  {
    id: 'avatar',
    path: '/studio/avatar',
    label: '数字人演播厅',
    icon: 'person',
    phase: 'Phase 5',
    adminOnly: true,
  },
]

export function canAccessStudioDomain(
  session: Pick<SessionPayload, 'authenticated' | 'permissions' | 'is_super_admin'> | null | undefined,
  domainId: StudioDomainNavItem['id'],
): boolean {
  if (!session?.authenticated) {
    return false
  }
  if (domainId === 'avatar') {
    return canAccessAvatarStudio(session)
  }
  if (domainId === 'connectors' || domainId === 'copywriting' || domainId === 'workflows' || domainId === 'delivery') {
    return (
      session.is_super_admin === true ||
      hasPermission(session, 'menu:studio:home') ||
      hasPermission(session, `menu:studio:${domainId}`)
    )
  }
  return session.is_super_admin === true || hasPermission(session, `menu:studio:${domainId}`)
}

export function visibleStudioDomains(
  session: Pick<SessionPayload, 'authenticated' | 'permissions' | 'is_super_admin'> | null | undefined,
): StudioDomainNavItem[] {
  return STUDIO_DOMAINS.filter((item) => canAccessStudioDomain(session, item.id))
}

export interface AdminNavItem {
  path: string
  label: string
  phase?: string
  superAdminOnly?: boolean
}

export interface AdminNavGroup {
  key: string
  label: string
  icon: IconName
  superAdminOnly?: boolean
  items: readonly AdminNavItem[]
}

export const ADMIN_NAV_GROUPS: readonly AdminNavGroup[] = [
  {
    key: 'iam',
    label: '组织与权限',
    icon: 'users',
    items: [
      { path: '/admin/iam/departments', label: '部门与成员管理' },
      { path: '/admin/iam/groups', label: '跨部门项目组' },
      { path: '/admin/iam/roles', label: '角色权限与数据范围' },
    ],
  },
  {
    key: 'catalog',
    label: '模型与算力中心',
    icon: 'cube',
    items: [
      { path: '/admin/catalog/providers', label: '供应商与 GPU 算力节点' },
      { path: '/admin/catalog/models', label: '模型能力目录' },
      { path: '/admin/catalog/slots', label: '业务槽位路由绑定' },
    ],
  },
  {
    key: 'agentic',
    label: 'Agent · Skills · MCP',
    icon: 'spark',
    items: [
      { path: '/admin/agent/skills', label: 'Skills 技能仓库' },
      { path: '/admin/agent/mcp', label: 'MCP 服务网关' },
      { path: '/admin/agent/orchestration', label: '专职 Agent 编排配置' },
      { path: '/admin/agent/connectors', label: '连接器与 CLI 运维' },
    ],
  },
  {
    key: 'ops',
    label: '运营监控与审计',
    icon: 'shield',
    items: [
      { path: '/admin/ops/tasks', label: '异步任务与异常补偿' },
      { path: '/admin/ops/audit', label: '用量台账与安全审计' },
    ],
  },
  {
    key: 'system',
    label: '系统设置',
    icon: 'settings',
    superAdminOnly: true,
    items: [{ path: '/admin/system/config', label: '系统配置', superAdminOnly: true }],
  },
]

export function visibleAdminNavGroups(
  session: Pick<SessionPayload, 'authenticated' | 'is_super_admin'> | null | undefined,
): AdminNavGroup[] {
  const isSuperAdmin = Boolean(session?.authenticated && session.is_super_admin === true)
  return ADMIN_NAV_GROUPS.filter((group) => !group.superAdminOnly || isSuperAdmin).map((group) => ({
    ...group,
    items: group.items.filter((item) => !item.superAdminOnly || isSuperAdmin),
  }))
}
