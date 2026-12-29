<template>
  <div class="intelligence-test" :class="{ 'intelligence-test--embedded': isEmbedded, 'intelligence-test--in-app': inApp }">
    <header v-if="!isEmbedded" class="test-header">
      <div class="test-header__inner">
        <RouterLink to="/home" class="brand-link" aria-label="返回首页">
          <span class="brand-mark"><img :src="siteLogo || '/logo.svg'" alt="" /></span>
          <span class="brand-name">{{ siteName }}</span>
        </RouterLink>
        <div class="header-actions">
          <RouterLink to="/login" class="header-link">登录</RouterLink>
          <button class="icon-button" type="button" :title="isDark ? '切换到浅色模式' : '切换到深色模式'" @click="toggleTheme">
            <Icon :name="isDark ? 'sun' : 'moon'" size="sm" />
          </button>
        </div>
      </div>
    </header>

    <main class="test-shell">
      <section class="test-intro">
        <div>
          <p class="eyebrow"><Icon name="brain" size="xs" /> {{ copy.eyebrow }}</p>
          <h1>{{ t('intelligenceTest.title') }}</h1>
          <p class="intro-description">{{ t('intelligenceTest.combinedDescription') }}</p>
        </div>
        <button class="refresh-button" type="button" :disabled="loading || candyLoading" @click="refreshAll">
          <Icon name="refresh" size="sm" :class="{ 'spin-once': loading || candyLoading }" />
          {{ loading || candyLoading ? copy.refreshing : copy.refresh }}
        </button>
      </section>

      <section id="test-results-candy" class="mb-10" aria-labelledby="candy-heading">
        <h2 id="candy-heading" class="mb-4 text-lg font-semibold">{{ t('intelligenceTest.candy') }}</h2>
        <CandyTestResults :response="candyResponse" :loading="candyLoading && !candyHasLoaded" :error="candyError" :initial-group-id="asQueryString(route.query.candy_group_id)" @refresh="loadCandyResults" />
      </section>

      <section id="test-results-svg" aria-labelledby="svg-heading">
      <h2 id="svg-heading" class="mb-4 text-lg font-semibold">{{ t('intelligenceTest.svg') }}</h2>
      <div class="toolbar" role="toolbar" :aria-label="copy.filters">
        <div class="filter-tabs" role="tablist" :aria-label="copy.groups">
          <button
            type="button"
            class="filter-tab"
            :class="{ active: selectedGroup === ALL_GROUP }"
            role="tab"
            :aria-selected="selectedGroup === ALL_GROUP"
            @click="selectedGroup = ALL_GROUP"
          >
            {{ copy.allGroups }} <span>{{ totalCount }}</span>
          </button>
          <button
            v-for="group in groups"
            :key="group.key"
            type="button"
            class="filter-tab"
            :class="{ active: selectedGroup === group.key }"
            role="tab"
            :aria-selected="selectedGroup === group.key"
            @click="selectedGroup = group.key"
          >
            {{ group.name }} <span v-if="group.rateMultiplier != null" class="group-rate">×{{ formatMultiplier(group.rateMultiplier) }}</span> <span>{{ group.items.length }}</span>
          </button>
        </div>
        <div class="toolbar-controls">
          <label class="select-wrap">
            <span class="sr-only">{{ copy.statusFilter }}</span>
            <select v-model="statusFilter" :aria-label="copy.statusFilter">
              <option value="all">{{ copy.allStatus }}</option>
              <option value="ok">{{ copy.validated }}</option>
              <option value="recent">{{ copy.recent }}</option>
            </select>
            <Icon name="chevronDown" size="xs" />
          </label>
        </div>
      </div>

      <div v-if="loading && !hasLoaded" class="state-panel">
        <div class="loader"></div>
        <p>{{ copy.loading }}</p>
      </div>
      <div v-else-if="error" class="state-panel state-panel--error">
        <Icon name="exclamationCircle" size="lg" />
        <h2>{{ copy.loadFailed }}</h2>
        <p>{{ error }}</p>
        <button type="button" class="secondary-button" @click="loadResults">{{ copy.retry }}</button>
      </div>
      <div v-else-if="visibleGroups.length === 0" class="state-panel">
        <Icon name="beaker" size="lg" />
        <h2>{{ copy.noResults }}</h2>
        <p>{{ copy.noResultsDescription }}</p>
      </div>
      <div v-else class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-3" data-testid="svg-groups">
        <article v-for="group in visibleGroups" :key="group.key" class="group-section flex min-w-0 flex-col rounded-xl border border-gray-200 bg-white p-4 dark:border-dark-700 dark:bg-dark-900">
          <header class="relative mb-3 space-y-2">
            <div>
              <h3 class="break-words font-semibold">{{ group.name }}</h3>
              <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('intelligenceTest.svgWorkCount', group.items.length) }}<template v-if="group.rateMultiplier != null"> · ×{{ formatMultiplier(group.rateMultiplier) }}</template></p>
            </div>
            <div class="flex flex-wrap items-center gap-1.5">
              <button
                v-if="group.id != null"
                type="button"
                class="inline-flex min-h-[30px] items-center gap-1 rounded-lg border border-gray-200 px-2 text-xs text-gray-600 hover:bg-gray-100 dark:border-dark-600 dark:text-gray-300 dark:hover:bg-dark-700"
                @click="quickCreateApiKey(group)"
              >
                <Icon name="plus" size="xs" />
                {{ copy.quickCreateKey }}
              </button>
              <a
                class="inline-flex min-h-[30px] items-center gap-1 rounded-lg border border-gray-200 px-2 text-xs text-gray-600 hover:bg-gray-100 dark:border-dark-600 dark:text-gray-300 dark:hover:bg-dark-700"
                :href="MODEL_FINGERPRINT_URL"
                target="_blank"
                rel="noopener noreferrer"
              >
                <Icon name="externalLink" size="xs" />
                {{ copy.modelFingerprintTest }}
              </a>
              <SVGGroupPrompts :group-name="group.name" :items="group.promptItems" />
            </div>
          </header>
          <button
            v-if="group.latest"
            type="button"
            class="mt-auto overflow-hidden rounded-lg border border-gray-200 text-left hover:border-primary-400 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500 dark:border-dark-600 dark:hover:border-primary-500"
            aria-haspopup="dialog"
            :aria-label="t('intelligenceTest.svgHistoryForGroup', { group: group.name })"
            @click="historyGroupKey = group.key"
          >
            <span class="relative block aspect-[4/3] bg-white">
              <img :src="getAssetUrl(group.latest)" :alt="`${group.name} ${modelLabel(group.latest)}`" class="h-full w-full object-contain" loading="lazy" />
              <span v-if="isValidated(group.latest)" class="validated-mark" :title="copy.validated"><Icon name="check" size="xs" /></span>
            </span>
            <span class="block border-t border-gray-200 p-3 dark:border-dark-700">
              <span class="block truncate text-sm font-semibold">{{ modelLabel(group.latest) }}</span>
              <span class="mt-1 flex flex-wrap gap-x-2 text-xs text-gray-500 dark:text-gray-400">
                <span>{{ copy.reasoning }}：{{ formatEffort(group.latest.effort) }}</span>
                <span>{{ copy.elapsed }}：{{ formatLatency(group.latest.latency_ms) || '—' }}</span>
                <span>{{ formatDate(group.latest) }}</span>
              </span>
              <span class="mt-2 inline-flex items-center gap-1 text-xs font-medium text-primary-600 dark:text-primary-400">
                {{ t('intelligenceTest.svgHistory') }} <Icon name="chevronRight" size="xs" />
              </span>
            </span>
          </button>
          <p v-else class="flex flex-1 items-center justify-center rounded-lg bg-gray-50 p-6 text-center text-sm text-gray-500 dark:bg-dark-800 dark:text-gray-400">{{ copy.emptyGroup }}</p>
        </article>
      </div>
      </section>
    </main>

    <BaseDialog :show="!!historyGroup" :title="historyGroup ? t('intelligenceTest.svgHistoryForGroup', { group: historyGroup.name }) : ''" width="wide" close-on-click-outside @close="historyGroupKey = null">
      <template v-if="historyGroup">
        <ul v-if="historyGroup.items.length" class="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3" data-testid="svg-history">
          <li v-for="(item, index) in historyGroup.items" :key="item.id ?? `index:${index}`" class="min-w-0">
            <button
              type="button"
              class="block w-full overflow-hidden rounded-lg border border-gray-200 text-left hover:border-primary-400 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500 dark:border-dark-600 dark:hover:border-primary-500"
              aria-haspopup="dialog"
              @click="openHistoryPreview(item)"
            >
              <span class="relative block aspect-[4/3] bg-white">
                <img :src="getAssetUrl(item)" alt="" class="h-full w-full object-contain" loading="lazy" />
                <span v-if="isValidated(item)" class="validated-mark" :title="copy.validated"><Icon name="check" size="xs" /></span>
              </span>
              <span class="block border-t border-gray-200 p-3 dark:border-dark-700">
                <span class="block truncate text-sm font-semibold">{{ modelLabel(item) }}</span>
                <span class="block text-xs text-gray-500 dark:text-gray-400">{{ formatDate(item) }}</span>
              </span>
            </button>
          </li>
        </ul>
        <p v-else class="py-6 text-center text-sm text-gray-500 dark:text-gray-400">{{ copy.emptyGroup }}</p>
      </template>
    </BaseDialog>

    <BaseDialog :show="!!preview" :title="preview?.group || copy.preview" width="extra-wide" :z-index="60" close-on-click-outside @close="preview = null">
      <template v-if="preview">
        <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
          <p class="min-w-0 break-words text-sm text-gray-600 dark:text-gray-300">{{ modelLabel(preview.item) }}</p>
          <div class="flex flex-wrap gap-2">
            <button type="button" class="preview-tab" :class="{ active: previewMode === 'render' }" :aria-pressed="previewMode === 'render'" @click="previewMode = 'render'">{{ copy.renderedPreview }}</button>
            <button v-if="preview.item.svg_content" type="button" class="preview-tab" :class="{ active: previewMode === 'source' }" :aria-pressed="previewMode === 'source'" @click="previewMode = 'source'">{{ copy.sourceCode }}</button>
          </div>
        </div>
        <div v-if="previewMode === 'source' && preview.item.svg_content" class="preview-source"><pre><code>{{ preview.item.svg_content }}</code></pre></div>
        <div v-else class="preview-canvas overflow-hidden rounded-lg bg-white">
          <iframe v-if="preview.item.svg_content" :srcdoc="getSVGPreviewDocument(preview.item.svg_content)" sandbox="" :title="copy.preview" />
          <img v-else :src="getAssetUrl(preview.item)" :alt="copy.svgWork" />
        </div>
        <footer class="mt-3 flex flex-wrap gap-2 text-xs text-gray-500 dark:text-gray-400">
          <span>{{ formatDate(preview.item) }}</span>
          <span>{{ copy.reasoning }}：{{ formatEffort(preview.item.effort) }}</span>
          <span>{{ copy.elapsed }}：{{ formatLatency(preview.item.latency_ms) || '—' }}</span>
          <span v-if="preview.item.svg_content">{{ hasSVGAnimation(preview.item.svg_content) ? copy.animatedSVG : copy.staticSVG }}</span>
          <span v-if="isValidated(preview.item)" class="inline-flex items-center gap-1 text-emerald-700 dark:text-emerald-400"><Icon name="check" size="xs" /> {{ copy.validated }}</span>
        </footer>
      </template>
    </BaseDialog>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { setLocale } from '@/i18n'
