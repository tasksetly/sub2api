import { apiClient } from '../client'

export interface UpstreamReconciliationResult {
  provider_id: number
  provider: string
  start: string
  end: string
  upstream_cost: number
  local_cost: number
  difference: number
  error?: string
  email_error?: string
}

const endpoint = '/admin/upstream-providers/reconciliation'

export async function getReconciliationEmail(): Promise<string> {
  const { data } = await apiClient.get<{ email: string }>(endpoint)
  return data.email
}

export async function saveReconciliationEmail(email: string): Promise<void> {
  await apiClient.put(endpoint, { email })
}

export async function reconcileUpstreams(): Promise<UpstreamReconciliationResult[]> {
  const { data } = await apiClient.post<{ results: UpstreamReconciliationResult[] }>(endpoint, {}, { timeout: 540000 })
  return data.results
}
