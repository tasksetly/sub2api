<template>
  <AppLayout>
    <div class="mx-auto max-w-7xl space-y-6 p-4 sm:p-6">
      <div class="flex flex-col justify-between gap-4 sm:flex-row sm:items-end">
        <div>
          <p class="text-xs font-semibold uppercase tracking-wider text-primary-600">{{ t('intelligenceTest.types') }}</p>
          <h1 class="mt-1 text-2xl font-bold text-gray-900 dark:text-white">{{ t('intelligenceTest.title') }}</h1>
          <p class="mt-2 max-w-2xl text-sm text-gray-500 dark:text-dark-400">{{ t('intelligenceTest.adminDescription') }}</p>
        </div>
        <div class="flex gap-2">
          <RouterLink to="/intelligence-test/results" class="btn btn-secondary">
            <Icon name="chart" size="sm" class="mr-2" />打开展示页
          </RouterLink>
          <button class="btn btn-primary" @click="openCreate">
            <Icon name="plus" size="sm" class="mr-2" />新建测试
          </button>
        </div>
      </div>

      <div v-if="error" class="rounded-lg border border-red-200 bg-red-50 p-3 text-sm text-red-700 dark:border-red-900/50 dark:bg-red-950/30 dark:text-red-300">{{ error }}</div>

      <p v-if="feedback" role="status" class="rounded-lg bg-blue-50 p-3 text-sm text-blue-800 dark:bg-blue-950 dark:text-blue-200">{{ feedback }}</p>

      <div class="overflow-hidden rounded-xl border border-gray-200 bg-white shadow-sm dark:border-dark-700 dark:bg-dark-900">
        <div class="flex items-center justify-between border-b border-gray-200 px-4 py-3 dark:border-dark-700">
          <div><h2 class="font-semibold text-gray-900 dark:text-white">{{ t('intelligenceTest.configured') }}</h2><p class="text-xs text-gray-500 dark:text-dark-400">{{ t('intelligenceTest.configHint') }}</p></div>
          <button class="btn btn-secondary" :disabled="loading" title="刷新" @click="load"><Icon name="refresh" size="sm" :class="loading ? 'animate-spin' : ''" /></button>
        </div>
        <div v-if="loading" class="p-10 text-center text-sm text-gray-500">加载中...</div>
        <div v-else-if="!configs.length" class="p-10 text-center text-sm text-gray-500">还没有测试配置。先绑定一个 API Key 分组并填写提示词。</div>
        <div v-else class="divide-y divide-gray-200 dark:divide-dark-700">
          <div v-for="item in orderedConfigs" :key="item.id" class="flex flex-col gap-4 p-4 lg:flex-row lg:items-center lg:justify-between">
            <div class="min-w-0">
              <div class="flex flex-wrap items-center gap-2"><h3 class="font-semibold text-gray-900 dark:text-white">{{ item.name }}</h3><span class="text-xs text-primary-600">{{ t(item.answer_mode === 'candy' ? 'intelligenceTest.candy' : 'intelligenceTest.svg') }}</span><span class="rounded-full px-2 py-0.5 text-xs" :class="item.enabled ? 'bg-emerald-100 text-emerald-700' : 'bg-gray-100 text-gray-500'">{{ item.enabled ? '运行中' : '已停用' }}</span></div>
              <p class="mt-1 text-sm text-gray-500 dark:text-dark-400">{{ item.group_name || '未绑定分组' }} · {{ item.model_name || item.model_id }} · {{ item.reasoning_effort || '默认推理' }} · {{ item.cron_expression }}</p>
              <p class="mt-2 line-clamp-2 max-w-3xl text-xs text-gray-400">{{ item.prompt_text }}</p>
              <p class="mt-2 text-xs text-gray-500">{{ t('intelligenceTest.lastRun') }}: {{ item.last_run_at ? formatDateTime(item.last_run_at) : '—' }} · {{ t('intelligenceTest.nextRun') }}: {{ item.enabled && item.next_run_at ? formatDateTime(item.next_run_at) : '—' }}</p>
              <p v-if="runningId === item.id" class="mt-2 text-xs text-primary-600">{{ t('intelligenceTest.background') }}</p>
            </div>
            <div class="flex shrink-0 items-center gap-2">
              <button class="btn btn-secondary" :disabled="runningId !== null" title="立即运行" @click="run(item)"><Icon name="play" size="sm" class="mr-1" />{{ runningId === item.id ? '运行中' : '立即运行' }}</button>
              <button class="btn btn-secondary" title="编辑" @click="openEdit(item)"><Icon name="edit" size="sm" class="mr-1" />编辑</button>
              <button class="btn btn-secondary text-red-600" title="删除" @click="remove(item)"><Icon name="trash" size="sm" /></button>
            </div>
          </div>
        </div>
      </div>

      <BaseDialog :show="dialogOpen" :title="t(editing ? 'intelligenceTest.edit' : 'intelligenceTest.create')" @close="dialogOpen = false">
        <form class="space-y-4" @submit.prevent="save">
          <div>
            <label for="intelligence-mode" class="input-label">{{ t('intelligenceTest.types') }}</label>
            <select id="intelligence-mode" v-model="form.answer_mode" class="input" :disabled="!!editing">
              <option value="svg">{{ t('intelligenceTest.svg') }}</option>
              <option value="candy">{{ t('intelligenceTest.candy') }}</option>
            </select>
            <p v-if="editing" class="mt-1 text-xs text-gray-500">{{ t('intelligenceTest.immutableType') }}</p>
          </div>
          <div v-if="form.answer_mode === 'candy'" class="space-y-2 rounded-lg bg-blue-50 p-3 text-sm text-blue-800 dark:bg-blue-950 dark:text-blue-200">
            <p>{{ t('intelligenceTest.fixedPrompt') }}</p><p>{{ t('intelligenceTest.rule') }}</p><p>{{ t('intelligenceTest.publicNote') }}</p>
          </div>
          <div>
            <label for="intelligence-name" class="input-label">{{ t('intelligenceTest.name') }}</label>
            <input id="intelligence-name" :value="testName" class="input" readonly :placeholder="t('intelligenceTest.selectKey')" />
            <p class="mt-1 text-xs text-gray-500">{{ t('intelligenceTest.nameFollowsGroup') }}</p>
          </div>
          <div class="grid gap-4 sm:grid-cols-2">
            <div>
              <label for="intelligence-api-key" class="input-label">{{ t('intelligenceTest.apiKey') }}</label>
              <select id="intelligence-api-key" v-model.number="form.api_key_id" class="input" required :disabled="saving" @change="form.model_id = ''; form.model_name = ''">
                <option :value="0" disabled>{{ t('intelligenceTest.selectKey') }}</option>
                <option v-for="key in apiKeys" :key="key.id" :value="key.id">{{ key.group_name }} · {{ key.name }} ({{ key.key_prefix }}...)</option>
              </select>
            </div>
            <div>
              <label for="intelligence-model" class="input-label">{{ t('intelligenceTest.model') }}</label>
              <Select id="intelligence-model" v-model="form.model_id" :options="modelOptions" searchable :loading="modelsLoading" :disabled="saving || modelsLoading || !form.api_key_id" :placeholder="t('intelligenceTest.selectModel')" @update:model-value="form.model_name = ''" />
            </div>
          </div>
          <div class="flex items-center gap-2 text-xs text-gray-500">
            <span>{{ t('intelligenceTest.modelsHint') }}</span>
            <button type="button" class="underline" :disabled="modelsLoading || saving || !form.api_key_id" @click="modelsRefresh++">{{ t('common.refresh') }}</button>
          </div>
          <p v-if="modelsError" role="alert" class="text-sm text-red-600">{{ modelsError }}</p>
          <p v-else-if="!modelsLoading && form.api_key_id && !modelOptions.length" class="text-sm text-gray-500">{{ t('intelligenceTest.noModels') }}</p>
          <p v-else-if="!modelsLoading && form.model_id && !modelAvailable" role="alert" class="text-sm text-red-600">{{ t('intelligenceTest.modelUnavailable') }}</p>
          <div><label class="input-label">模型展示名称（选填）</label><input v-model="form.model_name" class="input" placeholder="留空时显示模型 ID" /></div>
          <div><label class="input-label">推理等级</label><select v-model="form.reasoning_effort" class="input"><option value="">模型默认</option><option value="low">低 (low)</option><option value="medium">中 (medium)</option><option value="high">高 (high)</option><option value="xhigh">极高 (xhigh)</option><option value="max">最大 (max)</option></select><p class="mt-1 text-xs text-gray-500">可选等级取决于模型；不支持的等级会由上游拒绝。</p></div>
          <IntelligenceTestPromptFields v-if="dialogOpen && form.answer_mode === 'svg'" v-model="form.prompt_text" :disabled="saving" @saving="templateSaving = $event" />
          <div class="grid gap-4 sm:grid-cols-2"><div><label class="input-label">Cron（默认每小时）</label><input v-model="form.cron_expression" class="input" placeholder="0 * * * *" /></div><div><label class="input-label">展示 Top N</label><input v-model.number="form.keep_count" type="number" min="1" max="100" class="input" /></div></div>
          <p class="text-xs text-gray-500">{{ t('intelligenceTest.configHint') }}</p>
          <label class="flex items-center gap-2 text-sm text-gray-700 dark:text-dark-300"><input v-model="form.enabled" type="checkbox" class="h-4 w-4 rounded border-gray-300 text-primary-600" />启用定时测试</label>
          <div class="flex justify-end gap-2"><button type="button" class="btn btn-secondary" @click="dialogOpen = false">取消</button><button type="submit" class="btn btn-primary" :disabled="!canSave">{{ saving ? '保存中...' : '保存配置' }}</button></div>
        </form>
      </BaseDialog>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import Select, { type SelectOption } from '@/components/common/Select.vue'
