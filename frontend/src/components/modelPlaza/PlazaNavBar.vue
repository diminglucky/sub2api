<template>
  <header class="sticky top-0 z-30 border-b border-gray-200/80 bg-white/95 backdrop-blur dark:border-dark-700/80 dark:bg-dark-950/95">
    <div class="mx-auto flex h-16 max-w-[1720px] items-center justify-between gap-4 px-4 sm:px-6 lg:px-8">
      <RouterLink to="/" class="flex min-w-0 items-center gap-2.5">
        <template v-if="settings">
          <span class="flex h-8 w-8 shrink-0 items-center justify-center overflow-hidden rounded-lg bg-white ring-1 ring-gray-200 dark:bg-dark-800 dark:ring-dark-700">
            <img :src="siteLogo || '/logo.svg'" alt="Logo" class="h-full w-full object-contain" />
          </span>
          <span class="truncate text-base font-semibold tracking-[-0.02em] text-gray-950 dark:text-white">{{ siteName }}</span>
        </template>
        <template v-else>
          <span class="h-8 w-8 animate-pulse rounded-lg bg-gray-200 dark:bg-dark-700"></span>
          <span class="h-4 w-24 animate-pulse rounded bg-gray-200 dark:bg-dark-700"></span>
        </template>
      </RouterLink>

      <nav class="hidden items-center gap-1 md:flex">
        <RouterLink to="/" class="rounded-md px-3 py-2 text-sm font-medium text-gray-600 transition hover:bg-gray-50 hover:text-gray-950 dark:text-dark-300 dark:hover:bg-dark-800 dark:hover:text-white">{{ t('modelPlaza.nav.home') }}</RouterLink>
        <RouterLink to="/model-plaza" class="rounded-md bg-gray-100 px-3 py-2 text-sm font-medium text-gray-950 dark:bg-dark-800 dark:text-white">{{ t('modelPlaza.nav.pricing') }}</RouterLink>
        <RouterLink to="/docs" class="rounded-md px-3 py-2 text-sm font-medium text-gray-600 transition hover:bg-gray-50 hover:text-gray-950 dark:text-dark-300 dark:hover:bg-dark-800 dark:hover:text-white">{{ t('modelPlaza.nav.docs') }}</RouterLink>
        <RouterLink v-if="isAuthenticated" to="/keys" class="rounded-md px-3 py-2 text-sm font-medium text-gray-600 transition hover:bg-gray-50 hover:text-gray-950 dark:text-dark-300 dark:hover:bg-dark-800 dark:hover:text-white">{{ t('modelPlaza.nav.keys') }}</RouterLink>
      </nav>

      <div class="flex shrink-0 items-center gap-2">
        <RouterLink v-if="isAuthenticated" :to="backTarget" class="inline-flex items-center justify-center rounded-lg bg-primary-500 px-4 py-2 text-sm font-semibold text-white transition hover:bg-primary-400">
          {{ t('modelPlaza.nav.backToDashboard') }}
        </RouterLink>
        <template v-else>
          <RouterLink :to="{ path: '/login', query: { redirect: '/model-plaza' } }" class="hidden rounded-lg px-3 py-2 text-sm font-medium text-gray-700 transition hover:bg-gray-50 dark:text-dark-200 dark:hover:bg-dark-800 sm:inline-flex">{{ t('modelPlaza.nav.login') }}</RouterLink>
          <RouterLink :to="{ path: '/register', query: { redirect: '/model-plaza' } }" class="inline-flex items-center justify-center rounded-lg bg-primary-500 px-4 py-2 text-sm font-semibold text-white transition hover:bg-primary-400">{{ t('modelPlaza.nav.register') }}</RouterLink>
        </template>
      </div>
    </div>
  </header>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { sanitizeUrl } from '@/utils/url'
import { normalizeBrandName } from '@/utils/brand'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'

const { t } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()

const settings = computed(() => appStore.cachedPublicSettings)
const siteName = computed(() => normalizeBrandName(settings.value?.site_name))
const siteLogo = computed(() => sanitizeUrl(settings.value?.site_logo || '', { allowRelative: true, allowDataUrl: true }))
const isAuthenticated = computed(() => authStore.isAuthenticated)
const backTarget = computed(() => (authStore.isAdmin ? '/admin/dashboard' : '/dashboard'))
</script>