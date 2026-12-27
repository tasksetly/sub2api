import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import type { UpstreamProviderWithStats } from '@/types/upstreamProvider'
import UpstreamFinanceTable from '../UpstreamFinanceTable.vue'

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string, args?: { raw: string; correction: number }) =>
      key === 'admin.upstreamProviders.amountCorrectedFrom' ? `Raw ${args?.raw} × ${args?.correction}` : key
  })
}))

const provider: UpstreamProviderWithStats = {
  id: 1, provider_type: 'sub2api', name: 'upstream', base_url: 'https://example.com', notes: null,
  has_password: false, has_totp_secret: false, has_token: true, has_refresh_token: false,
  token_expires_at: null, rate_correction: 0.1, balance: 80, frozen_balance: 5,
  upstream_concurrency: null, status: 'active', last_sync_at: null, sync_enabled: true,
  created_at: '', updated_at: '', account_count: 0, group_count: 0, local_requests: 12,
  min_rate: null, max_rate: null, local_cost_usd: 2.5, local_user_billed_usd: 3,
  finance: {
    order_count: 1, recharge_usd: 100, paid_amounts: { CNY: 70 },
    unknown_credit_orders: 0, unknown_paid_orders: 0, coverage: 'upstream_history',
    orders_synced_at: '2026-12-27T00:00:00Z', usage_synced_at: '2026-12-27T00:00:00Z',
    used_usd: 20, consumed_cost_usd: 2, gross_profit_usd: 1, cost_difference_usd: 0.5
  }
}

describe('upstream finance amounts', () => {
  it('corrects upstream balances and credits, but not actual payments or costs already in accounting units', () => {
    const wrapper = mount(UpstreamFinanceTable, { props: { providers: [provider] } })
    const cells = wrapper.findAll('tbody td').map((cell) => cell.text())
    expect(cells[1]).toContain('$8.0000')
    expect(cells[1]).toContain('Raw $80.0000 × 0.1')
    expect(cells[1]).toContain('$0.5000')
    expect(cells[1]).toContain('Raw $5.0000 × 0.1')
    expect(cells[2]).toContain('$10.0000')
    expect(cells[2]).toContain('Raw $100.0000 × 0.1')
    expect(cells[3]).toBe('CNY 70.00')
    expect(cells[4]).toContain('$20.0000')
    expect(cells.slice(5)).toEqual(['$2.0000', '$2.5000', '$3.0000', '$1.0000', '$0.5000'])
  })

  it('distinguishes a zero balance from a missing snapshot', () => {
    const wrapper = mount(UpstreamFinanceTable, {
      props: { providers: [
        { ...provider, balance: 0, frozen_balance: null, finance: null },
        { ...provider, id: 2, balance: null, frozen_balance: null, finance: null }
      ] }
    })
    const rows = wrapper.findAll('tbody tr')
    expect(rows[0].findAll('td')[1].text()).toContain('$0.0000')
    expect(rows[1].findAll('td')[1].text()).toBe('—')
    expect(rows[1].findAll('td')[5].text()).toBe('—')
  })
})