import IntelligenceTestPromptFields from '@/components/intelligenceTest/IntelligenceTestPromptFields.vue'
import { extractApiErrorMessage } from '@/utils/apiError'
import { formatDateTime } from '@/utils/format'
import { adminAPI, type IntelligenceTestConfig, type IntelligenceTestAPIKeyOption, type IntelligenceTestRunStatus } from '@/api/admin'

const { t } = useI18n()
const feedback = ref('')
const configs = ref<IntelligenceTestConfig[]>([])
const apiKeys = ref<IntelligenceTestAPIKeyOption[]>([])
const loading = ref(false)
const saving = ref(false)
const templateSaving = ref(false)
const modelOptions = ref<SelectOption[]>([])
const modelsLoading = ref(false)
const modelsError = ref('')
const modelsRefresh = ref(0)
const orderedConfigs = computed(() => [...configs.value].sort((a, b) => Number(b.answer_mode === 'candy') - Number(a.answer_mode === 'candy')))
const runningId = ref<number | null>(null)
const dialogOpen = ref(false)
const editing = ref<IntelligenceTestConfig | null>(null)
const error = ref('')
let runPollTimer: ReturnType<typeof setTimeout> | null = null
const form = reactive({ answer_mode: 'svg' as 'svg' | 'candy', name: '', model_id: '', model_name: '', reasoning_effort: '', prompt_text: '', api_key_id: 0, cron_expression: '0 * * * *', keep_count: 20, enabled: true })

