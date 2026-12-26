import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import InvoiceSettingsCard from '../InvoiceSettingsCard.vue'

const mocks = vi.hoisted(() => ({
  getInvoiceSettings: vi.fn(),
  updateInvoiceSettings: vi.fn(),
  showSuccess: vi.fn(),
  showError: vi.fn()
}))

vi.mock('@/api/admin/payment', () => ({ adminPaymentAPI: mocks }))
vi.mock('@/stores/app', () => ({ useAppStore: () => mocks }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

const settings = {
  base_url: 'https://agent-qq.com',
  key_id: 'configured-key',
  api_configured: true,
  webhook_secret_configured: true
}

beforeEach(() => {
  vi.clearAllMocks()
  mocks.getInvoiceSettings.mockResolvedValue({ data: settings })
  mocks.updateInvoiceSettings.mockResolvedValue({ data: settings })
})

describe('InvoiceSettingsCard', () => {
  it('keeps the saved credentials on a callback-only change and resets the password draft', async () => {
    const wrapper = mount(InvoiceSettingsCard)
    await flushPromises()
    const [apiSecret, callbackSecret] = wrapper.findAll<HTMLInputElement>('input[type=password]')
    expect(apiSecret.element.value).toBe('')
    expect(callbackSecret.element.value).toBe('')
    expect(wrapper.get<HTMLButtonElement>('button').element.disabled).toBe(true)

    await callbackSecret.setValue('replacement-callback')
    await wrapper.get('button').trigger('click')
    await flushPromises()

    expect(mocks.updateInvoiceSettings).toHaveBeenCalledWith({ webhook_secret: 'replacement-callback' })
    expect(callbackSecret.element.value).toBe('')
    expect(wrapper.get<HTMLButtonElement>('button').element.disabled).toBe(true)
    wrapper.unmount()
  })

  it('only sends an empty callback secret when clear is selected', async () => {
    const wrapper = mount(InvoiceSettingsCard)
    await flushPromises()
    await wrapper.get('input[type=checkbox]').setValue(true)
    await wrapper.get('button').trigger('click')
    await flushPromises()

    expect(mocks.updateInvoiceSettings).toHaveBeenCalledWith({ webhook_secret: '' })
    wrapper.unmount()
  })
})