import CandyTestResults from '@/components/intelligenceTest/CandyTestResults.vue'
import SVGGroupPrompts from '@/components/intelligenceTest/SVGGroupPrompts.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { getSVGPreviewDocument } from '@/utils/svgPreview'
import { computed, onMounted, ref } from 'vue'
import { useIntervalFn } from '@vueuse/core'
import { useRoute, useRouter } from 'vue-router'
import Icon from '@/components/icons/Icon.vue'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { getIntelligenceTest, type IntelligenceTestItem, type IntelligenceTestResponse } from '@/api/intelligenceTest'

const { t, locale } = useI18n()
const props = defineProps<{ inApp?: boolean }>()
const ALL_GROUP = '__all__'
const MODEL_FINGERPRINT_URL = 'https://lm.ikale.io/#/?mode=api'
const route = useRoute()
const router = useRouter()
const appStore = useAppStore()
const authStore = useAuthStore()
const candyResponse = ref<IntelligenceTestResponse>({})
const candyLoading = ref(false)
const candyHasLoaded = ref(false)
const candyError = ref('')
const loading = ref(false)
const hasLoaded = ref(false)
const error = ref('')
const selectedGroup = ref(ALL_GROUP)
const statusFilter = ref<'all' | 'ok' | 'recent'>('all')
const historyGroupKey = ref<string | null>(null)
const response = ref<IntelligenceTestResponse>({})
const preview = ref<{ item: IntelligenceTestItem; group: string } | null>(null)
const previewMode = ref<'render' | 'source'>('render')

