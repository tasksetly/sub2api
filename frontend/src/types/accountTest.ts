export interface AccountContextTestResult {
  model: string
  estimated_input_tokens: number
  reported_input_tokens: number
  ratio: number
  inflation_percent: number
  tolerance_percent: number
  inflated: boolean
}

export interface AccountTestOptions {
  modelId?: string
  mode?: 'default' | 'context'
  contextTestTokens?: number
  signal?: AbortSignal
}

export interface AccountTestResult {
  success: boolean
  message: string
  code?: string
  latency_ms?: number
  context_test?: AccountContextTestResult
}

export interface BulkAccountTestResult {
  accountId: number
  name: string
  status: 'pending' | 'running' | 'passed' | 'inflated' | 'error' | 'cancelled'
  result?: AccountContextTestResult
  error?: string
}
