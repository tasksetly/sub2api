<template>
  <div class="space-y-2 rounded-lg border border-gray-200 p-3 dark:border-dark-500">
    <p
      class="text-sm font-medium"
      :class="result.inflated ? 'text-red-600 dark:text-red-400' : 'text-green-700 dark:text-green-400'"
      role="status"
    >
      {{ t(result.inflated ? 'admin.accounts.contextTest.inflated' : 'admin.accounts.contextTest.passed') }}
    </p>
    <p class="break-all text-xs text-gray-500 dark:text-gray-400">{{ result.model }}</p>
    <dl class="grid grid-cols-2 gap-3 text-sm">
      <div>
        <dt class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.accounts.contextTest.estimatedTokens') }}</dt>
        <dd class="font-mono text-gray-900 dark:text-gray-100">{{ result.estimated_input_tokens.toLocaleString() }}</dd>
      </div>
      <div>
        <dt class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.accounts.contextTest.reportedTokens') }}</dt>
        <dd class="font-mono text-gray-900 dark:text-gray-100">{{ result.reported_input_tokens.toLocaleString() }}</dd>
      </div>
      <div>
        <dt class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.accounts.contextTest.ratio') }}</dt>
        <dd class="font-mono text-gray-900 dark:text-gray-100">{{ result.ratio.toFixed(3) }}×</dd>
      </div>
      <div>
        <dt class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.accounts.contextTest.inflation') }}</dt>
        <dd class="font-mono text-gray-900 dark:text-gray-100">{{ result.inflation_percent.toFixed(2) }}%</dd>
      </div>
    </dl>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { AccountContextTestResult } from '@/types/accountTest'

defineProps<{ result: AccountContextTestResult }>()
const { t } = useI18n()
</script>