const isEmbedded = computed(() => props.inApp || route.query.ui_mode === 'embedded' || route.query.embedded === '1')
const isDark = ref(route.query.theme === 'dark' || (
  route.query.theme !== 'light' &&
  typeof document !== 'undefined' &&
  document.documentElement.classList.contains('dark')
))
const siteName = computed(() => appStore.siteName || 'Sub2API')
const siteLogo = computed(() => appStore.siteLogo || '')
const query = computed(() => ({
  user_id: asQueryString(route.query.user_id),
  token: asQueryString(route.query.token),
  question_id: asQueryString(route.query.question_id),
  prompt_id: asQueryString(route.query.prompt_id),
}))

const config = computed(() => ({
  ...response.value,
  ...(response.value.config || {}),
}))

const isEnglish = computed(() => String(route.query.lang || locale.value).toLowerCase().startsWith('en'))
const copy = computed(() => isEnglish.value ? {
  eyebrow: 'Capability benchmark', refresh: 'Refresh', refreshing: 'Refreshing', filters: 'Result filters', groups: 'Groups', allGroups: 'All groups', statusFilter: 'Status', allStatus: 'All status', validated: 'Validated', recent: 'Last hour', loading: 'Loading recent SVG works…', loadFailed: 'Unable to load results', retry: 'Try again', noResults: 'No works yet', noResultsDescription: 'Configure a prompt and API key group in the admin panel, then results will appear here.', emptyGroup: 'No works match the current filter.', svgWork: 'SVG work', unknownModel: 'Unknown model', preview: 'SVG preview', reasoning: 'Effort', elapsed: 'Elapsed', renderedPreview: 'Preview', sourceCode: 'SVG source', staticSVG: 'Static SVG', animatedSVG: 'Animated SVG', quickCreateKey: 'Quick create API key', modelFingerprintTest: 'Model fingerprint test',
} : {
  eyebrow: '能力测试', refresh: '刷新', refreshing: '刷新中', filters: '结果筛选', groups: '分组', allGroups: '全部分组', statusFilter: '状态', allStatus: '全部状态', validated: '已通过校验', recent: '最近 1 小时', loading: '正在加载最近的 SVG 作品…', loadFailed: '结果加载失败', retry: '重新加载', noResults: '还没有测试作品', noResultsDescription: '请先在后台配置提示词和 API Key 分组，生成结果后会显示在这里。', emptyGroup: '当前筛选条件下暂无作品', svgWork: 'SVG 作品', unknownModel: '未知模型', preview: 'SVG 作品预览', reasoning: '推理', elapsed: '耗时', renderedPreview: '效果预览', sourceCode: 'SVG 源码', staticSVG: '静态 SVG', animatedSVG: '含动画', quickCreateKey: '快速创建 API Key', modelFingerprintTest: '模型指纹测试',
})

