import { apiClient } from '../client'

export interface UpstreamIPReport {
  start: string
  end: string
  ips: { ip: string; requests: number }[]
  providers: {
    provider_id: number
    provider: string
    ips: { ip: string; requests: number }[]
    scanned: number
    missing_ip: number
    incomplete: boolean
    error?: string
  }[]
}

export async function getUpstreamRequestIPs(): Promise<UpstreamIPReport> {
  const { data } = await apiClient.get<UpstreamIPReport>('/admin/upstream-providers/request-ips', { timeout: 540000 })
  return data
}
