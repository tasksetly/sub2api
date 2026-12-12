<template>
  <section class="space-y-5 border-b border-gray-200 py-6 dark:border-dark-700">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <h2 class="text-lg font-semibold text-gray-900 dark:text-white">{{ t('admin.settings.smtpPool.title') }}</h2>
      <button type="button" class="btn btn-secondary btn-sm" :disabled="busy" @click="refresh">
        <Icon name="refresh" size="sm" :class="{ 'animate-spin': loading }" />
        {{ t('common.refresh') }}
      </button>
    </div>
    <p v-if="errorMessage" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ errorMessage }}</p>
    <div v-if="conflict" role="alert" class="flex flex-wrap items-center gap-3 text-sm text-amber-700 dark:text-amber-400">
      <span>{{ t('admin.settings.smtpPool.conflict') }}</span>
      <button type="button" class="btn btn-secondary btn-sm" :disabled="busy" @click="loadSettings">{{ t('admin.settings.smtpPool.reload') }}</button>
    </div>
    <fieldset ref="fields" :disabled="busy || !loaded" class="min-w-0 space-y-5" @keydown.enter="handleEnter">
      <label class="flex items-center justify-between gap-4 text-sm text-gray-900 dark:text-white">
        {{ t('admin.settings.smtpPool.enabled') }}
        <Toggle v-model="enabled" :aria-label="t('admin.settings.smtpPool.enabled')" />
      </label>
      <p class="text-sm text-gray-500 dark:text-gray-400">{{ t('admin.settings.smtpPool.usagePolicy', { timezone: poolTimezone }) }}</p>
      <div v-for="(provider, index) in providers" :key="provider.draftKey" class="space-y-4 border-t border-gray-200 pt-5 dark:border-dark-700">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <span class="min-w-0 break-all text-sm font-medium text-gray-900 dark:text-white">{{ provider.name || t('admin.settings.smtpPool.providerNumber', { number: index + 1 }) }}</span>
          <div class="flex items-center gap-3">
            <span class="text-sm tabular-nums" :class="quotaFull(provider) ? 'text-amber-700 dark:text-amber-400' : 'text-gray-500 dark:text-gray-400'">
              {{ t('admin.settings.smtpPool.today') }} {{ provider.sent_today }} / {{ provider.daily_limit || t('admin.settings.smtpPool.unlimited') }}
            </span>
            <Toggle v-model="provider.enabled" :aria-label="t('admin.settings.smtpPool.providerEnabled')" />
            <button type="button" class="btn btn-ghost btn-sm" :aria-label="t('common.delete')" :title="t('common.delete')" @click="providers.splice(index, 1)">
              <Icon name="trash" size="sm" />
            </button>
          </div>
        </div>
        <div class="grid min-w-0 gap-4 md:grid-cols-2">
          <label class="min-w-0">
            <span class="input-label">{{ t('admin.settings.smtpPool.name') }}</span>
            <input v-model="provider.name" class="input" required maxlength="100" autocomplete="off" />
          </label>
          <label class="min-w-0">
            <span class="input-label">{{ t('admin.settings.smtpPool.dailyLimit') }}</span>
            <input v-model.number="provider.daily_limit" class="input" type="number" required min="0" max="1000000000" step="1" />
          </label>
          <label class="min-w-0">
            <span class="input-label">{{ t('admin.settings.smtp.host') }}</span>
            <input v-model="provider.host" class="input" required maxlength="253" :placeholder="t('admin.settings.smtp.hostPlaceholder')" autocomplete="off" />
          </label>
          <label class="min-w-0">
            <span class="input-label">{{ t('admin.settings.smtp.port') }}</span>
            <input v-model.number="provider.port" class="input" type="number" required min="1" max="65535" step="1" />
          </label>
          <label class="min-w-0">
            <span class="input-label">{{ t('admin.settings.smtp.username') }}</span>
            <input v-model="provider.username" class="input" maxlength="320" autocomplete="off" />
          </label>
          <label class="min-w-0">
            <span class="input-label">{{ t('admin.settings.smtp.password') }}</span>
            <input v-model="provider.password" class="input" type="password" maxlength="4096" autocomplete="new-password" :placeholder="provider.password_configured ? t('admin.settings.smtp.passwordConfiguredHint') : t('admin.settings.smtp.passwordPlaceholder')" />
          </label>
          <label class="min-w-0">
            <span class="input-label">{{ t('admin.settings.smtp.fromEmail') }}</span>
            <input v-model="provider.from_email" class="input" type="email" required maxlength="320" autocomplete="off" />
          </label>
          <label class="min-w-0">
            <span class="input-label">{{ t('admin.settings.smtp.fromName') }}</span>
            <input v-model="provider.from_name" class="input" maxlength="200" autocomplete="off" />
          </label>
        </div>
        <div class="flex flex-wrap items-center justify-between gap-3">
          <label class="flex items-center gap-3 text-sm text-gray-900 dark:text-white">
            <Toggle v-model="provider.use_tls" :aria-label="t('admin.settings.smtp.useTls')" />
            {{ t('admin.settings.smtp.useTls') }}
          </label>
          <div class="flex flex-wrap gap-2">
            <button type="button" class="btn btn-secondary btn-sm" :disabled="dirty || !provider.id" @click="test(provider, false)">
              <Icon name="link" size="sm" />{{ t('admin.settings.smtp.testConnection') }}
            </button>
            <button type="button" class="btn btn-secondary btn-sm" :disabled="dirty || !provider.id || !provider.enabled || quotaFull(provider)" @click="test(provider, true)">
              <Icon name="mail" size="sm" />{{ t('admin.settings.testEmail.sendTestEmail') }}
            </button>
          </div>
        </div>
      </div>
      <div class="flex flex-wrap gap-3">
        <button type="button" class="btn btn-secondary" :disabled="providers.length >= 50" @click="addProvider">
          <Icon name="plus" size="sm" />{{ t('admin.settings.smtpPool.add') }}
        </button>
        <button type="button" data-testid="smtp-pool-save" class="btn btn-primary" :disabled="!dirty || conflict || (enabled && providers.length === 0)" @click="save">
          {{ saving ? t('common.saving') : t('admin.settings.smtpPool.save') }}
        </button>
      </div>
      <label class="block max-w-lg">
        <span class="input-label">{{ t('admin.settings.testEmail.recipientEmail') }}</span>
        <input ref="recipientInput" v-model="recipient" class="input" type="email" maxlength="320" :placeholder="t('admin.settings.testEmail.recipientEmailPlaceholder')" autocomplete="off" />
      </label>
    </fieldset>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { getSMTPPool, updateSMTPPool, testSMTPProvider, type SMTPPoolSettings, type SMTPProviderSettings } from '@/api/admin/settings'
