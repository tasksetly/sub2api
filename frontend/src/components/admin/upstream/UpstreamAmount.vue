<template>
  <span v-if="amount != null" class="whitespace-nowrap">
    ${{ formatCostFixed(amount * correction) }}{{ suffix }}
    <span v-if="correction !== 1" class="block text-xs font-normal text-gray-500 dark:text-gray-400">
      {{ t('admin.upstreamProviders.amountCorrectedFrom', { raw: `$${formatCostFixed(amount)}`, correction }) }}
    </span>
  </span>
  <span v-else class="text-gray-400">—</span>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { formatCostFixed } from '@/utils/format'

withDefaults(defineProps<{
  amount?: number | null
  // Only pass a correction for amounts in upstream units, not recorded or converted costs.
  correction?: number
  suffix?: string
}>(), { correction: 1, suffix: '' })

const { t } = useI18n()
</script>
