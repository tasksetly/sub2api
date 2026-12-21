import { describe, expect, it } from 'vitest'
import {
  WORKBUDDY_CONFIG_PATH,
  buildWorkBuddyChatCompletionsUrl,
  buildWorkBuddyModelsConfig,
  serializeWorkBuddyModelsConfig
} from '@/utils/workbuddyImport'

describe('workbuddyImport utils', () => {
  it('exposes the WorkBuddy models.json path', () => {
    expect(WORKBUDDY_CONFIG_PATH).toBe('~/.workbuddy-ai/models.json')
  })

  it.each([
    ['https://api.example.com', 'https://api.example.com/v1/chat/completions'],
    ['https://api.example.com/', 'https://api.example.com/v1/chat/completions'],
    ['https://api.example.com/v1', 'https://api.example.com/v1/chat/completions'],
    ['https://api.example.com/v1/', 'https://api.example.com/v1/chat/completions'],
    ['https://api.example.com/v1/chat/completions', 'https://api.example.com/v1/chat/completions'],
    ['', '/v1/chat/completions']
  ])('builds a complete Chat Completions URL for base URL %s', (baseUrl, expected) => {
    expect(buildWorkBuddyChatCompletionsUrl(baseUrl)).toBe(expected)
  })

  it('builds multiple model entries with one availableModels list', () => {
    const config = buildWorkBuddyModelsConfig({
      baseUrl: 'https://api.example.com',
      apiKey: 'sk-test',
      vendor: 'Sub2API',
      models: [
        { id: 'claude-sonnet-4-6', display_name: 'Claude Sonnet 4.6' },
        { id: 'gpt-5.5' },
        { id: 'claude-sonnet-4-6', display_name: 'duplicate' },
        { id: '  ' }
      ]
    })

    expect(config).toEqual({
      models: [
        {
          id: 'claude-sonnet-4-6',
          name: 'Claude Sonnet 4.6',
          vendor: 'Sub2API',
          apiKey: 'sk-test',
          url: 'https://api.example.com/v1/chat/completions',
          supportsToolCall: true
        },
        {
          id: 'gpt-5.5',
          name: 'gpt-5.5',
          vendor: 'Sub2API',
          apiKey: 'sk-test',
          url: 'https://api.example.com/v1/chat/completions',
          supportsToolCall: true
        }
      ],
      availableModels: ['claude-sonnet-4-6', 'gpt-5.5']
    })
  })

  it('serializes models.json as pretty JSON with a trailing newline', () => {
    const content = serializeWorkBuddyModelsConfig({
      models: [],
      availableModels: []
    })
    expect(content).toBe('{\n  "models": [],\n  "availableModels": []\n}\n')
  })
})