import Icon from '@/components/icons/Icon.vue'
import Toggle from '@/components/common/Toggle.vue'
import { useAppStore } from '@/stores/app'
import { extractApiErrorCode, extractApiErrorMessage } from '@/utils/apiError'

type ProviderDraft = SMTPProviderSettings & { draftKey: string }
const emit = defineEmits<{ 'update:enabled': [value: boolean] }>()
const { t } = useI18n()
const appStore = useAppStore()
const enabled = ref(false)
const version = ref('')
const poolTimezone = ref('')
const providers = ref<ProviderDraft[]>([])
const recipient = ref('')
const recipientInput = ref<HTMLInputElement | null>(null)
const fields = ref<HTMLFieldSetElement | null>(null)
const loading = ref(false)
const saving = ref(false)
const testing = ref(false)
const loaded = ref(false)
const conflict = ref(false)
const errorMessage = ref('')
const snapshot = ref('')
let draftSequence = 0
const busy = computed(() => loading.value || saving.value || testing.value)
const configuration = computed(() => ({
  enabled: enabled.value,
  providers: providers.value.map(provider => ({
    id: provider.id,
    name: provider.name,
    host: provider.host,
    port: provider.port,
    username: provider.username,
    password: provider.password,
    from_email: provider.from_email,
    from_name: provider.from_name,
    use_tls: provider.use_tls,
    enabled: provider.enabled,
    daily_limit: provider.daily_limit
  }))
}))
const dirty = computed(() => JSON.stringify(configuration.value) !== snapshot.value)

