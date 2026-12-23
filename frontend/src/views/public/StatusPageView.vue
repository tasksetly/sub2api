<template>
  <div class="min-h-screen bg-gray-50 text-gray-900 dark:bg-dark-950 dark:text-white">
    <header class="border-b border-gray-200 bg-white/95 dark:border-dark-800 dark:bg-dark-900/95">
      <div class="mx-auto max-w-6xl px-4 py-5 sm:px-6 lg:px-8">
        <div class="flex flex-col gap-4 lg:flex-row lg:items-start lg:justify-between">
          <div class="min-w-0">
            <router-link
              to="/home"
              class="inline-flex items-center gap-1.5 text-sm text-gray-500 transition-colors hover:text-primary-600 dark:text-dark-300 dark:hover:text-primary-400"
            >
              <Icon name="arrowLeft" size="sm" />
              {{ t('statusPage.backHome') }}
            </router-link>
            <h1 class="mt-3 text-2xl font-semibold tracking-normal text-gray-950 dark:text-white">
              {{ t('statusPage.title') }}
            </h1>
            <p class="mt-1 text-sm text-gray-500 dark:text-dark-300">
              {{ t('statusPage.subtitle') }}
            </p>
          </div>

          <div class="flex flex-wrap items-center gap-2">
            <button
              type="button"
              class="btn btn-secondary"
              :disabled="refreshing"
              @click="manualRefresh"
            >
              <Icon name="refresh" size="sm" :class="{ 'animate-spin': refreshing }" />
              {{ refreshing ? t('statusPage.refreshing') : t('statusPage.refresh') }}
            </button>
            <a
              :href="STATUS_PAGE_PUBLIC_URL"
              target="_blank"
              rel="noopener noreferrer"
              class="btn btn-primary"
            >
              <Icon name="externalLink" size="sm" />
              {{ t('statusPage.fullStatusPage') }}
            </a>
          </div>
        </div>

        <div class="mt-4 flex flex-wrap items-center gap-x-4 gap-y-2 text-xs text-gray-500 dark:text-dark-400">
          <span class="inline-flex items-center gap-1.5">
            <Icon name="clock" size="xs" />
            {{ t('statusPage.checkIntervalNote') }}
          </span>
          <span class="inline-flex items-center gap-1.5">
            <Icon name="sync" size="xs" />
            {{ t('statusPage.autoRefreshNote') }}
          </span>
          <span v-if="lastUpdatedAt" class="inline-flex items-center gap-1.5">
            <Icon name="clock" size="xs" />
            {{ t('statusPage.lastUpdated') }}: {{ formatLocalTime(lastUpdatedAt) }}
          </span>
        </div>
      </div>
    </header>

    <main class="mx-auto max-w-6xl px-4 py-6 sm:px-6 lg:px-8">
      <div v-if="initialLoading" aria-live="polite" :aria-label="t('statusPage.loading')">
        <div class="rounded-xl border border-gray-200 bg-white p-4 dark:border-dark-800 dark:bg-dark-900 sm:p-5">
          <Skeleton class="h-5 w-36" />
          <Skeleton class="mt-3 h-4 w-64 max-w-full" />
        </div>
        <div class="mt-5 grid gap-4 md:grid-cols-2">
          <div
            v-for="i in 4"
            :key="i"
            class="rounded-xl border border-gray-200 bg-white p-4 dark:border-dark-800 dark:bg-dark-900 sm:p-5"
          >
            <div class="flex items-center justify-between gap-3">
              <Skeleton class="h-5 w-24" />
              <Skeleton class="h-6 w-16" variant="circle" />
            </div>
            <div class="mt-4 grid grid-cols-3 gap-2">
              <Skeleton v-for="j in 3" :key="j" class="h-14" />
            </div>
            <Skeleton class="mt-4 h-9" />
          </div>
        </div>
      </div>

      <div
        v-else-if="!hasData && errorMessage"
        class="rounded-xl border border-red-200 bg-red-50 p-6 text-red-700 dark:border-red-900/60 dark:bg-red-950/30 dark:text-red-200"
      >
        <div class="flex items-start gap-3">
          <Icon name="exclamationTriangle" size="lg" class="mt-0.5 shrink-0" />
          <div class="min-w-0">
            <h2 class="text-base font-semibold">{{ t('statusPage.loadFailedTitle') }}</h2>
            <p class="mt-1 text-sm">{{ t('statusPage.loadFailedDesc') }}</p>
            <p class="mt-2 text-xs break-words opacity-80">
              {{ t('statusPage.errorDetail', { message: errorMessage }) }}
            </p>
            <button
              type="button"
              class="btn btn-secondary mt-4"
              :disabled="refreshing"
              @click="manualRefresh"
            >
              <Icon name="refresh" size="sm" :class="{ 'animate-spin': refreshing }" />
              {{ t('statusPage.retry') }}
            </button>
          </div>
        </div>
      </div>

      <template v-else>
        <div
          v-if="errorMessage"
          class="mb-4 rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-800 dark:border-amber-900/60 dark:bg-amber-950/30 dark:text-amber-200"
        >
          {{ t('statusPage.refreshFailed') }}
        </div>

        <section
          class="rounded-xl border p-4 sm:p-5"
          :class="overallToneClass"
          aria-live="polite"
        >
          <div class="flex items-start gap-3">
            <span
              class="mt-1.5 inline-flex h-3 w-3 shrink-0 rounded-full"
              :class="overallDotClass"
            ></span>
            <div class="min-w-0">
              <h2 class="text-lg font-semibold">{{ overallTitle }}</h2>
              <p class="mt-1 text-sm">{{ overallDescription }}</p>
              <p class="mt-1 text-xs opacity-80">
                {{ t('statusPage.overall.counts', overallCounts) }}
              </p>
              <p
                v-if="overall.state !== 'empty' && overall.state !== 'stale' && overall.counts.stale > 0"
                class="mt-1 text-xs font-medium text-amber-800 dark:text-amber-200"
              >
                {{ t('statusPage.overall.staleDesc', { stale: overall.counts.stale }) }}
              </p>
              <p
                v-if="overall.state !== 'empty' && overall.state !== 'missing' && overall.counts.missing > 0"
                class="mt-1 text-xs font-medium text-amber-800 dark:text-amber-200"
              >
                {{ t('statusPage.overall.missingDesc', { missing: overall.counts.missing }) }}
              </p>

              <div class="mt-3 flex flex-wrap items-center gap-x-4 gap-y-1.5 text-xs opacity-80">
                <span
                  v-for="key in legendKeys"
                  :key="key"
                  class="inline-flex items-center gap-1.5"
                >
                  <span class="inline-block h-2.5 w-2.5 rounded-sm" :class="barClass(key)"></span>
                  {{ t(`statusPage.legend.${key}`) }}
                </span>
              </div>
            </div>
          </div>
        </section>

        <section
          v-for="group in groups"
          :key="group.key"
          class="mt-5"
        >
          <h2 class="mb-3 text-base font-semibold text-gray-900 dark:text-white">
            {{ group.name || t('statusPage.groupFallback', { index: group.index }) }}
          </h2>
          <div class="grid gap-4 md:grid-cols-2">
            <article
              v-for="service in group.services"
              :key="service.key"
              class="rounded-xl border border-gray-200 bg-white p-4 dark:border-dark-800 dark:bg-dark-900 sm:p-5"
            >
            <div class="flex items-start justify-between gap-3">
              <div class="min-w-0">
                <h3 class="truncate text-base font-semibold">{{ service.label }}</h3>
                <p v-if="service.monitorId" class="mt-0.5 text-xs text-gray-500 dark:text-dark-400">
                  ID {{ service.monitorId }}
                </p>
              </div>
              <div class="shrink-0 text-right">
                <p class="text-[11px] text-gray-500 dark:text-dark-400">
                  {{ t('statusPage.currentStatus') }}
                </p>
                <div class="mt-1 flex flex-wrap justify-end gap-1.5">
                  <span
                    v-if="service.stale"
                    class="inline-flex items-center rounded-full bg-amber-100 px-2 py-0.5 text-[11px] font-medium text-amber-700 dark:bg-amber-500/15 dark:text-amber-300"
                  >
                    {{ t('statusPage.stale') }}
                  </span>
                  <span
                    class="inline-flex items-center rounded-full px-2 py-0.5 text-[11px] font-medium"
                    :class="statusPillClass(service.currentStatus)"
                  >
                    {{ statusLabel(service.currentStatus) }}
                  </span>
                </div>
              </div>
            </div>

            <p
              v-if="service.stale"
              class="mt-2 text-xs text-amber-700 dark:text-amber-300"
            >
              {{ t('statusPage.staleHint') }}
            </p>

            <div class="mt-4 grid grid-cols-3 gap-2">
              <div class="min-w-0 rounded-lg bg-gray-50 p-2.5 dark:bg-dark-950/50">
                <p class="text-[11px] leading-tight text-gray-500 dark:text-dark-400">
                  {{ t('statusPage.lastLatency') }}
                </p>
                <p class="mt-1 break-words text-sm font-semibold tabular-nums">
                  {{ formatPing(service.ping) }}
                </p>
              </div>
              <div class="min-w-0 rounded-lg bg-gray-50 p-2.5 dark:bg-dark-950/50">
                <p class="text-[11px] leading-tight text-gray-500 dark:text-dark-400">
                  {{ t('statusPage.lastChecked') }}
                </p>
                <p class="mt-1 break-words text-sm font-semibold tabular-nums">
                  {{ formatLocalTime(service.lastCheckedAt) }}
                </p>
              </div>
              <div class="min-w-0 rounded-lg bg-gray-50 p-2.5 dark:bg-dark-950/50">
                <p class="text-[11px] leading-tight text-gray-500 dark:text-dark-400">
                  {{ t('statusPage.uptime24h') }}
                </p>
                <p class="mt-1 break-words text-sm font-semibold tabular-nums">
                  {{ formatUptime(service.availability24) }}
                </p>
              </div>
            </div>

            <div class="mt-4">
              <div class="flex items-center justify-between gap-2">
                <p class="text-xs font-medium text-gray-500 dark:text-dark-400">
                  {{ t('statusPage.history') }}
                </p>
                <p
                  v-if="service.heartbeats.length > 0"
                  class="text-[11px] text-gray-400 dark:text-dark-500"
                >
                  {{ t('statusPage.historySamples', { count: service.heartbeats.length }) }}
                </p>
              </div>

              <div
                v-if="service.heartbeats.length > 0"
                class="mt-2 flex h-9 items-end gap-[2px] overflow-hidden rounded-lg bg-gray-50 p-1 dark:bg-dark-950/60"
                role="img"
                :aria-label="t('statusPage.historyAria', { name: service.label })"
              >
                <span
                  v-for="(heartbeat, index) in service.heartbeats"
                  :key="`${heartbeat.time}-${index}`"
                  class="h-full min-w-[2px] max-w-[10px] flex-1 rounded-[2px] sm:max-w-[14px]"
                  :class="barClass(heartbeat.status)"
                  :title="heartbeatTitle(heartbeat)"
                ></span>
              </div>
              <p
                v-else
                class="mt-2 rounded-lg bg-gray-50 py-3 text-center text-xs text-gray-500 dark:bg-dark-950/60 dark:text-dark-400"
              >
                {{ t('statusPage.noData') }}
              </p>

              <p
                v-if="service.accumulating"
                class="mt-2 text-[11px] text-gray-500 dark:text-dark-400"
              >
                {{ t('statusPage.accumulating', { count: service.heartbeats.length }) }}
              </p>
            </div>
            </article>
          </div>
        </section>

        <footer
          class="mt-6 flex flex-col gap-3 border-t border-gray-200 pt-4 text-xs text-gray-500 dark:border-dark-800 dark:text-dark-400 sm:flex-row sm:items-center sm:justify-between"
        >
          <p>{{ t('statusPage.footerNote') }}</p>
          <a
            :href="STATUS_PAGE_PUBLIC_URL"
            target="_blank"
            rel="noopener noreferrer"
            class="inline-flex shrink-0 items-center gap-1 text-primary-600 transition-colors hover:text-primary-700 dark:text-primary-400 dark:hover:text-primary-300"
          >
            {{ t('statusPage.fullStatusPage') }}
            <Icon name="externalLink" size="xs" />
          </a>
        </footer>
      </template>
    </main>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import Skeleton from '@/components/common/Skeleton.vue'
