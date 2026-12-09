import { Alert, Checkbox, Table } from 'antd'
import { useCallback, useMemo, useState } from 'react'
import { ConfirmDialog } from '../design-system/components/ConfirmDialog'
import { StudioButton } from '../design-system/components/StudioButton'
import { StudioCard } from '../design-system/components/StudioCard'
import { StudioDialog } from '../design-system/components/StudioDialog'
import { StudioError } from '../design-system/components/StudioError'
import { StudioField } from '../design-system/components/StudioField'
import { StudioInput } from '../design-system/components/StudioInput'
import { StudioSelect } from '../design-system/components/StudioSelect'
import { StudioSkeleton } from '../design-system/components/StudioSkeleton'
import { StudioTag } from '../design-system/components/StudioTag'
import { useLoad } from '../hooks/useLoad'
import { useI18n } from '../i18n'
import {
  createDepartment,
  deleteDepartment,
  listDepartments,
  listGroups,
  listIamUsers,
  listRoles,
  updateDepartment,
  updateIamUser,
  type Department,
  type UserStatus,
  type UserSummary,
} from '../services/iam'

interface DeptModalState {
  mode: 'create' | 'edit'
  dept?: Department
}

export function DepartmentsPage() {
  const { t } = useI18n()
  const [search, setSearch] = useState('')
  const [statusFilter, setStatusFilter] = useState<'all' | UserStatus>('all')

  const loadAll = useCallback(async () => {
    const [departments, usersResp, roles, groups] = await Promise.all([
      listDepartments(true),
      listIamUsers({}),
      listRoles(),
      listGroups(false),
    ])
    return { departments, users: usersResp.items, roles, groups }
  }, [])

  const { data, error, loading, reload } = useLoad(loadAll)

  // Department modal state
  const [deptModal, setDeptModal] = useState<DeptModalState | null>(null)
  const [deptName, setDeptName] = useState('')
  const [deptParentId, setDeptParentId] = useState('')
  const [deptSort, setDeptSort] = useState('10')
  const [deptStatus, setDeptStatus] = useState<'active' | 'disabled'>('active')
  const [deptBusy, setDeptBusy] = useState(false)
  const [deptError, setDeptError] = useState<unknown>(undefined)

  // Delete department confirm
  const [deleteTarget, setDeleteTarget] = useState<Department | null>(null)
  const [deleteBusy, setDeleteBusy] = useState(false)
  const [deleteError, setDeleteError] = useState<unknown>(undefined)

  // User assignment modal
  const [editingUser, setEditingUser] = useState<UserSummary | null>(null)
  const [assignDeptId, setAssignDeptId] = useState('')
  const [assignRoleIds, setAssignRoleIds] = useState<string[]>([])
  const [assignGroupIds, setAssignGroupIds] = useState<string[]>([])
  const [assignStatus, setAssignStatus] = useState<UserStatus>('active')
  const [assignBusy, setAssignBusy] = useState(false)
  const [assignError, setAssignError] = useState<unknown>(undefined)

  const departments = useMemo(() => data?.departments ?? [], [data?.departments])
  const users = useMemo(() => data?.users ?? [], [data?.users])
  const roles = useMemo(() => data?.roles ?? [], [data?.roles])
  const groups = useMemo(() => data?.groups ?? [], [data?.groups])

  const filteredUsers = useMemo(() => {
    const q = search.trim().toLowerCase()
    return users.filter((u) => {
      if (statusFilter !== 'all' && u.status !== statusFilter) return false
      if (!q) return true
      return (
        u.display_name.toLowerCase().includes(q) ||
        u.email.toLowerCase().includes(q) ||
        (u.employee_no ?? '').toLowerCase().includes(q)
      )
    })
  }, [search, statusFilter, users])

  const pendingCount = useMemo(
    () => users.filter((u) => u.status === 'pending_assignment').length,
    [users],
  )

  function openCreateDept() {
    setDeptModal({ mode: 'create' })
    setDeptName('')
    setDeptParentId('dept_root')
    setDeptSort('10')
    setDeptStatus('active')
    setDeptError(undefined)
  }

  function openEditDept(dept: Department) {
    setDeptModal({ mode: 'edit', dept })
    setDeptName(dept.name)
    setDeptParentId(dept.parent_id ?? '')
    setDeptSort(String(dept.sort_order))
    setDeptStatus(dept.status)
    setDeptError(undefined)
  }

  async function saveDepartment() {
    if (!deptModal) return
    setDeptBusy(true)
    setDeptError(undefined)
    try {
      const sortNum = Number.parseInt(deptSort, 10)
      if (deptModal.mode === 'create') {
        await createDepartment({
          name: deptName.trim(),
          parent_id: deptParentId || null,
          sort_order: Number.isNaN(sortNum) ? 10 : sortNum,
        })
      } else if (deptModal.dept) {
        await updateDepartment(deptModal.dept.id, {
          name: deptName.trim(),
          parent_id: deptParentId || null,
          sort_order: Number.isNaN(sortNum) ? deptModal.dept.sort_order : sortNum,
          status: deptStatus,
        })
      }
      setDeptModal(null)
      reload()
    } catch (reason) {
      setDeptError(reason)
    } finally {
      setDeptBusy(false)
    }
  }

  async function confirmDeleteDept() {
    if (!deleteTarget) return
    setDeleteBusy(true)
    setDeleteError(undefined)
    try {
      await deleteDepartment(deleteTarget.id)
      setDeleteTarget(null)
      reload()
    } catch (reason) {
      setDeleteError(reason)
    } finally {
      setDeleteBusy(false)
    }
  }

  function openAssignUser(user: UserSummary) {
    setEditingUser(user)
    setAssignDeptId(user.primary_dept_id ?? '')
    const matchedRoles = roles
      .filter((r) => user.role_codes.includes(r.code))
      .map((r) => r.id)
    setAssignRoleIds(matchedRoles)
    setAssignGroupIds(user.group_ids)
    setAssignStatus(user.status === 'pending_assignment' ? 'active' : user.status)
    setAssignError(undefined)
  }

  async function saveUserAssignment() {
    if (!editingUser) return
    setAssignBusy(true)
    setAssignError(undefined)
    try {
      await updateIamUser(editingUser.id, {
        primary_dept_id: assignDeptId || null,
        role_ids: assignRoleIds,
        group_ids: assignGroupIds,
        status: assignStatus,
      })
      setEditingUser(null)
      reload()
    } catch (reason) {
      setAssignError(reason)
    } finally {
      setAssignBusy(false)
    }
  }

  const deptParentOptions = departments
    .filter((d) => d.id !== deptModal?.dept?.id && d.id !== 'dept_pending')
    .map((d) => ({ value: d.id, label: d.name }))

  const assignableDeptOptions = departments
    .filter((d) => d.status === 'active')
    .map((d) => ({ value: d.id, label: d.name }))

  const userStatusLabel = (status: UserStatus) => {
    switch (status) {
      case 'pending_assignment':
        return t('待分配部门')
      case 'active':
        return t('已启用')
      case 'disabled':
        return t('已禁用')
      case 'locked':
        return t('已锁定')
    }
  }

  return (
    <div className="studio-admin-grid" style={{ maxWidth: 1360, margin: '0 auto' }}>
      <header className="studio-page-header">
        <div>
          <h1>{t('部门与成员管理')}</h1>
          <p>{t('管理企业多级组织架构、成员部门归属与权限角色分配。')}</p>
        </div>
        <div className="studio-header-actions">
          <StudioButton onClick={reload}>{t('刷新')}</StudioButton>
          <StudioButton variant="primary" onClick={openCreateDept}>
            {t('新建部门')}
          </StudioButton>
        </div>
      </header>

      <Alert
        type="info"
        showIcon
        title={t('员工仅通过注册页自主注册，后台不提供批量导入或代建账号')}
      />

      {error !== undefined && <StudioError error={error} />}
      {loading && !data && <StudioSkeleton shape="card" rows={5} />}

      {data && (
        <>
          <section className="studio-stat-strip" aria-label={t('组织与成员概览')}>
            <div className="studio-stat-cell">
              <span className="studio-stat-label">{t('组织部门数量')}</span>
              <strong className="studio-stat-value studio-tabular">{departments.length}</strong>
            </div>
            <div className="studio-stat-cell">
              <span className="studio-stat-label">{t('正常成员')}</span>
              <strong className="studio-stat-value studio-tabular">
                {users.filter((u) => u.status === 'active').length}
              </strong>
            </div>
            <div className="studio-stat-cell">
              <span className="studio-stat-label">{t('待分配成员')}</span>
              <strong className="studio-stat-value studio-tabular">{pendingCount}</strong>
            </div>
            <div className="studio-stat-cell">
              <span className="studio-stat-label">{t('角色与项目组')}</span>
              <strong className="studio-stat-value studio-tabular">
                {roles.length} / {groups.length}
              </strong>
            </div>
          </section>

          <StudioCard title={t('部门与成员管理')} eyebrow={`${departments.length}`}>
            <Table<Department>
              rowKey="id"
              size="small"
              pagination={false}
              scroll={{ x: 760 }}
              dataSource={departments}
              columns={[
                {
                  title: t('部门名称'),
                  dataIndex: 'name',
                  width: 180,
                  render: (name: string, record) => {
                    const depth = Math.max(
                      0,
                      record.ancestors_path.split('/').filter(Boolean).length - 1,
                    )
                    return (
                      <span style={{ paddingLeft: depth * 20, fontWeight: depth === 0 ? 600 : 400 }}>
                        {name}
                      </span>
                    )
                  },
                },
                {
                  title: t('路径'),
                  dataIndex: 'ancestors_path',
                  render: (val: string) => <code className="studio-tabular">{val}</code>,
                },
                {
                  title: t('成员数'),
                  dataIndex: 'member_count',
                  render: (val?: number) => <span className="studio-tabular">{val ?? 0}</span>,
                },
                {
                  title: t('状态'),
                  dataIndex: 'status',
                  render: (status: 'active' | 'disabled') => (
                    <StudioTag tone={status === 'active' ? 'success' : 'warning'}>
                      {status === 'active' ? t('已启用') : t('已禁用')}
                    </StudioTag>
                  ),
                },
                {
                  title: t('操作'),
                  key: 'actions',
                  render: (_, record) => (
                    <div style={{ display: 'flex', gap: 8 }}>
                      <StudioButton size="small" onClick={() => openEditDept(record)}>
                        {t('编辑部门')}
                      </StudioButton>
                      {record.id !== 'dept_root' && record.id !== 'dept_pending' && (
                        <StudioButton
                          size="small"
                          variant="danger"
                          onClick={() => {
                            setDeleteError(undefined)
                            setDeleteTarget(record)
                          }}
                        >
                          {t('删除部门')}
                        </StudioButton>
                      )}
                    </div>
                  ),
                },
              ]}
            />
          </StudioCard>

          <StudioCard
            title={t('待归属自主注册员工')}
            eyebrow={`${pendingCount}`}
            extra={
              <div className="studio-header-actions">
                <div style={{ width: 220 }}>
                  <StudioInput
                    value={search}
                    onChange={setSearch}
                    placeholder={t('搜索')}
                    aria-label={t('搜索')}
                  />
                </div>
                <div style={{ width: 160 }}>
                  <StudioSelect
                    aria-label={t('状态')}
                    value={statusFilter}
                    onChange={(v) => setStatusFilter(v as 'all' | UserStatus)}
                    options={[
                      { value: 'all', label: t('全部范围') },
                      { value: 'pending_assignment', label: t('待分配部门') },
                      { value: 'active', label: t('已启用') },
                      { value: 'disabled', label: t('已禁用') },
                      { value: 'locked', label: t('已锁定') },
                    ]}
                  />
                </div>
              </div>
            }
          >
            <Table<UserSummary>
              rowKey="id"
              size="small"
              scroll={{ x: 840 }}
              dataSource={filteredUsers}
              columns={[
                { title: t('姓名 / 昵称'), dataIndex: 'display_name' },
                { title: t('企业邮箱'), dataIndex: 'email' },
                {
                  title: t('所属部门'),
                  dataIndex: 'primary_dept_name',
                  render: (val?: string | null) => val || t('待分配部门'),
                },
                {
                  title: t('角色'),
                  dataIndex: 'role_codes',
                  render: (codes: string[]) => (
                    <div style={{ display: 'flex', gap: 4, flexWrap: 'wrap' }}>
                      {codes.map((c) => (
                        <StudioTag key={c}>{c}</StudioTag>
                      ))}
                    </div>
                  ),
                },
                {
                  title: t('状态'),
                  dataIndex: 'status',
                  render: (status: UserStatus) => (
                    <StudioTag
                      tone={
                        status === 'active'
                          ? 'success'
                          : status === 'pending_assignment'
                            ? 'warning'
                            : 'error'
                      }
                    >
                      {userStatusLabel(status)}
                    </StudioTag>
                  ),
                },
                {
                  title: t('操作'),
                  key: 'actions',
                  render: (_, user) => (
                    <StudioButton size="small" onClick={() => openAssignUser(user)}>
                      {t('分配部门与角色')}
                    </StudioButton>
                  ),
                },
              ]}
            />
          </StudioCard>
        </>
      )}

      {deptModal && (
        <StudioDialog
          title={deptModal.mode === 'create' ? t('新建部门') : t('编辑部门')}
          onClose={() => !deptBusy && setDeptModal(null)}
          busy={deptBusy}
        >
          <div className="studio-dialog-body studio-form-stack">
            <StudioField label={t('部门名称')} required>
              {(props) => <StudioInput {...props} value={deptName} onChange={setDeptName} />}
            </StudioField>
            {deptModal.dept?.id !== 'dept_root' && (
              <StudioField label={t('上级部门')}>
                {(props) => (
                  <StudioSelect
                    {...props}
                    value={deptParentId}
                    onChange={setDeptParentId}
                    options={deptParentOptions}
                  />
                )}
              </StudioField>
            )}
            <StudioField label={t('排序权重')}>
              {(props) => (
                <StudioInput {...props} type="number" value={deptSort} onChange={setDeptSort} />
              )}
            </StudioField>
            {deptModal.mode === 'edit' && (
              <StudioField label={t('状态')}>
                {(props) => (
                  <StudioSelect
                    {...props}
                    value={deptStatus}
                    onChange={(v) => setDeptStatus(v as 'active' | 'disabled')}
                    options={[
                      { value: 'active', label: t('已启用') },
                      { value: 'disabled', label: t('已禁用') },
                    ]}
                  />
                )}
              </StudioField>
            )}
            {deptError !== undefined && <StudioError error={deptError} />}
          </div>
          <div className="studio-dialog-actions">
            <StudioButton onClick={() => setDeptModal(null)} disabled={deptBusy}>
              {t('取消')}
            </StudioButton>
            <StudioButton variant="primary" loading={deptBusy} onClick={() => void saveDepartment()}>
              {t('保存')}
            </StudioButton>
          </div>
        </StudioDialog>
      )}

      {deleteTarget && (
        <ConfirmDialog
          title={t('删除部门')}
          message={`${t('确认删除空叶子部门')}：${deleteTarget.name}`}
          confirmLabel={t('删除')}
          busy={deleteBusy}
          error={deleteError ? String((deleteError as Error).message ?? '') : undefined}
          onCancel={() => setDeleteTarget(null)}
          onConfirm={() => void confirmDeleteDept()}
        />
      )}

      {editingUser && (
        <StudioDialog
          title={`${t('分配部门与角色')} · ${editingUser.display_name}`}
          onClose={() => !assignBusy && setEditingUser(null)}
          busy={assignBusy}
        >
          <div className="studio-dialog-body studio-form-stack">
            <StudioField label={t('所属部门')}>
              {(props) => (
                <StudioSelect
                  {...props}
                  value={assignDeptId}
                  onChange={setAssignDeptId}
                  options={assignableDeptOptions}
                />
              )}
            </StudioField>

            <StudioField label={t('状态')}>
              {(props) => (
                <StudioSelect
                  {...props}
                  value={assignStatus}
                  onChange={(v) => setAssignStatus(v as UserStatus)}
                  options={[
                    { value: 'active', label: t('已启用') },
                    { value: 'pending_assignment', label: t('待分配部门') },
                    { value: 'disabled', label: t('已禁用') },
                    { value: 'locked', label: t('已锁定') },
                  ]}
                />
              )}
            </StudioField>

            <div>
              <div style={{ marginBottom: 8, fontWeight: 600, fontSize: 13 }}>{t('角色')}</div>
              <Checkbox.Group
                value={assignRoleIds}
                onChange={(vals) => setAssignRoleIds(vals as string[])}
                options={roles.map((r) => ({ label: `${r.name} (${r.code})`, value: r.id }))}
              />
            </div>

            {groups.length > 0 && (
              <div>
                <div style={{ marginBottom: 8, fontWeight: 600, fontSize: 13 }}>
                  {t('跨部门项目组')}
                </div>
                <Checkbox.Group
                  value={assignGroupIds}
                  onChange={(vals) => setAssignGroupIds(vals as string[])}
                  options={groups.map((g) => ({ label: g.name, value: g.id }))}
                />
              </div>
            )}

            {assignError !== undefined && <StudioError error={assignError} />}
          </div>
          <div className="studio-dialog-actions">
            <StudioButton onClick={() => setEditingUser(null)} disabled={assignBusy}>
              {t('取消')}
            </StudioButton>
            <StudioButton
              variant="primary"
              loading={assignBusy}
              onClick={() => void saveUserAssignment()}
            >
              {t('保存')}
            </StudioButton>
          </div>
        </StudioDialog>
      )}
    </div>
  )
}
