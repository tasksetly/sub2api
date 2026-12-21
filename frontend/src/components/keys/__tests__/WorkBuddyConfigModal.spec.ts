import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

const { copyToClipboardMock, saveAsMock, listPlaygroundModelsMock } = vi.hoisted(() => ({
  copyToClipboardMock: vi.fn().mockResolvedValue(true),
  saveAsMock: vi.fn(),
  listPlaygroundModelsMock: vi.fn()
}))

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string) => key
  })
}))

vi.mock('@/composables/useClipboard', () => ({
  useClipboard: () => ({
    copyToClipboard: copyToClipboardMock
  })
}))

vi.mock('file-saver', () => ({
  saveAs: saveAsMock
}))

vi.mock('@/api/playground', () => ({
  listPlaygroundModels: listPlaygroundModelsMock
}))

import WorkBuddyConfigModal from '../WorkBuddyConfigModal.vue'

function mountModal() {
  return mount(WorkBuddyConfigModal, {
    props: {
      show: true,
      apiKey: 'sk-test',
      baseUrl: 'https://api.example.com',
      vendor: 'Sub2API'
    },
    global: {
      stubs: {
        BaseDialog: {
          props: ['show'],
          template: '<div v-if="show"><slot /><slot name="footer" /></div>'
        },
        Icon: { template: '<span />' }
      }
    }
  })
}

describe('WorkBuddyConfigModal', () => {
  afterEach(() => {
    copyToClipboardMock.mockClear()
    saveAsMock.mockClear()
    listPlaygroundModelsMock.mockReset()
  })

  it('loads group models and generates a multi-model models.json', async () => {
    listPlaygroundModelsMock.mockResolvedValue([
      { id: 'claude-sonnet-4-6', display_name: 'Claude Sonnet 4.6' },
      { id: 'gpt-5.5' }
    ])

    const wrapper = mountModal()
    await flushPromises()

    expect(listPlaygroundModelsMock).toHaveBeenCalledWith('sk-test', expect.objectContaining({
      baseUrl: 'https://api.example.com'
    }))

    const checkboxes = wrapper.findAll('input[type="checkbox"]')
    expect(checkboxes).toHaveLength(2)
    expect((checkboxes[0].element as HTMLInputElement).checked).toBe(true)
    expect((checkboxes[1].element as HTMLInputElement).checked).toBe(true)

    const config = JSON.parse(wrapper.find('pre code').text()) as {
      models: Array<{ id: string; url: string; apiKey: string }>
      availableModels: string[]
    }
    expect(config.models.map((model) => model.id)).toEqual(['claude-sonnet-4-6', 'gpt-5.5'])
    expect(config.models[0].url).toBe('https://api.example.com/v1/chat/completions')
    expect(config.models[0].apiKey).toBe('sk-test')
    expect(config.availableModels).toEqual(['claude-sonnet-4-6', 'gpt-5.5'])

    await checkboxes[1].trigger('change')
    const updated = JSON.parse(wrapper.find('pre code').text()) as { availableModels: string[] }
    expect(updated.availableModels).toEqual(['claude-sonnet-4-6'])
  })

  it('copies and downloads the generated config', async () => {
    listPlaygroundModelsMock.mockResolvedValue([{ id: 'gpt-5.5' }])

    const wrapper = mountModal()
    await flushPromises()

    const buttons = wrapper.findAll('button')
    await buttons.find((button) => button.text().includes('keys.workBuddy.copy'))!.trigger('click')
    await flushPromises()
    expect(copyToClipboardMock).toHaveBeenCalledWith(expect.stringContaining('"gpt-5.5"'))

    await buttons.find((button) => button.text().includes('keys.workBuddy.download'))!.trigger('click')
    expect(saveAsMock).toHaveBeenCalledTimes(1)
    expect(saveAsMock.mock.calls[0][1]).toBe('models.json')
  })

  it('shows an error state when the model list request fails', async () => {
    listPlaygroundModelsMock.mockRejectedValue(new Error('Invalid API key'))

    const wrapper = mountModal()
    await flushPromises()

    expect(wrapper.text()).toContain('keys.workBuddy.loadError')
  })
})
