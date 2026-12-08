import { Alert, Table } from 'antd'
import { useCallback, useState } from 'react'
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
  createMCPServer,
  deleteMCPServer,
  listAdminMCPServers,
  probeMCPServer,
  updateMCPServer,
  type MCPServerItem,
  type MCPTransport,
} from '../services/agent'

export function McpGatewayPage() {
  const { t } = useI18n()
  const loadMCPs = useCallback(() => listAdminMCPServers(), [])
  const { data, error, loading, reload } = useLoad(loadMCPs)

  const [modal, setModal] = useState<{ mode: 'create' | 'edit'; item?: MCPServerItem } | null>(null)
  const [serverCode, setServerCode] = useState('')
  const [displayName, setDisplayName] = useState('')
  const [transport, setTransport] = useState<MCPTransport>('streamable_http')
  const [endpointURL, setEndpointURL] = useState('')
  const [stdioCmd, setStdioCmd] = useState('studio-mcp-comfy')
  const [authToken, setAuthToken] = useState('')
  const [allowlistText, setAllowlistText] = useState('')
  const [rolesText, setRolesText] = useState('super_admin,senior_designer,designer')
  const [status, setStatus] = useState<'active' | 'disabled'>('active')

  const [busy, setBusy] = useState(false)
  const [notice, setNotice] = useState('')
  const [actionError, setActionError] = useState<unknown>(undefined)

  function openCreate() {
    setServerCode('')
    setDisplayName('')
    setTransport('streamable_http')
    setEndpointURL('')
    setStdioCmd('studio-mcp-comfy')
    setAuthToken('')
    setAllowlistText('')
    setRolesText('super_admin,senior_designer,designer')
    setStatus('active')
    setModal({ mode: 'create' })
  }

  function openEdit(item: MCPServerItem) {
    setServerCode(item.server_code)
    setDisplayName(item.display_name)
    setTransport(item.transport)
    setEndpointURL(item.endpoint_url ?? '')
    setStdioCmd(item.stdio_command ?? 'studio-mcp-comfy')
    setAuthToken('')
    setAllowlistText(item.tool_allowlist.join(', '))
    setRolesText(item.allowed_role_codes.join(', '))
    setStatus(item.status)
    setModal({ mode: 'edit', item })
  }

  async function onSave() {
    if (!modal) return
    setBusy(true)
    setActionError(undefined)
    const allowlist = allowlistText
      .split(',')
      .map((s) => s.trim())
      .filter(Boolean)
    const roles = rolesText
      .split(',')
      .map((s) => s.trim())
      .filter(Boolean)
    try {
      if (modal.mode === 'create') {
        await createMCPServer({
          server_code: serverCode.trim(),
          display_name: displayName.trim(),
          transport,
          endpoint_url: transport === 'stdio' ? undefined : endpointURL.trim(),
          stdio_command: transport === 'stdio' ? stdioCmd : undefined,
          auth_headers: authToken.trim() ? { Authorization: `Bearer ${authToken.trim()}` } : undefined,
          tool_allowlist: allowlist,
          allowed_role_codes: roles,
        })
      } else if (modal.item) {
        await updateMCPServer(modal.item.id, {
          display_name: displayName.trim(),
          endpoint_url: transport === 'stdio' ? undefined : endpointURL.trim(),
          stdio_command: transport === 'stdio' ? stdioCmd : undefined,
          tool_allowlist: allowlist,
          allowed_role_codes: roles,
          status,
        })
      }
      setModal(null)
      await reload()
    } catch (err) {
      setActionError(err)
    } finally {
      setBusy(false)
    }
  }

  async function onProbe(id: string) {
    setBusy(true)
    setNotice('')
    setActionError(undefined)
    try {
      const updated = await probeMCPServer(id)
      setNotice(`${updated.display_name}: ${updated.discovered_tools_json.length} ${t('个工具可用')}`)
      await reload()
    } catch (err) {
      setActionError(err)
    } finally {
      setBusy(false)
    }
  }

  async function onDelete(id: string) {
    setBusy(true)
    setActionError(undefined)
    try {
      await deleteMCPServer(id)
      await reload()
    } catch (err) {
      setActionError(err)
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="studio-admin-grid" style={{ maxWidth: 1360, margin: '0 auto' }}>
      <header className="studio-page-header">
        <div>
          <h1>{t('MCP 服务网关')}</h1>
          <p>{t('配置 StreamableHTTP、SSE 与受控白名单 STDIO MCP 工具网关，并按角色与工具白名单隔离访问权限。')}</p>
        </div>
        <div style={{ display: 'flex', gap: 10 }}>
          <StudioButton onClick={reload}>{t('刷新')}</StudioButton>
          <StudioButton variant="primary" onClick={openCreate}>
            {t('注册 MCP 服务')}
          </StudioButton>
        </div>
      </header>

      <Alert
        type="info"
        showIcon
        title={t('安全硬边界：STDIO 传输模式仅允许选择平台预审容器二进制（禁止注入任意宿主机 Shell 命令）。')}
      />

      {error !== undefined && <StudioError error={error} />}
      {actionError !== undefined && <StudioError error={actionError} />}
      {notice && <Alert type="success" showIcon title={notice} />}
      {loading && !data && <StudioSkeleton shape="card" rows={5} />}

      {data && (
        <StudioCard title={t('已接入 MCP 工具服务')} eyebrow={`${data.length}`}>
          <Table<MCPServerItem>
            rowKey="id"
            size="small"
            pagination={false}
            dataSource={data}
            columns={[
              { title: t('编码'), dataIndex: 'server_code' },
              { title: t('名称'), dataIndex: 'display_name' },
              {
                title: t('传输模式'),
                dataIndex: 'transport',
                render: (val: string) => <StudioTag>{val}</StudioTag>,
              },
              {
                title: t('端点 / 二进制'),
                key: 'target',
                render: (_, r) => r.endpoint_url || r.stdio_command || '—',
              },
              {
                title: t('已发现工具'),
                key: 'tools',
                render: (_, r) => (
                  <div style={{ display: 'flex', gap: 4, flexWrap: 'wrap' }}>
                    {r.discovered_tools_json.length === 0 ? (
                      <StudioTag>{t('未探测')}</StudioTag>
                    ) : (
                      r.discovered_tools_json.map((td) => <StudioTag key={td.name}>{td.name}</StudioTag>)
                    )}
                  </div>
                ),
              },
              {
                title: t('探测状态'),
                dataIndex: 'last_probe_status',
                render: (val: string) => (
                  <StudioTag tone={val === 'healthy' ? 'success' : val === 'unreachable' ? 'error' : 'default'}>
                    {val}
                  </StudioTag>
                ),
              },
              {
                title: t('操作'),
                key: 'actions',
                render: (_, r) => (
                  <div style={{ display: 'flex', gap: 8 }}>
                    <StudioButton size="small" disabled={busy} onClick={() => openEdit(r)}>
                      {t('编辑')}
                    </StudioButton>
                    <StudioButton size="small" disabled={busy} onClick={() => void onProbe(r.id)}>
                      {t('探测工具')}
                    </StudioButton>
                    <StudioButton size="small" disabled={busy} onClick={() => void onDelete(r.id)}>
                      {t('删除')}
                    </StudioButton>
                  </div>
                ),
              },
            ]}
          />
        </StudioCard>
      )}

      {modal && (
        <StudioDialog
          title={modal.mode === 'create' ? t('注册 MCP 服务') : t('编辑 MCP 服务')}
          onClose={() => setModal(null)}
          busy={busy}
          width={540}
        >
          <div className="studio-dialog-body studio-form-stack">
            {modal.mode === 'create' && (
              <>
                <StudioField label={t('编码')}>
                  {(p) => <StudioInput {...p} value={serverCode} onChange={setServerCode} placeholder="brand-mcp" />}
                </StudioField>
                <StudioField label={t('传输模式')}>
                  {(p) => (
                    <StudioSelect
                      {...p}
                      value={transport}
                      onChange={(val) => setTransport(val as MCPTransport)}
                      options={[
                        { value: 'streamable_http', label: 'streamable_http' },
                        { value: 'sse', label: 'sse' },
                        { value: 'stdio', label: t('stdio (受控白名单)') },
                      ]}
                    />
                  )}
                </StudioField>
              </>
            )}
            <StudioField label={t('名称')}>
              {(p) => <StudioInput {...p} value={displayName} onChange={setDisplayName} placeholder="Brand MCP" />}
            </StudioField>
            {transport === 'stdio' ? (
              <StudioField label={t('白名单二进制')}>
                {(p) => (
                  <StudioSelect
                    {...p}
                    value={stdioCmd}
                    onChange={setStdioCmd}
                    options={[
                      { value: 'studio-mcp-comfy', label: 'studio-mcp-comfy' },
                      { value: 'studio-mcp-figma', label: 'studio-mcp-figma' },
                      { value: 'studio-mcp-brand', label: 'studio-mcp-brand' },
                      { value: 'studio-mcp-asset', label: 'studio-mcp-asset' },
                      { value: 'studio-mcp-douyin', label: 'studio-mcp-douyin' },
                      { value: 'studio-mcp-feishu', label: 'studio-mcp-feishu' },
                      { value: 'studio-mcp-xiaohongshu', label: 'studio-mcp-xiaohongshu' },
                    ]}
                  />
                )}
              </StudioField>
            ) : (
              <StudioField label={t('端点地址')}>
                {(p) => <StudioInput {...p} value={endpointURL} onChange={setEndpointURL} placeholder="https://mcp.internal/rpc" />}
              </StudioField>
            )}
            {modal.mode === 'create' && (
              <StudioField label={t('Bearer 认证令牌（可选，KEK 加密）')}>
                {(p) => <StudioInput {...p} type="password" value={authToken} onChange={setAuthToken} />}
              </StudioField>
            )}
            <StudioField label={t('工具白名单（逗号分隔，留空允许全部已发现工具）')}>
              {(p) => <StudioInput {...p} value={allowlistText} onChange={setAllowlistText} placeholder="list_brand_colors,check_logo" />}
            </StudioField>
            <StudioField label={t('授权角色编码（逗号分隔）')}>
              {(p) => <StudioInput {...p} value={rolesText} onChange={setRolesText} />}
            </StudioField>
            {modal.mode === 'edit' && (
              <StudioField label={t('服务状态开关')}>
                {(p) => (
                  <StudioSelect
                    {...p}
                    value={status}
                    onChange={(val) => setStatus(val as 'active' | 'disabled')}
                    options={[
                      { value: 'active', label: t('已启用') },
                      { value: 'disabled', label: t('已禁用') },
                    ]}
                  />
                )}
              </StudioField>
            )}
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 10 }}>
              <StudioButton onClick={() => setModal(null)}>{t('取消')}</StudioButton>
              <StudioButton variant="primary" disabled={busy} onClick={() => void onSave()}>
                {t('保存')}
              </StudioButton>
            </div>
          </div>
        </StudioDialog>
      )}
    </div>
  )
}
