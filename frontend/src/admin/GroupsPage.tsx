import { Checkbox, Table } from 'antd'
import { useCallback, useMemo, useState } from 'react'
import { StudioButton } from '../design-system/components/StudioButton'
import { StudioCard } from '../design-system/components/StudioCard'
import { StudioDialog } from '../design-system/components/StudioDialog'
import { StudioError } from '../design-system/components/StudioError'
import { StudioField } from '../design-system/components/StudioField'
import { StudioInput, StudioTextArea } from '../design-system/components/StudioInput'
import { StudioSelect } from '../design-system/components/StudioSelect'
import { StudioSkeleton } from '../design-system/components/StudioSkeleton'
import { StudioTag } from '../design-system/components/StudioTag'
import { useLoad } from '../hooks/useLoad'
import { useI18n } from '../i18n'
import {
  createGroup,
  listGroupMembers,
  listGroups,
  listIamUsers,
  listRoles,
  replaceGroupMembers,
  updateGroup,
  type Group,
  type GroupMemberRole,
} from '../services/iam'

export function GroupsPage() {
  const { t } = useI18n()

  const loadAll = useCallback(async () => {
    const [groups, usersResp, roles] = await Promise.all([
      listGroups(true),
      listIamUsers({}),
      listRoles(),
    ])
    return { groups, users: usersResp.items, roles }
  }, [])

  const { data, error, loading, reload } = useLoad(loadAll)

  // Group create/edit modal
  const [groupModal, setGroupModal] = useState<{ mode: 'create' | 'edit'; group?: Group } | null>(
    null,
  )
  const [name, setName] = useState('')
  const [code, setCode] = useState('')
  const [description, setDescription] = useState('')
  const [roleIds, setRoleIds] = useState<string[]>([])
  const [busy, setBusy] = useState(false)
  const [modalError, setModalError] = useState<unknown>(undefined)

  // Group members modal
  const [memberGroup, setMemberGroup] = useState<Group | null>(null)
  const [memberRoleMap, setMemberRoleMap] = useState<Record<string, GroupMemberRole>>({})
  const [memberLoading, setMemberLoading] = useState(false)
  const [memberBusy, setMemberBusy] = useState(false)
  const [memberError, setMemberError] = useState<unknown>(undefined)

  const groups = useMemo(() => data?.groups ?? [], [data?.groups])
  const users = useMemo(() => data?.users ?? [], [data?.users])
  const roles = useMemo(
    () => (data?.roles ?? []).filter((r) => r.code !== 'super_admin'),
    [data?.roles],
  )

  function openCreate() {
    setGroupModal({ mode: 'create' })
    setName('')
    setCode('')
    setDescription('')
    setRoleIds([])
    setModalError(undefined)
  }

  function openEdit(group: Group) {
    setGroupModal({ mode: 'edit', group })
    setName(group.name)
    setCode(group.code)
    setDescription(group.description)
    setRoleIds(group.role_ids ?? [])
    setModalError(undefined)
  }

  async function saveGroup() {
    if (!groupModal) return
    setBusy(true)
    setModalError(undefined)
    try {
      if (groupModal.mode === 'create') {
        await createGroup({
          name: name.trim(),
          code: code.trim(),
          description: description.trim(),
          role_ids: roleIds,
        })
      } else if (groupModal.group) {
        await updateGroup(groupModal.group.id, {
          name: name.trim(),
          description: description.trim(),
          role_ids: roleIds,
        })
      }
      setGroupModal(null)
      reload()
    } catch (reason) {
      setModalError(reason)
    } finally {
      setBusy(false)
    }
  }

  async function toggleArchive(group: Group) {
    await updateGroup(group.id, { archived: !group.archived_at })
    reload()
  }

  async function openMembers(group: Group) {
    setMemberGroup(group)
    setMemberRoleMap({})
    setMemberError(undefined)
    setMemberLoading(true)
    try {
      const members = await listGroupMembers(group.id)
      const initial: Record<string, GroupMemberRole> = {}
      for (const m of members) {
        initial[m.user_id] = m.member_role
      }
      setMemberRoleMap(initial)
    } catch (reason) {
      setMemberError(reason)
    } finally {
      setMemberLoading(false)
    }
  }

  async function saveMembers() {
    if (!memberGroup) return
    setMemberBusy(true)
    setMemberError(undefined)
    try {
      const assignments = Object.entries(memberRoleMap).map(([user_id, member_role]) => ({
        user_id,
        member_role,
      }))
      await replaceGroupMembers(memberGroup.id, assignments)
      setMemberGroup(null)
      reload()
    } catch (reason) {
      setMemberError(reason)
    } finally {
      setMemberBusy(false)
    }
  }

  return (
    <div className="studio-admin-grid" style={{ maxWidth: 1360, margin: '0 auto' }}>
      <header className="studio-page-header">
        <div>
          <h1>{t('跨部门项目组')}</h1>
          <p>{t('管理跨部门专项视觉组及成员组内角色，组空间与部门树独立协作。')}</p>
        </div>
        <div style={{ display: 'flex', gap: 10 }}>
          <StudioButton onClick={reload}>{t('刷新')}</StudioButton>
          <StudioButton variant="primary" onClick={openCreate}>
            {t('新建跨部门项目组')}
          </StudioButton>
        </div>
      </header>

      {error !== undefined && <StudioError error={error} />}
      {loading && !data && <StudioSkeleton shape="card" rows={4} />}

      {data && (
        <StudioCard title={t('跨部门项目组')} eyebrow={`${groups.length}`}>
          <Table<Group>
            rowKey="id"
            size="small"
            dataSource={groups}
            columns={[
              { title: t('项目组名称'), dataIndex: 'name' },
              {
                title: t('编码'),
                dataIndex: 'code',
                render: (val: string) => <code className="studio-tabular">{val}</code>,
              },
              { title: t('描述'), dataIndex: 'description' },
              {
                title: t('成员数'),
                dataIndex: 'member_count',
                render: (val?: number) => <span className="studio-tabular">{val ?? 0}</span>,
              },
              {
                title: t('状态'),
                key: 'status',
                render: (_, record) => (
                  <StudioTag tone={record.archived_at ? 'warning' : 'success'}>
                    {record.archived_at ? t('已归档') : t('已启用')}
                  </StudioTag>
                ),
              },
              {
                title: t('操作'),
                key: 'actions',
                render: (_, record) => (
                  <div style={{ display: 'flex', gap: 8 }}>
                    <StudioButton size="small" onClick={() => openEdit(record)}>
                      {t('编辑')}
                    </StudioButton>
                    <StudioButton size="small" onClick={() => void openMembers(record)}>
                      {t('管理成员')}
                    </StudioButton>
                    <StudioButton size="small" onClick={() => void toggleArchive(record)}>
                      {record.archived_at ? t('恢复启用') : t('归档')}
                    </StudioButton>
                  </div>
                ),
              },
            ]}
          />
        </StudioCard>
      )}

      {groupModal && (
        <StudioDialog
          title={groupModal.mode === 'create' ? t('新建跨部门项目组') : t('编辑项目组')}
          onClose={() => !busy && setGroupModal(null)}
          busy={busy}
        >
          <div className="studio-dialog-body studio-form-stack">
            <StudioField label={t('项目组名称')} required>
              {(props) => <StudioInput {...props} value={name} onChange={setName} />}
            </StudioField>
            {groupModal.mode === 'create' && (
              <StudioField label={t('编码')} required>
                {(props) => (
                  <StudioInput {...props} value={code} onChange={setCode} placeholder="autumn_2026" />
                )}
              </StudioField>
            )}
            <StudioField label={t('描述')}>
              {(props) => (
                <StudioTextArea {...props} rows={3} value={description} onChange={setDescription} />
              )}
            </StudioField>
            <div>
              <div style={{ marginBottom: 8, fontWeight: 600, fontSize: 13 }}>{t('继承角色')}</div>
              <Checkbox.Group
                value={roleIds}
                onChange={(vals) => setRoleIds(vals as string[])}
                options={roles.map((r) => ({ label: `${r.name} (${r.code})`, value: r.id }))}
              />
            </div>
            {modalError !== undefined && <StudioError error={modalError} />}
          </div>
          <div className="studio-dialog-actions">
            <StudioButton onClick={() => setGroupModal(null)} disabled={busy}>
              {t('取消')}
            </StudioButton>
            <StudioButton variant="primary" loading={busy} onClick={() => void saveGroup()}>
              {t('保存')}
            </StudioButton>
          </div>
        </StudioDialog>
      )}

      {memberGroup && (
        <StudioDialog
          title={`${t('管理成员')} · ${memberGroup.name}`}
          onClose={() => !memberBusy && setMemberGroup(null)}
          busy={memberBusy}
          width={720}
        >
          <div className="studio-dialog-body studio-form-stack">
            {memberLoading ? (
              <StudioSkeleton shape="card" rows={4} />
            ) : (
              <Table
                rowKey="id"
                size="small"
                pagination={{ pageSize: 8 }}
                dataSource={users}
                columns={[
                  {
                    title: t('选择'),
                    key: 'checked',
                    width: 64,
                    render: (_, u) => (
                      <Checkbox
                        checked={Boolean(memberRoleMap[u.id])}
                        onChange={(e) => {
                          setMemberRoleMap((prev) => {
                            const next = { ...prev }
                            if (e.target.checked) next[u.id] = 'member'
                            else delete next[u.id]
                            return next
                          })
                        }}
                      />
                    ),
                  },
                  { title: t('姓名 / 昵称'), dataIndex: 'display_name' },
                  { title: t('企业邮箱'), dataIndex: 'email' },
                  {
                    title: t('组内角色'),
                    key: 'member_role',
                    width: 150,
                    render: (_, u) =>
                      memberRoleMap[u.id] ? (
                        <StudioSelect
                          aria-label={t('组内角色')}
                          value={memberRoleMap[u.id]}
                          onChange={(val) =>
                            setMemberRoleMap((prev) => ({
                              ...prev,
                              [u.id]: val as GroupMemberRole,
                            }))
                          }
                          options={[
                            { value: 'owner', label: t('组长') },
                            { value: 'lead', label: t('主创') },
                            { value: 'member', label: t('成员') },
                          ]}
                        />
                      ) : (
                        <span style={{ color: 'var(--studio-muted)' }}>—</span>
                      ),
                  },
                ]}
              />
            )}
            {memberError !== undefined && <StudioError error={memberError} />}
          </div>
          <div className="studio-dialog-actions">
            <StudioButton onClick={() => setMemberGroup(null)} disabled={memberBusy}>
              {t('取消')}
            </StudioButton>
            <StudioButton
              variant="primary"
              loading={memberBusy}
              disabled={memberLoading || memberError !== undefined}
              onClick={() => void saveMembers()}
            >
              {t('保存')}
            </StudioButton>
          </div>
        </StudioDialog>
      )}
    </div>
  )
}
