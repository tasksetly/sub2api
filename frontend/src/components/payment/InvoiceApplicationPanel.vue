<template>
  <slot
    :busy="busy"
    :selectedCount="selectedCount"
    :selectedAmount="selectedAmount"
    :selectionMeetsMinimum="selectionMeetsMinimum"
    :canApply="selectionMeetsMinimum && !busy"
    :isSelected="isSelected"
    :isClaimed="isClaimed"
    :invoiceable="invoiceable"
    :canApplySingle="canApplySingle"
    :toggleOrder="toggleOrder"
    :apply="openApplication"
    :clear="clearSelection"
  />
  <section class="card space-y-4 p-4" :class="slots.default ? 'mt-4' : ''">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h3 class="text-base font-semibold text-gray-900 dark:text-white">{{ t('payment.invoice.title') }}</h3>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t(slots.default ? 'payment.invoice.description' : 'payment.invoice.selfServiceDescription') }}</p>
      </div>
      <div class="flex items-center gap-2">
        <button type="button" class="btn btn-secondary" :aria-label="t('common.refresh')" :disabled="loading" @click="refreshHistory">
          <Icon name="refresh" size="sm" :class="loading ? 'animate-spin' : ''" />
        </button>
      </div>
    </div>

    <div v-if="loadError" class="rounded-lg border border-amber-200 bg-amber-50 p-3 text-sm text-amber-800 dark:border-amber-900/50 dark:bg-amber-900/20 dark:text-amber-300">
      {{ loadError }}
    </div>

    <template v-else>
      <div v-if="!$slots.default" class="flex flex-wrap items-center justify-between gap-3">
        <p class="text-sm text-gray-600 dark:text-gray-300">
          {{ t('payment.invoice.selectedSummary', { count: selectedCount, amount: formatPaymentAmount(selectedAmount, 'CNY') }) }}
        </p>
        <div class="flex flex-wrap gap-2">
          <button v-if="selectedCount" type="button" class="btn btn-secondary" :disabled="busy" @click="clearSelection">{{ t('payment.invoice.clearSelection') }}</button>
          <button type="button" class="btn btn-primary" :disabled="!selectionMeetsMinimum || busy" @click="openApplication()">
            {{ t('payment.invoice.apply') }}
          </button>
        </div>
      </div>
      <p v-if="!slots.default && selectedCount && !selectionMeetsMinimum" class="text-xs text-amber-700 dark:text-amber-300">{{ t('payment.invoice.minimumAmount') }}</p>

      <template v-if="!slots.default">
        <section class="space-y-2">
          <h4 class="text-sm font-semibold">{{ t('payment.invoice.onlinePayments') }}</h4>
          <OrderTable :orders="orders" :loading="ordersLoading">
            <template #select="{ row }">
              <input
                type="checkbox"
                class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500"
                :aria-label="t('payment.invoice.selectBill', { id: row.id })"
                :checked="isSelected(row.id)"
                :disabled="busy || !invoiceable(row)"
                @change="toggleOrder(row)"
              />
            </template>
            <template #actions="{ row }">
              <span v-if="isClaimed(row)" class="text-xs text-gray-500 dark:text-gray-400">{{ t('payment.invoice.alreadyApplied') }}</span>
              <span v-else-if="!invoiceable(row)" class="text-xs text-gray-500 dark:text-gray-400">{{ t('payment.invoice.ineligible') }}</span>
              <button v-else-if="canApplySingle(row)" type="button" class="btn btn-primary !px-2 !py-1 !text-xs" :disabled="busy" @click="openApplication(row)">{{ t('payment.invoice.quickApply') }}</button>
              <span v-else class="text-xs text-gray-500 dark:text-gray-400">{{ t('payment.invoice.eligible') }}</span>
            </template>
          </OrderTable>
          <Pagination
            v-if="orderPagination.total > 0"
            :page="orderPagination.page"
            :total="orderPagination.total"
            :page-size="orderPagination.page_size"
            @update:page="changeOrderPage"
            @update:pageSize="changeOrderPageSize"
          />
        </section>

        <section class="space-y-2 border-t border-gray-100 pt-4 dark:border-dark-700">
          <h4 class="text-sm font-semibold">{{ t('payment.invoice.redemptions') }}</h4>
          <div class="flex flex-wrap items-baseline gap-x-3 gap-y-1 text-xs">
            <p class="text-gray-500 dark:text-gray-400">{{ t('payment.invoice.redemptionHint') }}</p>
            <router-link to="/tickets" class="font-medium text-primary-600 underline dark:text-primary-400">{{ t('nav.tickets') }}</router-link>
          </div>
          <DataTable :columns="redeemColumns" :data="redemptions" :loading="redeemsLoading">
            <template #cell-select="{ row }">
              <input
                type="checkbox"
                class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500"
                :aria-label="t('payment.invoice.selectRedemption', { id: row.id })"
                :checked="selectedRedeems.has(row.id)"
                :disabled="busy || !redeemInvoiceable(row)"
                @change="toggleRedeem(row)"
              />
            </template>
            <template #cell-id="{ value }"><span class="font-mono">#{{ value }}</span></template>
            <template #cell-code_preview="{ value }"><span class="font-mono">{{ value || '—' }}</span></template>
            <template #cell-type="{ value }">{{ t(value === 'subscription' ? 'redeem.subscriptionAssigned' : 'redeem.balanceAddedRedeem') }}</template>
            <template #cell-value="{ row }">{{ typeof row.value === 'number' ? formatRedeemHistoryValue(row, t) : '—' }}</template>
            <template #cell-paid_amount="{ value }">
              <span v-if="value" class="font-medium">{{ formatPaymentAmount(Number(value), 'CNY') }}</span>
              <span v-else>—</span>
            </template>
            <template #cell-used_at="{ value }"><span class="text-xs text-gray-500 dark:text-gray-400">{{ formatDateTime(value) }}</span></template>
            <template #cell-invoice_status="{ row }">
              <span v-if="redeemClaimed(row)" class="text-xs text-gray-500 dark:text-gray-400">{{ t('payment.invoice.alreadyApplied') }}</span>
              <span v-else-if="!redeemInvoiceable(row)" class="text-xs text-amber-700 dark:text-amber-300">{{ t('payment.invoice.unverifiedRedemption') }}</span>
              <span v-else class="text-xs text-gray-500 dark:text-gray-400">{{ t('payment.invoice.eligible') }}</span>
            </template>
            <template #empty><p class="text-sm text-gray-500 dark:text-gray-400">{{ t('payment.invoice.noRedemptions') }}</p></template>
          </DataTable>
          <Pagination v-if="redeemPagination.total > 0" :page="redeemPagination.page" :total="redeemPagination.total"
            :page-size="redeemPagination.page_size" @update:page="changeRedeemPage" @update:pageSize="changeRedeemPageSize" />
        </section>
      </template>

      <div v-if="applications.length" class="space-y-2 border-t border-gray-100 pt-4 dark:border-dark-700">
        <h4 class="text-sm font-semibold text-gray-800 dark:text-gray-100">{{ t('payment.invoice.history') }}</h4>
        <article v-for="application in applications" :key="application.id" class="rounded-xl bg-gray-50 p-3 dark:bg-dark-800">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="min-w-0">
              <p class="truncate text-sm font-medium text-gray-900 dark:text-white">{{ application.title }}</p>
              <p class="mt-1 text-xs text-gray-500">
                {{ t('payment.invoice.applicationAmount', { amount: application.amount }) }}
                <template v-if="application.order_ids.length"> · {{ t('payment.invoice.orderCount', { count: application.order_ids.length }) }}</template>
                <template v-if="application.redeem_code_ids?.length"> · {{ t('payment.invoice.redemptionCount', { count: application.redeem_code_ids.length }) }}</template>
                · {{ new Date(application.created_at).toLocaleString() }}
              </p>
            </div>
            <div class="flex items-center gap-2">
              <span :class="statusClass(application.status)" class="rounded-full px-2 py-1 text-xs font-medium">{{ statusLabel(application.status) }}</span>
              <button v-if="application.status !== 'rejected'" class="btn btn-secondary !px-2 !py-1" :disabled="refreshingID === application.id" @click="refreshApplication(application)">
                {{ t('payment.invoice.refreshStatus') }}
              </button>
              <button v-if="application.status === 'issued' && invoicePDFs(application).length <= 1" class="btn btn-primary !px-2 !py-1" @click="downloadPDF(application)">
                {{ t('payment.invoice.download') }}
              </button>
            </div>
          </div>
          <details
            v-if="application.order_ids.length || application.redeem_code_ids?.length"
            :open="application.order_ids.length + (application.redeem_code_ids?.length ?? 0) <= 3"
            class="mt-2 text-xs text-gray-600 dark:text-gray-300"
          >
            <summary class="w-fit cursor-pointer font-medium">{{ t('payment.invoice.relatedRecords') }}</summary>
            <dl class="mt-1 space-y-1 pl-4">
              <div v-if="application.order_ids.length" class="flex flex-wrap gap-x-2">
                <dt>{{ t('payment.orders.orderId') }}</dt>
                <dd class="flex flex-wrap gap-x-2 font-mono"><span v-for="id in application.order_ids" :key="id">#{{ id }}</span></dd>
              </div>
              <div v-if="application.redeem_code_ids?.length" class="flex flex-wrap gap-x-2">
                <dt>{{ t('redeem.recordId') }}</dt>
                <dd class="flex flex-wrap gap-x-2 font-mono"><span v-for="id in application.redeem_code_ids" :key="id">#{{ id }}</span></dd>
              </div>
            </dl>
          </details>
          <p v-if="application.remote_data?.partialIssued === true" class="mt-2 text-xs text-blue-700 dark:text-blue-300">{{ t('payment.invoice.partialIssued') }}</p>
          <div v-if="application.status === 'issued' && invoicePDFs(application).length > 1" class="mt-2 flex flex-wrap gap-2">
            <button v-for="pdf in invoicePDFs(application)" :key="pdf.pdfId" class="btn btn-secondary !px-2 !py-1 text-xs" @click="downloadPDF(application, pdf.pdfId)">
              {{ t('payment.invoice.downloadPart', { seq: pdf.seq }) }}
              <span v-if="pdf.amount"> · ¥{{ pdf.amount }}</span>
            </button>
          </div>
          <dl v-if="application.invoice_specs?.length" class="mt-2 space-y-1 text-xs text-gray-600 dark:text-gray-300">
            <div v-for="(spec, index) in application.invoice_specs" :key="index" class="flex flex-wrap gap-x-3">
              <dt>{{ t('payment.invoice.specs') }} {{ index + 1 }}</dt>
              <dd v-if="spec.spec">{{ t('payment.invoice.specModel') }} {{ spec.spec }}</dd>
              <dd v-if="spec.unit">{{ t('payment.invoice.specUnit') }} {{ spec.unit }}</dd>
              <dd v-if="spec.quantity">{{ t('payment.invoice.specQuantity') }} {{ spec.quantity }}</dd>
              <dd v-if="spec.unitPrice">{{ t('payment.invoice.specUnitPrice') }} {{ spec.unitPrice }}</dd>
            </div>
          </dl>
          <p v-if="application.balance_charged_amount !== undefined" class="mt-2 text-xs text-gray-500">
            {{ t('payment.invoice.balanceCharged', { amount: application.balance_charged_amount }) }}
          </p>
          <p v-else-if="application.balance_hold_amount !== undefined" class="mt-2 text-xs text-gray-500">
            {{ t('payment.invoice.balanceHeld', { amount: application.balance_hold_amount }) }}
          </p>
          <p v-else-if="application.charged_amount !== '0.00'" class="mt-2 text-xs text-gray-500">
            {{ t('payment.invoice.chargedAmount', { amount: application.charged_amount }) }}
          </p>
          <p v-if="application.error_message" class="mt-2 text-xs text-red-600 dark:text-red-400">{{ application.error_message }}</p>
          <div v-if="remoteString(application.remote_data, 'category') || remoteString(application.remote_data, 'companyLabel') || remoteString(application.remote_data, 'issuerCompany')" class="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-xs text-gray-600 dark:text-gray-300">
            <span v-if="remoteString(application.remote_data, 'category')">{{ t('payment.invoice.finalCategory') }} {{ remoteString(application.remote_data, 'category') }}</span>
            <span v-if="remoteString(application.remote_data, 'companyLabel')">{{ t('payment.invoice.companyLabel') }} {{ remoteString(application.remote_data, 'companyLabel') }}</span>
            <span v-if="remoteString(application.remote_data, 'issuerCompany')">{{ t('payment.invoice.issuerCompany') }} {{ remoteString(application.remote_data, 'issuerCompany') }}</span>
          </div>
          <ul v-if="ruleMessages(application).length" class="mt-2 list-disc pl-5 text-xs text-blue-700 dark:text-blue-300">
            <li v-for="message in ruleMessages(application)" :key="message">{{ message }}</li>
          </ul>
        </article>
      </div>
    </template>
  </section>

  <BaseDialog :show="showDialog" :title="t('payment.invoice.applyTitle')" width="wide" @close="closeDialog">
    <form class="space-y-4" @submit.prevent="createApplication">
      <p class="rounded-lg bg-gray-50 p-3 text-sm text-gray-700 dark:bg-dark-800 dark:text-gray-200">
        {{ t('payment.invoice.amountSummary', { count: applicationOrders.length + applicationRedeems.length, amount: formatPaymentAmount(applicationAmountCents / 100, 'CNY') }) }}
      </p>
      <p v-if="applicationOrders.length" class="rounded-lg border border-amber-200 bg-amber-50 p-3 text-sm text-amber-800 dark:border-amber-900/50 dark:bg-amber-900/20 dark:text-amber-300">
        {{ t('payment.invoice.noRefundNotice') }}
      </p>
      <p class="text-sm text-gray-600 dark:text-gray-300">{{ t('payment.invoice.balanceChargeNotice') }}</p>
      <div class="grid gap-4 sm:grid-cols-2">
        <div>
          <label class="input-label">{{ t('payment.invoice.invoiceType') }}</label>
          <input v-model.trim="form.invoice_type" class="input mt-1 w-full" list="invoice-type-options" required maxlength="80" />
          <datalist id="invoice-type-options"><option v-for="value in options.types || []" :key="value" :value="value" /></datalist>
        </div>
        <div>
          <label class="input-label">{{ t('payment.invoice.category') }}</label>
          <input v-model.trim="form.category" class="input mt-1 w-full" list="invoice-category-options" required maxlength="80" />
          <datalist id="invoice-category-options"><option v-for="value in options.categories || []" :key="value" :value="value" /></datalist>
        </div>
        <div>
          <label class="input-label">{{ t('payment.invoice.titleLabel') }}</label>
          <input v-model.trim="form.title" class="input mt-1 w-full" required maxlength="120" />
        </div>
        <div>
          <label class="input-label">{{ t('payment.invoice.taxNumber') }}</label>
          <input v-model.trim="form.tax_number" class="input mt-1 w-full" maxlength="40" autocomplete="off" />
        </div>
        <div>
          <label class="input-label">{{ t('payment.invoice.recipientEmail') }}</label>
          <input v-model.trim="form.recipient_email" class="input mt-1 w-full" type="email" />
        </div>
        <div v-if="companyOptions.length">
          <label class="input-label">{{ t('payment.invoice.companyOption') }}</label>
          <select v-model="form.company_option" class="input mt-1 w-full">
            <option v-for="option in companyOptions" :key="option.value" :value="option.value">{{ option.label }}</option>
          </select>
        </div>
        <div v-else>
          <label class="input-label">{{ t('payment.invoice.companyMode') }}</label>
          <select v-model="form.company_mode" class="input mt-1 w-full">
            <option value="random">{{ t('payment.invoice.companyRandom') }}</option>
            <option value="fixed">{{ t('payment.invoice.companyFixed') }}</option>
          </select>
        </div>
        <div v-if="!companyOptions.length && (companyOptionsList.length || form.company_mode === 'fixed')">
          <label class="input-label">{{ t('payment.invoice.companyName') }}</label>
          <input v-model.trim="form.company_name" class="input mt-1 w-full" list="invoice-company-options" maxlength="120" />
          <datalist id="invoice-company-options"><option v-for="company in companyOptionsList" :key="company.value" :value="company.value" /></datalist>
        </div>
      </div>
      <fieldset class="space-y-2">
        <legend class="input-label">{{ t('payment.invoice.specs') }}</legend>
        <div v-for="(spec, index) in specs" :key="index" class="grid gap-2 rounded-lg border border-gray-200 p-3 dark:border-dark-700 sm:grid-cols-2">
          <label class="text-xs text-gray-600 dark:text-gray-300">
            {{ t('payment.invoice.specModel') }}
            <input v-model="spec.spec" class="input mt-1 w-full" maxlength="100" />
          </label>
          <label class="text-xs text-gray-600 dark:text-gray-300">
            {{ t('payment.invoice.specUnit') }}
            <input v-model="spec.unit" class="input mt-1 w-full" maxlength="30" />
          </label>
          <label class="text-xs text-gray-600 dark:text-gray-300">
            {{ t('payment.invoice.specQuantity') }}
            <input v-model="spec.quantity" class="input mt-1 w-full" inputmode="decimal" />
          </label>
          <label class="text-xs text-gray-600 dark:text-gray-300">
            {{ t('payment.invoice.specUnitPrice') }}
            <input v-model="spec.unitPrice" class="input mt-1 w-full" inputmode="decimal" />
          </label>
          <button type="button" class="btn btn-secondary justify-self-start" @click="specs.splice(index, 1)">{{ t('common.remove') }}</button>
        </div>
        <button type="button" class="btn btn-secondary" :disabled="specs.length >= 50 || dialogLoading" @click="addSpec">{{ t('payment.invoice.addSpec') }}</button>
      </fieldset>
      <div>
        <label class="input-label">{{ t('payment.invoice.remark') }}</label>
        <textarea v-model="form.invoice_remark" class="input mt-1 w-full" rows="3" maxlength="1000" />
      </div>
      <div v-if="enterpriseVerification" class="space-y-2 rounded-lg border border-amber-200 bg-amber-50 p-3 text-sm text-amber-900 dark:border-amber-900/40 dark:bg-amber-900/20 dark:text-amber-200">
        <p>{{ enterpriseVerification.hint || t('payment.invoice.enterpriseVerification') }}</p>
        <p v-if="enterpriseVerification.suggested?.title">{{ enterpriseVerification.suggested.title }}</p>
        <p v-if="enterpriseVerification.suggested?.taxNumber">{{ enterpriseVerification.suggested.taxNumber }}</p>
        <button v-if="enterpriseVerification.suggested?.title || enterpriseVerification.suggested?.taxNumber" type="button" class="btn btn-secondary" :disabled="dialogLoading" @click="applyEnterpriseSuggestion">{{ t('payment.invoice.applyEnterpriseSuggestion') }}</button>
      </div>
      <div v-if="preview" class="rounded-xl border border-blue-100 bg-blue-50 p-3 text-sm text-blue-900 dark:border-blue-900/40 dark:bg-blue-900/20 dark:text-blue-200">
        <div class="flex flex-wrap justify-between gap-2">
          <span>{{ t('payment.invoice.previewInvoiceAmount') }} {{ preview.invoiceAmount || formatPaymentAmount(applicationAmountCents / 100, 'CNY') }}</span>
          <span>{{ t('payment.invoice.previewCharge', { amount: preview.chargedAmount }) }}</span>
        </div>
        <div v-if="remoteString(preview, 'category') || remoteString(preview, 'companyLabel') || remoteString(preview, 'issuerCompany')" class="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-xs">
          <span v-if="remoteString(preview, 'category')">{{ t('payment.invoice.finalCategory') }} {{ remoteString(preview, 'category') }}</span>
          <span v-if="remoteString(preview, 'companyLabel')">{{ t('payment.invoice.companyLabel') }} {{ remoteString(preview, 'companyLabel') }}</span>
          <span v-if="remoteString(preview, 'issuerCompany')">{{ t('payment.invoice.issuerCompany') }} {{ remoteString(preview, 'issuerCompany') }}</span>
        </div>
        <p v-if="preview.balanceSufficient === false" class="mt-2 text-amber-700 dark:text-amber-300">{{ t('payment.invoice.balanceInsufficient') }}</p>
        <p v-if="preview.userBalanceSufficient === false" class="mt-2 text-amber-700 dark:text-amber-300">{{ t('payment.invoice.userBalanceInsufficient') }}</p>
        <ul v-if="previewRuleMessages.length" class="mt-2 list-disc pl-5">
          <li v-for="message in previewRuleMessages" :key="message">{{ message }}</li>
        </ul>
      </div>
      <p v-if="applicationAmountCents <= MIN_INVOICE_AMOUNT_CENTS" class="text-sm text-amber-700 dark:text-amber-300">{{ t('payment.invoice.minimumAmount') }}</p>
    </form>
    <template #footer>
      <div class="flex flex-wrap justify-end gap-2">
        <button type="button" class="btn btn-secondary" @click="closeDialog">{{ t('common.cancel') }}</button>
        <button type="button" class="btn btn-secondary" :disabled="!canPreview" @click="previewApplication">
          {{ dialogLoading && action === 'preview' ? t('common.processing') : t('payment.invoice.preview') }}
        </button>
        <button type="button" class="btn btn-primary" :disabled="!canSubmit" @click="createApplication">
          {{ dialogLoading && action === 'create' ? t('common.processing') : t('payment.invoice.submit') }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref, useSlots, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore, useAuthStore } from '@/stores'
