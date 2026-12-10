<template>
  <BaseDialog :show="show" :title="dialogTitle" width="wide" @close="emit('close')">
    <div class="space-y-5">
      <div v-if="abnormal" class="rounded-lg bg-red-50 px-3 py-2 text-sm text-red-700 dark:bg-red-900/20 dark:text-red-300">
        {{ t('admin.smartRouting.abnormalUntil', { time: formatDateTime(score?.abnormal_until) }) }}
      </div>

      <div v-if="score" class="grid grid-cols-2 gap-3 sm:grid-cols-4">
        <div v-for="item in summary" :key="item.label" class="rounded-lg bg-gray-50 px-3 py-2 dark:bg-dark-700">
          <div class="text-xs text-gray-500 dark:text-dark-400">{{ item.label }}</div>
          <div class="text-lg font-semibold text-gray-900 dark:text-white">{{ item.value }}</div>
        </div>
      </div>
      <p v-else class="text-sm text-gray-500 dark:text-dark-400">{{ t('admin.smartRouting.notScored') }}</p>

      <dl v-if="score" class="grid grid-cols-1 gap-x-6 gap-y-2 text-sm sm:grid-cols-2">
        <div v-for="item in details" :key="item.label" class="flex justify-between gap-3">
          <dt class="text-gray-500 dark:text-dark-400">{{ item.label }}</dt>
          <dd class="break-all text-right text-gray-900 dark:text-white">{{ item.value }}</dd>
        </div>
      </dl>
      <div v-if="score?.last_error" class="text-sm">
        <div class="text-gray-500 dark:text-dark-400">{{ t('admin.smartRouting.detail.lastError') }}</div>
        <pre class="mt-1 whitespace-pre-wrap break-all rounded bg-gray-50 p-2 text-xs text-gray-700 dark:bg-dark-700 dark:text-dark-200">{{ score.last_error }}</pre>
      </div>

      <div>
        <h4 class="mb-2 text-sm font-medium text-gray-900 dark:text-white">{{ t('admin.smartRouting.probeHistory') }}</h4>
        <div v-if="historyLoading" class="text-sm text-gray-400">…</div>
        <p v-else-if="history.length === 0" class="text-sm text-gray-500 dark:text-dark-400">{{ t('admin.smartRouting.noProbeHistory') }}</p>
        <div v-else class="max-h-72 overflow-auto">
          <table class="w-full text-left text-xs">
            <thead class="text-gray-500 dark:text-dark-400">
              <tr>
                <th class="py-1 pr-2">{{ t('admin.smartRouting.probeTable.time') }}</th>
                <th class="py-1 pr-2">{{ t('admin.smartRouting.probeTable.result') }}</th>
                <th class="py-1 pr-2">{{ t('admin.smartRouting.probeTable.model') }}</th>
                <th class="py-1 pr-2">{{ t('admin.smartRouting.probeTable.latency') }}</th>
                <th class="py-1">{{ t('admin.smartRouting.probeTable.attempts') }}</th>
              </tr>
            </thead>
            <tbody class="text-gray-800 dark:text-dark-200">
              <tr v-for="row in history" :key="row.id" class="border-t border-gray-100 align-top dark:border-dark-700">
                <td class="whitespace-nowrap py-1 pr-2">{{ formatDateTime(row.created_at) }}</td>
                <td class="py-1 pr-2" :class="row.success ? 'text-emerald-600' : 'text-red-600'">
                  {{ row.success ? t('admin.smartRouting.outcome.success') : t('admin.smartRouting.outcome.failed') }}
                </td>
                <td class="py-1 pr-2">{{ row.model || '-' }}</td>
                <td class="py-1 pr-2">{{ formatMs(row.attempts?.find(a => a.outcome === 'success')?.first_token_ms) }}</td>
                <td class="py-1">
                  <div v-for="(a, i) in row.attempts" :key="i" :title="a.error || ''">
                    {{ a.model || '(default)' }}: {{ t(`admin.smartRouting.outcome.${a.outcome}`) }}<span v-if="a.error_code"> ({{ a.error_code }})</span>
                  </div>
                  <div v-if="!row.success && row.error_message" class="break-all text-gray-500 dark:text-dark-400">{{ row.error_message }}</div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>
    <template #footer>
      <div class="flex justify-end gap-2">
        <button type="button" class="btn btn-secondary" @click="emit('close')">{{ t('common.close') }}</button>
        <button type="button" class="btn btn-primary" :disabled="probing || !account" @click="handleProbe">
          {{ t('admin.smartRouting.probeNow') }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { smartRoutingAPI, type AccountSmartScore, type SmartProbeResult } from '@/api/admin/smartRouting'
import { useAppStore } from '@/stores/app'
import { formatDateTime } from '@/utils/format'
import type { Account } from '@/types'

const props = defineProps<{
  show: boolean
  account: Account | null
  score: AccountSmartScore | null
}>()

const emit = defineEmits<{ (e: 'close'): void; (e: 'probed'): void }>()

const { t } = useI18n()
const appStore = useAppStore()

const history = ref<SmartProbeResult[]>([])
const historyLoading = ref(false)
const probing = ref(false)

const dialogTitle = computed(() => `${t('admin.smartRouting.column')} · ${props.account?.name ?? ''}`)

const abnormal = computed(() => {
  const until = props.score?.abnormal_until
  return !!until && new Date(until).getTime() > Date.now()
})

const pct = (v: number | null | undefined) => (v == null ? '-' : `${Math.round(v * 100)}`)
const pct1 = (v: number | null | undefined) => (v == null ? '-' : `${(v * 100).toFixed(1)}%`)
const formatMs = (v: number | null | undefined) => {
  if (v == null || !Number.isFinite(v) || v <= 0) return '-'
  return v < 1000 ? `${Math.round(v)} ms` : `${(v / 1000).toFixed(2)} s`
}

const summary = computed(() => {
  const s = props.score
  if (!s) return []
  return [
    { label: t('admin.smartRouting.detail.total'), value: abnormal.value ? '0' : pct(s.score) },
    { label: t('admin.smartRouting.detail.probe'), value: pct(s.probe_score) },
    {
      label: t('admin.smartRouting.detail.live'),
      value: s.live_score == null ? t('admin.smartRouting.detail.insufficientSamples') : pct(s.live_score)
    },
    { label: t('admin.smartRouting.detail.cost'), value: pct(s.cost_score) }
  ]
})

const details = computed(() => {
  const s = props.score
  if (!s) return []
  const unsupported = Object.entries(s.unsupported_models ?? {})
    .filter(([, until]) => new Date(until).getTime() > Date.now())
    .map(([model]) => model)
  return [
    { label: t('admin.smartRouting.detail.probeWeight'), value: pct1(s.probe_weight) },
    { label: t('admin.smartRouting.detail.probeSuccessRate'), value: pct1(s.probe_success_rate) },
    { label: t('admin.smartRouting.detail.probeLatency'), value: formatMs(s.probe_latency_ms) },
    { label: t('admin.smartRouting.detail.probeModel'), value: s.probe_model || '-' },
    { label: t('admin.smartRouting.detail.probeSamples'), value: String(s.probe_samples) },
    { label: t('admin.smartRouting.detail.liveRequests'), value: `${s.live_requests} (${s.live_errors})` },
    { label: t('admin.smartRouting.detail.liveErrorRate'), value: pct1(s.live_error_rate) },
    { label: t('admin.smartRouting.detail.liveTTFT'), value: formatMs(s.live_ttft_ms) },
    { label: t('admin.smartRouting.detail.costRate'), value: s.cost_rate == null ? '-' : String(s.cost_rate) },
    { label: t('admin.smartRouting.detail.unsupportedModels'), value: unsupported.length ? unsupported.join(', ') : '-' },
    { label: t('admin.smartRouting.detail.consecutiveFailures'), value: String(s.consecutive_failures) },
    { label: t('admin.smartRouting.detail.lastProbeAt'), value: s.last_probe_at ? formatDateTime(s.last_probe_at) : '-' },
    { label: t('admin.smartRouting.detail.nextProbeAt'), value: s.next_probe_at ? formatDateTime(s.next_probe_at) : '-' },
    { label: t('admin.smartRouting.detail.scoredAt'), value: s.scored_at ? formatDateTime(s.scored_at) : '-' }
  ]
})

const loadHistory = async () => {
  if (!props.account) return
  historyLoading.value = true
  try {
    history.value = await smartRoutingAPI.listProbeResults(props.account.id)
  } catch (error) {
    console.error('Failed to load smart routing probe history:', error)
    history.value = []
  } finally {
    historyLoading.value = false
  }
}

const handleProbe = async () => {
  if (!props.account) return
  probing.value = true
  try {
    await smartRoutingAPI.probeNow(props.account.id)
    appStore.showSuccess(t('admin.smartRouting.probeQueued'))
    emit('probed')
  } catch (error: any) {
    appStore.showError(error?.message || String(error))
  } finally {
    probing.value = false
  }
}

watch(
  () => [props.show, props.account?.id],
  ([visible]) => {
    if (visible) void loadHistory()
    else history.value = []
  },
  { immediate: true }
)
</script>
