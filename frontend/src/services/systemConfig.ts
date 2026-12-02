import { request } from '../api'

export interface SystemConfigField {
  key: string
  group: 'service' | 'authentication' | 'storage' | 'tracing' | 'security' | string
  secret: boolean
  read_only: boolean
  value: string
  configured: boolean
  source: 'environment' | 'file' | string
  pending: boolean
}

export interface SystemConfigReport {
  build_revision?: string
  version: string
  fields: SystemConfigField[]
  restart_required: boolean
}

export function getSystemConfig(): Promise<SystemConfigReport> {
  return request<SystemConfigReport>('/admin/system/config')
}

export function saveSystemConfig(
  version: string,
  changes: Record<string, string | null>,
): Promise<SystemConfigReport> {
  return request<SystemConfigReport>('/admin/system/config', {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ version, changes }),
  })
}