import { paymentAPI } from '@/api/payment'
import { extractApiErrorCode, extractApiErrorMetadata, extractI18nErrorMessage } from '@/utils/apiError'
import type { InvoiceApplication, InvoiceApplicationInput, InvoiceEnterpriseVerification, InvoiceFeePreview, InvoiceOptionValue, InvoiceOptions, InvoicePDF, InvoiceRedeem, PaymentOrder } from '@/types/payment'
import { formatPaymentAmount, normalizePaymentCurrency } from '@/components/payment/currency'
import { formatDateTime } from '@/utils/format'
import { formatRedeemHistoryValue } from '@/utils/redeemHistory'
import type { Column } from '@/components/common/types'
import BaseDialog from '@/components/common/BaseDialog.vue'
import DataTable from '@/components/common/DataTable.vue'
import Pagination from '@/components/common/Pagination.vue'
import Icon from '@/components/icons/Icon.vue'
import OrderTable from '@/components/payment/OrderTable.vue'

const MIN_INVOICE_AMOUNT_CENTS = 10_000
const { t } = useI18n()
const slots = useSlots()
const props = defineProps<{ paymentOrders?: PaymentOrder[] }>()
const emit = defineEmits<{ updated: [] }>()
const appStore = useAppStore()
const authStore = useAuthStore()
const loading = ref(false)
const ordersLoading = ref(false)
const redeemsLoading = ref(false)
const optionsLoading = ref(false)
const dialogLoading = ref(false)
const busy = computed(() => optionsLoading.value || dialogLoading.value)
const refreshingID = ref<number | null>(null)
const action = ref<'preview' | 'create' | ''>('')
const loadError = ref('')
const showDialog = ref(false)
const options = ref<InvoiceOptions>({})
const orders = ref<PaymentOrder[]>([])
const redemptions = ref<InvoiceRedeem[]>([])
const selectedRedeems = reactive(new Map<number, InvoiceRedeem>())
const redeemPagination = reactive({ page: 1, page_size: 20, total: 0 })
const applications = ref<InvoiceApplication[]>([])
const selected = reactive(new Map<number, PaymentOrder>())
const singleOrder = ref<PaymentOrder | null>(null)
const feePreview = ref<{ input: string; data: InvoiceFeePreview } | null>(null)
const specs = ref<Array<{ spec: string; unit: string; quantity: string; unitPrice: string }>>([])
const enterpriseFailure = ref<InvoiceEnterpriseVerification | null>(null)
const orderPagination = reactive({ page: 1, page_size: 20, total: 0 })
const form = reactive({
  invoice_type: '',
  category: '',
  company_mode: 'random' as 'random' | 'fixed',
  company_option: '',
  company_name: '',
  title: '',
  tax_number: '',
  recipient_email: '',
  invoice_remark: '',
})