const testName = computed(() => apiKeys.value.find(key => key.id === form.api_key_id)?.group_name || form.name)
const modelAvailable = computed(() => modelOptions.value.some(model => model.value === form.model_id))
const canSave = computed(() => !saving.value && !modelsLoading.value && !templateSaving.value && modelAvailable.value && !!testName.value.trim() && (form.answer_mode === 'candy' || !!form.prompt_text.trim()))

watch(() => [dialogOpen.value, form.api_key_id, modelsRefresh.value] as const, async ([open, keyId], _, onCleanup) => {
  modelOptions.value = []
  modelsError.value = ''
  modelsLoading.value = false
  if (!open || !keyId) return
  const controller = new AbortController()
  onCleanup(() => controller.abort())
  modelsLoading.value = true
  try {
    const models = await adminAPI.intelligenceTest.listModels(keyId, controller.signal)
    if (controller.signal.aborted) return
    modelOptions.value = models
      .filter(item => !/gpt-image-|gemini-.*image|grok-imagine|grok-video/i.test(item.id))
      .map(item => ({ value: item.id, label: item.display_name || item.id }))
    if (!form.model_id) form.model_id = String(modelOptions.value[0]?.value || '')
  } catch (cause) {
    if (!controller.signal.aborted) modelsError.value = extractApiErrorMessage(cause, t('intelligenceTest.modelsLoadFailed'))
  } finally {
    if (!controller.signal.aborted) modelsLoading.value = false
  }
})

