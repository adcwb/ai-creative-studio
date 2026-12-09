import { Alert, Checkbox, Table } from 'antd'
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
  createRole,
  listPermissionCatalog,
  listRoles,
  updateRole,
  type DataScope,
  type PermissionCatalogItem,
  type Role,
  type RoleResourceGrant,
} from '../services/iam'

const DATA_SCOPE_LABEL_KEYS: Record<DataScope, string> = {
  1: '1 · 仅本人',
  2: '2 · 所在项目组',
  3: '3 · 本部门',
  4: '4 · 本部门及子部门',
  5: '5 · 全公司公开资产',
}

export function RolesPage() {
  const { t } = useI18n()

  const loadAll = useCallback(async () => {
    const [roles, catalog] = await Promise.all([listRoles(), listPermissionCatalog()])
    return { roles, catalog }
  }, [])

  const { data, error, loading, reload } = useLoad(loadAll)

  const [roleModal, setRoleModal] = useState<{ mode: 'create' | 'edit'; role?: Role } | null>(null)
  const [code, setCode] = useState('')
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')
  const [dataScope, setDataScope] = useState<DataScope>(2)
  const [permissions, setPermissions] = useState<string[]>([])
  const [resourceGrants, setResourceGrants] = useState<RoleResourceGrant[]>([])
  const [newGrantType, setNewGrantType] = useState<RoleResourceGrant['resource_type']>('model_slot')
  const [newGrantKey, setNewGrantKey] = useState('')
  const [newGrantEffect, setNewGrantEffect] = useState<RoleResourceGrant['effect']>('allow')
  const [busy, setBusy] = useState(false)
  const [modalError, setModalError] = useState<unknown>(undefined)

  const roles = useMemo(() => data?.roles ?? [], [data?.roles])
  const catalogItems = useMemo(() => data?.catalog.permissions ?? [], [data?.catalog.permissions])

  const groupedCatalog = useMemo(() => {
    const groups = new Map<string, PermissionCatalogItem[]>()
    for (const item of catalogItems) {
      const list = groups.get(item.domain) ?? []
      list.push(item)
      groups.set(item.domain, list)
    }
    return Array.from(groups.entries())
  }, [catalogItems])

  function openCreate() {
    setRoleModal({ mode: 'create' })
    setCode('')
    setName('')
    setDescription('')
    setDataScope(2)
    setPermissions([
      'menu:studio:home',
      'menu:studio:image',
      'menu:studio:canvas',
      'project:workspace:read',
    ])
    setResourceGrants([])
    setNewGrantKey('')
    setModalError(undefined)
  }

  function openEdit(role: Role) {
    setRoleModal({ mode: 'edit', role })
    setCode(role.code)
    setName(role.name)
    setDescription(role.description)
    setDataScope(role.data_scope)
    setPermissions(role.permissions)
    setResourceGrants(role.resource_grants ?? [])
    setNewGrantKey('')
    setModalError(undefined)
  }

  function addResourceGrant() {
    const key = newGrantKey.trim()
    if (!key) return
    setResourceGrants((prev) => {
      const next = prev.filter(
        (g) => !(g.resource_type === newGrantType && g.resource_key === key),
      )
      return [...next, { resource_type: newGrantType, resource_key: key, effect: newGrantEffect }]
    })
    setNewGrantKey('')
  }

  async function saveRole() {
    if (!roleModal) return
    setBusy(true)
    setModalError(undefined)
    try {
      if (roleModal.mode === 'create') {
        await createRole({
          code: code.trim(),
          name: name.trim(),
          description: description.trim(),
          data_scope: dataScope,
          permissions,
          resource_grants: resourceGrants,
        })
      } else if (roleModal.role) {
        await updateRole(roleModal.role.id, {
          name: name.trim(),
          description: description.trim(),
          data_scope: dataScope,
          permissions,
          resource_grants: resourceGrants,
        })
      }
      setRoleModal(null)
      reload()
    } catch (reason) {
      setModalError(reason)
    } finally {
      setBusy(false)
    }
  }

  const isSuperAdminTarget = roleModal?.mode === 'edit' && roleModal.role?.code === 'super_admin'

  return (
    <div className="studio-admin-grid" style={{ maxWidth: 1360, margin: '0 auto' }}>
      <header className="studio-page-header">
        <div>
          <h1>{t('角色权限与数据范围')}</h1>
          <p>{t('配置菜单权限、操作权限、模型/Skill 资源白名单与五级资产数据范围。')}</p>
        </div>
        <div className="studio-header-actions">
          <StudioButton onClick={reload}>{t('刷新')}</StudioButton>
          <StudioButton variant="primary" onClick={openCreate}>
            {t('新建角色')}
          </StudioButton>
        </div>
      </header>

      <Alert
        type="warning"
        showIcon
        title={t('数字人相关权限（avatar:* / menu:studio:avatar）现阶段仅允许绑定至 super_admin 角色。')}
      />

      {error !== undefined && <StudioError error={error} />}
      {loading && !data && <StudioSkeleton shape="card" rows={5} />}

      {data && (
        <StudioCard title={t('角色权限与数据范围')} eyebrow={`${roles.length}`}>
          <Table<Role>
            rowKey="id"
            size="small"
            pagination={false}
            scroll={{ x: 760 }}
            dataSource={roles}
            columns={[
              {
                title: t('角色名称'),
                dataIndex: 'name',
                width: 170,
                render: (val: string, r) => (
                  <div style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
                    <strong>{val}</strong>
                    {r.is_builtin && <StudioTag>{t('内置')}</StudioTag>}
                  </div>
                ),
              },
              {
                title: t('编码'),
                dataIndex: 'code',
                width: 160,
                render: (val: string) => <code className="studio-tabular studio-slot-code">{val}</code>,
              },
              {
                title: t('数据范围'),
                dataIndex: 'data_scope',
                render: (scope: DataScope) => (
                  <StudioTag tone={scope === 5 ? 'success' : 'default'}>
                    {t(DATA_SCOPE_LABEL_KEYS[scope] ?? '1 · 仅本人')}
                  </StudioTag>
                ),
              },
              {
                title: t('权限数'),
                dataIndex: 'permissions',
                render: (perms: string[]) => (
                  <span className="studio-tabular">{perms.length}</span>
                ),
              },
              {
                title: t('操作'),
                key: 'actions',
                render: (_, r) => (
                  <StudioButton size="small" onClick={() => openEdit(r)}>
                    {t('编辑角色')}
                  </StudioButton>
                ),
              },
            ]}
          />
        </StudioCard>
      )}

      {roleModal && (
        <StudioDialog
          title={roleModal.mode === 'create' ? t('新建角色') : `${t('编辑角色')} · ${roleModal.role?.name}`}
          onClose={() => !busy && setRoleModal(null)}
          busy={busy}
          width={800}
        >
          <div className="studio-dialog-body studio-form-stack">
            {roleModal.mode === 'create' && (
              <StudioField label={t('编码')} required>
                {(props) => (
                  <StudioInput {...props} value={code} onChange={setCode} placeholder="brand_lead" />
                )}
              </StudioField>
            )}
            <StudioField label={t('角色名称')} required>
              {(props) => <StudioInput {...props} value={name} onChange={setName} />}
            </StudioField>
            <StudioField label={t('描述')}>
              {(props) => (
                <StudioTextArea {...props} rows={2} value={description} onChange={setDescription} />
              )}
            </StudioField>
            <StudioField label={t('数据范围')} required>
              {(props) => (
                <StudioSelect
                  {...props}
                  value={String(dataScope)}
                  disabled={isSuperAdminTarget}
                  onChange={(val) => setDataScope(Number(val) as DataScope)}
                  options={([1, 2, 3, 4, 5] as DataScope[]).map((level) => ({
                    value: String(level),
                    label: t(DATA_SCOPE_LABEL_KEYS[level]),
                  }))}
                />
              )}
            </StudioField>

            <div className="studio-form-stack">
              <div style={{ fontWeight: 600, fontSize: 13 }}>
                {t('菜单权限')} / {t('操作权限')}
              </div>
              {groupedCatalog.map(([domain, items]) => (
                <div
                  key={domain}
                  style={{
                    padding: 12,
                    borderRadius: 8,
                    border: '1px solid var(--studio-hairline)',
                    background: 'var(--studio-surface-1)',
                  }}
                >
                  <div style={{ marginBottom: 8, fontWeight: 600, fontSize: 12 }}>
                    <code>{domain}</code>
                  </div>
                  <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 8 }}>
                    {items.map((item) => {
                      const isAvatarPerm =
                        item.code === 'menu:studio:avatar' || item.code.startsWith('avatar:')
                      const disabled = isAvatarPerm && !isSuperAdminTarget
                      const checked = permissions.includes(item.code)
                      return (
                        <Checkbox
                          key={item.code}
                          checked={checked}
                          disabled={disabled}
                          onChange={(e) => {
                            setPermissions((prev) =>
                              e.target.checked
                                ? [...prev, item.code]
                                : prev.filter((p) => p !== item.code),
                            )
                          }}
                        >
                          <span>{item.description}</span>{' '}
                          <code style={{ fontSize: 11, color: 'var(--studio-muted)' }}>
                            {item.code}
                          </code>
                        </Checkbox>
                      )
                    })}
                  </div>
                </div>
              ))}
            </div>

            <div className="studio-form-stack">
              <div style={{ fontWeight: 600, fontSize: 13 }}>{t('资源白名单')}</div>
              <div style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
                <div style={{ width: 140 }}>
                  <StudioSelect
                    aria-label={t('资源类型')}
                    value={newGrantType}
                    onChange={(v) => setNewGrantType(v as RoleResourceGrant['resource_type'])}
                    options={[
                      { value: 'model_slot', label: t('模型槽位') },
                      { value: 'model', label: t('模型') },
                      { value: 'skill', label: 'Skill' },
                      { value: 'mcp_server', label: 'MCP' },
                    ]}
                  />
                </div>
                <div style={{ flex: 1 }}>
                  <StudioInput
                    aria-label={t('资源键')}
                    value={newGrantKey}
                    onChange={setNewGrantKey}
                    placeholder="canvas.image_hq"
                  />
                </div>
                <div style={{ width: 110 }}>
                  <StudioSelect
                    aria-label={t('授权效果')}
                    value={newGrantEffect}
                    onChange={(v) => setNewGrantEffect(v as RoleResourceGrant['effect'])}
                    options={[
                      { value: 'allow', label: t('允许') },
                      { value: 'deny', label: t('拒绝') },
                    ]}
                  />
                </div>
                <StudioButton onClick={addResourceGrant}>{t('添加规则')}</StudioButton>
              </div>
              {resourceGrants.length > 0 && (
                <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
                  {resourceGrants.map((g) => (
                    <div
                      key={`${g.resource_type}:${g.resource_key}`}
                      style={{
                        display: 'inline-flex',
                        alignItems: 'center',
                        gap: 6,
                        padding: '4px 8px',
                        borderRadius: 6,
                        border: '1px solid var(--studio-hairline)',
                        background: 'var(--studio-surface-1)',
                      }}
                    >
                      <StudioTag tone={g.effect === 'allow' ? 'success' : 'error'}>
                        {g.effect === 'allow' ? t('允许') : t('拒绝')}
                      </StudioTag>
                      <code style={{ fontSize: 12 }}>
                        {g.resource_type}:{g.resource_key}
                      </code>
                      <StudioButton
                        size="small"
                        variant="text"
                        ariaLabel={`${t('移除规则')} ${g.resource_key}`}
                        onClick={() =>
                          setResourceGrants((prev) =>
                            prev.filter(
                              (item) =>
                                !(
                                  item.resource_type === g.resource_type &&
                                  item.resource_key === g.resource_key
                                ),
                            ),
                          )
                        }
                      >
                        ×
                      </StudioButton>
                    </div>
                  ))}
                </div>
              )}
            </div>

            {modalError !== undefined && <StudioError error={modalError} />}
          </div>
          <div className="studio-dialog-actions">
            <StudioButton onClick={() => setRoleModal(null)} disabled={busy}>
              {t('取消')}
            </StudioButton>
            <StudioButton variant="primary" loading={busy} onClick={() => void saveRole()}>
              {t('保存')}
            </StudioButton>
          </div>
        </StudioDialog>
      )}
    </div>
  )
}
