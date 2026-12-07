import { useState } from 'react'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import { StudioTheme } from '../design-system/StudioTheme'
import { AdminShell } from '../shells/AdminShell'
import { useSessionStore } from '../stores/session'
import { AuditLogsPage } from './AuditLogsPage'
import { DepartmentsPage } from './DepartmentsPage'
import { GroupsPage } from './GroupsPage'
import { RolesPage } from './RolesPage'
import { SystemConfigPage } from './SystemConfigPage'

describe('AdminShell and IAM console', () => {
  it('blocks non-admin users from AdminShell with 403 empty state', () => {
    useSessionStore.setState({
      status: 'ready',
      session: {
        authenticated: true,
        user: {
          id: 'usr_1',
          username: 'linxia',
          display_name: '林夏',
          email: 'linxia@studio.corp',
          status: 'active',
          auth_provider: 'local',
          role_codes: ['designer'],
          group_ids: [],
          created_at: '2026-11-28T00:00:00Z',
        },
        permissions: ['menu:studio:home'],
        data_scope: 2,
        is_super_admin: false,
        csrf_token: 'csrf',
        workspaces: [],
        registration_enabled: true,
        allowed_email_domains: [],
      },
      error: undefined,
    })

    render(
      <StudioTheme>
        <MemoryRouter initialEntries={['/admin/iam/departments']}>
          <Routes>
            <Route path="/admin" element={<AdminShell />}>
              <Route path="iam/departments" element={<DepartmentsPage />} />
            </Route>
          </Routes>
        </MemoryRouter>
      </StudioTheme>,
    )

    expect(screen.getByText('没有权限')).toBeTruthy()
  })

  it('renders DepartmentsPage with self-registration-only notice and no bulk import', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation((input) => {
      const url = String(input)
      if (url.includes('/admin/iam/departments')) {
        return Promise.resolve(
          new Response(
            JSON.stringify({
              items: [
                {
                  id: 'dept_root',
                  parent_id: null,
                  ancestors_path: '/dept_root/',
                  name: '集团总部',
                  sort_order: 0,
                  status: 'active',
                  member_count: 1,
                  created_at: '2026-11-28T00:00:00Z',
                  updated_at: '2026-11-28T00:00:00Z',
                },
              ],
            }),
            { status: 200 },
          ),
        )
      }
      if (url.includes('/admin/iam/users')) {
        return Promise.resolve(
          new Response(
            JSON.stringify({
              items: [
                {
                  id: 'usr_pending',
                  username: 'newbie',
                  display_name: '新人设计师',
                  email: 'newbie@studio.corp',
                  status: 'pending_assignment',
                  auth_provider: 'local',
                  role_codes: ['designer'],
                  group_ids: [],
                  created_at: '2026-11-28T00:00:00Z',
                },
              ],
              total: 1,
            }),
            { status: 200 },
          ),
        )
      }
      return Promise.resolve(new Response(JSON.stringify({ items: [] }), { status: 200 }))
    })

    render(
      <StudioTheme>
        <DepartmentsPage />
      </StudioTheme>,
    )

    await waitFor(() => {
      expect(screen.getByText('集团总部')).toBeTruthy()
    })
    expect(screen.getByText('新人设计师')).toBeTruthy()
    expect(
      screen.getAllByText('员工仅通过注册页自主注册，后台不提供批量导入或代建账号').length,
    ).toBeGreaterThan(0)
  })

  it('locks avatar:* permissions for non-super_admin roles in RolesPage', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation((input) => {
      const url = String(input)
      if (url.includes('/admin/iam/roles')) {
        return Promise.resolve(
          new Response(
            JSON.stringify({
              items: [
                {
                  id: 'role_designer',
                  code: 'designer',
                  name: '视觉设计师',
                  description: '标准设计师',
                  is_builtin: true,
                  data_scope: 2,
                  permissions: ['menu:studio:home', 'menu:studio:canvas'],
                  resource_grants: [],
                  created_at: '2026-11-28T00:00:00Z',
                  updated_at: '2026-11-28T00:00:00Z',
                },
              ],
            }),
            { status: 200 },
          ),
        )
      }
      if (url.includes('/admin/iam/permissions')) {
        return Promise.resolve(
          new Response(
            JSON.stringify({
              permissions: [
                {
                  code: 'menu:studio:avatar',
                  domain: 'menu',
                  resource: 'studio',
                  action: 'avatar',
                  description: '访问数字人演播厅',
                  admin_only: true,
                },
                {
                  code: 'menu:studio:canvas',
                  domain: 'menu',
                  resource: 'studio',
                  action: 'canvas',
                  description: '访问无限设计画布',
                  admin_only: false,
                },
              ],
              data_scopes: [],
            }),
            { status: 200 },
          ),
        )
      }
      return Promise.resolve(new Response(JSON.stringify({ items: [] }), { status: 200 }))
    })

    render(
      <StudioTheme>
        <RolesPage />
      </StudioTheme>,
    )

    await waitFor(() => {
      expect(screen.getByText('视觉设计师')).toBeTruthy()
    })

    fireEvent.click(screen.getByRole('button', { name: '编辑角色' }))
    const avatarCheckbox = screen.getByRole('checkbox', { name: /menu:studio:avatar/ })
    expect((avatarCheckbox as HTMLInputElement).disabled).toBe(true)

    fireEvent.change(screen.getByLabelText('资源键'), {
      target: { value: 'canvas.image_hq' },
    })
    fireEvent.click(screen.getByRole('button', { name: '添加规则' }))
    expect(screen.getByText('model_slot:canvas.image_hq')).toBeTruthy()
  })

  it('preserves lead member_role via GET /groups/{id}/members in GroupsPage', async () => {
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation((input, init) => {
      const url = String(input)
      if (url.includes('/admin/iam/groups/grp_1/members') && (!init?.method || init.method === 'GET')) {
        return Promise.resolve(
          new Response(
            JSON.stringify({
              group_id: 'grp_1',
              members: [
                {
                  user_id: 'usr_lead',
                  display_name: '主创李四',
                  email: 'lisi@studio.corp',
                  member_role: 'lead',
                },
              ],
            }),
            { status: 200 },
          ),
        )
      }
      if (url.includes('/admin/iam/groups/grp_1/members') && init?.method === 'PUT') {
        return Promise.resolve(
          new Response(JSON.stringify({ group_id: 'grp_1', members: [] }), { status: 200 }),
        )
      }
      if (url.includes('/admin/iam/groups')) {
        return Promise.resolve(
          new Response(
            JSON.stringify({
              items: [
                {
                  id: 'grp_1',
                  name: '秋季战役组',
                  code: 'autumn_2026',
                  description: '跨部门组',
                  member_count: 1,
                  role_ids: [],
                  created_at: '2026-11-28T00:00:00Z',
                  updated_at: '2026-11-28T00:00:00Z',
                },
              ],
            }),
            { status: 200 },
          ),
        )
      }
      if (url.includes('/admin/iam/users')) {
        return Promise.resolve(
          new Response(
            JSON.stringify({
              items: [
                {
                  id: 'usr_lead',
                  username: 'lisi',
                  display_name: '主创李四',
                  email: 'lisi@studio.corp',
                  status: 'active',
                  auth_provider: 'local',
                  role_codes: ['designer'],
                  group_ids: ['grp_1'],
                  created_at: '2026-11-28T00:00:00Z',
                },
              ],
              total: 1,
            }),
            { status: 200 },
          ),
        )
      }
      return Promise.resolve(new Response(JSON.stringify({ items: [] }), { status: 200 }))
    })

    render(
      <StudioTheme>
        <GroupsPage />
      </StudioTheme>,
    )

    await waitFor(() => {
      expect(screen.getByText('秋季战役组')).toBeTruthy()
    })

    fireEvent.click(screen.getByRole('button', { name: '管理成员' }))
    await waitFor(() => {
      expect(screen.getByText('主创李四')).toBeTruthy()
    })

    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    await waitFor(() => {
      expect(fetchSpy).toHaveBeenCalledWith(
        expect.stringContaining('/api/v1/admin/iam/groups/grp_1/members'),
        expect.objectContaining({
          method: 'PUT',
          body: JSON.stringify({ members: [{ user_id: 'usr_lead', member_role: 'lead' }] }),
        }),
      )
    })
  })

  it('renders IAM audit log entries in AuditLogsPage', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(
        JSON.stringify({
          items: [
            {
              id: 'aud_1',
              actor_user_id: 'usr_admin',
              actor_email: 'admin@studio.corp',
              action: 'iam.role.update',
              target_type: 'role',
              target_id: 'role_designer',
              metadata: {},
              request_id: 'req_12345',
              ip_address: '127.0.0.1',
              created_at: '2026-11-28T10:00:00Z',
            },
          ],
          total: 1,
        }),
        { status: 200 },
      ),
    )

    render(
      <StudioTheme>
        <AuditLogsPage />
      </StudioTheme>,
    )

    await waitFor(() => {
      expect(screen.getByText('iam.role.update')).toBeTruthy()
    })
    expect(screen.getByText('role:role_designer')).toBeTruthy()
    expect(screen.getByText('req_12345')).toBeTruthy()
  })

  it('supports collapsible tree navigation and expand/collapse all in AdminShell', () => {
    useSessionStore.setState({
      status: 'ready',
      session: {
        authenticated: true,
        user: {
          id: 'usr_admin',
          username: 'admin',
          display_name: '超级管理员',
          email: 'admin@studio.corp',
          status: 'active',
          auth_provider: 'local',
          role_codes: ['super_admin'],
          group_ids: [],
          created_at: '2026-11-28T00:00:00Z',
        },
        permissions: ['menu:admin:console', 'iam:departments:manage'],
        data_scope: 5,
        is_super_admin: true,
        csrf_token: 'csrf_admin',
        workspaces: [],
        registration_enabled: true,
        allowed_email_domains: [],
      },
      error: undefined,
    })

    render(
      <StudioTheme>
        <MemoryRouter initialEntries={['/admin/catalog/providers']}>
          <Routes>
            <Route path="/admin" element={<AdminShell />}>
              <Route path="catalog/providers" element={<div>Providers View</div>} />
              <Route path="iam/departments" element={<div>Departments View</div>} />
            </Route>
          </Routes>
        </MemoryRouter>
      </StudioTheme>,
    )

    const catalogToggle = screen.getByTestId('admin-tree-group-catalog')
    expect(catalogToggle.getAttribute('aria-expanded')).toBe('true')
    expect(screen.getByRole('treeitem', { name: '供应商与 GPU 算力节点' })).toBeTruthy()

    const opsToggle = screen.getByTestId('admin-tree-group-ops')
    expect(opsToggle.getAttribute('aria-expanded')).toBe('true')
    fireEvent.click(opsToggle)
    expect(opsToggle.getAttribute('aria-expanded')).toBe('false')
    expect(screen.queryByText('用量台账与安全审计')).toBeNull()

    fireEvent.click(opsToggle)
    expect(opsToggle.getAttribute('aria-expanded')).toBe('true')
    expect(screen.getByText('用量台账与安全审计')).toBeTruthy()

    const toggleAll = screen.getByTestId('admin-tree-toggle-all')
    expect(toggleAll.textContent).toBe('全部收起')
    fireEvent.click(toggleAll)
    expect(screen.queryByText('用量台账与安全审计')).toBeNull()
    expect(toggleAll.textContent).toBe('全部展开')
  })

  it('shows 系统配置 nav and SystemConfigPage only to super_admin', async () => {
    useSessionStore.setState({
      status: 'ready',
      session: {
        authenticated: true,
        user: {
          id: 'usr_sec_admin',
          username: 'sec',
          display_name: '部门管理员',
          email: 'sec@studio.corp',
          status: 'active',
          auth_provider: 'local',
          role_codes: ['dept_admin'],
          group_ids: [],
          created_at: '2026-11-28T00:00:00Z',
        },
        permissions: ['menu:admin:console', 'iam:departments:manage'],
        data_scope: 3,
        is_super_admin: false,
        csrf_token: 'csrf_dept',
        workspaces: [],
        registration_enabled: true,
        allowed_email_domains: [],
      },
      error: undefined,
    })

    const nonSuper = render(
      <StudioTheme>
        <MemoryRouter initialEntries={['/admin/system/config']}>
          <Routes>
            <Route path="/admin" element={<AdminShell />}>
              <Route path="system/config" element={<SystemConfigPage />} />
            </Route>
          </Routes>
        </MemoryRouter>
      </StudioTheme>,
    )

    expect(screen.queryByTestId('admin-tree-group-system')).toBeNull()
    expect(screen.getByText('仅限超级管理员访问')).toBeTruthy()
    nonSuper.unmount()

    useSessionStore.setState({
      status: 'ready',
      session: {
        authenticated: true,
        user: {
          id: 'usr_super',
          username: 'admin',
          display_name: '超级管理员',
          email: 'admin@studio.corp',
          status: 'active',
          auth_provider: 'local',
          role_codes: ['super_admin'],
          group_ids: [],
          created_at: '2026-11-28T00:00:00Z',
        },
        permissions: ['menu:admin:console'],
        data_scope: 5,
        is_super_admin: true,
        csrf_token: 'csrf_super',
        workspaces: [],
        registration_enabled: true,
        allowed_email_domains: [],
      },
      error: undefined,
    })

    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation((input) => {
      const url = String(input)
      if (url.includes('/admin/system/config')) {
        return Promise.resolve(
          new Response(
            JSON.stringify({
              version: 'v1',
              restart_required: false,
              fields: [
                {
                  key: 'DATABASE_URL',
                  group: 'storage',
                  secret: true,
                  read_only: false,
                  value: '',
                  configured: true,
                  source: 'environment',
                  pending: false,
                },
                {
                  key: 'AUTH_ALLOW_REGISTRATION',
                  group: 'authentication',
                  secret: false,
                  read_only: false,
                  value: 'false',
                  configured: true,
                  source: 'file',
                  pending: false,
                },
                {
                  key: 'BLOB_S3_BUCKET',
                  group: 'storage',
                  secret: false,
                  read_only: false,
                  value: 'studio-assets',
                  configured: true,
                  source: 'file',
                  pending: false,
                },
              ],
            }),
            { status: 200, headers: { 'Content-Type': 'application/json' } },
          ),
        )
      }
      return Promise.resolve(new Response('{}', { status: 200 }))
    })

    render(
      <StudioTheme>
        <MemoryRouter initialEntries={['/admin/system/config']}>
          <Routes>
            <Route path="/admin" element={<AdminShell />}>
              <Route path="system/config" element={<SystemConfigPage />} />
            </Route>
          </Routes>
        </MemoryRouter>
      </StudioTheme>,
    )

    expect(screen.getByTestId('admin-tree-group-system')).toBeTruthy()
    await waitFor(() => expect(screen.getByText('数据库与任务并发')).toBeTruthy())
    expect(screen.getByText('已配置密文')).toBeTruthy()
    expect(screen.getByDisplayValue('studio-assets')).toBeTruthy()
    expect(fetchSpy).toHaveBeenCalledWith(expect.stringContaining('/admin/system/config'), expect.anything())
  })

  it('collapses and expands AdminShell sidebar while preserving main content state', () => {
    localStorage.clear()
    function StatefulAdminView() {
      const [note, setNote] = useState('')
      return <input aria-label="后台草稿" value={note} onChange={(e) => setNote(e.target.value)} />
    }

    useSessionStore.setState({
      status: 'ready',
      session: {
        authenticated: true,
        user: {
          id: 'usr_admin',
          username: 'admin',
          display_name: '超级管理员',
          email: 'admin@studio.corp',
          status: 'active',
          auth_provider: 'local',
          role_codes: ['super_admin'],
          group_ids: [],
          created_at: '2026-11-28T00:00:00Z',
        },
        permissions: ['menu:admin:console'],
        data_scope: 5,
        is_super_admin: true,
        csrf_token: 'csrf_admin',
        workspaces: [],
        registration_enabled: true,
        allowed_email_domains: [],
      },
      error: undefined,
    })

    render(
      <StudioTheme>
        <MemoryRouter initialEntries={['/admin/system/config']}>
          <Routes>
            <Route path="/admin" element={<AdminShell />}>
              <Route path="system/config" element={<StatefulAdminView />} />
            </Route>
          </Routes>
        </MemoryRouter>
      </StudioTheme>,
    )

    const input = screen.getByLabelText('后台草稿') as HTMLInputElement
    fireEvent.change(input, { target: { value: '保持配置草稿' } })

    fireEvent.click(screen.getByTestId('admin-sidebar-collapse-btn'))
    expect(screen.getByTestId('admin-sidebar-expand-btn')).toBeTruthy()
    expect(screen.queryByTestId('admin-tree-toggle-all')).toBeNull()
    expect((screen.getByLabelText('后台草稿') as HTMLInputElement).value).toBe('保持配置草稿')

    fireEvent.click(screen.getByTestId('admin-sidebar-expand-btn'))
    expect(screen.getByTestId('admin-tree-toggle-all')).toBeTruthy()
    expect((screen.getByLabelText('后台草稿') as HTMLInputElement).value).toBe('保持配置草稿')
  })
})
