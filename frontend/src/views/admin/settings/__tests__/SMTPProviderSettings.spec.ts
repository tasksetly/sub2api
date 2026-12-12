import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import SMTPProviderSettings from '../SMTPProviderSettings.vue'

const mocks = vi.hoisted(() => ({
  get: vi.fn(), save: vi.fn(), test: vi.fn(), showSuccess: vi.fn(), showError: vi.fn()
}))
vi.mock('@/api/admin/settings', () => ({
  getSMTPPool: mocks.get, updateSMTPPool: mocks.save, testSMTPProvider: mocks.test
}))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess: mocks.showSuccess, showError: mocks.showError }) }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

const initialSettings = () => ({
  enabled: true, version: 'v1', timezone: 'Asia/Shanghai', providers: [{
    id: 'a', name: 'Provider A', host: 'smtp.example.com', port: 587, username: 'sender',
    from_email: 'sender@example.com', from_name: 'Site', use_tls: true, enabled: true,
    daily_limit: 100, password_configured: true, sent_today: 3
  }]
})
const wrappers: ReturnType<typeof mount>[] = []
function mountSettings() {
  const wrapper = mount(SMTPProviderSettings)
  wrappers.push(wrapper)
  return wrapper
}
afterEach(() => wrappers.splice(0).forEach(wrapper => wrapper.unmount()))
beforeEach(() => {
  vi.clearAllMocks()
  mocks.get.mockResolvedValue(initialSettings())
})

describe('SMTPProviderSettings', () => {
  it('refreshes usage without discarding edits and only saves provider configuration', async () => {
    const wrapper = mountSettings()
    await flushPromises()
    await wrapper.findAll('input')[0].setValue('Renamed')
    const updated = initialSettings()
    updated.providers[0].sent_today = 8
    mocks.get.mockResolvedValue(updated)
    await wrapper.findAll('button').find(button => button.text() === 'common.refresh')!.trigger('click')
    await flushPromises()
    expect((wrapper.findAll('input')[0].element as HTMLInputElement).value).toBe('Renamed')
    expect(wrapper.text()).toContain('8 / 100')
    mocks.save.mockResolvedValue({ ...updated, version: 'v2' })
    await wrapper.get('[data-testid="smtp-pool-save"]').trigger('click')
    await flushPromises()
    const payload = mocks.save.mock.calls[0][0]
    expect(payload.version).toBe('v1')
    expect(payload.providers[0]).toMatchObject({ id: 'a', name: 'Renamed', password: '' })
    expect(payload.providers[0]).not.toHaveProperty('sent_today')
    expect(payload.providers[0]).not.toHaveProperty('password_configured')
  })

  it('blocks stale saves after a conflict and supports reloading the saved configuration', async () => {
    const wrapper = mountSettings()
    await flushPromises()
    await wrapper.findAll('input')[0].setValue('Unsaved')
    mocks.save.mockRejectedValue({ status: 409, reason: 'SMTP_POOL_CONFLICT' })
    await wrapper.get('[data-testid="smtp-pool-save"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('admin.settings.smtpPool.conflict')
    expect(wrapper.get('[data-testid="smtp-pool-save"]').attributes('disabled')).toBeDefined()
    mocks.get.mockResolvedValue({ ...initialSettings(), version: 'v2' })
    await wrapper.findAll('button').find(button => button.text() === 'admin.settings.smtpPool.reload')!.trigger('click')
    await flushPromises()
    expect((wrapper.findAll('input')[0].element as HTMLInputElement).value).toBe('Provider A')
    expect(wrapper.text()).not.toContain('admin.settings.smtpPool.conflict')
  })

  it('tests saved providers and refreshes usage after failed delivery attempts', async () => {
    const wrapper = mountSettings()
    await flushPromises()
    mocks.test.mockRejectedValue(new Error('SMTP delivery failed'))
    const updated = initialSettings()
    updated.providers[0].sent_today = 4
    mocks.get.mockResolvedValue(updated)
    const inputs = wrapper.findAll('input[type="email"]')
    await inputs[inputs.length - 1].setValue('recipient@example.com')
    await wrapper.findAll('button').find(button => button.text() === 'admin.settings.testEmail.sendTestEmail')!.trigger('click')
    await flushPromises()
    expect(mocks.test).toHaveBeenCalledWith('a', 'recipient@example.com')
    expect(wrapper.text()).toContain('4 / 100')
    expect(mocks.showError).toHaveBeenCalled()
  })
})
