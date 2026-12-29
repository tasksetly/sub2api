import { describe, expect, it, vi } from 'vitest'
import { createI18n } from 'vue-i18n'
import en from '@/i18n/locales/en/intelligenceTest'
import { flushPromises, mount } from '@vue/test-utils'
import { getIntelligenceTest } from '@/api/intelligenceTest'
import IntelligenceTestView from '../IntelligenceTestView.vue'

vi.mock('@/api/intelligenceTest', () => ({ getIntelligenceTest: vi.fn() }))
vi.mock('vue-router', () => ({ useRoute: () => ({ query: {} }), useRouter: () => ({ push: vi.fn() }) }))
vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ siteName: 'Test', siteLogo: '', fetchPublicSettings: vi.fn() }),
}))
vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({ isAuthenticated: false }),
}))

describe('Intelligence results loading', () => {
  it('loads on mount, permits manual refresh, and polls for updates', async () => {
    vi.useFakeTimers()
    vi.mocked(getIntelligenceTest).mockResolvedValue({ items: [], groups: [] })
    const wrapper = mount(IntelligenceTestView, {
      props: { inApp: true },
      global: { plugins: [createI18n({ legacy: false, locale: 'en', messages: { en } })], stubs: { Icon: true, RouterLink: true } },
    })
    try {
      await flushPromises()
      expect(getIntelligenceTest).toHaveBeenCalledTimes(2)
      expect(wrapper.find('.loader').exists()).toBe(false)

      await wrapper.get('.refresh-button').trigger('click')
      await flushPromises()
      expect(getIntelligenceTest).toHaveBeenCalledTimes(4)

      await vi.advanceTimersByTimeAsync(60_000)
      expect(getIntelligenceTest).toHaveBeenCalledTimes(6)

      expect(getIntelligenceTest).toHaveBeenCalledWith(expect.objectContaining({ answer_mode: 'candy' }))
      expect(getIntelligenceTest).toHaveBeenCalledWith(expect.objectContaining({ answer_mode: 'svg' }))
      expect(wrapper.get('#test-results-candy').isVisible()).toBe(true)
      expect(wrapper.get('#test-results-svg').isVisible()).toBe(true)
      expect(wrapper.html().indexOf('test-results-candy')).toBeLessThan(wrapper.html().indexOf('test-results-svg'))
      expect(wrapper.find('[data-test^="test-mode-"]').exists()).toBe(false)
    } finally {
      wrapper.unmount()
      vi.useRealTimers()
      vi.clearAllMocks()
    }
  })

  it.each(['candy', 'svg'] as const)('keeps the other section visible when %s fails', async failedMode => {
    vi.mocked(getIntelligenceTest).mockImplementation(async query => {
      if (query?.answer_mode === failedMode) throw new Error(`${failedMode} unavailable`)
      return { items: [], groups: [] }
    })
    const wrapper = mount(IntelligenceTestView, {
      props: { inApp: true },
      global: { plugins: [createI18n({ legacy: false, locale: 'en', messages: { en } })], stubs: { Icon: true, RouterLink: true } },
    })
    try {
      await flushPromises()
      expect(wrapper.text()).toContain(`${failedMode} unavailable`)
      expect(wrapper.find('[data-testid="candy-summary"]').exists()).toBe(failedMode !== 'candy')
      expect(wrapper.find('.state-panel--error').exists()).toBe(failedMode === 'svg')
      const otherMode = failedMode === 'svg' ? 'candy' : 'svg'
      expect(wrapper.get(`#test-results-${otherMode}`).isVisible()).toBe(true)
    } finally {
      wrapper.unmount()
      vi.clearAllMocks()
    }
  })

  it('shows the latest SVG per group and opens that group’s history and sandboxed preview', async () => {
    const oldSvg = '<svg><title>Older work</title></svg>'
    vi.mocked(getIntelligenceTest).mockImplementation(async query => query?.answer_mode === 'svg' ? {
      groups: [{ id: 10, name: 'Group A' }, { id: 20, name: 'Group B' }, { id: 30, name: 'Empty group' }],
      items: [
        { id: 1, group_id: 10, model_name: 'Older A', svg_content: oldSvg, created_at: '2026-12-29T01:00:00Z', status: 'validated' },
        { id: 2, group_id: 20, model_name: 'Only B', svg_content: '<svg/>', created_at: '2026-12-29T02:00:00Z', check: true },
        { id: 3, group_id: 10, model_name: 'Newer A', svg_content: '<svg/>', created_at: '2026-12-29T03:00:00Z' },
      ],
    } : { items: [] })
    const wrapper = mount(IntelligenceTestView, {
      props: { inApp: true },
      global: { plugins: [createI18n({ legacy: false, locale: 'en', messages: { en } })], stubs: { Icon: true, RouterLink: true, Teleport: true } },
    })
    try {
      await flushPromises()
      const cards = wrapper.get('[data-testid="svg-groups"]').findAll('article')
      expect(cards).toHaveLength(3)
      expect(cards[0].text()).toContain('Newer A')
      expect(cards[0].text()).not.toContain('Older A')
      expect(cards[1].text()).toContain('Only B')
      expect(cards[2].find('button[aria-haspopup="dialog"]').exists()).toBe(false)
      expect(wrapper.find('[data-testid="svg-history"]').exists()).toBe(false)

      const openHistory = () => cards[0].get('button[aria-haspopup="dialog"]').trigger('click')
      const historyButtons = () => wrapper.get('[data-testid="svg-history"]').findAll('button')
      await openHistory()
      expect(historyButtons().map(button => button.text())).toEqual([
        expect.stringContaining('Newer A'), expect.stringContaining('Older A'),
      ])
      expect(wrapper.find('iframe').exists()).toBe(false)
      await historyButtons()[1].trigger('click')
      expect(wrapper.get('iframe').attributes('sandbox')).toBe('')
      const previewTabs = wrapper.findAll('.preview-tab')
      expect(previewTabs[1].text()).toBe('SVG source')
      await previewTabs[1].trigger('click')
      expect(wrapper.get('.preview-source code').text()).toBe(oldSvg)

      const escape = async () => {
        document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
        await flushPromises()
      }
      await escape()
      expect(wrapper.find('.preview-source').exists()).toBe(false)
      expect(historyButtons()).toHaveLength(2)
      await escape()
      expect(wrapper.find('[data-testid="svg-history"]').exists()).toBe(false)

      await wrapper.get<HTMLSelectElement>('#test-results-svg select').setValue('ok')
      await openHistory()
      expect(historyButtons()).toHaveLength(1)
      expect(historyButtons()[0].text()).toContain('Older A')
    } finally {
      wrapper.unmount()
      vi.clearAllMocks()
    }
  })

  it('reveals only the prompts belonging to the selected SVG group button', async () => {
    vi.mocked(getIntelligenceTest).mockImplementation(async query => query?.answer_mode === 'svg' ? {
      config: { prompt_text: 'Global prompt' },
      items: [
        { id: 1, group_id: 10, group_name: 'Shared', svg_content: '<svg/>', prompt_text: 'Saved prompt A' },
        { id: 2, group_id: 20, group_name: 'Shared', svg_content: '<svg/>', prompt_text: 'Current prompt B', prompt_is_current: true },
      ],
    } : { items: [] })
    const wrapper = mount(IntelligenceTestView, {
      props: { inApp: true },
      global: { plugins: [createI18n({ legacy: false, locale: 'en', messages: { en } })], stubs: { Icon: true, RouterLink: true } },
    })
    try {
      await flushPromises()
      const [first, second] = wrapper.findAll('.group-section')
      const firstButton = first.get('button[aria-controls]')
      const secondButton = second.get('button[aria-controls]')
      const firstPanel = first.get(`[id="${firstButton.attributes('aria-controls')}"]`)
      const secondPanel = second.get(`[id="${secondButton.attributes('aria-controls')}"]`)
      expect(firstPanel.isVisible()).toBe(false)
      await firstButton.trigger('pointerenter', { pointerType: 'mouse' })
      expect(firstPanel.isVisible()).toBe(true)
      expect(firstPanel.text()).toContain('Saved prompt A')
      expect(firstPanel.text()).not.toContain('Current prompt B')
      expect(secondPanel.isVisible()).toBe(false)
      await secondButton.trigger('click')
      expect(secondPanel.isVisible()).toBe(true)
      expect(secondPanel.text()).toContain('The original prompt was not recorded.')
      expect(secondPanel.text()).toContain('Current prompt B')
      expect(wrapper.text()).not.toContain('Global prompt')
    } finally {
      wrapper.unmount()
      vi.clearAllMocks()
    }
  })
})
