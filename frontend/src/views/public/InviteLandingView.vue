<template>
  <div class="relative flex min-h-screen flex-col overflow-hidden bg-gradient-to-br from-gray-50 via-primary-50/30 to-gray-100 dark:from-dark-950 dark:via-dark-900 dark:to-dark-950">
    <!-- Background Decorations -->
    <div class="pointer-events-none absolute inset-0 overflow-hidden">
      <div class="absolute -right-40 -top-40 h-96 w-96 rounded-full bg-primary-400/20 blur-3xl"></div>
      <div class="absolute -bottom-40 -left-40 h-96 w-96 rounded-full bg-primary-500/15 blur-3xl"></div>
      <div class="absolute inset-0 bg-[linear-gradient(rgba(20,184,166,0.03)_1px,transparent_1px),linear-gradient(90deg,rgba(20,184,166,0.03)_1px,transparent_1px)] bg-[size:64px_64px]"></div>
    </div>

    <!-- Header -->
    <header class="relative z-20 px-6 py-4">
      <nav class="mx-auto flex max-w-6xl items-center justify-between">
        <RouterLink to="/home" class="flex items-center gap-2" :aria-label="siteName">
          <div class="h-10 w-10 overflow-hidden rounded-xl shadow-md">
            <img :src="siteLogo || '/logo.png'" alt="Logo" class="h-full w-full object-contain" />
          </div>
          <span class="hidden text-base font-semibold text-gray-900 dark:text-white sm:inline">{{ siteName }}</span>
        </RouterLink>

        <div class="flex items-center gap-3">
          <LocaleSwitcher />
          <RouterLink
            v-if="!isAuthenticated"
            to="/login"
            class="rounded-lg px-3 py-2 text-sm font-medium text-gray-600 transition-colors hover:bg-gray-100 hover:text-gray-900 dark:text-dark-300 dark:hover:bg-dark-800 dark:hover:text-white"
          >
            {{ t('invite.login') }}
          </RouterLink>
          <RouterLink
            :to="isAuthenticated ? '/affiliate' : '/register'"
            class="rounded-lg bg-primary-600 px-4 py-2 text-sm font-semibold text-white shadow-sm shadow-primary-600/20 transition hover:bg-primary-700"
          >
            {{ isAuthenticated ? t('invite.goToAffiliate') : t('invite.joinNow') }}
          </RouterLink>
        </div>
      </nav>
    </header>

    <main class="relative z-10 mx-auto w-full max-w-6xl flex-1 px-6 pb-16 pt-10 sm:pt-16">
      <!-- Hero -->
      <section class="mx-auto max-w-3xl text-center">
        <span class="inline-flex items-center gap-1.5 rounded-full border border-primary-200 bg-primary-50 px-3 py-1 text-xs font-semibold text-primary-700 dark:border-primary-500/30 dark:bg-primary-500/10 dark:text-primary-300">
          <Icon name="link" size="xs" />
          {{ t('invite.badge') }}
        </span>
        <h1 class="mt-5 text-3xl font-bold tracking-tight text-gray-950 dark:text-white sm:text-5xl">
          {{ t('invite.heroTitle') }}
        </h1>
        <p class="mx-auto mt-5 max-w-2xl text-base leading-7 text-gray-600 dark:text-dark-300 sm:text-lg">
          {{ t('invite.heroDescription') }}
        </p>
        <div class="mt-8 flex flex-col items-center justify-center gap-3 sm:flex-row">
          <RouterLink
            :to="isAuthenticated ? '/affiliate' : '/register'"
            class="inline-flex w-full items-center justify-center gap-2 rounded-xl bg-primary-600 px-6 py-3 text-sm font-semibold text-white shadow-lg shadow-primary-600/25 transition hover:bg-primary-700 sm:w-auto"
          >
            {{ isAuthenticated ? t('invite.goToAffiliate') : t('invite.ctaPrimary') }}
            <Icon name="arrowRight" size="sm" />
          </RouterLink>
          <RouterLink
            v-if="isAuthenticated"
            to="/dashboard"
            class="inline-flex w-full items-center justify-center rounded-xl border border-gray-200 bg-white px-6 py-3 text-sm font-semibold text-gray-700 transition hover:bg-gray-50 dark:border-dark-700 dark:bg-dark-900 dark:text-dark-200 dark:hover:bg-dark-800 sm:w-auto"
          >
            {{ t('invite.goToDashboard') }}
          </RouterLink>
          <RouterLink
            v-else
            to="/login"
            class="inline-flex w-full items-center justify-center rounded-xl border border-gray-200 bg-white px-6 py-3 text-sm font-semibold text-gray-700 transition hover:bg-gray-50 dark:border-dark-700 dark:bg-dark-900 dark:text-dark-200 dark:hover:bg-dark-800 sm:w-auto"
          >
            {{ t('invite.ctaSecondary') }}
          </RouterLink>
        </div>
      </section>

      <!-- Rate Card -->
      <section v-if="rebateRate !== null" class="mx-auto mt-12 max-w-2xl">
        <div class="rounded-2xl border border-primary-100 bg-white/80 p-6 text-center shadow-sm backdrop-blur dark:border-dark-700 dark:bg-dark-900/80">
          <p class="text-sm font-medium text-gray-500 dark:text-dark-400">{{ t('invite.rate.label') }}</p>
          <p class="mt-2 text-5xl font-bold tracking-tight text-primary-600 dark:text-primary-400">
            {{ formattedRebateRate }}<span class="ml-1 text-2xl font-semibold">%</span>
          </p>
          <p class="mt-3 text-sm leading-6 text-gray-500 dark:text-dark-400">
            {{ t('invite.rate.hint', { rate: formattedRebateRate }) }}
          </p>
        </div>
      </section>

      <!-- Steps -->
      <section class="mt-16">
        <h2 class="text-center text-2xl font-bold text-gray-950 dark:text-white">{{ t('invite.steps.title') }}</h2>
        <div class="mt-8 grid gap-6 md:grid-cols-3">
          <div
            v-for="(step, index) in steps"
            :key="step.title"
            class="rounded-2xl border border-gray-200 bg-white p-6 shadow-sm dark:border-dark-700 dark:bg-dark-900"
          >
            <div class="flex h-10 w-10 items-center justify-center rounded-xl bg-primary-50 text-primary-600 dark:bg-primary-500/10 dark:text-primary-300">
              <span class="text-sm font-bold">{{ index + 1 }}</span>
            </div>
            <h3 class="mt-4 text-base font-semibold text-gray-950 dark:text-white">{{ step.title }}</h3>
            <p class="mt-2 text-sm leading-6 text-gray-600 dark:text-dark-300">{{ step.description }}</p>
          </div>
        </div>
      </section>

      <!-- Payout Options -->
      <section class="mt-16">
        <h2 class="text-center text-2xl font-bold text-gray-950 dark:text-white">{{ t('invite.payout.title') }}</h2>
        <div class="mt-8 grid gap-6 md:grid-cols-2">
          <div class="rounded-2xl border border-gray-200 bg-white p-6 shadow-sm dark:border-dark-700 dark:bg-dark-900">
            <div class="flex h-10 w-10 items-center justify-center rounded-xl bg-emerald-50 text-emerald-600 dark:bg-emerald-500/10 dark:text-emerald-300">
              <Icon name="sync" size="sm" />
            </div>
            <h3 class="mt-4 text-base font-semibold text-gray-950 dark:text-white">{{ t('invite.payout.transferTitle') }}</h3>
            <p class="mt-2 text-sm leading-6 text-gray-600 dark:text-dark-300">{{ t('invite.payout.transferDescription') }}</p>
          </div>
          <div class="rounded-2xl border border-gray-200 bg-white p-6 shadow-sm dark:border-dark-700 dark:bg-dark-900">
            <div class="flex h-10 w-10 items-center justify-center rounded-xl bg-primary-50 text-primary-600 dark:bg-primary-500/10 dark:text-primary-300">
              <Icon name="chart" size="sm" />
            </div>
            <h3 class="mt-4 text-base font-semibold text-gray-950 dark:text-white">{{ t('invite.payout.withdrawTitle') }}</h3>
            <p class="mt-2 text-sm leading-6 text-gray-600 dark:text-dark-300">{{ t('invite.payout.withdrawDescription') }}</p>
          </div>
        </div>
      </section>

      <!-- FAQ -->
      <section class="mx-auto mt-16 max-w-3xl">
        <h2 class="text-center text-2xl font-bold text-gray-950 dark:text-white">{{ t('invite.faq.title') }}</h2>
        <div class="mt-8 space-y-4">
          <div
            v-for="item in faqs"
            :key="item.question"
            class="rounded-xl border border-gray-200 bg-white p-5 dark:border-dark-700 dark:bg-dark-900"
          >
            <h3 class="text-sm font-semibold text-gray-950 dark:text-white">{{ item.question }}</h3>
            <p class="mt-2 text-sm leading-6 text-gray-600 dark:text-dark-300">{{ item.answer }}</p>
          </div>
        </div>
      </section>

      <!-- Bottom CTA -->
      <section class="mt-16">
        <div class="rounded-3xl bg-gradient-to-r from-primary-600 to-primary-500 px-6 py-10 text-center shadow-xl shadow-primary-600/20 sm:px-12">
          <h2 class="text-2xl font-bold text-white sm:text-3xl">{{ t('invite.bottomCta.title') }}</h2>
          <p class="mx-auto mt-3 max-w-xl text-sm leading-6 text-primary-50">{{ t('invite.bottomCta.description') }}</p>
          <RouterLink
            :to="isAuthenticated ? '/affiliate' : '/register'"
            class="mt-6 inline-flex items-center justify-center gap-2 rounded-xl bg-white px-6 py-3 text-sm font-semibold text-primary-700 shadow-sm transition hover:bg-primary-50"
          >
            {{ isAuthenticated ? t('invite.goToAffiliate') : t('invite.ctaPrimary') }}
            <Icon name="arrowRight" size="sm" />
          </RouterLink>
        </div>
      </section>
    </main>

    <!-- Footer -->
    <footer class="relative z-10 border-t border-gray-200/50 px-6 py-8 dark:border-dark-800/50">
      <div class="mx-auto flex max-w-6xl flex-col items-center justify-center gap-4 text-center sm:flex-row sm:text-left">
        <p class="text-sm text-gray-500 dark:text-dark-400">
          &copy; {{ currentYear }} {{ siteName }}. {{ t('home.footer.allRightsReserved') }}
        </p>
        <div class="flex flex-wrap items-center justify-center gap-x-5 gap-y-2 sm:justify-start">
          <RouterLink to="/legal/terms" class="text-sm text-gray-500 transition-colors hover:text-gray-700 dark:text-dark-400 dark:hover:text-white">
            {{ t('legal.documents.terms') }}
          </RouterLink>
          <RouterLink to="/legal/privacy" class="text-sm text-gray-500 transition-colors hover:text-gray-700 dark:text-dark-400 dark:hover:text-white">
            {{ t('legal.documents.privacy') }}
          </RouterLink>
          <RouterLink to="/legal/refund" class="text-sm text-gray-500 transition-colors hover:text-gray-700 dark:text-dark-400 dark:hover:text-white">
            {{ t('legal.documents.refund') }}
          </RouterLink>
        </div>
      </div>
    </footer>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuthStore, useAppStore } from '@/stores'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import Icon from '@/components/icons/Icon.vue'
