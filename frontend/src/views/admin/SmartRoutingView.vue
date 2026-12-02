<template>
  <AppLayout>
    <div class="space-y-6">
      <div class="flex flex-col gap-4 lg:flex-row lg:items-center lg:justify-between">
        <div>
          <h1 class="text-2xl font-semibold text-gray-900 dark:text-white">{{ t('admin.smartRouting.title') }}</h1>
          <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('admin.smartRouting.description') }}</p>
        </div>
        <button type="button" class="btn btn-primary" :disabled="loading || saving" @click="save">
          {{ t('common.save') }}
        </button>
      </div>

      <div v-if="loading" class="flex items-center justify-center py-16">
        <div class="h-8 w-8 animate-spin rounded-full border-b-2 border-primary-600"></div>
      </div>

      <template v-else>
        <div class="card space-y-5 p-5">
          <div class="flex items-center justify-between gap-4">
            <div>
              <div class="font-medium text-gray-900 dark:text-white">{{ t('admin.smartRouting.config.enabled') }}</div>
              <p class="text-sm text-gray-500 dark:text-gray-400">{{ t('admin.smartRouting.config.enabledHint') }}</p>
            </div>
            <Toggle v-model="form.enabled" />
          </div>

          <div class="rounded-lg bg-amber-50 px-3 py-2 text-sm text-amber-800 dark:bg-amber-900/20 dark:text-amber-200">
            {{ t('admin.smartRouting.config.overrideNotice') }}
          </div>

          <div>
            <label class="input-label">{{ t('admin.smartRouting.config.groups') }}</label>
            <p class="mb-2 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.smartRouting.config.groupsHint') }}</p>
            <div class="mb-3 flex flex-col gap-2 sm:flex-row">
              <Select
                v-model="groupPlatform"
                :options="groupPlatformOptions"
                :aria-label="t('admin.smartRouting.config.platform')"
                class="sm:w-48"
              />
              <input
                v-model="groupSearch"
                type="search"
                class="input sm:flex-1"
                :placeholder="t('admin.groups.searchGroups')"
                :aria-label="t('admin.groups.searchGroups')"
              />
            </div>
            <div class="flex max-h-60 flex-wrap gap-2 overflow-auto">
              <label
                v-for="group in filteredGroups"
                :key="group.id"
                class="inline-flex cursor-pointer items-center gap-2 rounded-md border px-2 py-1 text-sm"
                :class="selectedGroups.has(group.id)
                  ? 'border-primary-500 bg-primary-50 text-primary-700 dark:bg-primary-900/20 dark:text-primary-300'
                  : 'border-gray-200 text-gray-700 dark:border-dark-600 dark:text-dark-200'"
              >
                <input type="checkbox" class="h-4 w-4 rounded border-gray-300 text-primary-600" :checked="selectedGroups.has(group.id)" @change="toggleGroup(group.id)" />
                <span>{{ group.name }}</span>
                <span class="text-xs text-gray-400">{{ group.platform }}</span>
              </label>
              <p v-if="filteredGroups.length === 0" class="py-2 text-sm text-gray-500 dark:text-gray-400">
                {{ t('admin.smartRouting.config.noMatchingGroups') }}
              </p>
            </div>
          </div>

          <div>
            <label class="input-label">{{ t('admin.smartRouting.config.selectionMode') }}</label>
            <div class="mt-1 grid grid-cols-1 gap-2 sm:grid-cols-2">
              <label
                v-for="mode in modes"
                :key="mode.value"
                class="flex cursor-pointer gap-2 rounded-lg border p-3"
                :class="form.selection_mode === mode.value ? 'border-primary-500' : 'border-gray-200 dark:border-dark-600'"
              >
                <input v-model="form.selection_mode" type="radio" :value="mode.value" class="mt-1" />
                <span>
                  <span class="block text-sm font-medium text-gray-900 dark:text-white">{{ mode.label }}</span>
                  <span class="block text-xs text-gray-500 dark:text-gray-400">{{ mode.hint }}</span>
                </span>
              </label>
            </div>
          </div>
        </div>

        <div class="card space-y-5 p-5">
          <h2 class="text-lg font-medium text-gray-900 dark:text-white">{{ t('admin.smartRouting.config.probeSection') }}</h2>

          <div>
            <label class="input-label">{{ t('admin.smartRouting.config.platformModels') }}</label>
            <p class="mb-2 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.smartRouting.config.platformModelsHint') }}</p>
            <div class="space-y-3">
              <div v-for="(row, index) in platformRows" :key="index" class="flex flex-col gap-2 sm:flex-row sm:items-start">
                <select v-model="row.platform" class="input sm:w-48">
                  <option value="">{{ t('admin.smartRouting.config.platform') }}</option>
                  <option v-for="opt in CONCRETE_PLATFORM_OPTIONS" :key="opt.value" :value="opt.value">{{ opt.label }}</option>
                </select>
                <textarea v-model="row.models" rows="3" class="input flex-1 font-mono text-xs" :placeholder="t('admin.smartRouting.config.models')" />
                <button type="button" class="btn btn-secondary" @click="platformRows.splice(index, 1)">{{ t('common.delete') }}</button>
              </div>
              <button type="button" class="btn btn-secondary" @click="platformRows.push({ platform: '', models: '' })">
                {{ t('admin.smartRouting.config.addPlatform') }}
              </button>
            </div>
          </div>

          <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
            <div>
              <label class="input-label">{{ t('admin.smartRouting.config.probePrompt') }}</label>
              <input v-model="form.probe_prompt" class="input" />
            </div>
            <div>
              <label class="input-label">{{ t('admin.smartRouting.config.probeExpectedAnswer') }}</label>
              <input v-model="form.probe_expected_answer" class="input" />
              <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.smartRouting.config.probeExpectedAnswerHint') }}</p>
            </div>
            <div v-for="field in probeNumberFields" :key="field.key">
              <label class="input-label">{{ field.label }}</label>
              <input v-model.number="form[field.key]" type="number" min="1" class="input" />
            </div>
          </div>
        </div>

        <div class="card space-y-5 p-5">
          <h2 class="text-lg font-medium text-gray-900 dark:text-white">{{ t('admin.smartRouting.config.scoreSection') }}</h2>
          <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
            <div>
              <label class="input-label">{{ t('admin.smartRouting.config.probeWeight') }}: {{ form.probe_weight.toFixed(2) }}</label>
              <input v-model.number="form.probe_weight" type="range" min="0" max="1" step="0.05" class="w-full" />
              <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.smartRouting.config.probeWeightHint') }}</p>
            </div>
            <div>
              <label class="input-label">{{ t('admin.smartRouting.config.costWeight') }}: {{ form.cost_weight.toFixed(2) }}</label>
              <input v-model.number="form.cost_weight" type="range" min="0" max="1" step="0.05" class="w-full" />
              <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.smartRouting.config.costWeightHint') }}</p>
            </div>
            <div v-if="form.selection_mode === 'weighted'">
              <label class="input-label">{{ t('admin.smartRouting.config.scoreExponent') }}</label>
              <input v-model.number="form.score_exponent" type="number" min="1" max="5" step="0.5" class="input" />
              <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.smartRouting.config.scoreExponentHint') }}</p>
            </div>
            <div v-for="field in scoreNumberFields" :key="field.key">
              <label class="input-label">{{ field.label }}</label>
              <input v-model.number="form[field.key]" type="number" min="1" class="input" />
            </div>
          </div>
        </div>
      </template>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Toggle from '@/components/common/Toggle.vue'