const redeemColumns = computed<Column[]>(() => [
  { key: 'select', label: t('payment.invoice.selectOrder') },
  { key: 'id', label: t('redeem.recordId') },
  { key: 'code_preview', label: t('redeem.redeemCodeLabel') },
  { key: 'type', label: t('payment.invoice.redemptionType') },
  { key: 'value', label: t('payment.invoice.redemptionValue') },
  { key: 'paid_amount', label: t('payment.invoice.verifiedAmount') },
  { key: 'used_at', label: t('payment.invoice.redeemedAt') },
  { key: 'invoice_status', label: t('payment.invoice.invoiceStatus') },
])

const claimedOrderIDs = computed(() => new Set(applications.value.filter((item) => item.status !== 'rejected').flatMap((item) => item.order_ids)))
const claimedRedeemIDs = computed(() => new Set(applications.value.filter((item) => item.status !== 'rejected').flatMap((item) => item.redeem_code_ids || [])))
const selectedOrders = computed(() => [...selected.values()])
const selectedCount = computed(() => selected.size + selectedRedeems.size)
const selectedAmountCents = computed(() => selectedOrders.value.reduce((sum, order) => sum + paidAmountCents(order), 0)
  + [...selectedRedeems.values()].reduce((sum, item) => sum + Math.round(Number(item.paid_amount) * 100), 0))