import { useSeoMeta } from '@/composables/useSeoMeta'

const { t } = useI18n()
const authStore = useAuthStore()
const appStore = useAppStore()

useSeoMeta({
  titleKey: 'invite.seoTitle',
  descriptionKey: 'invite.seoDescription',
})

const isAuthenticated = computed(() => authStore.isAuthenticated)
const siteName = computed(() => appStore.siteName || 'Sub2API')
const siteLogo = computed(() => appStore.siteLogo)
const currentYear = computed(() => new Date().getFullYear())

// 展示后台上配置的全局返现比例；未启用返现或读取失败时不展示比例卡片。
const rebateRate = computed<number | null>(() => {
  if (!appStore.cachedPublicSettings?.affiliate_enabled) return null
  const rate = Number(appStore.cachedPublicSettings?.affiliate_rebate_rate)
  return Number.isFinite(rate) && rate > 0 ? rate : null
})
const formattedRebateRate = computed(() => {
  const rate = rebateRate.value ?? 0
  return Number.isInteger(rate) ? String(rate) : rate.toFixed(2).replace(/0+$/, '').replace(/\.$/, '')
})

const steps = computed(() => [
  { title: t('invite.steps.step1Title'), description: t('invite.steps.step1Description') },
  { title: t('invite.steps.step2Title'), description: t('invite.steps.step2Description') },
  { title: t('invite.steps.step3Title'), description: t('invite.steps.step3Description') },
])

const faqs = computed(() => [
  { question: t('invite.faq.q1'), answer: t('invite.faq.a1') },
  { question: t('invite.faq.q2'), answer: t('invite.faq.a2') },
  { question: t('invite.faq.q3'), answer: t('invite.faq.a3') },
  { question: t('invite.faq.q4'), answer: t('invite.faq.a4') },
])

onMounted(() => {
  if (!appStore.publicSettingsLoaded) {
    appStore.fetchPublicSettings().catch(() => {})
  }
})
</script>
