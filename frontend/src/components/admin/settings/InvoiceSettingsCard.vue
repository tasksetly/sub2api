<template>
  <section class="card" aria-labelledby="invoice-settings-title">
    <div class="flex flex-wrap items-center justify-between gap-3 border-b border-gray-100 px-4 py-3 dark:border-dark-700">
      <div>
        <h2 id="invoice-settings-title" class="text-base font-semibold text-gray-900 dark:text-white">
          {{ t('admin.settings.payment.invoice.title') }}
        </h2>
        <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
          {{ t('admin.settings.payment.invoice.description') }}
        </p>
      </div>
      <button v-if="current" type="button" class="btn btn-primary btn-sm" :disabled="saving || !dirty" @click="save">
        {{ saving ? t('common.saving') : t('admin.settings.payment.invoice.save') }}
      </button>
    </div>

    <div class="p-4">
      <p v-if="loading" role="status" class="text-sm text-gray-500 dark:text-gray-400">{{ t('common.loading') }}</p>
      <div v-else-if="!current" class="flex items-center gap-3">
        <p role="alert" class="text-sm text-red-600 dark:text-red-400">{{ t('admin.settings.payment.invoice.loadError') }}</p>
        <button type="button" class="btn btn-secondary btn-sm" @click="load">{{ t('admin.settings.payment.invoice.retry') }}</button>
      </div>
      <fieldset v-else class="grid grid-cols-1 gap-4 sm:grid-cols-2" :disabled="saving" @keydown.enter.prevent="save">
        <label class="block sm:col-span-2">
          <span class="input-label">{{ t('admin.settings.payment.invoice.baseURL') }}</span>
          <input v-model.trim="baseURL" type="url" class="input" maxlength="2048" placeholder="https://agent-qq.com" />
        </label>
        <label class="block">
          <span class="input-label">{{ t('admin.settings.payment.invoice.keyID') }}</span>
          <input v-model.trim="keyID" type="text" class="input" maxlength="1024" autocomplete="off" />
        </label>
        <label class="block">
          <span class="input-label">{{ t('admin.settings.payment.invoice.secret') }}</span>
          <input v-model="secret" type="password" class="input" maxlength="4096" autocomplete="new-password"
            :placeholder="current.api_configured ? t('admin.settings.payment.invoice.secretConfigured') : undefined" />
        </label>
        <p class="text-xs text-gray-500 dark:text-gray-400 sm:col-span-2">{{ t('admin.settings.payment.invoice.credentialsHint') }}</p>
        <div class="space-y-2 sm:col-span-2">
          <label class="block">
            <span class="input-label">{{ t('admin.settings.payment.invoice.webhookSecret') }}</span>
            <input v-model="webhookSecret" type="password" class="input" maxlength="4096" autocomplete="new-password"
              :disabled="clearWebhookSecret"
              :placeholder="current.webhook_secret_configured ? t('admin.settings.payment.invoice.secretConfigured') : undefined" />
          </label>
          <label v-if="current.webhook_secret_configured" class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
            <input v-model="clearWebhookSecret" type="checkbox" class="rounded" />
            {{ t('admin.settings.payment.invoice.clearWebhookSecret') }}
          </label>
          <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.settings.payment.invoice.webhookHint') }}</p>
          <code class="break-all text-xs text-gray-700 dark:text-gray-300">/api/v1/payment/webhook/invoice</code>
        </div>
      </fieldset>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminPaymentAPI, type AdminInvoiceSettings, type UpdateInvoiceSettingsRequest } from '@/api/admin/payment'
import { useAppStore } from '@/stores/app'
import { extractI18nErrorMessage } from '@/utils/apiError'

const { t } = useI18n()
const appStore = useAppStore()
const current = ref<AdminInvoiceSettings | null>(null)
const loading = ref(true)
const saving = ref(false)
const baseURL = ref('')
const keyID = ref('')
const secret = ref('')
const webhookSecret = ref('')
const clearWebhookSecret = ref(false)

const apiChanged = computed(() => current.value !== null && (
  baseURL.value !== current.value.base_url || keyID.value !== current.value.key_id || secret.value !== ''
))
const dirty = computed(() => apiChanged.value || webhookSecret.value !== '' || clearWebhookSecret.value)

function applySettings(settings: AdminInvoiceSettings) {
  current.value = settings
  baseURL.value = settings.base_url
  keyID.value = settings.key_id
  secret.value = ''
  webhookSecret.value = ''
  clearWebhookSecret.value = false
}

async function load() {
  loading.value = true
  try {
    applySettings((await adminPaymentAPI.getInvoiceSettings()).data)
  } catch {
    current.value = null
  } finally {
    loading.value = false
  }
}

async function save() {
  if (!current.value || !dirty.value || saving.value) return
  const payload: UpdateInvoiceSettingsRequest = {}
  if (apiChanged.value) {
    payload.base_url = baseURL.value
    payload.key_id = keyID.value
    if (secret.value !== '') payload.secret = secret.value
  }
  if (clearWebhookSecret.value) payload.webhook_secret = ''
  else if (webhookSecret.value !== '') payload.webhook_secret = webhookSecret.value

  saving.value = true
  try {
    applySettings((await adminPaymentAPI.updateInvoiceSettings(payload)).data)
    appStore.showSuccess(t('admin.settings.payment.invoice.saved'))
  } catch (err: unknown) {
    appStore.showError(extractI18nErrorMessage(err, t, 'admin.settings.payment.invoice.errors', t('admin.settings.payment.invoice.saveError')))
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>