function apply(settings: SMTPPoolSettings) {
  enabled.value = settings.enabled
  version.value = settings.version
  poolTimezone.value = settings.timezone
  providers.value = settings.providers.map(provider => ({ ...provider, password: '', draftKey: provider.id }))
  snapshot.value = JSON.stringify(configuration.value)
  conflict.value = false
  loaded.value = true
  emit('update:enabled', settings.enabled)
}

async function loadSettings() {
  if (busy.value) return
  loading.value = true
  errorMessage.value = ''
  try {
    apply(await getSMTPPool())
  } catch (error) {
    errorMessage.value = extractApiErrorMessage(error, t('admin.settings.smtpPool.loadFailed'))
  } finally {
    loading.value = false
  }
}

function updateUsage(settings: SMTPPoolSettings) {
  conflict.value = settings.version !== version.value
  poolTimezone.value = settings.timezone
  for (const provider of providers.value) {
    const saved = settings.providers.find(item => item.id === provider.id)
    if (saved) provider.sent_today = saved.sent_today
  }
}

async function refresh() {
  if (!loaded.value) return loadSettings()
  if (busy.value) return
  loading.value = true
  errorMessage.value = ''
  try {
    updateUsage(await getSMTPPool())
  } catch (error) {
    errorMessage.value = extractApiErrorMessage(error, t('admin.settings.smtpPool.loadFailed'))
  } finally {
    loading.value = false
  }
}

function addProvider() {
  providers.value.push({ id: '', draftKey: `draft-${++draftSequence}`, name: '', host: '', port: 587, username: '', password: '', from_email: '', from_name: '', use_tls: true, enabled: true, daily_limit: 100, sent_today: 0, password_configured: false })
}

function quotaFull(provider: SMTPProviderSettings) {
  return provider.daily_limit > 0 && provider.sent_today >= provider.daily_limit
}

async function save() {
  if (busy.value || !loaded.value || !dirty.value || conflict.value) return
  const inputs = fields.value?.querySelectorAll<HTMLInputElement>('input') ?? []
  if (Array.from(inputs).some(input => input !== recipientInput.value && !input.reportValidity())) return
  saving.value = true
  errorMessage.value = ''
  try {
    apply(await updateSMTPPool({ ...configuration.value, version: version.value }))
    appStore.showSuccess(t('common.saved'))
  } catch (error) {
    errorMessage.value = extractApiErrorMessage(error, t('admin.settings.smtpPool.saveFailed'))
    if (extractApiErrorCode(error) === 'SMTP_POOL_CONFLICT' || (error as { status?: number }).status === 409) conflict.value = true
  } finally {
    saving.value = false
  }
}

function handleEnter(event: KeyboardEvent) {
  if (!(event.target instanceof HTMLInputElement)) return
  event.preventDefault()
  if (event.target !== recipientInput.value) void save()
}

async function test(provider: ProviderDraft, sendEmail: boolean) {
  if (busy.value || dirty.value || !provider.id) return
  if (sendEmail && (!recipient.value.trim() || !recipientInput.value?.reportValidity())) {
    appStore.showError(t('admin.settings.testEmail.enterRecipientHint'))
    return
  }
  testing.value = true
  try {
    await testSMTPProvider(provider.id, sendEmail ? recipient.value.trim() : undefined)
    appStore.showSuccess(t(sendEmail ? 'admin.settings.testEmailSent' : 'admin.settings.smtpConnectionSuccess'))
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('admin.settings.smtpPool.testFailed')))
  } finally {
    try {
      updateUsage(await getSMTPPool())
    } catch (error) {
      errorMessage.value = extractApiErrorMessage(error, t('admin.settings.smtpPool.loadFailed'))
    }
    testing.value = false
  }
}

onMounted(loadSettings)
</script>