import { formatDate } from '@/utils/format'
import {
  STATUS_PAGE_PUBLIC_URL,
  fetchStatusHeartbeats,
  fetchStatusPage,
  type RawHeartbeatResponse,
  type RawStatusPageResponse,
} from '@/api/statusPage'
import {
  buildStatusGroups,
  formatAvailabilityPercent,
  summarizeStatusServices,
  type HeartbeatStatusKind,
  type ServiceStatusKind,
  type StatusGroupView,
  type StatusHeartbeat,
  type StatusServiceView,
} from '@/utils/statusPage'

const REFRESH_INTERVAL_MS = 60_000
const legendKeys: HeartbeatStatusKind[] = ['normal', 'down', 'pending', 'maintenance']

const { t, locale } = useI18n()

const statusPageData = ref<RawStatusPageResponse | null>(null)
const heartbeatData = ref<RawHeartbeatResponse | null>(null)
const initialLoading = ref(true)
const refreshing = ref(false)
const errorMessage = ref('')
const lastUpdatedAt = ref<number | null>(null)
const now = ref(Date.now())

let refreshTimer: number | null = null
let mounted = false

const hasData = computed(() => statusPageData.value !== null && heartbeatData.value !== null)

const groups = computed<StatusGroupView[]>(() =>
  buildStatusGroups(statusPageData.value, heartbeatData.value, now.value)
)