const selectedAmount = computed(() => selectedAmountCents.value / 100)
const selectionMeetsMinimum = computed(() => selectedAmountCents.value > MIN_INVOICE_AMOUNT_CENTS)
const applicationOrders = computed(() => singleOrder.value ? [singleOrder.value] : selectedOrders.value)
const applicationRedeems = computed(() => singleOrder.value ? [] : [...selectedRedeems.keys()])
const applicationAmountCents = computed(() => singleOrder.value ? paidAmountCents(singleOrder.value) : selectedAmountCents.value)
const canPreview = computed(() => !busy.value && (singleOrder.value ? canApplySingle(singleOrder.value) : selectionMeetsMinimum.value))
const preview = computed(() => feePreview.value?.input === JSON.stringify(buildInput()) ? feePreview.value.data : null)
const canSubmit = computed(() => canPreview.value && preview.value?.balanceSufficient === true && preview.value.userBalanceSufficient
  && (!applicationRedeems.value.length || !!preview.value.invoiceAmount))
const previewRuleMessages = computed(() => Array.isArray(preview.value?.ruleMessages) ? preview.value.ruleMessages.filter((item): item is string => typeof item === 'string') : [])
const companyOptions = computed(() => normalizeOptions(options.value.companyOptions))
const companyOptionsList = computed(() => normalizeOptions(options.value.companies))
const enterpriseVerification = computed(() => {
  const verification = enterpriseFailure.value || preview.value?.enterpriseVerification
  if (!verification || (!enterpriseFailure.value && verification.passed !== false && !verification.hint)) return null
  return verification
})

