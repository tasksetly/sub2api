<template>
  <span v-if="loading && !score" class="text-xs text-gray-400 dark:text-dark-500">…</span>
  <button
    v-else-if="score"
    type="button"
    class="inline-flex items-center gap-1 rounded-md px-2 py-1 text-xs font-medium transition-opacity hover:opacity-80"
    :class="badgeClass"
    :title="title"
    @click="emit('open')"
  >
    <span v-if="abnormal">{{ t('admin.smartRouting.abnormal') }}</span>
    <span v-else>{{ Math.round(score.score * 100) }}</span>
  </button>
  <button
    v-else
    type="button"
    class="text-sm text-gray-400 hover:text-gray-600 dark:text-dark-500 dark:hover:text-dark-300"
    @click="emit('open')"
  >
    {{ t('admin.smartRouting.notScored') }}
  </button>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AccountSmartScore } from '@/api/admin/smartRouting'
import { formatDateTime } from '@/utils/format'

const props = defineProps<{
  score: AccountSmartScore | null
  loading?: boolean
}>()

const emit = defineEmits<{ (e: 'open'): void }>()

const { t } = useI18n()

const abnormal = computed(() => {
  const until = props.score?.abnormal_until
  return !!until && new Date(until).getTime() > Date.now()
})

const badgeClass = computed(() => {
  if (abnormal.value) return 'bg-red-50 text-red-700 dark:bg-red-900/20 dark:text-red-300'
  const value = props.score?.score ?? 0
  if (value >= 0.75) return 'bg-emerald-50 text-emerald-700 dark:bg-emerald-900/20 dark:text-emerald-300'
  if (value >= 0.5) return 'bg-amber-50 text-amber-700 dark:bg-amber-900/20 dark:text-amber-300'
  return 'bg-red-50 text-red-700 dark:bg-red-900/20 dark:text-red-300'
})

const title = computed(() => {
  if (abnormal.value && props.score?.abnormal_until) {
    return t('admin.smartRouting.abnormalUntil', { time: formatDateTime(props.score.abnormal_until) })
  }
  return t('admin.smartRouting.column')
})
</script>