const services = computed<StatusServiceView[]>(() =>
  groups.value.flatMap((group) => group.services)
)

const overall = computed(() => summarizeStatusServices(services.value))

const overallCounts = computed<Record<string, number>>(() => ({
  normal: overall.value.counts.normal,
  down: overall.value.counts.down,
  pending: overall.value.counts.pending,
  maintenance: overall.value.counts.maintenance,
  stale: overall.value.counts.stale,
  missing: overall.value.counts.missing,
  total: services.value.length,
}))

const overallTitle = computed(() => t(`statusPage.overall.${overall.value.state}`))

const overallDescription = computed(() =>
  t(`statusPage.overall.${overall.value.state}Desc`, overallCounts.value)
)

const overallToneClass = computed(() => {
  switch (overall.value.state) {
    case 'allNormal':
      return 'border-emerald-200 bg-emerald-50 text-emerald-900 dark:border-emerald-900/60 dark:bg-emerald-950/30 dark:text-emerald-100'
    case 'outage':
      return 'border-red-200 bg-red-50 text-red-900 dark:border-red-900/60 dark:bg-red-950/30 dark:text-red-100'
    case 'empty':
      return 'border-gray-200 bg-white text-gray-900 dark:border-dark-800 dark:bg-dark-900 dark:text-white'
    case 'pending':
      return 'border-amber-200 bg-amber-50 text-amber-900 dark:border-amber-900/60 dark:bg-amber-950/30 dark:text-amber-100'
    case 'maintenance':
      return 'border-sky-200 bg-sky-50 text-sky-900 dark:border-sky-900/60 dark:bg-sky-950/30 dark:text-sky-100'
    case 'stale':
    case 'missing':
    default:
      return 'border-amber-200 bg-amber-50 text-amber-900 dark:border-amber-900/60 dark:bg-amber-950/30 dark:text-amber-100'
  }
})

