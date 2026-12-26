<template>
  <AppLayout>
    <div class="space-y-4">
      <h1 class="text-2xl font-semibold text-gray-900 dark:text-white">{{ t('nav.invoices') }}</h1>
      <InvoiceApplicationPanel />
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import InvoiceApplicationPanel from '@/components/payment/InvoiceApplicationPanel.vue'

const { t } = useI18n()
</script>
