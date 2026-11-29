import { request, setCSRFToken } from '../api'

export type WorkspaceKind = 'personal' | 'dept' | 'group'
export type UserStatus = 'pending_assignment' | 'active' | 'disabled' | 'locked'
export type DataScope = 1 | 2 | 3 | 4 | 5

export interface Workspace {
  id: string
  name: string
  kind: WorkspaceKind
  dept_id?: string | null
  group_id?: string | null
  role?: string | null
}

export interface UserSummary {
  id: string
  employee_no?: string | null
  username: string
  display_name: string
  email: string
  avatar_url?: string | null
  primary_dept_id?: string | null
  primary_dept_name?: string | null
  status: UserStatus
  auth_provider: 'local' | 'oidc'
  role_codes: string[]
  group_ids: string[]
  last_login_at?: string | null
  created_at: string
}

export interface SessionPayload {
  authenticated: boolean
  user?: UserSummary
  permissions: string[]
  data_scope: number
  is_super_admin: boolean
  csrf_token: string
  workspaces: Workspace[]
  registration_enabled: boolean
  allowed_email_domains: string[]
}

export interface RegisterRequest {
  email: string
  password: string
  display_name: string
  employee_no?: string | null
}

export interface LoginRequest {
  identifier: string
  password: string
}

export interface Department {
  id: string
  parent_id?: string | null
  ancestors_path: string
  name: string
  leader_user_id?: string | null
  sort_order: number
  status: 'active' | 'disabled'
  member_count?: number
  created_at: string
  updated_at: string
}

export interface CreateDepartmentRequest {
  parent_id?: string | null
  name: string
  leader_user_id?: string | null
  sort_order?: number
}

export interface UpdateDepartmentRequest {
  parent_id?: string | null
  name?: string
  leader_user_id?: string | null
  sort_order?: number
  status?: 'active' | 'disabled'
}

export interface UpdateUserAssignmentRequest {
  primary_dept_id?: string | null
  role_ids?: string[]
  group_ids?: string[]
  status?: UserStatus
  display_name?: string
  employee_no?: string | null
}

export interface Group {
  id: string
  name: string
  code: string
  description: string
  owner_user_id?: string | null
  archived_at?: string | null
  member_count?: number
  role_ids?: string[]
  created_at: string
  updated_at: string
}

export interface CreateGroupRequest {
  name: string
  code: string
  description?: string
  owner_user_id?: string | null
  role_ids?: string[]
}

export interface UpdateGroupRequest {
  name?: string
  description?: string
  owner_user_id?: string | null
  archived?: boolean
  role_ids?: string[]
}

export type GroupMemberRole = 'owner' | 'lead' | 'member'

export interface GroupMember {
  user_id: string
  display_name: string
  email: string
  employee_no?: string | null
  member_role: GroupMemberRole
}

export interface GroupMemberAssignment {
  user_id: string
  member_role: GroupMemberRole
}

export interface RoleResourceGrant {
  resource_type: 'model_slot' | 'model' | 'skill' | 'mcp_server'
  resource_key: string
  effect: 'allow' | 'deny'
}

export interface Role {
  id: string
  code: string
  name: string
  description: string
  is_builtin: boolean
  data_scope: DataScope
  permissions: string[]
  resource_grants: RoleResourceGrant[]
  created_at: string
  updated_at: string
}

export interface CreateRoleRequest {
  code: string
  name: string
  description?: string
  data_scope: DataScope
  permissions: string[]
  resource_grants?: RoleResourceGrant[]
}

export interface UpdateRoleRequest {
  name?: string
  description?: string
  data_scope?: DataScope
  permissions?: string[]
  resource_grants?: RoleResourceGrant[]
}

export interface PermissionCatalogItem {
  code: string
  domain: string
  resource: string
  action: string
  description: string
  admin_only: boolean
}

export interface DataScopeDefinition {
  level: DataScope
  code: 'SELF' | 'GROUP' | 'DEPT' | 'DEPT_AND_CHILDREN' | 'ALL_PUBLIC'
  label: string
}

export interface PermissionCatalog {
  permissions: PermissionCatalogItem[]
  data_scopes: DataScopeDefinition[]
}

export interface AuditLogEntry {
  id: string
  actor_user_id: string
  actor_email?: string | null
  action: string
  target_type: string
  target_id: string
  metadata: Record<string, unknown>
  request_id: string
  ip_address?: string | null
  created_at: string
}

export interface ListUsersParams {
  dept_id?: string
  status?: UserStatus
  q?: string
}

