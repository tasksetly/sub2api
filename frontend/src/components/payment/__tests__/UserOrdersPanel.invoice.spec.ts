import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { defineComponent } from 'vue'
import type { InvoiceApplication, InvoiceRedeem, PaymentOrder } from '@/types/payment'
import { formatDateTime } from '@/utils/format'
import UserOrdersPanel from '../UserOrdersPanel.vue'
import InvoiceApplicationPanel from '../InvoiceApplicationPanel.vue'
import Pagination from '@/components/common/Pagination.vue'

const api = vi.hoisted(() => ({
  getMyOrders: vi.fn(),
  getRefundEligibleProviders: vi.fn(),
  getInvoiceOptions: vi.fn(),
  getInvoiceRedeems: vi.fn(),
  listInvoices: vi.fn(),
  getInvoice: vi.fn(),
  previewInvoice: vi.fn(),
  createInvoice: vi.fn(),
}))
const showError = vi.hoisted(() => vi.fn())
vi.mock('@/api/payment', () => ({ paymentAPI: api }))
vi.mock('@/stores', () => ({
  useAppStore: () => ({ showError, showSuccess: vi.fn() }),
  useAuthStore: () => ({ refreshUser: vi.fn().mockResolvedValue(undefined) }),
}))
vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key }),
}))
enableAutoUnmount(afterEach)

const OrderTable = defineComponent({
  props: ['orders'],
  template: '<div><article v-for="order in orders" :key="order.id" :data-order-id="order.id"><slot name="select" :row="order" /><slot name="actions" :row="order" /></article></div>',
})
const BaseDialog = defineComponent({
  props: ['show'],
  template: '<div v-if="show" data-dialog><slot /><slot name="footer" /></div>',
})

function order(id: number, amount: number, extra: Partial<PaymentOrder> = {}): PaymentOrder {
  return {
    id, user_id: 1, amount, pay_amount: amount, currency: 'CNY', fee_rate: 0,
    payment_type: 'alipay', out_trade_no: `bill-${id}`, status: 'COMPLETED',
    order_type: 'balance', created_at: '2026-12-26T08:00:00Z', expires_at: '',
    refund_amount: 0, ...extra,
  }
}

function redemption(id: number, extra: Partial<InvoiceRedeem> = {}): InvoiceRedeem {
  return {
    id, type: 'balance', code_preview: 'CARD-001...', value: 95, validity_days: 0, group_name: '',
    used_at: '2026-12-26T09:15:00Z', paid_amount: '40.01', invoice_reserved: false, ...extra,
  }
}

beforeEach(() => {
  vi.clearAllMocks()
  api.getMyOrders.mockResolvedValue({
    data: { items: [order(1, 60), order(2, 40), order(3, 95, { pay_amount: 100.01 }), order(5, 110, { pay_amount: 100 })], total: 30 },
  })
  api.getRefundEligibleProviders.mockResolvedValue({ data: { provider_instance_ids: [] } })
  api.getInvoiceOptions.mockResolvedValue({ data: { types: ['电子普通发票'], categories: ['咨询服务费'] } })
  api.listInvoices.mockResolvedValue({ data: [] })
  api.getInvoiceRedeems.mockResolvedValue({ data: { items: [], total: 0 } })
  api.previewInvoice.mockResolvedValue({ data: { chargedAmount: '5.25', balanceSufficient: true, userBalanceSufficient: true } })
  api.createInvoice.mockResolvedValue({ data: { id: 1, status: 'processing' } })
})

async function openBills() {
  const wrapper = mount(UserOrdersPanel, {
    global: { stubs: { OrderTable, BaseDialog, Select: true, Pagination: true, Icon: true, RouterLink: true } },
  })
  await flushPromises()
  return wrapper
}