watch(() => JSON.stringify(buildInput()), () => { enterpriseFailure.value = null })
watch(() => props.paymentOrders, (currentOrders) => {
  for (const order of currentOrders || []) {
    if (!selected.has(order.id)) continue
    if (invoiceable(order)) selected.set(order.id, order)
    else selected.delete(order.id)
  }
})

function addSpec() {
  specs.value.push({ spec: '', unit: '', quantity: '', unitPrice: '' })
}

async function loadHistory() {
  loading.value = true
  loadError.value = ''
  try {
    applications.value = (await paymentAPI.listInvoices()).data || []
    for (const orderID of claimedOrderIDs.value) selected.delete(orderID)
    for (const id of claimedRedeemIDs.value) selectedRedeems.delete(id)
    if (!slots.default) await Promise.all([loadOrders(), loadRedeems()])
  } catch (err: unknown) {
    loadError.value = extractI18nErrorMessage(err, t, 'payment.errors', t('payment.invoice.unavailable'))
  } finally {
    loading.value = false
  }
}

async function loadOptions() {
  options.value = (await paymentAPI.getInvoiceOptions()).data || {}
  if (!form.invoice_type) form.invoice_type = options.value.types?.[0] || ''
  if (!form.category) form.category = options.value.categories?.[0] || ''
  if (!form.company_option) form.company_option = companyOptions.value[0]?.value || ''
  if (!companyOptions.value.length && (options.value.companyMode === 'random' || options.value.companyMode === 'fixed')) {
    form.company_mode = options.value.companyMode
  }
  if (!form.company_name && options.value.fixedCompany) form.company_name = options.value.fixedCompany
}

