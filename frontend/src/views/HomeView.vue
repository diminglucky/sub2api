<template>
  <!-- Custom Home Content: Full Page Mode -->
  <div v-if="hasHomeContent" class="min-h-screen">
    <!-- iframe mode -->
    <iframe
      v-if="isHomeContentUrl"
      :src="homeContent.trim()"
      class="h-screen w-full border-0"
      allowfullscreen
    ></iframe>
    <!-- HTML mode - SECURITY: homeContent is admin-only setting, XSS risk is acceptable -->
    <div v-else v-html="homeContent"></div>
  </div>

  <!-- Compact Home Page -->
  <div
    v-else-if="compactHomeEnabled"
    data-testid="compact-home"
    class="flex min-h-screen flex-col bg-gray-50 text-gray-900 dark:bg-dark-950 dark:text-white"
  >
    <header class="border-b border-gray-200 px-4 py-4 sm:px-6 dark:border-dark-800">
      <nav class="mx-auto flex max-w-5xl flex-wrap items-center justify-between gap-3 sm:gap-4">
        <div class="flex min-w-0 flex-1 items-center gap-3">
          <img
            :src="siteLogo || '/logo.svg'"
            alt="Logo"
            class="h-9 w-9 shrink-0 rounded-lg object-contain"
          />
          <span class="min-w-0 truncate text-base font-semibold">{{ siteName }}</span>
        </div>
        <div class="flex max-w-full shrink-0 flex-wrap items-center justify-end gap-2">
          <router-link to="/docs" class="inline-flex h-10 items-center gap-1.5 rounded-lg px-2.5 text-sm font-medium text-gray-600 hover:bg-gray-100 dark:text-dark-300 dark:hover:bg-dark-800">
            <Icon name="book" size="sm" />{{ t('apiDocs.title') }}
          </router-link>
          <LocaleSwitcher />
          <a
            v-if="docUrl"
            :href="docUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg text-gray-500 hover:bg-gray-100 dark:text-dark-400 dark:hover:bg-dark-800"
            :title="t('home.viewDocs')"
          >
            <Icon name="book" size="md" />
          </a>
          <router-link
            v-if="showModelPlazaEntry"
            to="/model-plaza"
            class="flex h-10 shrink-0 items-center gap-1.5 rounded-lg px-2.5 text-sm font-medium text-gray-500 hover:bg-gray-100 hover:text-gray-700 dark:text-dark-400 dark:hover:bg-dark-800 dark:hover:text-white"
            :title="t('nav.modelPlaza')"
          >
            <Icon name="grid" size="md" />
            <span class="hidden sm:inline">{{ t('nav.modelPlaza') }}</span>
          </router-link>
          <button
            class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg text-gray-500 hover:bg-gray-100 dark:text-dark-400 dark:hover:bg-dark-800"
            :title="isDark ? t('home.switchToLight') : t('home.switchToDark')"
            @click="toggleTheme"
          >
            <Icon v-if="isDark" name="sun" size="md" />
            <Icon v-else name="moon" size="md" />
          </button>
          <router-link
            :to="isAuthenticated ? dashboardPath : '/login'"
            class="inline-flex min-h-10 shrink-0 items-center justify-center rounded-lg bg-gray-900 px-4 py-2 text-sm font-medium text-white hover:bg-gray-800 dark:bg-white dark:text-gray-900 dark:hover:bg-gray-200"
          >
            {{ isAuthenticated ? t('home.dashboard') : t('home.login') }}
          </router-link>
        </div>
      </nav>
    </header>

    <main class="flex min-w-0 flex-1 items-center justify-center px-4 py-16 sm:px-6">
      <div class="min-w-0 max-w-2xl text-center">
        <img
          :src="siteLogo || '/logo.svg'"
          alt="Logo"
          class="mx-auto mb-6 h-20 w-20 rounded-2xl object-contain"
        />
        <h1 class="[overflow-wrap:anywhere] text-3xl font-bold md:text-4xl">{{ siteName }}</h1>
        <p class="mt-4 whitespace-pre-wrap [overflow-wrap:anywhere] text-base text-gray-600 dark:text-dark-300">{{ siteSubtitle }}</p>
        <router-link
          :to="isAuthenticated ? dashboardPath : '/login'"
          class="mt-8 inline-flex min-h-10 items-center justify-center rounded-lg bg-primary-600 px-5 py-2.5 text-sm font-medium text-white hover:bg-primary-700"
        >
          {{ isAuthenticated ? t('home.goToDashboard') : t('home.login') }}
        </router-link>
      </div>
    </main>

    <footer class="min-w-0 border-t border-gray-200 px-4 py-5 text-center text-sm text-gray-500 [overflow-wrap:anywhere] sm:px-6 dark:border-dark-800 dark:text-dark-400">
      &copy; {{ currentYear }} {{ siteName }}
    </footer>
  </div>

  <!-- Default Home Page -->
  <div v-else class="min-h-screen bg-[#fcfaf7] text-[#171513] dark:bg-dark-950 dark:text-white">
    <header class="sticky inset-x-0 top-0 z-30 border-b border-[#eadfd4] bg-[#fcfaf7]/90 backdrop-blur-xl dark:border-dark-800 dark:bg-dark-950/90">
      <nav class="mx-auto flex h-[72px] max-w-7xl items-center gap-4 px-4 sm:px-6 lg:px-8">
        <router-link to="/" class="flex min-w-0 items-center gap-2.5" aria-label="Home">
          <img :src="siteLogo || '/logo.svg'" alt="Logo" class="h-8 w-8 rounded-lg object-contain" />
          <span class="truncate text-lg font-semibold tracking-tight">{{ siteName }}</span>
        </router-link>
        <div class="ml-auto hidden items-center gap-7 text-sm text-[#746d67] lg:flex dark:text-dark-300">
          <a v-if="docUrl" :href="docUrl" target="_blank" rel="noopener noreferrer" class="transition-colors hover:text-[#171513] dark:hover:text-white">{{ t('home.docs') }}</a>
          <router-link v-if="showModelPlazaEntry" to="/model-plaza" class="transition-colors hover:text-[#171513] dark:hover:text-white">{{ t('nav.modelPlaza') }}</router-link>
        </div>
        <div class="ml-auto flex items-center gap-1.5 sm:gap-2 lg:ml-0">
          <router-link to="/docs" class="inline-flex h-9 shrink-0 items-center gap-1.5 rounded-full px-2 text-xs font-medium text-[#746d67] transition hover:bg-[#ffeadc] hover:text-[#171513] sm:px-3 sm:text-sm dark:text-dark-300 dark:hover:bg-dark-800 dark:hover:text-white">
            <Icon name="book" size="sm" class="hidden sm:block" />{{ t('apiDocs.title') }}
          </router-link>
          <LocaleSwitcher />
          <button class="flex h-9 w-9 items-center justify-center rounded-full text-[#746d67] transition hover:bg-[#ffeadc] hover:text-[#171513] dark:text-dark-300 dark:hover:bg-dark-800 dark:hover:text-white" :title="isDark ? t('home.switchToLight') : t('home.switchToDark')" @click="toggleTheme">
            <Icon v-if="isDark" name="sun" size="sm" />
            <Icon v-else name="moon" size="sm" />
          </button>
          <router-link :to="isAuthenticated ? dashboardPath : '/login'" class="hidden h-9 items-center justify-center rounded-full bg-[#fb6415] px-4 text-sm font-medium text-black transition hover:bg-[#ff7a33] sm:inline-flex">
            {{ isAuthenticated ? t('home.dashboard') : t('home.login') }}
          </router-link>
          <router-link :to="isAuthenticated ? dashboardPath : '/login'" class="flex h-9 w-9 items-center justify-center rounded-full bg-[#fb6415] text-sm font-semibold text-black sm:hidden" :aria-label="isAuthenticated ? t('home.dashboard') : t('home.login')">
            <span v-if="isAuthenticated">{{ userInitial }}</span><Icon v-else name="arrowRight" size="sm" />
          </router-link>
        </div>
      </nav>
    </header>

    <main>
      <section id="overview" class="home-hero relative overflow-hidden border-b border-[#eadfd4] dark:border-dark-800">
        <div class="home-hero__aurora pointer-events-none absolute inset-0"></div>
        <div class="home-hero__grid pointer-events-none absolute inset-0"></div>
        <div class="relative mx-auto grid max-w-7xl items-center gap-14 px-4 pb-20 pt-16 sm:px-6 lg:grid-cols-[minmax(0,1fr)_560px] lg:px-8 lg:pb-24 lg:pt-20">
          <div class="max-w-3xl">
            <p class="mb-6 inline-flex rounded-full border border-[#eadfd4] bg-white/65 px-3.5 py-1.5 text-[11px] font-semibold uppercase tracking-[0.18em] text-[#746d67] shadow-[0_8px_24px_rgba(91,64,46,0.04)] backdrop-blur dark:border-dark-700 dark:bg-dark-900/70 dark:text-dark-300">AI API Gateway</p>
            <h1 class="max-w-3xl text-[clamp(3.8rem,7vw,6rem)] font-bold leading-[0.9] tracking-[-0.055em] text-[#171513] dark:text-white">
              <span class="block">{{ siteName }}</span>
              <span class="mt-3 block bg-gradient-to-r from-[#171513] via-[#9b806f] to-[#fb6415] bg-clip-text text-transparent lg:whitespace-nowrap dark:from-white dark:via-[#f4d7c5] dark:to-[#fb6415]">AI GATEWAY.</span>
            </h1>
            <p class="mt-7 max-w-2xl text-base leading-8 text-[#746d67] sm:text-lg dark:text-dark-300">{{ siteSubtitle }}</p>
            <p class="mt-3 max-w-2xl text-sm leading-7 text-[#8b7d72] sm:text-base dark:text-dark-400">{{ t('home.heroDescription') }}</p>
            <div class="mt-9 flex flex-col gap-3 sm:flex-row">
              <router-link :to="isAuthenticated ? dashboardPath : '/login'" class="inline-flex h-12 items-center justify-center gap-2 rounded-full bg-[#fb6415] px-7 text-sm font-semibold text-[#171513] shadow-[0_12px_28px_rgba(251,100,21,0.22)] transition hover:-translate-y-0.5 hover:bg-[#ff7a33] hover:shadow-[0_16px_34px_rgba(251,100,21,0.28)]">
                {{ isAuthenticated ? t('home.goToDashboard') : t('home.getStarted') }}<Icon name="arrowRight" size="sm" />
              </router-link>
              <a v-if="docUrl" :href="docUrl" target="_blank" rel="noopener noreferrer" class="inline-flex h-12 items-center justify-center rounded-full border border-[#d8c7b8] bg-white/70 px-7 text-sm font-medium text-[#171513] transition hover:border-[#bfa997] hover:bg-white dark:border-dark-700 dark:bg-dark-900/70 dark:text-dark-100 dark:hover:bg-dark-800">{{ t('home.viewDocs') }}</a>
              <a v-else-if="showModelPlazaEntry" href="#pricing" class="inline-flex h-12 items-center justify-center rounded-full border border-[#d8c7b8] bg-white/70 px-7 text-sm font-medium text-[#171513] transition hover:border-[#bfa997] hover:bg-white dark:border-dark-700 dark:bg-dark-900/70 dark:text-dark-100 dark:hover:bg-dark-800">{{ t('homePricing.viewPricing') }}</a>
            </div>
          </div>
          <div class="relative flex justify-center lg:justify-end">
            <GatewayOrb :providers="gatewayOrbProviders" />
          </div>
        </div>
      </section>

      <section class="mx-auto max-w-7xl px-4 py-14 sm:px-6 lg:px-8">
        <div class="grid gap-3 sm:grid-cols-3">
          <div class="flex items-center gap-3 rounded-xl border border-[#eadfd4] bg-white/70 px-4 py-3 dark:border-dark-800 dark:bg-dark-900/70"><Icon name="swap" size="sm" class="text-[#fb6415]" /><span class="text-sm font-medium text-[#443b36] dark:text-dark-200">{{ t('home.tags.subscriptionToApi') }}</span></div>
          <div class="flex items-center gap-3 rounded-xl border border-[#eadfd4] bg-white/70 px-4 py-3 dark:border-dark-800 dark:bg-dark-900/70"><Icon name="shield" size="sm" class="text-[#fb6415]" /><span class="text-sm font-medium text-[#443b36] dark:text-dark-200">{{ t('home.tags.stickySession') }}</span></div>
          <div class="flex items-center gap-3 rounded-xl border border-[#eadfd4] bg-white/70 px-4 py-3 dark:border-dark-800 dark:bg-dark-900/70"><Icon name="chart" size="sm" class="text-[#fb6415]" /><span class="text-sm font-medium text-[#443b36] dark:text-dark-200">{{ t('home.tags.realtimeBilling') }}</span></div>
        </div>
      </section>

      <HomePricingPreview :visible="showModelPlazaEntry" :show-entry="showModelPlazaEntry" :can-manage="isAdmin" />

      <section id="features" class="border-y border-[#eadfd4] bg-[#fff7ef] py-20 dark:border-dark-800 dark:bg-dark-900/50">
        <div class="mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
          <div class="mb-10 max-w-2xl"><p class="text-xs font-semibold uppercase tracking-[0.18em] text-[#fb6415]">Core capabilities</p><h2 class="mt-3 text-3xl font-semibold tracking-tight text-[#171513] sm:text-4xl dark:text-white">{{ t('home.providers.title') }}</h2><p class="mt-4 text-base leading-7 text-[#746d67] dark:text-dark-300">{{ t('home.providers.description') }}</p></div>
          <div class="grid gap-4 md:grid-cols-3">
            <article class="rounded-2xl border border-[#eadfd4] bg-[#fcfaf7] p-6 dark:border-dark-700 dark:bg-dark-900"><div class="mb-5 flex h-10 w-10 items-center justify-center rounded-xl bg-[#ffeadc] text-[#fb6415] dark:bg-[#3c2418]"><Icon name="server" size="md" /></div><h3 class="text-lg font-semibold">{{ t('home.features.unifiedGateway') }}</h3><p class="mt-3 text-sm leading-7 text-[#746d67] dark:text-dark-300">{{ t('home.features.unifiedGatewayDesc') }}</p></article>
            <article class="rounded-2xl border border-[#eadfd4] bg-[#fcfaf7] p-6 dark:border-dark-700 dark:bg-dark-900"><div class="mb-5 flex h-10 w-10 items-center justify-center rounded-xl bg-[#ffeadc] text-[#fb6415] dark:bg-[#3c2418]"><Icon name="users" size="md" /></div><h3 class="text-lg font-semibold">{{ t('home.features.multiAccount') }}</h3><p class="mt-3 text-sm leading-7 text-[#746d67] dark:text-dark-300">{{ t('home.features.multiAccountDesc') }}</p></article>
            <article class="rounded-2xl border border-[#eadfd4] bg-[#fcfaf7] p-6 dark:border-dark-700 dark:bg-dark-900"><div class="mb-5 flex h-10 w-10 items-center justify-center rounded-xl bg-[#ffeadc] text-[#fb6415] dark:bg-[#3c2418]"><Icon name="chart" size="md" /></div><h3 class="text-lg font-semibold">{{ t('home.features.balanceQuota') }}</h3><p class="mt-3 text-sm leading-7 text-[#746d67] dark:text-dark-300">{{ t('home.features.balanceQuotaDesc') }}</p></article>
          </div>
        </div>
      </section>

      <section id="providers" class="mx-auto max-w-7xl px-4 py-20 sm:px-6 lg:px-8">
        <div class="grid gap-10 lg:grid-cols-[minmax(0,0.8fr)_minmax(0,1.2fr)] lg:items-center"><div><p class="text-xs font-semibold uppercase tracking-[0.18em] text-[#fb6415]">Supported models</p><h2 class="mt-3 text-3xl font-semibold tracking-tight sm:text-4xl">{{ t('home.providers.title') }}</h2><p class="mt-4 text-base leading-7 text-[#746d67] dark:text-dark-300">{{ t('home.providers.description') }}</p></div><div class="flex flex-wrap gap-3">
          <div v-for="provider in [{ key: 'claude', letter: 'C' }, { key: 'gpt', letter: 'G' }, { key: 'gemini', letter: 'G' }, { key: 'antigravity', letter: 'A' }]" :key="provider.key" class="flex items-center gap-3 rounded-xl border border-[#eadfd4] bg-white px-4 py-3 dark:border-dark-800 dark:bg-dark-900"><span class="flex h-8 w-8 items-center justify-center rounded-lg bg-[#ffeadc] text-sm font-bold text-[#fb6415] dark:bg-[#3c2418]">{{ provider.letter }}</span><span class="text-sm font-medium">{{ provider.key === 'gpt' ? 'GPT' : t(`home.providers.${provider.key}`) }}</span><span class="rounded-full bg-[#ffeadc] px-2 py-0.5 text-[10px] font-semibold text-[#9d3e0a] dark:bg-[#3c2418] dark:text-[#ffb287]">{{ t('home.providers.supported') }}</span>
          </div><div class="flex items-center gap-3 rounded-xl border border-dashed border-[#d8c7b8] px-4 py-3 text-[#8b7d72] dark:border-dark-700 dark:text-dark-400"><span class="flex h-8 w-8 items-center justify-center rounded-lg bg-[#ffeadc] text-sm font-bold dark:bg-dark-800">+</span><span class="text-sm">{{ t('home.providers.more') }}</span></div>
        </div></div>
      </section>

      <section class="border-t border-[#eadfd4] bg-[#fff7ef] py-20 dark:border-dark-800 dark:bg-dark-900/40">
        <div class="mx-auto max-w-4xl px-4 text-center sm:px-6 lg:px-8">
          <p class="text-xs font-semibold uppercase tracking-[0.18em] text-[#fb6415]">{{ t('home.getStarted') }}</p>
          <h2 class="mt-4 text-3xl font-semibold tracking-tight text-[#171513] sm:text-4xl dark:text-white">{{ siteName }} API Gateway</h2>
          <p class="mx-auto mt-4 max-w-2xl text-sm leading-7 text-[#746d67] dark:text-dark-300">{{ siteSubtitle }}</p>
          <router-link :to="isAuthenticated ? dashboardPath : '/login'" class="mt-8 inline-flex h-11 items-center justify-center gap-2 rounded-full bg-[#fb6415] px-6 text-sm font-semibold text-black transition hover:bg-[#ff7a33]">{{ isAuthenticated ? t('home.goToDashboard') : t('home.getStarted') }}<Icon name="arrowRight" size="sm" /></router-link>
        </div>
      </section>
    </main>

    <footer class="border-t border-[#eadfd4] px-4 py-8 dark:border-dark-800"><div class="mx-auto flex max-w-7xl flex-col items-center justify-between gap-4 text-center text-sm text-[#8b7d72] sm:flex-row sm:text-left dark:text-dark-400"><p>&copy; {{ currentYear }} {{ siteName }}. {{ t('home.footer.allRightsReserved') }}</p><a v-if="docUrl" :href="docUrl" target="_blank" rel="noopener noreferrer" class="transition hover:text-[#fb6415]">{{ t('home.docs') }}</a></div></footer>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuthStore, useAppStore } from '@/stores'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import Icon from '@/components/icons/Icon.vue'