interface DisplayGroup { key: string; id?: string | number; name: string; items: IntelligenceTestItem[]; rateMultiplier?: number }

function groupKey(id: string | number | undefined, name: string) {
  return id == null ? `name:${name}` : `id:${id}`
}

const groups = computed(() => {
  const direct = (response.value.items || []).map((item) => ({ ...item }))
  const runs = (response.value.runs || []).flatMap((run) => (run.items || []).map((item) => ({
    ...item,
    ts: item.ts || item.created_at || run.ts || run.created_at,
  })))
  const all = direct.length ? direct : runs
  const keepCount = Math.max(1, Number(config.value.keep_count || response.value.keep_count || 20))
  const configuredGroups = new Map<string, DisplayGroup>()
  for (const configuredGroup of response.value.groups || []) {
    const { id, name, rate_multiplier: rateMultiplier } = typeof configuredGroup === 'string' ? { name: configuredGroup, id: undefined, rate_multiplier: undefined } : configuredGroup
    const label = name || String(id ?? '')
    if (!label) continue
    const key = groupKey(id, label)
    configuredGroups.set(key, { key, id, name: label, rateMultiplier, items: [] })
  }
  const works = all
    .filter((item) => item.svg || item.svg_url || item.svg_content || item.image_url)
    .sort((a, b) => dateValue(b) - dateValue(a))
  for (const item of works) {
    const name = item.group_name || item.group || String(item.group_id || (isEnglish.value ? 'Ungrouped' : '未分组'))
    const key = groupKey(item.group_id, name)
    let group = configuredGroups.get(key)
    if (!group) {
      group = { key, id: item.group_id, name, rateMultiplier: item.rate_multiplier, items: [] }
      configuredGroups.set(key, group)
      if (item.group_id != null && !configuredGroups.get(groupKey(undefined, name))?.items.length) {
        configuredGroups.delete(groupKey(undefined, name))
      }
    }
    if (group.items.length < keepCount) group.items.push(item)
  }
  return [...configuredGroups.values()]
})

