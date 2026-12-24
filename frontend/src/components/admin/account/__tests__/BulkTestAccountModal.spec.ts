import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import BulkTestAccountModal from '../BulkTestAccountModal.vue'

const { getAvailableModels } = vi.hoisted(() => ({
  getAvailableModels: vi.fn()
}))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    accounts: {
      getAvailableModels
    }
  }
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key
    })
  }
})

function mountModal() {
  return mount(BulkTestAccountModal, {
    props: {
      show: false,
      accountIds: [11, 22],
      testing: false
    },
    global: {
      stubs: {
        BaseDialog: { template: '<div><slot /><slot name="footer" /></div>' },
        Select: {
          props: ['modelValue', 'options'],
          emits: ['update:modelValue'],
          template: '<select data-test="model-select" :value="modelValue" @change="$emit(\'update:modelValue\', $event.target.value)"><option v-for="option in options" :key="option.value" :value="option.value">{{ option.label }}</option></select>'
        },
        Icon: true
      }
    }
  })
}

describe('BulkTestAccountModal', () => {
  beforeEach(() => {
    getAvailableModels.mockReset()
  })

  it('shows only models shared by every selected account and confirms the selected model', async () => {
    getAvailableModels
      .mockResolvedValueOnce([
        { id: 'gpt-5.4', display_name: 'GPT-5.4' },
        { id: 'gpt-4.1', display_name: 'GPT-4.1' }
      ])
      .mockResolvedValueOnce([
        { id: 'gpt-5.4', display_name: 'GPT-5.4' },
        { id: 'gpt-5.3', display_name: 'GPT-5.3' }
      ])

    const wrapper = mountModal()
    await wrapper.setProps({ show: true })
    await flushPromises()

    expect(getAvailableModels).toHaveBeenCalledTimes(2)
    expect(getAvailableModels).toHaveBeenCalledWith(11)
    expect(getAvailableModels).toHaveBeenCalledWith(22)
    expect(wrapper.findAll('#bulk-test-model option').map(option => option.text())).toEqual(['GPT-5.4'])

    const startButton = wrapper.findAll('button').find(button => button.text().includes('admin.accounts.bulkActions.startTest'))
    expect(startButton).toBeTruthy()
    await startButton!.trigger('click')

    expect(wrapper.emitted('confirm')).toEqual([['gpt-5.4']])
  })

  it('disables testing when selected accounts have no common model', async () => {
    getAvailableModels
      .mockResolvedValueOnce([{ id: 'gpt-5.4', display_name: 'GPT-5.4' }])
      .mockResolvedValueOnce([{ id: 'claude-sonnet-4', display_name: 'Claude Sonnet 4' }])

    const wrapper = mountModal()
    await wrapper.setProps({ show: true })
    await flushPromises()

    const startButton = wrapper.findAll('button').find(button => button.text().includes('admin.accounts.bulkActions.startTest'))
    expect(startButton).toBeTruthy()
    expect((startButton!.element as HTMLButtonElement).disabled).toBe(true)
    await startButton!.trigger('click')

    expect(wrapper.emitted('confirm')).toBeUndefined()
  })

  it('sends context probe options and displays individual results while allowing cancellation', async () => {
    getAvailableModels.mockResolvedValue([{ id: 'gpt-5.4', display_name: 'GPT-5.4' }])
    const wrapper = mountModal()
    await wrapper.setProps({ show: true })
    await flushPromises()
    await wrapper.get('#bulk-test-mode').setValue('context')
    await wrapper.get('#bulk-context-size').setValue('275000')
    const startButton = wrapper.findAll('button').find(button => button.text().includes('admin.accounts.bulkActions.startTest'))
    await startButton!.trigger('click')
    expect(wrapper.emitted('confirm')).toEqual([['gpt-5.4', { mode: 'context', contextTestTokens: 275000 }]])

    await wrapper.setProps({
      testing: true,
      results: [
        { accountId: 11, name: 'inflated-account', status: 'inflated', result: {
          model: 'gpt-5.4', estimated_input_tokens: 10000, reported_input_tokens: 17000,
          ratio: 1.7, inflation_percent: 70, tolerance_percent: 10, inflated: true
        } },
        { accountId: 22, name: 'pending-account', status: 'running' }
      ]
    } as any)
    expect(wrapper.text()).toContain('1.700×')
    expect(wrapper.text()).toContain('70.00%')
    expect(wrapper.text()).toContain('pending-account')
    expect((wrapper.get('#bulk-test-mode').element as HTMLSelectElement).disabled).toBe(true)
    const stopButton = wrapper.findAll('button').find(button => button.text().includes('admin.accounts.contextTest.stop'))
    await stopButton!.trigger('click')
    expect(wrapper.emitted('cancel')).toHaveLength(1)
  })
})