import Select from '@/components/common/Select.vue'
import { adminAPI } from '@/api/admin'
import type { SmartRoutingConfig } from '@/api/admin/smartRouting'
import { CONCRETE_PLATFORM_OPTIONS, GROUP_PLATFORM_OPTIONS } from '@/constants/platforms'
import { useAppStore } from '@/stores/app'
import type { AdminGroup } from '@/types'

type NumberKey =
  | 'probe_interval_minutes'
  | 'probe_concurrency'
  | 'probe_history_size'
  | 'failure_threshold'
  | 'retry_delay_seconds'
  | 'abnormal_minutes'
  | 'unsupported_model_ttl_hours'
  | 'live_window_minutes'
  | 'live_min_samples'

const { t } = useI18n()
const appStore = useAppStore()

const loading = ref(true)
const saving = ref(false)
const groups = ref<AdminGroup[]>([])
const groupPlatform = ref('')
const groupSearch = ref('')
const groupPlatformOptions = computed(() => [
  { value: '', label: t('admin.groups.allPlatforms') },
  ...GROUP_PLATFORM_OPTIONS
])
const filteredGroups = computed(() => {
  const query = groupSearch.value.trim().toLowerCase()
  return groups.value.filter(group =>
    (!groupPlatform.value || group.platform === groupPlatform.value) &&
    (!query || group.name.toLowerCase().includes(query))
  )
})
const platformRows = ref<{ platform: string; models: string }[]>([])