const overallDotClass = computed(() => {
  switch (overall.value.state) {
    case 'allNormal':
      return 'bg-emerald-500'
    case 'outage':
      return 'bg-red-500'
    case 'pending':
      return 'bg-amber-500'
    case 'maintenance':
      return 'bg-sky-500'
    case 'empty':
      return 'bg-gray-400'
    case 'stale':
    case 'missing':
    default:
      return 'bg-amber-500'
  }
})

function statusPillClass(status: ServiceStatusKind): string {
  switch (status) {
    case 'normal':
      return 'bg-emerald-100 text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300'
    case 'down':
      return 'bg-red-100 text-red-700 dark:bg-red-500/15 dark:text-red-300'
    case 'pending':
      return 'bg-amber-100 text-amber-700 dark:bg-amber-500/15 dark:text-amber-300'
    case 'maintenance':
      return 'bg-sky-100 text-sky-700 dark:bg-sky-500/15 dark:text-sky-300'
    case 'unknown':
    case 'missing':
    default:
      return 'bg-gray-100 text-gray-600 dark:bg-dark-800 dark:text-dark-300'
  }
}

function statusLabel(status: ServiceStatusKind): string {
  return t(`statusPage.status.${status}`)
}

function barClass(status: HeartbeatStatusKind): string {
  switch (status) {
    case 'normal':
      return 'bg-emerald-500'
    case 'down':
      return 'bg-red-500'
    case 'pending':
      return 'bg-amber-500'
    case 'maintenance':
      return 'bg-sky-500'
    default:
      return 'bg-gray-300 dark:bg-dark-600'
  }
}

