<template>
  <section class="card space-y-4 p-4">
    <div class="flex flex-wrap items-start justify-between gap-3">
      <div>
        <h2 class="font-semibold text-gray-900 dark:text-white">{{ t('usage.supplierCost.requestIPsTitle') }}</h2>
        <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('usage.supplierCost.requestIPsHint') }}</p>
      </div>
      <button type="button" class="btn btn-secondary" :disabled="loading" @click="load">{{ loading ? t('usage.supplierCost.requestIPsLoading') : t('usage.supplierCost.requestIPsLoad') }}</button>
    </div>
    <template v-if="report">
      <p class="text-sm text-gray-500">{{ t('usage.supplierCost.requestIPsRange', { start: new Date(report.start).toLocaleString(), end: new Date(report.end).toLocaleString() }) }}</p>
      <p v-if="!report.providers.length" class="text-sm text-gray-500">{{ t('usage.supplierCost.reconciliationEmpty') }}</p>
      <div v-if="report.ips.length">
        <h3 class="font-medium text-gray-900 dark:text-white">{{ t('usage.supplierCost.requestIPsAll', { count: report.ips.length }) }}</h3>
        <ul class="mt-2 flex flex-wrap gap-2"><li v-for="item in report.ips" :key="item.ip" class="rounded bg-gray-100 px-3 py-1 text-sm dark:bg-gray-800"><span class="font-mono">{{ item.ip }}</span> <span class="text-gray-500">{{ t('usage.supplierCost.requestIPsRequests', { count: item.requests }) }}</span></li></ul>
      </div>
      <div v-for="provider in report.providers" :key="provider.provider_id" class="border-t border-gray-200 pt-3 dark:border-gray-700">
        <h3 class="font-medium text-gray-900 dark:text-white">{{ provider.provider }}</h3>
        <p v-if="provider.error" class="mt-1 text-sm text-red-600 dark:text-red-400">{{ provider.error }}</p>
        <template v-else>
          <p class="mt-1 text-sm text-gray-500">{{ t('usage.supplierCost.requestIPsCounts', { requests: provider.scanned, missing: provider.missing_ip }) }}</p>
          <p v-if="provider.incomplete" class="mt-1 text-sm text-amber-700 dark:text-amber-400">{{ t('usage.supplierCost.requestIPsIncomplete') }}</p>
          <p v-if="!provider.ips.length" class="mt-1 text-sm text-gray-500">{{ t('usage.supplierCost.requestIPsEmpty') }}</p>
          <ul v-else class="mt-2 flex flex-wrap gap-2"><li v-for="item in provider.ips" :key="item.ip" class="rounded bg-gray-100 px-3 py-1 text-sm dark:bg-gray-800"><span class="font-mono">{{ item.ip }}</span> <span class="text-gray-500">{{ t('usage.supplierCost.requestIPsRequests', { count: item.requests }) }}</span></li></ul>
        </template>
      </div>
    </template>
  </section>
</template>
<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { getUpstreamRequestIPs, type UpstreamIPReport } from '@/api/admin/upstreamRequestIPs'
import { useAppStore } from '@/stores/app'

const { t } = useI18n()
const app = useAppStore()
const report = ref<UpstreamIPReport | null>(null)
const loading = ref(false)
const load = async () => {
  loading.value = true
  report.value = null
  try { report.value = await getUpstreamRequestIPs() }
  catch { app.showError(t('usage.supplierCost.requestIPsFailed')) }
  finally { loading.value = false }
}
</script>
