/**
 * User Payment API endpoints
 * Handles payment operations for regular users
 */

import { apiClient } from './client'
import type {
  PaymentConfig,
  SubscriptionPlan,
  MethodLimitsResponse,
  CheckoutInfoResponse,
  CreateOrderRequest,
  CreateOrderResult,
  PaymentOrder,
  InvoiceApplication,
  InvoiceApplicationInput,
  InvoiceFeePreview,
  InvoiceOptions,
  InvoiceRedeem
} from '@/types/payment'
import type { BasePaginationResponse } from '@/types'

export interface PublicOrderVerifyResult {
  out_trade_no: string
  status: string
  paid: boolean
  created_at: string
  expires_at: string
}

export const paymentAPI = {
  /** Get payment configuration (enabled types, limits, etc.) */
  getConfig() {
    return apiClient.get<PaymentConfig>('/payment/config')
  },

  /** Get available subscription plans */
  getPlans() {
    return apiClient.get<SubscriptionPlan[]>('/payment/plans')
  },

  /** Get all checkout page data in a single call */
  getCheckoutInfo() {
    return apiClient.get<CheckoutInfoResponse>('/payment/checkout-info')
  },

  /** Get payment method limits and fee rates */
  getLimits() {
    return apiClient.get<MethodLimitsResponse>('/payment/limits')
  },

  /** Create a new payment order */
  createOrder(data: CreateOrderRequest) {
    return apiClient.post<CreateOrderResult>('/payment/orders', data)
  },

  /** Get current user's orders */
  getMyOrders(params?: { page?: number; page_size?: number; status?: string }) {
    return apiClient.get<BasePaginationResponse<PaymentOrder>>('/payment/orders/my', { params })
  },

  getInvoiceOptions() {
    return apiClient.get<InvoiceOptions>('/payment/invoices/options')
  },

  getInvoiceRedeems(params: { page: number; page_size: number }) {
    return apiClient.get<BasePaginationResponse<InvoiceRedeem>>('/payment/invoices/redeems', { params })
  },

  previewInvoice(data: InvoiceApplicationInput) {
    return apiClient.post<InvoiceFeePreview>('/payment/invoices/preview', data)
  },

  createInvoice(data: InvoiceApplicationInput) {
    return apiClient.post<InvoiceApplication>('/payment/invoices', data)
  },

  listInvoices() {
    return apiClient.get<InvoiceApplication[]>('/payment/invoices')
  },

  getInvoice(id: number) {
    return apiClient.get<InvoiceApplication>(`/payment/invoices/${id}`)
  },

  async downloadInvoicePDF(id: number, pdfID?: string) {
    const target = pdfID ? `/payment/invoices/${id}/pdfs/${encodeURIComponent(pdfID)}` : `/payment/invoices/${id}/pdf`
    const response = await apiClient.get<Blob>(target, {
      responseType: 'blob',
      validateStatus: () => true,
    })
    if (response.status < 200 || response.status >= 300) {
      let payload: Record<string, unknown> = {}
      if (response.data instanceof Blob) {
        try {
          payload = JSON.parse(await response.data.text()) as Record<string, unknown>
        } catch {
          payload = {}
        }
      }
      throw {
        status: response.status,
        code: payload.code,
        message: payload.message || `Invoice PDF request failed with status ${response.status}`,
        reason: payload.reason,
        metadata: payload.metadata,
      }
    }
    const contentType = String(response.headers['content-type'] || '').split(';')[0]?.trim().toLowerCase()
    if (contentType !== 'application/pdf') {
      throw new Error('Invoice service returned an invalid PDF response')
    }
    return response
  },

  /** Get a specific order by ID */
  getOrder(id: number) {
    return apiClient.get<PaymentOrder>(`/payment/orders/${id}`)
  },

  /** Cancel a pending order */
  cancelOrder(id: number) {
    return apiClient.post(`/payment/orders/${id}/cancel`)
  },

  /** Verify order payment status with upstream provider */
  verifyOrder(outTradeNo: string) {
    return apiClient.post<PaymentOrder>('/payment/orders/verify', { out_trade_no: outTradeNo })
  },

  /** Legacy-compatible public order lookup by out_trade_no */
  verifyOrderPublic(outTradeNo: string) {
    return apiClient.post<PublicOrderVerifyResult>('/payment/public/orders/verify', { out_trade_no: outTradeNo })
  },

  /** Resolve an order from a signed resume token without auth */
  resolveOrderPublicByResumeToken(resumeToken: string) {
    return apiClient.post<PublicOrderVerifyResult>('/payment/public/orders/resolve', { resume_token: resumeToken })
  },

  /** Request a refund for a completed order */
  requestRefund(id: number, data: { reason: string }) {
    return apiClient.post(`/payment/orders/${id}/refund-request`, data)
  },

  /** Get provider instance IDs that allow user refund */
  getRefundEligibleProviders() {
    return apiClient.get<{ provider_instance_ids: string[] }>('/payment/orders/refund-eligible-providers')
  }
}