describe('standalone invoice page', () => {
  it('shows the original bill fields, redemption details and the IDs associated with the invoice', async () => {
    const bill = order(7, 90, { pay_amount: 160, invoice_reserved: true })
    const item = redemption(7, { type: 'subscription', validity_days: 30, group_name: 'Pro', invoice_reserved: true })
    api.getMyOrders.mockResolvedValue({ data: { items: [bill], total: 1 } })
    api.getInvoiceRedeems.mockResolvedValue({ data: { items: [item], total: 1 } })
    const application: InvoiceApplication = {
      id: 1, client_order_no: 'invoice-1', status: 'processing', invoice_type: 'normal', title: 'Example',
      category: 'service', amount: '200.01', charged_amount: '0.00', order_ids: [7], redeem_code_ids: [7],
      created_at: bill.created_at, updated_at: bill.created_at,
    }
    api.listInvoices.mockResolvedValue({ data: [application] })
    const wrapper = mount(InvoiceApplicationPanel, { global: { stubs: { BaseDialog, Pagination: true, Icon: true, RouterLink: true } } })
    await flushPromises()
    const rows = wrapper.findAll('table tbody tr[data-row-id="7"]')
    expect(rows).toHaveLength(2)
    const [billRow, redeemRow] = rows
    expect(billRow.text()).toContain('bill-7')
    expect(billRow.text()).toContain('160.00')
    expect(billRow.text()).toContain('payment.orders.creditedAmount')
    expect(billRow.text()).toContain('payment.methods.alipay')
    expect(redeemRow.text()).toContain('CARD-001...')
    expect(redeemRow.text()).toContain('30redeem.days - Pro')
    expect(redeemRow.text()).toContain('40.01')
    expect(redeemRow.text()).toContain(formatDateTime(item.used_at))
    const references = wrapper.get('details')
    expect(references.attributes('open')).toBeDefined()
    expect(references.findAll('dt').map(term => term.text())).toEqual(['payment.orders.orderId', 'redeem.recordId'])
    expect(references.findAll('dd').map(records => records.text())).toEqual(['#7', '#7'])
  })

  it('combines verified redemptions and online orders with the same ID', async () => {
    api.getMyOrders.mockResolvedValue({ data: { items: [order(7, 60)], total: 1 } })
    api.getInvoiceRedeems.mockResolvedValue({ data: { total: 3, items: [
      redemption(7),
      redemption(8, { paid_amount: null, code_preview: '' }),
      redemption(9, { type: 'subscription', validity_days: 30, paid_amount: '120.00', invoice_reserved: true }),
    ] } })
    api.previewInvoice.mockResolvedValue({ data: { invoiceAmount: '100.01', chargedAmount: '5.25', balanceSufficient: true, userBalanceSufficient: true } })
    const wrapper = mount(InvoiceApplicationPanel, { global: { stubs: { BaseDialog, Pagination: true, Icon: true, RouterLink: true } } })
    await flushPromises()
    const [online, verified, unverified, reserved] = wrapper.findAll('input[type=checkbox]')
    expect(unverified.attributes('disabled')).toBeDefined()
    expect(reserved.attributes('disabled')).toBeDefined()
    await online.setValue(true)
    await verified.setValue(true)
    const button = (key: string) => wrapper.findAll('button').find(item => item.text() === `payment.invoice.${key}`)!
    await button('apply').trigger('click')
    await flushPromises()
    await button('preview').trigger('click')
    await flushPromises()
    expect(api.previewInvoice).toHaveBeenCalledWith(expect.objectContaining({ payment_order_ids: [7], redeem_code_ids: [7] }))
    await button('submit').trigger('click')
    await flushPromises()
    expect(api.createInvoice).toHaveBeenCalledWith(expect.objectContaining({ payment_order_ids: [7], redeem_code_ids: [7], confirmed_amount: '100.01', confirmed_fee: '5.25' }))
  })
})