import { sanitizeUrl } from '@/utils/url'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'
import HomePricingPreview from '@/components/home/HomePricingPreview.vue'
import GatewayOrb from '@/components/home/GatewayOrb.vue'
import { normalizeBrandName } from '@/utils/brand'

const { t } = useI18n()

const authStore = useAuthStore()
const appStore = useAppStore()

const gatewayOrbProviders = [
  { name: 'OpenAI', x: 11, y: 10, delay: 0 },
  { name: 'Anthropic', x: 81, y: 19, delay: 1800 },
  { name: 'Google Gemini', x: 12, y: 74, delay: 3400 },
  { name: 'DeepSeek', x: 84, y: 81, delay: 5100 },
]
// Site settings - directly from appStore (already initialized from injected config)
const siteName = computed(() => normalizeBrandName(appStore.cachedPublicSettings?.site_name || appStore.siteName))
const siteLogo = computed(() => sanitizeUrl(appStore.cachedPublicSettings?.site_logo || appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
const siteSubtitle = computed(() => appStore.cachedPublicSettings?.site_subtitle || 'AI API Gateway Platform')
const docUrl = computed(() => sanitizeUrl(appStore.cachedPublicSettings?.doc_url || appStore.docUrl || ''))
const homeContent = computed(() => appStore.cachedPublicSettings?.home_content || '')
const hasHomeContent = computed(() => homeContent.value.trim().length > 0)
const compactHomeEnabled = computed(() => appStore.cachedPublicSettings?.compact_home_enabled === true)
const modelPlazaEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.modelPlaza))

