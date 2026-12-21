<template>
  <BaseDialog
    :show="show"
    :title="t('keys.workBuddy.title')"
    width="wide"
    @close="emit('close')"
  >
    <div class="space-y-4">
      <p class="text-sm text-gray-600 dark:text-gray-400">
        {{ t('keys.workBuddy.description') }}
      </p>

      <div
        v-if="loading"
        class="flex items-center justify-center gap-2 rounded-lg border border-gray-200 px-4 py-8 text-sm text-gray-500 dark:border-dark-700 dark:text-gray-400"
      >
        <Icon name="refresh" size="sm" class="animate-spin" />
        {{ t('keys.workBuddy.loading') }}
      </div>

      <div
        v-else-if="errorMessage"
        class="flex flex-col items-center gap-3 rounded-lg border border-red-200 bg-red-50 px-4 py-6 text-center text-sm text-red-700 dark:border-red-900 dark:bg-red-900/20 dark:text-red-300"
      >
        <span>{{ t('keys.workBuddy.loadError') }}</span>
        <button type="button" class="btn btn-secondary btn-sm" @click="loadModels">
          {{ t('keys.workBuddy.retry') }}
        </button>
      </div>

      <div
        v-else-if="models.length === 0"
        class="rounded-lg border border-gray-200 px-4 py-8 text-center text-sm text-gray-500 dark:border-dark-700 dark:text-gray-400"
      >
        {{ t('keys.workBuddy.empty') }}
      </div>

      <template v-else>
        <div class="flex flex-wrap items-center justify-between gap-2">
          <span class="text-sm text-gray-600 dark:text-gray-400">
            {{ t('keys.workBuddy.selectedCount', { count: selectedIds.length, total: models.length }) }}
          </span>
          <div class="flex items-center gap-2">
            <button
              type="button"
              class="btn btn-secondary btn-sm"
              @click="selectAll"
            >
              {{ t('keys.workBuddy.selectAll') }}
            </button>
            <button
              type="button"
              class="btn btn-secondary btn-sm"
              :disabled="selectedIds.length === 0"
              @click="clearSelection"
            >
              {{ t('keys.workBuddy.deselectAll') }}
            </button>
          </div>
        </div>

        <div class="max-h-64 overflow-y-auto rounded-lg border border-gray-200 p-1 dark:border-dark-700">
          <label
            v-for="model in models"
            :key="model.id"
            class="flex cursor-pointer items-start gap-3 rounded-md px-3 py-2 hover:bg-gray-50 dark:hover:bg-dark-700"
          >
            <input
              type="checkbox"
              class="mt-0.5 h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500 dark:border-dark-500 dark:bg-dark-700"
              :value="model.id"
              :checked="selectedIds.includes(model.id)"
              @change="toggleModel(model.id)"
            />
            <span class="min-w-0">
              <span class="block truncate text-sm font-medium text-gray-900 dark:text-white">
                {{ model.display_name || model.id }}
              </span>
              <span class="block truncate font-mono text-xs text-gray-500 dark:text-gray-400">
                {{ model.id }}
              </span>
            </span>
          </label>
        </div>

        <div class="space-y-2">
          <div class="flex items-center justify-between gap-2">
            <span class="text-sm font-medium text-gray-900 dark:text-white">
              {{ t('keys.workBuddy.preview') }}
            </span>
            <div class="flex items-center gap-2">
              <button
                type="button"
                class="btn btn-secondary btn-sm"
                :disabled="!configContent"
                @click="copyConfig"
              >
                <Icon name="copy" size="sm" class="mr-1" />
                {{ t('keys.workBuddy.copy') }}
              </button>
              <button
                type="button"
                class="btn btn-primary btn-sm"
                :disabled="!configContent"
                @click="downloadConfig"
              >
                <Icon name="download" size="sm" class="mr-1" />
                {{ t('keys.workBuddy.download') }}
              </button>
            </div>
          </div>
          <p class="text-xs text-gray-500 dark:text-gray-400">
            {{ t('keys.workBuddy.pathHint', { path: WORKBUDDY_CONFIG_PATH }) }}
          </p>
          <p class="text-xs text-amber-600 dark:text-amber-400">
            {{ t('keys.workBuddy.mergeHint') }}
          </p>
          <div v-if="configContent" class="overflow-hidden rounded-xl bg-gray-900 dark:bg-dark-900">
            <pre class="max-h-64 overflow-auto p-4 text-xs font-mono text-gray-100"><code>{{ configContent }}</code></pre>
          </div>
          <p v-else class="text-sm text-gray-500 dark:text-gray-400">
            {{ t('keys.workBuddy.noSelection') }}
          </p>
        </div>
      </template>
    </div>

    <template #footer>
      <div class="flex justify-end">
        <button type="button" class="btn btn-secondary" @click="emit('close')">
          {{ t('common.close') }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { saveAs } from 'file-saver'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import { useClipboard } from '@/composables/useClipboard'
import { listPlaygroundModels, type PlaygroundModel } from '@/api/playground'
import {
  WORKBUDDY_CONFIG_PATH,
  buildWorkBuddyModelsConfig,
  serializeWorkBuddyModelsConfig
} from '@/utils/workbuddyImport'

interface Props {
  show: boolean
  apiKey: string
  baseUrl: string
  vendor?: string
}

const props = withDefaults(defineProps<Props>(), {
  vendor: 'Sub2API'
})

const emit = defineEmits<{ (e: 'close'): void }>()

const { t } = useI18n()
const { copyToClipboard } = useClipboard()

const loading = ref(false)
const errorMessage = ref('')
const models = ref<PlaygroundModel[]>([])
const selectedIds = ref<string[]>([])
let controller: AbortController | null = null
let requestId = 0

const selectedModels = computed(() => {
  const selected = new Set(selectedIds.value)
  return models.value.filter((model) => selected.has(model.id))
})

const configContent = computed(() => {
  if (selectedModels.value.length === 0) return ''
  return serializeWorkBuddyModelsConfig(buildWorkBuddyModelsConfig({
    baseUrl: props.baseUrl,
    apiKey: props.apiKey,
    vendor: props.vendor,
    models: selectedModels.value
  }))
})

function resetState() {
  controller?.abort()
  controller = null
  requestId += 1
  loading.value = false
  errorMessage.value = ''
  models.value = []
  selectedIds.value = []
}

async function loadModels() {
  if (!props.show || !props.apiKey) return
  controller?.abort()
  const currentRequestId = ++requestId
  const currentController = new AbortController()
  controller = currentController
  loading.value = true
  errorMessage.value = ''
  models.value = []
  selectedIds.value = []

  try {
    const result = await listPlaygroundModels(props.apiKey, {
      signal: currentController.signal,
      baseUrl: props.baseUrl
    })
    if (currentRequestId !== requestId) return
    models.value = result
    selectedIds.value = result.map((model) => model.id)
  } catch (error) {
    if (currentRequestId !== requestId) return
    if ((error as { name?: string } | null)?.name === 'AbortError') return
    errorMessage.value = error instanceof Error ? error.message : 'failed'
  } finally {
    if (currentRequestId === requestId) {
      loading.value = false
      controller = null
    }
  }
}

function toggleModel(id: string) {
  if (selectedIds.value.includes(id)) {
    selectedIds.value = selectedIds.value.filter((item) => item !== id)
  } else {
    selectedIds.value = [...selectedIds.value, id]
  }
}

function selectAll() {
  selectedIds.value = models.value.map((model) => model.id)
}

function clearSelection() {
  selectedIds.value = []
}

async function copyConfig() {
  if (!configContent.value) return
  await copyToClipboard(configContent.value)
}

function downloadConfig() {
  if (!configContent.value) return
  saveAs(
    new Blob([configContent.value], { type: 'application/json;charset=utf-8' }),
    'models.json'
  )
}

watch(
  () => [props.show, props.apiKey, props.baseUrl] as const,
  ([show]) => {
    if (show) {
      void loadModels()
    } else {
      resetState()
    }
  },
  { immediate: true }
)

onUnmounted(() => {
  resetState()
})
</script>
