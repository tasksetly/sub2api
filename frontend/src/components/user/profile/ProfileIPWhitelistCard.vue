<template>
  <div class="card">
    <div class="border-b border-gray-100 px-6 py-4 dark:border-dark-700">
      <h2 class="text-lg font-medium text-gray-900 dark:text-white">
        {{ t('profile.ipWhitelist.title') }}
      </h2>
      <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
        {{ t('profile.ipWhitelist.description') }}
      </p>
    </div>
    <div class="space-y-4 px-6 py-6">
      <div v-if="loading" class="flex items-center justify-center py-6">
        <div class="h-8 w-8 animate-spin rounded-full border-b-2 border-primary-500"></div>
      </div>

      <template v-else>
        <p v-if="loadError" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ loadError }}</p>

        <label class="flex items-center justify-between gap-4 text-sm text-gray-900 dark:text-white">
          {{ t('profile.ipWhitelist.enabled') }}
          <Toggle v-model="enabled" :aria-label="t('profile.ipWhitelist.enabled')" />
        </label>

        <div>
          <label for="profile-ip-whitelist-rules" class="input-label">{{ t('profile.ipWhitelist.rules') }}</label>
          <textarea
            id="profile-ip-whitelist-rules"
            v-model="rulesText"
            rows="4"
            class="input font-mono"
            :placeholder="t('profile.ipWhitelist.rulesPlaceholder')"
            spellcheck="false"
          />
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('profile.ipWhitelist.rulesHint') }}</p>
        </div>

        <div class="flex flex-wrap items-center gap-3 text-sm">
          <span class="text-gray-500 dark:text-gray-400">{{ t('profile.ipWhitelist.currentIP') }}:</span>
          <code class="break-all font-mono text-gray-900 dark:text-white">{{ currentIP || '—' }}</code>
          <button
            v-if="currentIP && !currentIPCovered"
            type="button"
            class="btn btn-ghost text-xs"
            @click="addCurrentIP"
          >
            {{ t('profile.ipWhitelist.addCurrentIP') }}
          </button>
        </div>

        <p class="text-xs text-amber-700 dark:text-amber-400">{{ t('profile.ipWhitelist.lockoutWarning') }}</p>
        <p v-if="formError" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ formError }}</p>

        <button type="button" class="btn btn-primary" :disabled="!canSave" @click="save">
          {{ saving ? t('common.saving') : t('common.save') }}
        </button>
      </template>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Toggle from '@/components/common/Toggle.vue'
import { useAppStore } from '@/stores/app'
import { extractApiErrorCode, extractApiErrorMessage } from '@/utils/apiError'
import {
  getJWTIPWhitelist,
  updateJWTIPWhitelist,
  type JWTIPWhitelist,
} from '@/api/user'

const { t } = useI18n()
const appStore = useAppStore()

const saved = ref<JWTIPWhitelist | null>(null)
const enabled = ref(false)
const rulesText = ref('')
const currentIP = ref('')
const loading = ref(false)
const saving = ref(false)
const loadError = ref('')
const formError = ref('')

const rules = computed(() =>
  rulesText.value
    .split(/[\s,]+/)
    .map((rule) => rule.trim())
    .filter(Boolean)
)
const rulesDirty = computed(() => {
  if (!saved.value) return false
  return rules.value.join(',') !== saved.value.rules.join(',')
})
const dirty = computed(() => !!saved.value && (enabled.value !== saved.value.enabled || rulesDirty.value))
const canSave = computed(() => !!saved.value && !saving.value && dirty.value && (!enabled.value || rules.value.length > 0))
// 简单判断当前 IP 是否已被某条规则覆盖（仅用于决定是否展示“加入当前 IP”按钮）
const currentIPCovered = computed(() => !!currentIP.value && rules.value.includes(currentIP.value))

function apply(value: JWTIPWhitelist) {
  saved.value = value
  enabled.value = value.enabled
  rulesText.value = value.rules.join('\n')
  if (value.current_ip) {
    currentIP.value = value.current_ip
  }
  formError.value = ''
}

function addCurrentIP() {
  if (!currentIP.value || currentIPCovered.value) return
  const lines = rulesText.value.trim()
  rulesText.value = lines ? `${lines}\n${currentIP.value}` : currentIP.value
}

async function load() {
  if (loading.value) return
  loading.value = true
  loadError.value = ''
  try {
    apply(await getJWTIPWhitelist())
  } catch (error) {
    loadError.value = extractApiErrorMessage(error, t('profile.ipWhitelist.loadFailed'))
  } finally {
    loading.value = false
  }
}

async function save() {
  if (!canSave.value) return
  saving.value = true
  formError.value = ''
  try {
    apply(await updateJWTIPWhitelist({ enabled: enabled.value, rules: rules.value }))
    appStore.showSuccess(t('profile.ipWhitelist.saved'))
  } catch (error) {
    const code = extractApiErrorCode(error)
    if (code === 'IP_WHITELIST_LOCKS_OUT_CURRENT_IP') {
      formError.value = t('profile.ipWhitelist.lockoutRejected')
    } else if (code === 'IP_WHITELIST_INVALID' || code === 'IP_WHITELIST_TOO_MANY') {
      formError.value = t('profile.ipWhitelist.invalidRules')
    } else {
      formError.value = extractApiErrorMessage(error, t('profile.ipWhitelist.saveFailed'))
    }
  } finally {
    saving.value = false
  }
}

onMounted(() => {
  void load()
})
</script>