async function load() {
  loading.value = true; error.value = ''
  try { [configs.value, apiKeys.value] = await Promise.all([adminAPI.intelligenceTest.listConfigs(), adminAPI.intelligenceTest.listAPIKeys()]) } catch (cause) { error.value = cause instanceof Error ? cause.message : '加载失败' } finally { loading.value = false }
}
function resetForm() { Object.assign(form, { answer_mode: 'svg', name: '', model_id: '', model_name: '', reasoning_effort: '', prompt_text: '', api_key_id: apiKeys.value[0]?.id || 0, cron_expression: '0 * * * *', keep_count: 20, enabled: true }) }
function openCreate() { editing.value = null; resetForm(); dialogOpen.value = true }
function openEdit(item: IntelligenceTestConfig) { editing.value = item; Object.assign(form, { answer_mode: item.answer_mode || 'svg', name: item.name, model_id: item.model_id, model_name: item.model_name || '', reasoning_effort: item.reasoning_effort || '', prompt_text: item.prompt_text, api_key_id: item.api_key_id, cron_expression: item.cron_expression, keep_count: item.keep_count, enabled: item.enabled }); dialogOpen.value = true }
async function save() { if (!canSave.value) return; saving.value = true; error.value = ''; try { const input = { ...form, name: testName.value }; if (editing.value) await adminAPI.intelligenceTest.update(editing.value.id, input); else await adminAPI.intelligenceTest.create(input); dialogOpen.value = false; await load() } catch (cause) { error.value = cause instanceof Error ? cause.message : '保存失败' } finally { saving.value = false } }
function scheduleRunPoll(id: number) {
  runPollTimer = setTimeout(() => { void pollRun(id) }, 3000)
}
async function finishRun(state: IntelligenceTestRunStatus) {
  runningId.value = null
  await load()
  if (state.status === 'validated' || state.status === 'incorrect') {
    feedback.value = t(state.status === 'validated' ? 'intelligenceTest.runPassed' : 'intelligenceTest.runIncorrect')
  } else {
    error.value = state.status === 'idle'
      ? '运行状态已丢失，请检查最近结果后重试。'
      : state.error ? '运行失败：' + state.error : t('intelligenceTest.runFailed')
  }
}
async function pollRun(id: number) {
  try {
    const state = await adminAPI.intelligenceTest.getRunStatus(id)
    if (state.running) { scheduleRunPoll(id); return }
    await finishRun(state)
  } catch (cause) {
    runningId.value = null
    error.value = cause instanceof Error ? cause.message : '查询运行状态失败'
  }
}
async function run(item: IntelligenceTestConfig) {
  if (runningId.value !== null) return
  runningId.value = item.id
  feedback.value = ''
  error.value = ''
  try {
    const state = await adminAPI.intelligenceTest.runNow(item.id)
    if (state.running) scheduleRunPoll(item.id)
    else await finishRun(state)
  } catch (cause) {
    runningId.value = null
    error.value = cause instanceof Error ? cause.message : '启动运行失败'
  }
}
async function remove(item: IntelligenceTestConfig) { if (!window.confirm(`确定删除“${item.name}”吗？`)) return; try { await adminAPI.intelligenceTest.remove(item.id); await load() } catch (cause) { error.value = cause instanceof Error ? cause.message : '删除失败' } }
onMounted(load)
onBeforeUnmount(() => { if (runPollTimer) clearTimeout(runPollTimer) })
</script>
