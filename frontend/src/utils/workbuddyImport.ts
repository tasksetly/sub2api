export const WORKBUDDY_CONFIG_PATH = '~/.workbuddy-ai/models.json'

export interface WorkBuddyModelOption {
  id: string
  display_name?: string
}

export interface WorkBuddyModelEntry {
  id: string
  name: string
  vendor: string
  apiKey: string
  url: string
  supportsToolCall: boolean
}

export interface WorkBuddyModelsConfig {
  models: WorkBuddyModelEntry[]
  availableModels: string[]
}

export interface WorkBuddyModelsConfigInput {
  baseUrl: string
  apiKey: string
  vendor: string
  models: WorkBuddyModelOption[]
}

/**
 * WorkBuddy 的自定义模型走 OpenAI Chat Completions，`url` 必须是完整接口地址。
 * 同时兼容 base URL 已带 `/v1`、带完整 `/v1/chat/completions` 或两者都不带的情况。
 */
export function buildWorkBuddyChatCompletionsUrl(baseUrl: string): string {
  const normalized = (baseUrl || '').trim().replace(/\/+$/, '')
  if (!normalized) return '/v1/chat/completions'
  if (/\/v1\/chat\/completions$/i.test(normalized)) return normalized
  if (/\/v1$/i.test(normalized)) return `${normalized}/chat/completions`
  return `${normalized}/v1/chat/completions`
}

export function buildWorkBuddyModelsConfig(input: WorkBuddyModelsConfigInput): WorkBuddyModelsConfig {
  const url = buildWorkBuddyChatCompletionsUrl(input.baseUrl)
  const vendor = (input.vendor || '').trim() || 'Sub2API'
  const seen = new Set<string>()
  const models: WorkBuddyModelEntry[] = []

  for (const model of input.models) {
    const id = (model.id || '').trim()
    if (!id || seen.has(id)) continue
    seen.add(id)
    models.push({
      id,
      name: (model.display_name || '').trim() || id,
      vendor,
      apiKey: input.apiKey,
      url,
      supportsToolCall: true
    })
  }

  return {
    models,
    availableModels: models.map((model) => model.id)
  }
}

export function serializeWorkBuddyModelsConfig(config: WorkBuddyModelsConfig): string {
  return `${JSON.stringify(config, null, 2)}\n`
}