function json(method: string, body?: unknown): RequestInit {
  return {
    method,
    headers: { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  }
}

/** Fills contract-required session fields so a partial or null server payload can never crash the shell. */
export function normalizeSession(raw: Partial<SessionPayload> | null | undefined): SessionPayload {
  return {
    authenticated: raw?.authenticated === true,
    user: raw?.user ?? undefined,
    permissions: Array.isArray(raw?.permissions) ? raw.permissions : [],
    data_scope: typeof raw?.data_scope === 'number' ? raw.data_scope : 0,
    is_super_admin: raw?.is_super_admin === true,
    csrf_token: typeof raw?.csrf_token === 'string' ? raw.csrf_token : '',
    workspaces: Array.isArray(raw?.workspaces) ? raw.workspaces : [],
    registration_enabled: raw?.registration_enabled !== false,
    allowed_email_domains: Array.isArray(raw?.allowed_email_domains)
      ? raw.allowed_email_domains
      : [],
  }
}

function accept(raw: Partial<SessionPayload>): SessionPayload {
  const payload = normalizeSession(raw)
  if (payload.csrf_token) setCSRFToken(payload.csrf_token)
  return payload
}

export async function getSession(): Promise<SessionPayload> {
  return accept(await request<Partial<SessionPayload>>('/auth/session'))
}

export async function registerUser(input: RegisterRequest): Promise<SessionPayload> {
  return accept(await request<Partial<SessionPayload>>('/auth/register', json('POST', input)))
}

export async function loginUser(input: LoginRequest): Promise<SessionPayload> {
  return accept(await request<Partial<SessionPayload>>('/auth/login', json('POST', input)))
}

export async function logoutUser(): Promise<void> {
  await request<{ authenticated: false }>('/auth/logout', json('POST'))
}

export async function listWorkspaces(): Promise<Workspace[]> {
  return (await request<{ items: Workspace[] }>('/workspaces')).items
}

export async function listDepartments(includeDisabled = true): Promise<Department[]> {
  const query = includeDisabled ? '?include_disabled=true' : ''
  return (await request<{ items: Department[] }>(`/admin/iam/departments${query}`)).items
}

export function createDepartment(input: CreateDepartmentRequest): Promise<Department> {
  return request<Department>('/admin/iam/departments', json('POST', input))
}

export function updateDepartment(id: string, input: UpdateDepartmentRequest): Promise<Department> {
  return request<Department>(
    `/admin/iam/departments/${encodeURIComponent(id)}`,
    json('PATCH', input),
  )
}

export function deleteDepartment(id: string): Promise<{ deleted: boolean; id: string }> {
  return request(`/admin/iam/departments/${encodeURIComponent(id)}`, json('DELETE'))
}

export function listIamUsers(
  params: ListUsersParams = {},
): Promise<{ items: UserSummary[]; total: number }> {
  const query = new URLSearchParams()
  if (params.dept_id) query.set('dept_id', params.dept_id)
  if (params.status) query.set('status', params.status)
  if (params.q) query.set('q', params.q)
  const suffix = query.toString()
  return request(`/admin/iam/users${suffix ? `?${suffix}` : ''}`)
}

export function updateIamUser(
  id: string,
  input: UpdateUserAssignmentRequest,
): Promise<UserSummary> {
  return request<UserSummary>(`/admin/iam/users/${encodeURIComponent(id)}`, json('PATCH', input))
}

export async function listGroups(includeArchived = false): Promise<Group[]> {
  const query = includeArchived ? '?include_archived=true' : ''
  return (await request<{ items: Group[] }>(`/admin/iam/groups${query}`)).items
}

export function createGroup(input: CreateGroupRequest): Promise<Group> {
  return request<Group>('/admin/iam/groups', json('POST', input))
}

export function updateGroup(id: string, input: UpdateGroupRequest): Promise<Group> {
  return request<Group>(`/admin/iam/groups/${encodeURIComponent(id)}`, json('PATCH', input))
}

export async function listGroupMembers(groupId: string): Promise<GroupMember[]> {
  return (
    await request<{ group_id: string; members: GroupMember[] }>(
      `/admin/iam/groups/${encodeURIComponent(groupId)}/members`,
    )
  ).members
}

export async function replaceGroupMembers(
  groupId: string,
  members: GroupMemberAssignment[],
): Promise<GroupMember[]> {
  return (
    await request<{ group_id: string; members: GroupMember[] }>(
      `/admin/iam/groups/${encodeURIComponent(groupId)}/members`,
      json('PUT', { members }),
    )
  ).members
}

export async function listRoles(): Promise<Role[]> {
  return (await request<{ items: Role[] }>('/admin/iam/roles')).items
}

export function createRole(input: CreateRoleRequest): Promise<Role> {
  return request<Role>('/admin/iam/roles', json('POST', input))
}

export function updateRole(id: string, input: UpdateRoleRequest): Promise<Role> {
  return request<Role>(`/admin/iam/roles/${encodeURIComponent(id)}`, json('PATCH', input))
}

export function listPermissionCatalog(): Promise<PermissionCatalog> {
  return request<PermissionCatalog>('/admin/iam/permissions')
}

export function listAuditLogs(
  params: { action?: string; actor_user_id?: string; limit?: number; offset?: number } = {},
): Promise<{ items: AuditLogEntry[]; total: number }> {
  const query = new URLSearchParams()
  if (params.action) query.set('action', params.action)
  if (params.actor_user_id) query.set('actor_user_id', params.actor_user_id)
  if (params.limit !== undefined) query.set('limit', String(params.limit))
  if (params.offset !== undefined) query.set('offset', String(params.offset))
  const suffix = query.toString()
  return request(`/admin/iam/audit-logs${suffix ? `?${suffix}` : ''}`)
}