const visibleGroups = computed(() => groups.value
  .filter((group) => selectedGroup.value === ALL_GROUP || selectedGroup.value === group.key)
  .map((group) => {
    const items = group.items.filter(matchesFilter)
    return { ...group, promptItems: group.items, items, latest: items[0] }
  }))
const totalCount = computed(() => groups.value.reduce((total, group) => total + group.items.length, 0))
const historyGroup = computed(() => visibleGroups.value.find((group) => group.key === historyGroupKey.value))

function asQueryString(value: unknown) {
  return typeof value === 'string' && value.trim() ? value : undefined
}

function parseDate(value: string) {
  const normalized = value.includes('T') ? value : value.replace(' ', 'T')
  const hasTimezone = /(?:Z|[+-]\d{2}:?\d{2})$/i.test(normalized)
  return Date.parse(hasTimezone ? normalized : `${normalized}+08:00`)
}

function dateValue(item: IntelligenceTestItem) {
  const value = item.ts || item.created_at || item.updated_at || ''
  const parsed = parseDate(value)
  return Number.isFinite(parsed) ? parsed : 0
}

function modelLabel(item: IntelligenceTestItem) {
  return item.model_name || item.model || item.model_id || copy.value.unknownModel
}

function isValidated(item: IntelligenceTestItem) {
  return item.check || item.status === 'validated'
}

function matchesFilter(item: IntelligenceTestItem) {
  if (statusFilter.value === 'ok' && !isValidated(item)) return false
  if (statusFilter.value === 'recent' && Date.now() - dateValue(item) > 60 * 60 * 1000) return false
  return true
}

function getAssetUrl(item: IntelligenceTestItem) {
  if (item.svg_content) return `data:image/svg+xml;charset=utf-8,${encodeURIComponent(item.svg_content)}`
  const source = item.image_url || item.svg_url || item.svg || ''
  if (!source) return ''
  if (/^\s*(?:<svg|<\?xml)/i.test(source)) return `data:image/svg+xml;charset=utf-8,${encodeURIComponent(source)}`
  if (/^(data:|blob:|https?:\/\/|\/)/i.test(source)) return source
  const base = config.value.asset_base_url || '/pelican-test/data/'
  return `${base.replace(/\/+$/, '')}/${source.replace(/^\/+/, '')}`
}

function hasSVGAnimation(svg: string) {
  return /<(?:animate|animateMotion|animateTransform|animateColor|set)\b|@keyframes\b|\banimation(?:-name)?\s*:/i.test(svg)
}

function formatEffort(value: string | null | undefined) {
  if (!value) return isEnglish.value ? 'default' : '默认强度'
  const labels: Record<string, string> = isEnglish.value ? { low: 'low', medium: 'medium', high: 'high', xhigh: 'xhigh', max: 'max' } : { low: '低', medium: '中', high: '高', xhigh: '极高', max: '最大' }
  return labels[value] || value
}

function formatMultiplier(value: number) {
  return Number(value.toFixed(4)).toString()
}

function formatLatency(value?: number) {
  return typeof value === 'number' && value > 0 ? `${(value / 1000).toFixed(1)}s` : ''
}