async function loadOrders() {
  ordersLoading.value = true
  try {
    const response = await paymentAPI.getMyOrders({ page: orderPagination.page, page_size: orderPagination.page_size, status: 'COMPLETED' })
    orders.value = response.data.items || []
    orderPagination.total = response.data.total || 0
    for (const order of orders.value) {
      if (!selected.has(order.id)) continue
      if (invoiceable(order)) selected.set(order.id, order)
      else selected.delete(order.id)
    }
  } catch (err: unknown) {
    appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')))
  } finally {
    ordersLoading.value = false
  }
}

async function loadRedeems() {
  redeemsLoading.value = true
  try {
    const response = await paymentAPI.getInvoiceRedeems({ page: redeemPagination.page, page_size: redeemPagination.page_size })
    redemptions.value = response.data.items || []
    redeemPagination.total = response.data.total || 0
    for (const item of redemptions.value) {
      if (!selectedRedeems.has(item.id)) continue
      if (redeemInvoiceable(item)) selectedRedeems.set(item.id, item)
      else selectedRedeems.delete(item.id)
    }
  } catch (err: unknown) {
    appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')))
  } finally {
    redeemsLoading.value = false
  }
}

function changeRedeemPage(page: number) {
  redeemPagination.page = page
  void loadRedeems()
}