function formatLocalTime(timestamp: number | null): string {
  if (timestamp === null || !Number.isFinite(timestamp)) return t('statusPage.noData')
  return formatDate(
    new Date(timestamp),
    {
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
      hour12: false,
    },
    String(locale.value)
  )
}

function formatPing(ping: number | null): string {
  if (ping === null || !Number.isFinite(ping)) return t('statusPage.noData')
  const value = Number.isInteger(ping) ? String(ping) : ping.toFixed(1)
  return `${value} ms`
}

function formatUptime(availability: number | null): string {
  return formatAvailabilityPercent(availability) ?? t('statusPage.noData')
}

function heartbeatTitle(heartbeat: StatusHeartbeat): string {
  const parts = [formatLocalTime(heartbeat.time), statusLabel(heartbeat.status)]
  if (heartbeat.ping !== null) {
    parts.push(formatPing(heartbeat.ping))
  }
  return parts.join(' · ')
}

async function loadStatus(): Promise<void> {
  if (refreshing.value) return
  refreshing.value = true
  now.value = Date.now()

  try {
    const [pageResponse, heartbeatResponse] = await Promise.all([
      fetchStatusPage(),
      fetchStatusHeartbeats(),
    ])
    if (!mounted) return
    statusPageData.value = pageResponse
    heartbeatData.value = heartbeatResponse
    lastUpdatedAt.value = Date.now()
    now.value = Date.now()
    errorMessage.value = ''
  } catch (error) {
    if (!mounted) return
    errorMessage.value = error instanceof Error ? error.message : String(error)
  } finally {
    if (mounted) {
      refreshing.value = false
      initialLoading.value = false
    }
  }
}

function manualRefresh(): void {
  void loadStatus()
}

onMounted(() => {
  mounted = true
  void loadStatus()
  refreshTimer = window.setInterval(() => {
    now.value = Date.now()
    void loadStatus()
  }, REFRESH_INTERVAL_MS)
})

onBeforeUnmount(() => {
  mounted = false
  if (refreshTimer !== null) {
    window.clearInterval(refreshTimer)
    refreshTimer = null
  }
})
</script>