function formatDate(item: IntelligenceTestItem) {
  const value = item.ts || item.created_at || item.updated_at
  if (!value) return ''
  const date = new Date(parseDate(value))
  if (Number.isNaN(date.getTime())) return value.slice(5, 16)
  return new Intl.DateTimeFormat(isEnglish.value ? 'en-US' : 'zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }).format(date)
}

async function loadCandyResults() {
  if (candyLoading.value) return
  candyLoading.value = true
  candyError.value = ''
  try {
    candyResponse.value = await getIntelligenceTest({ ...query.value, answer_mode: 'candy' })
    candyHasLoaded.value = true
  } catch (cause) {
    candyError.value = cause instanceof Error ? cause.message : t('intelligenceTest.loadFailed')
  } finally {
    candyLoading.value = false
  }
}

function refreshAll() {
  void loadCandyResults()
  void loadResults()
}

async function loadResults() {
  if (loading.value) return
  loading.value = true
  error.value = ''
  try {
    response.value = await getIntelligenceTest({ ...query.value, answer_mode: 'svg' })
    if (!historyGroup.value) historyGroupKey.value = null
    hasLoaded.value = true
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : (isEnglish.value ? 'The test service is unavailable.' : '测试服务暂时不可用，请稍后重试。')
  } finally {
    loading.value = false
  }
}

useIntervalFn(refreshAll, 60_000)

function quickCreateApiKey(group: DisplayGroup) {
  if (group.id == null) return
  const target = `/keys?quick_create=1&group_id=${encodeURIComponent(String(group.id))}`
  if (authStore.isAuthenticated) {
    void router.push(target)
  } else {
    void router.push({ path: '/login', query: { redirect: target } })
  }
}

function openHistoryPreview(item: IntelligenceTestItem) {
  const group = historyGroup.value
  if (!group) return
  previewMode.value = 'render'
  preview.value = { item, group: group.name }
}

function toggleTheme() {
  isDark.value = !isDark.value
  document.documentElement.classList.toggle('dark', isDark.value)
  localStorage.setItem('theme', isDark.value ? 'dark' : 'light')
}

onMounted(() => {
  if (route.query.lang === 'en' || route.query.lang === 'zh') void setLocale(route.query.lang)
  void appStore.fetchPublicSettings()
  document.documentElement.classList.toggle('dark', isDark.value)
  refreshAll()
})
</script>

<style scoped>
.intelligence-test { min-height: 100vh; background: #f6f7f9; color: #111827; }
.intelligence-test--embedded { background: transparent; }
.test-header { border-bottom: 1px solid #e5e7eb; background: rgba(255,255,255,.92); }
.test-header__inner, .test-shell { width: min(1280px, calc(100% - 40px)); margin: 0 auto; }
.test-header__inner { display:flex; align-items:center; justify-content:space-between; min-height:64px; }
.brand-link, .header-actions, .header-link, .toolbar, .toolbar-controls, .filter-tabs { display:flex; align-items:center; }
.brand-link { gap:10px; color:inherit; text-decoration:none; }
.brand-mark { width:34px; height:34px; overflow:hidden; display:grid; place-items:center; border:1px solid #e5e7eb; border-radius:9px; background:white; }
.brand-mark img { width:100%; height:100%; object-fit:contain; }
.brand-name { font-size:15px; font-weight:650; }
.header-actions { gap:8px; }.header-link { font-size:13px; color:#6b7280; text-decoration:none; padding:7px 10px; }.header-link:hover { color:#111827; }
.icon-button { display:grid; place-items:center; width:34px; height:34px; border:1px solid #e5e7eb; border-radius:8px; color:#6b7280; background:#fff; cursor:pointer; }.icon-button:hover { color:#111827; background:#f9fafb; }
.test-shell { padding:34px 0 70px; }.test-intro { display:flex; justify-content:space-between; align-items:flex-end; gap:24px; margin-bottom:24px; }.eyebrow { display:flex; align-items:center; gap:6px; margin:0 0 8px; color:#2563eb; font-size:12px; font-weight:700; text-transform:uppercase; letter-spacing:.08em; }.test-intro h1 { margin:0; font-size:28px; line-height:1.2; letter-spacing:0; }.intro-description { max-width:670px; margin:8px 0 0; color:#6b7280; font-size:14px; }.refresh-button, .secondary-button { display:inline-flex; align-items:center; gap:8px; border:1px solid #dbe1e8; border-radius:8px; padding:9px 13px; background:#fff; color:#374151; font:inherit; font-size:13px; cursor:pointer; white-space:nowrap; }.refresh-button:hover, .secondary-button:hover { border-color:#93c5fd; color:#1d4ed8; }.refresh-button:disabled { opacity:.6; cursor:wait; }.spin-once { animation:spin 1s linear infinite; }
.toolbar { justify-content:space-between; gap:16px; margin-bottom:20px; }.filter-tabs { gap:7px; flex-wrap:wrap; }.filter-tab { border:1px solid #e1e5ea; border-radius:999px; padding:7px 13px; background:#fff; color:#4b5563; font:inherit; font-size:13px; cursor:pointer; }.filter-tab span { margin-left:4px; color:#9ca3af; }.filter-tab .group-rate { color:#2563eb; }.filter-tab.active { border-color:#111827; background:#111827; color:#fff; }.filter-tab.active span, .filter-tab.active .group-rate { color:#d1d5db; }.select-wrap { position:relative; display:inline-flex; align-items:center; }.select-wrap select { appearance:none; min-width:112px; border:1px solid #e1e5ea; border-radius:8px; padding:8px 30px 8px 10px; background:#fff; color:#374151; font:inherit; font-size:13px; cursor:pointer; }.select-wrap svg { position:absolute; right:9px; pointer-events:none; color:#6b7280; }.sr-only { position:absolute; width:1px; height:1px; padding:0; margin:-1px; overflow:hidden; clip:rect(0,0,0,0); white-space:nowrap; border:0; }
.validated-mark { position:absolute; top:10px; right:10px; display:grid; place-items:center; width:23px; height:23px; border-radius:50%; color:#047857; background:#d1fae5; }
.state-panel { display:flex; flex-direction:column; align-items:center; justify-content:center; min-height:300px; padding:30px; border:1px dashed #d7dde5; border-radius:10px; color:#9ca3af; background:rgba(255,255,255,.6); text-align:center; }.state-panel h2 { margin:13px 0 4px; color:#374151; font-size:16px; }.state-panel p { max-width:440px; margin:0; font-size:13px; line-height:1.6; }.state-panel--error { color:#dc2626; }.state-panel--error h2 { color:#991b1b; }.state-panel--error p { color:#6b7280; }.state-panel .secondary-button { margin-top:16px; }.loader { width:28px; height:28px; border:3px solid #dbeafe; border-top-color:#2563eb; border-radius:50%; animation:spin .8s linear infinite; }
.preview-tab { border:1px solid #dbe1e8; border-radius:7px; padding:7px 10px; color:#64748b; background:#fff; font:inherit; font-size:12px; cursor:pointer; }.preview-tab.active { border-color:#2563eb; color:#1d4ed8; background:#eff6ff; }.preview-canvas iframe, .preview-canvas img { display:block; width:100%; height:min(62vh, 720px); border:0; object-fit:contain; }.preview-source { max-height:62vh; overflow:auto; padding:16px; color:#dbeafe; background:#0b1220; }.preview-source pre { margin:0; font:12px/1.6 ui-monospace, SFMono-Regular, Consolas, monospace; white-space:pre; tab-size:2; }
@keyframes spin { to { transform:rotate(360deg); } }
@media (prefers-reduced-motion:reduce) { .spin-once, .loader { animation:none; } }
@media (max-width:720px) { .test-header__inner, .test-shell { width:min(100% - 28px, 1280px); }.test-shell { padding-top:24px; }.test-intro { align-items:flex-start; flex-direction:column; gap:14px; }.test-intro h1 { font-size:24px; }.refresh-button { align-self:flex-start; }.toolbar { align-items:flex-start; flex-direction:column; }.toolbar-controls { width:100%; }.select-wrap, .select-wrap select { width:100%; } }
.dark .intelligence-test { background:#0f172a; color:#f8fafc; }.dark .test-header { border-color:#1e293b; background:rgba(15,23,42,.92); }.dark .brand-mark, .dark .icon-button, .dark .refresh-button, .dark .secondary-button, .dark .filter-tab, .dark .select-wrap select { border-color:#334155; background:#111c2e; color:#e2e8f0; }.dark .header-link, .dark .intro-description, .dark .state-panel p { color:#94a3b8; }.dark .eyebrow { color:#60a5fa; }.dark .filter-tab { color:#cbd5e1; }.dark .filter-tab.active { border-color:#f8fafc; background:#f8fafc; color:#0f172a; }.dark .filter-tab.active span { color:#64748b; }.dark .state-panel h2 { color:#f8fafc; }.dark .state-panel { border-color:#334155; background:rgba(15,23,42,.55); }.dark .state-panel--error h2 { color:#fca5a5; }
.dark .preview-tab { border-color:#334155; color:#cbd5e1; background:#111c2e; }.dark .preview-tab.active { border-color:#60a5fa; color:#bfdbfe; background:#1e3a8a; }
.intelligence-test--in-app, .dark .intelligence-test--in-app { min-height:0; background:transparent; }
.intelligence-test--in-app .test-shell { width:100%; padding:0; }
</style>
