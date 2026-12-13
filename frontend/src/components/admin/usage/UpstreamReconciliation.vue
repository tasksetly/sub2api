<template>
  <section class="card p-4 space-y-4">
    <div>
      <h2 class="font-semibold text-gray-900 dark:text-white">{{ t('usage.supplierCost.reconciliationTitle') }}</h2>
      <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('usage.supplierCost.reconciliationHint') }}</p>
    </div>
    <form class="flex flex-wrap items-end gap-3" @submit.prevent="saveEmail">
      <div class="w-full sm:max-w-sm">
        <label for="reconciliation-email" class="input-label">{{ t('usage.supplierCost.reconciliationEmail') }}</label>
        <input id="reconciliation-email" v-model.trim="email" class="input" type="email" :placeholder="t('usage.supplierCost.reconciliationEmailPlaceholder')" />
      </div>
      <button class="btn btn-secondary" type="submit" :disabled="saving || checking">{{ t('common.save') }}</button>
      <button class="btn btn-primary" type="button" :disabled="checking || saving" @click="check">{{ checking ? t('usage.supplierCost.reconciliationChecking') : t('usage.supplierCost.reconciliationCheck') }}</button>
    </form>
    <p v-if="!email" class="text-sm text-amber-700 dark:text-amber-400">{{ t('usage.supplierCost.reconciliationNoEmail') }}</p>
    <p v-if="results && !results.length" class="text-sm text-gray-500">{{ t('usage.supplierCost.reconciliationEmpty') }}</p>
    <p v-if="successfulCount" class="text-sm text-gray-600 dark:text-gray-300">{{ t('usage.supplierCost.reconciliationTotal', { total: totalDifference.toFixed(6), count: successfulCount }) }}</p>
    <div v-if="results && results.length" class="overflow-x-auto">
      <table class="w-full text-left text-sm">
        <thead class="text-gray-500"><tr><th class="py-2 pr-4">{{ t('usage.supplierCost.reconciliationProvider') }}</th><th class="py-2 pr-4">{{ t('usage.supplierCost.reconciliationUpstream') }}</th><th class="py-2 pr-4">{{ t('usage.supplierCost.reconciliationLocal') }}</th><th class="py-2 pr-4">{{ t('usage.supplierCost.reconciliationDifference') }}</th><th class="py-2">{{ t('usage.supplierCost.reconciliationStatus') }}</th></tr></thead>
        <tbody><tr v-for="row in results" :key="row.provider_id" class="border-t border-gray-200 dark:border-gray-700">
          <td class="py-2 pr-4">{{ row.provider }}<div v-if="!row.error" class="text-xs text-gray-500">{{ new Date(row.start).toLocaleString() }} – {{ new Date(row.end).toLocaleString() }}</div></td>
          <template v-if="!row.error"><td class="py-2 pr-4">${{ row.upstream_cost.toFixed(6) }}</td><td class="py-2 pr-4">${{ row.local_cost.toFixed(6) }}</td><td class="py-2 pr-4" :class="row.difference > 0 ? 'text-red-600 dark:text-red-400' : ''">${{ row.difference.toFixed(6) }}</td></template>
          <template v-else><td colspan="3">—</td></template>
          <td class="py-2" :class="row.error || row.email_error || row.difference > 0 ? 'text-red-600 dark:text-red-400' : 'text-gray-500'">{{ row.error || row.email_error || (row.difference > 0 ? t('usage.supplierCost.reconciliationAlert') : t('usage.supplierCost.reconciliationOK')) }}</td>
        </tr></tbody>
      </table>
    </div>
  </section>
</template>
<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { getReconciliationEmail, saveReconciliationEmail, reconcileUpstreams, type UpstreamReconciliationResult } from '@/api/admin/upstreamReconciliation'
import { useAppStore } from '@/stores/app'

const { t } = useI18n()
const app = useAppStore()
const email = ref('')
const saving = ref(false)
const checking = ref(false)
const results = ref<UpstreamReconciliationResult[] | null>(null)
const successfulResults = computed(() => (results.value || []).filter((row) => !row.error))
const successfulCount = computed(() => successfulResults.value.length)
const totalDifference = computed(() => successfulResults.value.reduce((sum, row) => sum + row.difference, 0))
onMounted(async () => {
  try { email.value = await getReconciliationEmail() }
  catch { app.showError(t('usage.supplierCost.reconciliationLoadFailed')) }
})
const saveEmail = async () => {
  saving.value = true
  try { await saveReconciliationEmail(email.value); app.showSuccess(t('usage.supplierCost.reconciliationSaved')) }
  catch { app.showError(t('usage.supplierCost.reconciliationSaveFailed')) }
  finally { saving.value = false }
}
const check = async () => {
  checking.value = true
  results.value = null
  try { results.value = await reconcileUpstreams() }
  catch { app.showError(t('usage.supplierCost.reconciliationFailed')) }
  finally { checking.value = false }
}
</script>