const form = reactive<SmartRoutingConfig>({
  enabled: false,
  group_ids: [],
  selection_mode: 'weighted',
  platform_models: {},
  probe_prompt: '',
  probe_expected_answer: '',
  probe_interval_minutes: 10,
  probe_concurrency: 4,
  probe_history_size: 10,
  failure_threshold: 2,
  retry_delay_seconds: 90,
  abnormal_minutes: 60,
  unsupported_model_ttl_hours: 24,
  probe_weight: 0.7,
  cost_weight: 0.3,
  score_exponent: 2,
  live_window_minutes: 30,
  live_min_samples: 20
})

const selectedGroups = computed(() => new Set(form.group_ids))

const toggleGroup = (id: number) => {
  form.group_ids = selectedGroups.value.has(id) ? form.group_ids.filter(g => g !== id) : [...form.group_ids, id]
}

const modes = computed(() => [
  { value: 'weighted', label: t('admin.smartRouting.config.modeWeighted'), hint: t('admin.smartRouting.config.modeWeightedHint') },
  { value: 'best', label: t('admin.smartRouting.config.modeBest'), hint: t('admin.smartRouting.config.modeBestHint') }
])

const probeNumberFields = computed<{ key: NumberKey; label: string }[]>(() => [
  { key: 'probe_interval_minutes', label: t('admin.smartRouting.config.probeInterval') },
  { key: 'probe_concurrency', label: t('admin.smartRouting.config.probeConcurrency') },
  { key: 'probe_history_size', label: t('admin.smartRouting.config.probeHistorySize') },
  { key: 'failure_threshold', label: t('admin.smartRouting.config.failureThreshold') },
  { key: 'retry_delay_seconds', label: t('admin.smartRouting.config.retryDelay') },
  { key: 'abnormal_minutes', label: t('admin.smartRouting.config.abnormalMinutes') },
  { key: 'unsupported_model_ttl_hours', label: t('admin.smartRouting.config.unsupportedTTL') }
])

const scoreNumberFields = computed<{ key: NumberKey; label: string }[]>(() => [
  { key: 'live_window_minutes', label: t('admin.smartRouting.config.liveWindow') },
  { key: 'live_min_samples', label: t('admin.smartRouting.config.liveMinSamples') }
])

const applyConfig = (cfg: SmartRoutingConfig) => {
  Object.assign(form, cfg, { group_ids: cfg.group_ids ?? [], platform_models: cfg.platform_models ?? {} })
  platformRows.value = Object.entries(form.platform_models).map(([platform, models]) => ({
    platform,
    models: models.join('\n')
  }))
}

const collectPlatformModels = (): Record<string, string[]> => {
  const out: Record<string, string[]> = {}
  for (const row of platformRows.value) {
    const platform = row.platform.trim()
    if (!platform) continue
    const models = row.models.split(/[\n,]/).map(m => m.trim()).filter(Boolean)
    if (models.length) out[platform] = [...(out[platform] ?? []), ...models]
  }
  return out
}

const load = async () => {
  loading.value = true
  try {
    const [cfg, groupList] = await Promise.all([adminAPI.smartRouting.getConfig(), adminAPI.groups.getAll()])
    groups.value = groupList ?? []
    applyConfig(cfg)
  } catch (error: any) {
    appStore.showError(error?.message || t('admin.smartRouting.config.loadFailed'))
  } finally {
    loading.value = false
  }
}

const save = async () => {
  saving.value = true
  try {
    const saved = await adminAPI.smartRouting.updateConfig({ ...form, platform_models: collectPlatformModels() })
    applyConfig(saved)
    appStore.showSuccess(t('admin.smartRouting.config.saved'))
  } catch (error: any) {
    appStore.showError(error?.message || String(error))
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>