function changeRedeemPageSize(size: number) {
  redeemPagination.page_size = size
  changeRedeemPage(1)
}

function redeemClaimed(item: InvoiceRedeem) {
  return item.invoice_reserved || claimedRedeemIDs.value.has(item.id)
}

function redeemInvoiceable(item: InvoiceRedeem) {
  return Number(item.paid_amount) > 0 && !redeemClaimed(item)
}

function toggleRedeem(item: InvoiceRedeem) {
  if (busy.value) return
  if (selectedRedeems.delete(item.id) || !redeemInvoiceable(item)) return
  if (selectedCount.value >= 100) {
    appStore.showError(t('payment.invoice.selectionLimit'))
    return
  }
  selectedRedeems.set(item.id, item)
}

function paidAmountCents(order: PaymentOrder) {
  return Math.round(order.pay_amount * 100)
}

function invoiceable(order: PaymentOrder) {
  return order.status === 'COMPLETED' && Number(order.refund_amount) === 0 && paidAmountCents(order) > 0 && normalizePaymentCurrency(order.currency) === 'CNY' && !isClaimed(order)
}

function canApplySingle(order: PaymentOrder) {
  return invoiceable(order) && paidAmountCents(order) > MIN_INVOICE_AMOUNT_CENTS
}

function isClaimed(order: PaymentOrder) {
  return order.invoice_reserved === true || claimedOrderIDs.value.has(order.id)
}

function isSelected(orderID: number) { return selected.has(orderID) }

function toggleOrder(order: PaymentOrder) {
  if (busy.value) return
  if (selected.has(order.id)) {
    selected.delete(order.id)
    return
  }
  if (!invoiceable(order)) return
  if (selectedCount.value >= 100) {
    appStore.showError(t('payment.invoice.selectionLimit'))
    return
  }
  selected.set(order.id, order)
}

async function openApplication(order?: PaymentOrder) {
  const canApply = () => order ? canApplySingle(order) : selectionMeetsMinimum.value
  if (busy.value || showDialog.value || !canApply()) return
  optionsLoading.value = true
  try {
    await loadOptions()
    if (!canApply()) return
    singleOrder.value = order ?? null
    feePreview.value = null
    enterpriseFailure.value = null
    showDialog.value = true
  } catch (err: unknown) {
    appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('payment.invoice.unavailable')))
  } finally {
    optionsLoading.value = false
  }
}

function clearSelection() {
  if (busy.value) return
  selected.clear()
  selectedRedeems.clear()
}

function changeOrderPage(page: number) {
  orderPagination.page = page
  void loadOrders()
}

function changeOrderPageSize(size: number) {
  orderPagination.page_size = size
  orderPagination.page = 1
  void loadOrders()
}

function normalizeOptions(values?: InvoiceOptionValue[]) {
  return (values || []).map((item) => {
    if (typeof item === 'string') return { value: item, label: item }
    const value = item.value ?? item.option ?? item.id ?? item.name ?? ''
    const label = item.label ?? item.name ?? item.companyName ?? value
    return { value: String(value), label: String(label) }
  }).filter((item) => item.value !== '')
}

function buildInput(): InvoiceApplicationInput {
  return {
    payment_order_ids: applicationOrders.value.map((order) => order.id),
    ...(applicationRedeems.value.length ? { redeem_code_ids: applicationRedeems.value } : {}),
    invoice_type: form.invoice_type.trim(),
    invoice_subject_type: 'company',
    ...(form.company_option ? { company_option: form.company_option } : { company_mode: form.company_mode }),
    ...(form.company_name.trim() ? { company_name: form.company_name.trim() } : {}),
    title: form.title.trim(),
    tax_number: form.tax_number.trim(),
    recipient_email: form.recipient_email.trim(),
    category: form.category.trim(),
    invoice_remark: form.invoice_remark,
    invoice_specs: specs.value.map((item) => ({
      ...(item.spec ? { spec: item.spec } : {}),
      ...(item.unit ? { unit: item.unit } : {}),
      ...(item.quantity.trim() ? { quantity: item.quantity.trim() } : {}),
      ...(item.unitPrice.trim() ? { unitPrice: item.unitPrice.trim() } : {}),
    })),
  }
}

async function previewApplication() {
  if (!canPreview.value) return
  const input = buildInput()
  action.value = 'preview'
  dialogLoading.value = true
  feePreview.value = null
  enterpriseFailure.value = null
  try {
    feePreview.value = { input: JSON.stringify(input), data: (await paymentAPI.previewInvoice(input)).data }
  } catch (err: unknown) {
    readEnterpriseFailure(err)
    appStore.showError(extractI18nErrorMessage(err, t, 'payment.invoice.errors', t('common.error')))
  } finally {
    dialogLoading.value = false
    action.value = ''
  }
}

