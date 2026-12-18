<template>
  <BaseDialog
    :show="show"
    :title="t('admin.upstreamProviders.keyWhitelistTitle')"
    @close="emit('close')"
  >
    <div class="space-y-4">
      <p class="text-sm text-gray-600 dark:text-gray-300">
        {{ t('admin.upstreamProviders.keyWhitelistHint') }}
      </p>

      <div v-if="result" class="space-y-3">
        <h4 class="text-sm font-medium text-gray-900 dark:text-white">
          {{ t('admin.upstreamProviders.keyWhitelistResultTitle') }}
        </h4>
        <p class="text-sm text-gray-600 dark:text-gray-300">
          {{
            t('admin.upstreamProviders.keyWhitelistSummary', {
              keys: result.keys,
              updated: result.updated,
              skipped: result.skipped,
              failed: result.failed
            })
          }}
        </p>
        <ul
          class="max-h-72 divide-y divide-gray-200 overflow-y-auto rounded border border-gray-200 dark:divide-gray-700 dark:border-gray-700"
        >
          <li
            v-for="provider in result.providers"
            :key="provider.provider_id"
            class="flex items-start justify-between gap-3 px-3 py-2 text-sm"
          >
            <div class="min-w-0">
              <div class="text-gray-900 dark:text-white">{{ provider.provider }}</div>
              <div v-if="provider.error" class="text-xs text-red-600 dark:text-red-400">
                {{ provider.error }}
              </div>
              <div v-else class="text-xs text-gray-500 dark:text-gray-400">
                {{
                  t('admin.upstreamProviders.keyWhitelistProviderSummary', {
                    keys: provider.keys,
                    updated: provider.updated,
                    skipped: provider.skipped,
                    failed: provider.failed
                  })
                }}
              </div>
              <ul
                v-if="provider.errors?.length"
                class="mt-1 space-y-0.5 text-xs text-red-600 dark:text-red-400"
              >
                <li v-for="(item, index) in provider.errors" :key="index" class="break-all">
                  {{ item }}
                </li>
              </ul>
            </div>
            <span
              :class="
                provider.error || provider.failed > 0 ? 'badge badge-danger' : 'badge badge-success'
              "
            >
              {{
                provider.error || provider.failed > 0
                  ? t('admin.upstreamProviders.keyWhitelistFailedBadge')
                  : t('admin.upstreamProviders.keyWhitelistOkBadge')
              }}
            </span>
          </li>
        </ul>
        <div class="flex justify-end pt-2">
          <button type="button" class="btn btn-secondary" @click="emit('close')">
            {{ t('common.close') }}
          </button>
        </div>
      </div>

      <form v-else class="space-y-4" @submit.prevent="handleSubmit">
        <div>
          <label for="upstream-key-whitelist-ip" class="input-label">
            {{ t('admin.upstreamProviders.keyWhitelistIP') }}
          </label>
          <input
            id="upstream-key-whitelist-ip"
            v-model="form.ip"
            type="text"
            class="input"
            :placeholder="t('admin.upstreamProviders.keyWhitelistIPPlaceholder')"
            :disabled="submitting"
          />
        </div>
        <div>
          <label for="upstream-key-whitelist-concurrency" class="input-label">
            {{ t('admin.upstreamProviders.keyWhitelistConcurrency') }}
          </label>
          <input
            id="upstream-key-whitelist-concurrency"
            v-model.number="form.concurrency"
            type="number"
            min="1"
            max="64"
            class="input"
            :disabled="submitting"
          />
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
            {{
              t('admin.upstreamProviders.keyWhitelistConcurrencyHelp', {
                count: defaultConcurrency
              })
            }}
          </p>
        </div>
        <div class="flex justify-end gap-2 pt-2">
          <button type="button" class="btn btn-secondary" @click="emit('close')">
            {{ t('common.cancel') }}
          </button>
          <button
            type="submit"
            class="btn btn-primary"
            :disabled="submitting || !form.ip.trim()"
          >
            {{
              submitting
                ? t('admin.upstreamProviders.keyWhitelistRunning')
                : t('admin.upstreamProviders.keyWhitelistSubmit')
            }}
          </button>
        </div>
      </form>
    </div>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type {
  AddUpstreamKeyIPWhitelistRequest,
  UpstreamKeyIPWhitelistResult
} from '@/types/upstreamProvider'
import BaseDialog from '@/components/common/BaseDialog.vue'

interface Props {
  show: boolean
  submitting: boolean
  result: UpstreamKeyIPWhitelistResult | null
  providerCount: number
}

const props = defineProps<Props>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'submit', payload: AddUpstreamKeyIPWhitelistRequest): void
}>()

const { t } = useI18n()

const form = ref({
  ip: '',
  concurrency: undefined as number | undefined
})

const defaultConcurrency = computed(() => Math.max(1, props.providerCount * 2))

watch(
  () => props.show,
  (show) => {
    if (!show) return
    form.value = {
      ip: '',
      concurrency: props.providerCount > 0 ? props.providerCount * 2 : undefined
    }
  }
)

function handleSubmit() {
  const ip = form.value.ip.trim()
  if (!ip) return
  const payload: AddUpstreamKeyIPWhitelistRequest = { ip }
  if (typeof form.value.concurrency === 'number' && form.value.concurrency > 0) {
    payload.concurrency = form.value.concurrency
  }
  emit('submit', payload)
}
</script>