// Check if homeContent is a URL (for iframe display)
const isHomeContentUrl = computed(() => {
  const content = homeContent.value.trim()
  return content.startsWith('http://') || content.startsWith('https://')
})

// Theme
const isDark = ref(document.documentElement.classList.contains('dark'))

// Auth state
const isAuthenticated = computed(() => authStore.isAuthenticated)
const modelPlazaRequiresAuth = computed(
  () => appStore.cachedPublicSettings?.model_plaza_require_auth === true,
)
const showModelPlazaEntry = computed(
  () => modelPlazaEnabled.value && (isAuthenticated.value || !modelPlazaRequiresAuth.value),
)
const isAdmin = computed(() => authStore.isAdmin)
const dashboardPath = computed(() => isAdmin.value ? '/admin/dashboard' : '/dashboard')
const userInitial = computed(() => {
  const user = authStore.user
  if (!user || !user.email) return ''
  return user.email.charAt(0).toUpperCase()
})

// Current year for footer
const currentYear = computed(() => new Date().getFullYear())

// Toggle theme
function toggleTheme() {
  isDark.value = !isDark.value
  document.documentElement.classList.toggle('dark', isDark.value)
  localStorage.setItem('theme', isDark.value ? 'dark' : 'light')
}

// Initialize theme
function initTheme() {
  const savedTheme = localStorage.getItem('theme')
  if (
    savedTheme === 'dark' ||
    (!savedTheme && window.matchMedia('(prefers-color-scheme: dark)').matches)
  ) {
    isDark.value = true
    document.documentElement.classList.add('dark')
  }
}