describe('billing invoice entry', () => {
  it('requires a combined paid amount strictly greater than 100', async () => {
    const wrapper = await openBills()
    const apply = wrapper.findAll('button').find(button => button.text() === 'payment.invoice.mergeApply')!
    await wrapper.get('[data-order-id="1"] input').setValue(true)
    await wrapper.get('[data-order-id="2"] input').setValue(true)
    expect(apply.attributes('disabled')).toBeDefined()
    expect(wrapper.find('[data-dialog]').exists()).toBe(false)
    await wrapper.get('[data-order-id="3"] input').setValue(true)
    expect(apply.attributes('disabled')).toBeUndefined()
    await apply.trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-dialog]').exists()).toBe(true)
    expect(api.createInvoice).not.toHaveBeenCalled()
  })

  it('keeps selected bills across pages and submits the confirmed fee once', async () => {
    const wrapper = await openBills()
    await wrapper.get('[data-order-id="1"] input').setValue(true)
    api.getMyOrders.mockResolvedValue({ data: { items: [order(4, 50)], total: 30 } })
    wrapper.getComponent(Pagination).vm.$emit('update:page', 2)
    await flushPromises()
    await wrapper.get('[data-order-id="4"] input').setValue(true)
    await wrapper.findAll('button').find(button => button.text() === 'payment.invoice.mergeApply')!.trigger('click')
    await flushPromises()
    const submit = wrapper.findAll('button').find(button => button.text() === 'payment.invoice.submit')!
    expect(submit.attributes('disabled')).toBeDefined()
    await wrapper.findAll('button').find(button => button.text() === 'payment.invoice.preview')!.trigger('click')
    await flushPromises()
    expect(api.previewInvoice).toHaveBeenCalledWith(expect.objectContaining({ payment_order_ids: [1, 4] }))
    expect(submit.attributes('disabled')).toBeUndefined()
    await submit.trigger('click')
    await flushPromises()
    expect(api.createInvoice).toHaveBeenCalledTimes(1)
    expect(api.createInvoice).toHaveBeenCalledWith(expect.objectContaining({ payment_order_ids: [1, 4], confirmed_fee: '5.25' }))
  })

  it('invoices a single bill by paid amount without replacing the merge selection', async () => {
    const wrapper = await openBills()
    expect(wrapper.find('[data-order-id="1"] button').exists()).toBe(false)
    expect(wrapper.find('[data-order-id="5"] button').exists()).toBe(false)
    await wrapper.get('[data-order-id="1"] input').setValue(true)
    const singleInvoice = wrapper.get('[data-order-id="3"] button')
    expect(singleInvoice.text()).toBe('payment.invoice.quickApply')
    await singleInvoice.trigger('click')
    await flushPromises()
    api.previewInvoice.mockResolvedValue({ data: { chargedAmount: '5.25', balanceSufficient: true, userBalanceSufficient: false } })
    await wrapper.findAll('button').find(button => button.text() === 'payment.invoice.preview')!.trigger('click')
    await flushPromises()
    expect(api.previewInvoice).toHaveBeenCalledWith(expect.objectContaining({ payment_order_ids: [3] }))
    const submit = wrapper.findAll('button').find(button => button.text() === 'payment.invoice.submit')!
    expect(submit.attributes('disabled')).toBeDefined()
    expect(api.createInvoice).not.toHaveBeenCalled()
    await wrapper.findAll('button').find(button => button.text() === 'common.cancel')!.trigger('click')
    expect(wrapper.get<HTMLInputElement>('[data-order-id="1"] input').element.checked).toBe(true)
    expect(wrapper.get<HTMLInputElement>('[data-order-id="3"] input').element.checked).toBe(false)
  })

  it('loads options on demand and lets the user retry after a failure', async () => {
    api.getInvoiceOptions.mockRejectedValueOnce(new Error('options unavailable'))
    const wrapper = await openBills()
    const singleInvoice = wrapper.get('[data-order-id="3"] button')
    expect(api.getInvoiceOptions).not.toHaveBeenCalled()
    expect(api.listInvoices).toHaveBeenCalledOnce()
    await singleInvoice.trigger('click')
    await flushPromises()
    expect(showError).toHaveBeenCalledWith('options unavailable')
    expect(wrapper.find('[data-dialog]').exists()).toBe(false)
    expect(singleInvoice.attributes('disabled')).toBeUndefined()
    await singleInvoice.trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-dialog]').exists()).toBe(true)
  })

  it('restores the invoice action after checking a rejected application', async () => {
    const bill = order(3, 150, { invoice_reserved: true })
    const application: InvoiceApplication = {
      id: 1, client_order_no: 'invoice-1', status: 'processing', invoice_type: 'normal', title: 'Example',
      category: 'service', amount: '150.00', charged_amount: '0.00', order_ids: [3],
      created_at: bill.created_at, updated_at: bill.created_at,
    }
    api.getMyOrders.mockResolvedValueOnce({ data: { items: [bill], total: 1 } })
    api.listInvoices.mockResolvedValue({ data: [application] })
    api.getInvoice.mockResolvedValueOnce({ data: { ...application, status: 'rejected' } })
    const wrapper = await openBills()
    expect(wrapper.find('[data-order-id="3"] button').exists()).toBe(false)
    api.getMyOrders.mockResolvedValue({ data: { items: [order(3, 150)], total: 1 } })
    await wrapper.findAll('button').find(button => button.text() === 'payment.invoice.refreshStatus')!.trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-order-id="3"] button').text()).toBe('payment.invoice.quickApply')
  })

  it('blocks previously invoiced bills even when they are outside the recent application history', async () => {
    api.getMyOrders.mockResolvedValue({ data: { items: [order(1, 200, { invoice_reserved: true }), order(2, 200, { refund_amount: 10 }), order(3, 200, { currency: 'USD' }), order(4, 200, { status: 'PAID' })], total: 4 } })
    const wrapper = await openBills()
    for (const checkbox of wrapper.findAll('article input')) expect(checkbox.attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-order-id="1"]').text()).toContain('payment.invoice.alreadyApplied')
    expect(wrapper.findAll('article button')).toHaveLength(0)
  })
})
