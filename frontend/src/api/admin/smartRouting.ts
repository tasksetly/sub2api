import { apiClient } from '../client'

export type SmartRoutingSelectionMode = 'weighted' | 'best'

export interface SmartRoutingConfig {
  enabled: boolean
  group_ids: number[]
  selection_mode: SmartRoutingSelectionMode
  platform_models: Record<string, string[]>
  probe_prompt: string
  probe_expected_answer: string
  probe_interval_minutes: number
  probe_concurrency: number
  probe_history_size: number
  failure_threshold: number
  retry_delay_seconds: number
  abnormal_minutes: number
  unsupported_model_ttl_hours: number
  probe_weight: number
  cost_weight: number
  score_exponent: number
  live_window_minutes: number
  live_min_samples: number
}

export interface AccountSmartScore {
  account_id: number
  score: number
  probe_score: number | null
  live_score: number | null
  cost_score: number | null
  probe_weight: number
  probe_success_rate: number | null
  probe_latency_ms: number | null
  probe_samples: number
  probe_model: string
  live_requests: number
  live_errors: number
  live_error_rate: number | null
  live_ttft_ms: number | null
  cost_rate: number | null
  unsupported_models: Record<string, string>
  consecutive_failures: number
  abnormal_until: string | null
  last_error: string
  last_probe_at: string | null
  next_probe_at: string | null
  scored_at: string | null
  updated_at: string
}

export interface SmartProbeAttempt {
  first_token_ms?: number
  model: string
  outcome: 'success' | 'unsupported' | 'skipped_unsupported' | 'failed' | 'rate_limited'
  error_code?: number
  error?: string
  latency_ms?: number
}

export interface SmartProbeResult {
  id: number
  account_id: number
  success: boolean
  model: string
  latency_ms: number
  error_code: number
  error_message: string
  attempts: SmartProbeAttempt[]
  created_at: string
}

export async function getConfig(): Promise<SmartRoutingConfig> {
  const { data } = await apiClient.get<SmartRoutingConfig>('/admin/smart-routing/config')
  return data
}

export async function updateConfig(config: SmartRoutingConfig): Promise<SmartRoutingConfig> {
  const { data } = await apiClient.put<SmartRoutingConfig>('/admin/smart-routing/config', config)
  return data
}

export async function getBatchScores(accountIds: number[]): Promise<Record<string, AccountSmartScore>> {
  const { data } = await apiClient.post<{ scores: Record<string, AccountSmartScore> }>(
    '/admin/smart-routing/scores/batch',
    { account_ids: accountIds }
  )
  return data?.scores ?? {}
}

export async function listProbeResults(accountId: number, limit = 30): Promise<SmartProbeResult[]> {
  const { data } = await apiClient.get<SmartProbeResult[]>(`/admin/smart-routing/accounts/${accountId}/probes`, {
    params: { limit }
  })
  return data ?? []
}

export async function probeNow(accountId: number): Promise<void> {
  await apiClient.post(`/admin/smart-routing/accounts/${accountId}/probe`)
}

export const smartRoutingAPI = { getConfig, updateConfig, getBatchScores, listProbeResults, probeNow }
export default smartRoutingAPI