onMounted(() => {
  initTheme()

  // Check auth state
  authStore.checkAuth()

  // Ensure public settings are loaded (will use cache if already loaded from injected config)
  if (!appStore.publicSettingsLoaded) {
    appStore.fetchPublicSettings()
  }
})
</script>

<style scoped>
.home-hero {
  background:
    radial-gradient(circle at 7% 18%, rgb(251 100 21 / 0.12), transparent 31%),
    radial-gradient(circle at 86% 18%, rgb(76 102 255 / 0.1), transparent 29%),
    linear-gradient(180deg, #fcfaf7 0%, #fffaf6 62%, #fcfaf7 100%);
}

.home-hero__aurora {
  background:
    radial-gradient(circle at 73% 45%, rgb(255 255 255 / 0.95) 0 15%, transparent 40%),
    radial-gradient(circle at 63% 37%, rgb(251 100 21 / 0.08), transparent 30%);
}

.home-hero__grid {
  opacity: 0.32;
  background-image:
    linear-gradient(to right, rgb(110 82 62 / 0.08) 1px, transparent 1px),
    linear-gradient(to bottom, rgb(110 82 62 / 0.08) 1px, transparent 1px);
  background-size: 44px 44px;
  mask-image: linear-gradient(to bottom, black, transparent 72%);
}



</style>