async function createApplication() {
  if (!canSubmit.value || !preview.value) return
  action.value = 'create'
  dialogLoading.value = true
  try {
    const input = buildInput()
    const { data: application } = await paymentAPI.createInvoice({
      ...input,
      confirmed_fee: preview.value.chargedAmount,
      ...(input.redeem_code_ids?.length ? { confirmed_amount: preview.value.invoiceAmount } : {}),
    })
    closeDialog()
    for (const id of input.payment_order_ids) selected.delete(id)
    for (const id of input.redeem_code_ids || []) selectedRedeems.delete(id)
    await refreshHistory()
    if (application.status === 'submitting') {
      appStore.showSuccess(t('payment.invoice.submitPending'))
    } else {
      appStore.showSuccess(t('payment.invoice.submitSuccess'))
    }
  } catch (err: unknown) {
    const code = extractApiErrorCode(err)
    readEnterpriseFailure(err)
    if (code === 'INVOICE_FEE_CHANGED' || code === 'INVOICE_USER_BALANCE_INSUFFICIENT' || code === 'ENTERPRISE_VERIFY_FAILED' || code === 'INVOICE_ORDER_CHANGED') {
      feePreview.value = null
    }
    appStore.showError(extractI18nErrorMessage(err, t, 'payment.invoice.errors', t('common.error')))
    await refreshHistory()
  } finally {
    void authStore.refreshUser().catch(() => {})
    dialogLoading.value = false
    action.value = ''
  }
}

function closeDialog() {
  showDialog.value = false
  singleOrder.value = null
  feePreview.value = null
  enterpriseFailure.value = null
}

function readEnterpriseFailure(err: unknown) {
  const raw = extractApiErrorMetadata(err)?.enterprise_verification
  if (typeof raw !== 'string') return
  try {
    const value: unknown = JSON.parse(raw)
    if (value && typeof value === 'object' && !Array.isArray(value)) {
      enterpriseFailure.value = value as InvoiceEnterpriseVerification
    }
  } catch { /* The provider's message remains available in the error toast. */ }
}

function applyEnterpriseSuggestion() {
  const suggested = enterpriseVerification.value?.suggested
  if (suggested?.title) form.title = suggested.title
  if (suggested?.taxNumber) form.tax_number = suggested.taxNumber
  feePreview.value = null
  enterpriseFailure.value = null
}

async function refreshHistory() {
  await loadHistory()
  emit('updated')
}

async function refreshApplication(application: InvoiceApplication) {
  refreshingID.value = application.id
  try {
    const updated = (await paymentAPI.getInvoice(application.id)).data
    applications.value = applications.value.map((item) => item.id === updated.id ? updated : item)
    if (updated.status === 'rejected') {
      if (!slots.default) await Promise.all([loadOrders(), loadRedeems()])
      emit('updated')
    }
  } catch (err: unknown) {
    appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')))
  } finally {
    void authStore.refreshUser().catch(() => {})
    refreshingID.value = null
  }
}

function invoicePDFs(application: InvoiceApplication): InvoicePDF[] {
  const values = application.remote_data?.pdfs
  if (!Array.isArray(values)) return []
  return values.filter((value): value is InvoicePDF => value && typeof value === 'object' && typeof value.pdfId === 'string' && typeof value.seq === 'number')
}

async function downloadPDF(application: InvoiceApplication, pdfID?: string) {
  try {
    const response = await paymentAPI.downloadInvoicePDF(application.id, pdfID)
    const blobURL = URL.createObjectURL(response.data)
    const anchor = document.createElement('a')
    anchor.href = blobURL
    anchor.download = invoiceFilename(response.headers['content-disposition'])
    anchor.click()
    URL.revokeObjectURL(blobURL)
  } catch (err: unknown) {
    appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')))
  }
}

function invoiceFilename(contentDisposition?: string) {
  const encoded = contentDisposition?.match(/filename\*=UTF-8''([^;]+)/i)?.[1]
  if (encoded) {
    try { return decodeURIComponent(encoded) } catch { return 'invoice.pdf' }
  }
  return contentDisposition?.match(/filename="?([^";]+)"?/i)?.[1] || 'invoice.pdf'
}

function statusLabel(status: string) {
  const labels: Record<string, string> = {
    submitting: t('payment.invoice.statusSubmitting'),
    processing: t('payment.invoice.statusProcessing'),
    issued: t('payment.invoice.statusIssued'),
    failed: t('payment.invoice.statusFailed'),
    rejected: t('payment.invoice.statusRejected'),
  }
  return labels[status] || status
}

function statusClass(status: string) {
  if (status === 'issued') return 'bg-green-100 text-green-700 dark:bg-green-900/30 dark:text-green-300'
  if (status === 'failed' || status === 'rejected') return 'bg-red-100 text-red-700 dark:bg-red-900/30 dark:text-red-300'
  return 'bg-blue-100 text-blue-700 dark:bg-blue-900/30 dark:text-blue-300'
}

function ruleMessages(application: InvoiceApplication) {
  const messages = application.remote_data?.ruleMessages
  return Array.isArray(messages) ? messages.filter((item): item is string => typeof item === 'string') : []
}

function remoteString(data: Record<string, unknown> | null | undefined, key: string) {
  const value = data?.[key]
  if (typeof value === 'string') return value
  if (value && typeof value === 'object') return JSON.stringify(value)
  return ''
}

onMounted(() => { void loadHistory() })
</script>
