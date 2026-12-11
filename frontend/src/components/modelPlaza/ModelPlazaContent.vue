<template>
  <div class="plaza-page">
    <section :class="embedded ? 'px-1 py-4' : 'mx-auto max-w-[1720px] px-4 pb-7 pt-8 sm:px-6'">
      <div class="text-center">
        <h1 :class="embedded ? 'text-center text-2xl font-semibold tracking-[-0.035em] text-gray-950 dark:text-white' : 'text-center text-3xl font-semibold tracking-[-0.04em] text-gray-950 dark:text-white sm:text-4xl'">
          {{ t('modelPlaza.hero.title') }}
        </h1>
        <p class="mx-auto mt-3 max-w-2xl text-sm text-gray-500 dark:text-dark-400">{{ t('modelPlaza.hero.description') }}</p>
        <div class="mt-4 flex items-center justify-center text-[11px] text-gray-400 dark:text-dark-500">
          <span>{{ t('modelPlaza.hero.live') }}: {{ lastUpdatedLabel }}</span>
        </div>
      </div>
      <div class="mt-6 border-t border-gray-200 dark:border-dark-700"></div>
      <div v-if="!embedded" class="plaza-vendor-strip mt-5 flex gap-2 overflow-x-auto pb-2 min-[1480px]:justify-center">
        <button v-for="item in quickPlatformOptions" :key="item.platform" type="button" class="inline-flex shrink-0 items-center gap-1 rounded-full border px-3 py-1.5 text-xs font-medium transition" :class="selectedPlatform === item.platform ? 'border-primary-300 bg-primary-50 text-primary-700 dark:border-primary-500/30 dark:bg-primary-500/10 dark:text-primary-300' : 'border-gray-200 bg-white text-gray-700 hover:border-gray-300 dark:border-dark-700 dark:bg-dark-900 dark:text-dark-300'" @click="selectedPlatform = selectedPlatform === item.platform ? 'all' : item.platform">
          <span>{{ platformOfferLabel(item.platform) }}</span>
          <span class="text-gray-400">{{ t('modelPlaza.hero.lowestAt', { rate: item.minRate }) }}</span>
        </button>
      </div>
    </section>

    <div v-if="descriptionHtml" class="mx-auto mb-6 max-w-[1720px] px-4 sm:px-6 lg:px-8">
      <div class="plaza-description rounded-xl border border-gray-200 bg-gray-50/60 px-4 py-3 text-sm dark:border-dark-700 dark:bg-dark-900/60" v-html="descriptionHtml"></div>
    </div>

    <div class="mx-auto max-w-[1720px] px-4 sm:px-6 lg:px-8">
      <div class="mb-2 flex items-center justify-between">
        <div class="inline-flex items-center gap-1 text-sm">
          <button type="button" class="rounded-md border px-3 py-1.5 font-medium transition" :class="selectedScope === 'all' ? 'border-gray-300 bg-white text-gray-950 shadow-sm dark:border-dark-600 dark:bg-dark-900 dark:text-white' : 'border-transparent text-gray-500 hover:text-gray-900 dark:text-dark-400 dark:hover:text-dark-100'" @click="selectedScope = 'all'">{{ t('modelPlaza.tabs.all') }}</button>
          <button type="button" class="rounded-md border px-3 py-1.5 font-medium transition" :class="selectedScope === 'subscription' ? 'border-gray-300 bg-white text-gray-950 shadow-sm dark:border-dark-600 dark:bg-dark-900 dark:text-white' : 'border-transparent text-gray-500 hover:text-gray-900 dark:text-dark-400 dark:hover:text-dark-100'" @click="selectedScope = 'subscription'">{{ t('modelPlaza.tabs.subscription') }}</button>
        </div>
      </div>

      <div v-if="loading" class="flex min-h-[420px] items-center justify-center">
        <div class="h-8 w-8 animate-spin rounded-full border-2 border-primary-500/25 border-t-primary-500"></div>
      </div>
      <div v-else-if="error" class="my-8 rounded-xl border border-red-200 bg-red-50 px-5 py-10 text-center text-sm text-red-600 dark:border-red-500/30 dark:bg-red-500/10 dark:text-red-300">
        {{ t('modelPlaza.loadFailed') }}
      </div>
      <template v-else>
        <div class="grid gap-8 py-6 lg:grid-cols-[210px_minmax(0,1fr)] lg:items-start">
          <div class="plaza-sidebar-shell hidden lg:sticky lg:top-20 lg:block">
            <PlazaPricingSidebar :cards="scopedCards" :selected-platform="selectedPlatform" :selected-billing="selectedBilling" :selected-rate="selectedRate" :now="pricingNow" @update:platform="selectedPlatform = $event" @update:billing="selectedBilling = $event" @update:rate="selectedRate = $event" @clear="clearFilters" />
          </div>

          <div class="min-w-0">
            <PlazaPricingToolbar
              :search-query="searchQuery"
              :count="filteredCards.length"
              :total="scopedCards.length"
              :active-filter-count="activeFilterCount"
              :sort-by="sortBy"
              :view-mode="viewMode"
              @open-filters="mobileFiltersOpen = true"
              @update:search-query="searchQuery = $event"
              @refresh="$emit('refresh')"
              @update:sort="sortBy = $event"
              @update:view="viewMode = $event"
            />

            <section class="mt-3 rounded-lg bg-gray-50/80 p-3 dark:bg-dark-900/60">
              <button type="button" class="flex w-full items-center justify-between gap-4 text-left" @click="groupPanelOpen = !groupPanelOpen">
                <span class="inline-flex items-center gap-2 text-xs font-medium text-gray-600 dark:text-dark-300">
                  <Icon :name="groupPanelOpen ? 'chevronDown' : 'chevronRight'" size="xs" class="h-3.5 w-3.5" />
                  {{ t('modelPlaza.panels.availableGroups') }}
                </span>
                <span v-if="currentGroupLabel" class="inline-flex items-center gap-2 text-[11px] text-gray-400"><span>{{ currentGroupLabel.name }}</span><span class="font-mono text-gray-500 dark:text-dark-400">{{ currentGroupLabel.rate }}x</span></span>
              </button>
              <div v-if="groupPanelOpen" class="mt-3 flex flex-wrap gap-2">
                <button type="button" class="rounded-md border px-2.5 py-1 text-xs transition" :class="selectedGroupId === 'all' ? 'border-primary-500 bg-primary-500 text-white' : 'border-gray-200 bg-white text-gray-700 hover:border-gray-300 dark:border-dark-700 dark:bg-dark-900 dark:text-dark-300'" @click="selectedGroupId = 'all'">{{ t('modelPlaza.panels.optimalGroup') }}</button>
                <button v-for="group in groupFilterOptions" :key="group.id" type="button" class="rounded-md border px-2.5 py-1 text-xs transition" :class="selectedGroupId === group.id ? 'border-primary-500 bg-primary-500 text-white' : 'border-gray-200 bg-white text-gray-700 hover:border-gray-300 dark:border-dark-700 dark:bg-dark-900 dark:text-dark-300'" @click="selectedGroupId = group.id">
                  {{ group.name }} <span class="ml-1 text-[10px] opacity-60">{{ group.rate }}x</span>
                </button>
              </div>
            </section>

            <div class="mt-5 flex items-center justify-between gap-3">
              <p class="text-sm text-gray-500 dark:text-dark-400"><span class="font-semibold text-gray-950 dark:text-white">{{ filteredCards.length }}</span> {{ t('modelPlaza.panels.results') }}</p>
              <button type="button" class="text-xs font-medium text-gray-500 underline underline-offset-4 transition hover:text-primary-600 dark:text-dark-400" @click="clearFilters">{{ t('modelPlaza.panels.resetFilters') }}</button>
            </div>

            <PlazaModelGrid v-if="viewMode === 'cards'" class="mt-3" :cards="sortedCards" :unit="tokenUnit" :window="performanceWindow" :now="pricingNow" @open="openModel" @clear="clearFilters" />
            <PlazaModelTable v-else class="mt-3" :cards="sortedCards" :unit="tokenUnit" :now="pricingNow" @open="openModel" />
          </div>
        </div>
      </template>
    </div>

    <section v-if="!embedded" class="mx-auto mt-10 max-w-[1720px] px-4 sm:px-6 lg:px-8">
      <h2 class="text-2xl font-semibold tracking-[-0.03em] text-gray-950 dark:text-white">{{ t('modelPlaza.info.title') }}</h2>
      <div class="mt-5 grid gap-px overflow-hidden rounded-xl border border-gray-200 bg-gray-200 dark:border-dark-700 dark:bg-dark-700 md:grid-cols-3">
        <div class="bg-white p-5 dark:bg-dark-900">
          <p class="text-xs font-medium text-primary-600">1:1</p>
          <h3 class="mt-2 text-base font-semibold text-gray-950 dark:text-white">{{ t('modelPlaza.info.creditTitle') }}</h3>
          <p class="mt-2 text-sm leading-6 text-gray-500 dark:text-dark-400">{{ t('modelPlaza.info.creditBody') }}</p>
        </div>
        <div class="bg-white p-5 dark:bg-dark-900">
          <p class="text-xs font-medium text-primary-600">PAYG</p>
          <h3 class="mt-2 text-base font-semibold text-gray-950 dark:text-white">{{ t('modelPlaza.info.paygTitle') }}</h3>
          <p class="mt-2 text-sm leading-6 text-gray-500 dark:text-dark-400">{{ t('modelPlaza.info.paygBody') }}</p>
        </div>
        <div class="bg-white p-5 dark:bg-dark-900">
          <p class="text-xs font-medium text-primary-600">∞</p>
          <h3 class="mt-2 text-base font-semibold text-gray-950 dark:text-white">{{ t('modelPlaza.info.validityTitle') }}</h3>
          <p class="mt-2 text-sm leading-6 text-gray-500 dark:text-dark-400">{{ t('modelPlaza.info.validityBody') }}</p>
        </div>
      </div>

      <div class="mt-14 overflow-hidden rounded-2xl bg-gray-950 px-6 py-10 text-white sm:px-10">
        <div class="flex flex-col gap-6 lg:flex-row lg:items-end lg:justify-between">
          <div class="max-w-2xl">
            <h2 class="text-3xl font-semibold tracking-[-0.04em]">{{ t('modelPlaza.cta.title') }}</h2>
            <p class="mt-3 text-sm leading-6 text-gray-400">{{ t('modelPlaza.cta.description') }}</p>
          </div>
          <div class="flex flex-wrap gap-2">
            <RouterLink to="/docs" class="rounded-lg border border-white/15 bg-white/5 px-4 py-2.5 text-sm font-medium text-white transition hover:bg-white/10">{{ t('modelPlaza.cta.docs') }}</RouterLink>
            <RouterLink :to="isAuthenticated ? '/keys' : { path: '/login', query: { redirect: '/keys' } }" class="rounded-lg bg-primary-500 px-4 py-2.5 text-sm font-semibold text-white transition hover:bg-primary-400">{{ t('modelPlaza.cta.keys') }}</RouterLink>
          </div>
        </div>
      </div>

      <footer class="flex flex-col gap-3 border-t border-gray-200 py-8 text-xs text-gray-400 dark:border-dark-700 dark:text-dark-500 sm:flex-row sm:items-center sm:justify-between">
        <p>{{ t('modelPlaza.footer.tagline') }}</p>
        <div class="flex flex-wrap gap-4">
          <RouterLink to="/model-plaza" class="transition hover:text-primary-600">{{ t('modelPlaza.footer.pricing') }}</RouterLink>
          <RouterLink to="/docs" class="transition hover:text-primary-600">{{ t('modelPlaza.footer.docs') }}</RouterLink>
          <a href="/health" class="transition hover:text-primary-600">{{ t('modelPlaza.footer.status') }}</a>
        </div>
      </footer>
    </section>

    <Teleport to="body">
      <Transition name="plaza-mobile-filters">
        <div v-if="mobileFiltersOpen" class="fixed inset-0 z-[100000020] lg:hidden">
          <div class="absolute inset-0 bg-slate-950/35 backdrop-blur-[2px]" @click="mobileFiltersOpen = false"></div>
          <div class="absolute inset-y-0 left-0 w-[88%] max-w-sm overflow-y-auto bg-white p-4 shadow-2xl dark:bg-dark-950">
            <div class="mb-3 flex items-center justify-between">
              <h2 class="text-sm font-semibold text-gray-950 dark:text-white">{{ t('modelPlaza.filters.title') }}</h2>
              <button type="button" class="rounded-lg p-1.5 text-gray-400" :aria-label="t('modelPlaza.cards.close')" @click="mobileFiltersOpen = false"><Icon name="x" size="sm" /></button>
            </div>
            <PlazaPricingSidebar :cards="scopedCards" :selected-platform="selectedPlatform" :selected-billing="selectedBilling" :selected-rate="selectedRate" :now="pricingNow" @update:platform="selectedPlatform = $event" @update:billing="selectedBilling = $event" @update:rate="selectedRate = $event" @clear="clearFilters" />
          </div>
        </div>
      </Transition>
    </Teleport>

    <PlazaModelDetailsDrawer :open="selectedCard !== null" :card="selectedCard" :groups="response?.groups ?? []" :window="performanceWindow" :now="pricingNow" @close="selectedModelKey = null" />
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import DOMPurify from 'dompurify'
import { marked } from 'marked'
import Icon from '@/components/icons/Icon.vue'
import PlazaModelGrid from './PlazaModelGrid.vue'
import PlazaModelTable from './PlazaModelTable.vue'
import PlazaModelDetailsDrawer from './PlazaModelDetailsDrawer.vue'
import PlazaPricingSidebar from './PlazaPricingSidebar.vue'
import PlazaPricingToolbar from './PlazaPricingToolbar.vue'
import type { ModelPlazaResponse, PlazaPerformanceWindow } from '@/api/modelPlaza'
import { platformDisplayName } from '@/constants/platformCatalog'
import { useAuthStore } from '@/stores/auth'
import { buildPlazaModelCards, comparePlazaModelsByRecency, resolvePlazaCardPerformance, resolvePlazaTimePricing, type PlazaBillingFilter, type PlazaModelCardData, type PlazaSortOption, type PlazaTokenUnit, type PlazaViewMode } from './plazaModelAggregation'

const props = defineProps<{
  response: ModelPlazaResponse | null
  loading: boolean
  error?: boolean
  embedded?: boolean
  performanceWindow: PlazaPerformanceWindow
}>()
defineEmits<{
  refresh: []
  'update:performanceWindow': [value: PlazaPerformanceWindow]
}>()

const { t, locale: i18nLocale } = useI18n()
const authStore = useAuthStore()
const isAuthenticated = computed(() => authStore.isAuthenticated)
const selectedPlatform = ref<string>('all')
const selectedGroupId = ref<number | 'all'>('all')
const selectedBilling = ref<PlazaBillingFilter>('all')
const selectedRate = ref<number | 'all'>('all')
const selectedScope = ref<'all' | 'subscription'>('all')
const searchQuery = ref('')
const tokenUnit = ref<PlazaTokenUnit>('1M')
const sortBy = ref<PlazaSortOption>('recommended')
const viewMode = ref<PlazaViewMode>('cards')
const mobileFiltersOpen = ref(false)
const selectedModelKey = ref<string | null>(null)
const groupPanelOpen = ref(true)
const lastUpdatedAt = ref<Date | null>(null)
const pricingNow = ref(new Date())
let pricingClockTimer: ReturnType<typeof setInterval> | null = null

onMounted(() => {
  pricingClockTimer = setInterval(() => { pricingNow.value = new Date() }, 30_000)
})
onBeforeUnmount(() => {
  if (pricingClockTimer) clearInterval(pricingClockTimer)
})

const descriptionHtml = computed(() => {
  const md = props.response?.description?.trim()
  return md ? DOMPurify.sanitize(marked.parse(md) as string) : ''
})

const allCards = computed(() => buildPlazaModelCards(props.response, selectedGroupId.value))
const subscriptionGroupIDs = computed(() => new Set(
  (props.response?.groups ?? [])
    .filter(group => group.subscription_type === 'subscription')
    .map(group => group.id)
))
const subscriptionCards = computed(() => allCards.value.filter(card => card.groupIds.some(id => subscriptionGroupIDs.value.has(id))))
const scopedCards = computed(() => selectedScope.value === 'all' ? allCards.value : subscriptionCards.value)
const filteredCards = computed(() => {
  const query = searchQuery.value.trim().toLowerCase()
  return scopedCards.value.filter(card => {
    if (selectedGroupId.value !== 'all' && !card.groupIds.includes(selectedGroupId.value)) return false
    if (selectedPlatform.value !== 'all' && card.platform !== selectedPlatform.value) return false
    if (selectedBilling.value !== 'all' && card.billingMode !== selectedBilling.value) return false
    if (selectedRate.value !== 'all' && currentCardRate(card) !== selectedRate.value) return false
    if (!query) return true
    return [card.name, card.platform, card.group?.name ?? '', ...card.sourceNames].some(value => value.toLowerCase().includes(query))
  })
})
const sortedCards = computed(() => {
  const cards = [...filteredCards.value]
  const price = (value: number | null) => value ?? Number.POSITIVE_INFINITY
  switch (sortBy.value) {
    case 'input_asc': return cards.sort((a, b) => price(currentCardInputPrice(a)) - price(currentCardInputPrice(b)))
    case 'input_desc': return cards.sort((a, b) => price(currentCardInputPrice(b)) - price(currentCardInputPrice(a)))
    case 'output_asc': return cards.sort((a, b) => price(currentCardOutputPrice(a)) - price(currentCardOutputPrice(b)))
    case 'output_desc': return cards.sort((a, b) => price(currentCardOutputPrice(b)) - price(currentCardOutputPrice(a)))
    case 'success_desc': return cards.sort((a, b) => (b.performance?.success_rate ?? -1) - (a.performance?.success_rate ?? -1))
    case 'ttft_asc': return cards.sort((a, b) => cardBestTTFT(a) - cardBestTTFT(b))
    default: return cards.sort(comparePlazaModelsByRecency)
  }
})
function cardBestTTFT(card: PlazaModelCardData): number {
  const performance = resolvePlazaCardPerformance(card.performance, card.performanceByGroup, card.performance?.window ?? props.performanceWindow)
  return performance?.ttft_avg_ms ?? performance?.ttft_p50_ms ?? Number.POSITIVE_INFINITY
}

const quickPlatformOptions = computed(() => {
  const platforms = new Map<string, { count: number; minRate: number }>()
  for (const card of scopedCards.value) {
    const current = platforms.get(card.platform)
    platforms.set(card.platform, {
      count: (current?.count ?? 0) + 1,
      minRate: Math.min(current?.minRate ?? Number.POSITIVE_INFINITY, currentCardRate(card))
    })
  }
  return [...platforms.entries()]
    .map(([platform, item]) => ({ platform, label: platformDisplayName(platform), ...item }))
    .sort((a, b) => b.count - a.count || a.label.localeCompare(b.label))
    .slice(0, 12)
})
const groupFilterOptions = computed(() => {
  return (props.response?.groups ?? [])
    .filter(group => group.models.length > 0)
    .map(group => ({ id: group.id, name: group.name, rate: group.user_rate_multiplier ?? group.rate_multiplier }))
    .sort((a, b) => a.rate - b.rate || a.name.localeCompare(b.name))
})
const currentGroupLabel = computed(() => {
  const selected = groupFilterOptions.value.find(group => group.id === selectedGroupId.value)
  return selected ?? groupFilterOptions.value[0] ?? null
})
const selectedCard = computed<PlazaModelCardData | null>(() => selectedModelKey.value ? allCards.value.find(card => card.key === selectedModelKey.value) ?? null : null)
const activeFilterCount = computed(() => Number(selectedGroupId.value !== 'all') + Number(selectedPlatform.value !== 'all') + Number(selectedBilling.value !== 'all') + Number(selectedRate.value !== 'all'))
const lastUpdatedLabel = computed(() => lastUpdatedAt.value
  ? new Intl.DateTimeFormat(i18nLocale?.value ?? 'zh-CN', { hour: '2-digit', minute: '2-digit' }).format(lastUpdatedAt.value)
  : '')

watch(() => props.response, value => {
  if (value) lastUpdatedAt.value = new Date()
}, { immediate: true })
watch(selectedBilling, billing => {
  if (billing === 'all' || selectedPlatform.value === 'all') return
  if (!allCards.value.some(card => card.billingMode === billing && card.platform === selectedPlatform.value)) {
    selectedPlatform.value = 'all'
  }
})
watch(selectedPlatform, platform => {
  if (platform === 'all' || selectedBilling.value === 'all') return
  if (!allCards.value.some(card => card.platform === platform && card.billingMode === selectedBilling.value)) {
    selectedBilling.value = 'all'
  }
})
watch([selectedScope, selectedGroupId], () => { selectedModelKey.value = null })

function currentCardMultiplier(card: PlazaModelCardData): number {
  return resolvePlazaTimePricing(card.model?.time_pricing, pricingNow.value).multiplier
}
function currentCardRate(card: PlazaModelCardData): number {
  return card.effectiveRate
}
function currentCardInputPrice(card: PlazaModelCardData): number | null {
  return card.inputPricePerToken == null ? null : card.inputPricePerToken * currentCardMultiplier(card)
}
function currentCardOutputPrice(card: PlazaModelCardData): number | null {
  return card.outputPricePerToken == null ? null : card.outputPricePerToken * currentCardMultiplier(card)
}

function platformOfferLabel(platform: string): string {
  const labels: Record<string, string> = {
    openai: 'ChatGPT',
    anthropic: 'Claude',
    gemini: 'Gemini',
    grok: 'Grok',
    deepseek: 'DeepSeek',
    zhipu: 'GLM',
    moonshot: 'Kimi',
    minimax: 'MiniMax',
    doubao: 'DouBao',
    qwen: 'Qwen'
  }
  return labels[platform] ?? platformDisplayName(platform)
}

function openModel(key: string) { selectedModelKey.value = key }
function clearFilters() {
  selectedGroupId.value = 'all'
  selectedPlatform.value = 'all'
  selectedBilling.value = 'all'
  selectedRate.value = 'all'
  searchQuery.value = ''
}
watch(pricingNow, () => {
  if (selectedRate.value !== 'all' && !scopedCards.value.some(card => currentCardRate(card) === selectedRate.value)) {
    selectedRate.value = 'all'
  }
})
watch(() => props.performanceWindow, () => { selectedModelKey.value = null })
</script>

<style scoped>
.plaza-page { @apply bg-white dark:bg-dark-950; }
.plaza-vendor-strip {
  scrollbar-width: auto;
  scrollbar-color: #9ca3af transparent;
}
.plaza-vendor-strip::-webkit-scrollbar { height: 8px; }
.plaza-vendor-strip::-webkit-scrollbar-track { background: transparent; }
.plaza-vendor-strip::-webkit-scrollbar-thumb { border-radius: 9999px; background: #9ca3af; }
.plaza-sidebar-shell {
  scrollbar-width: thin;
  scrollbar-color: #d1d5db transparent;
}
@media (min-width: 1024px) {
  .plaza-sidebar-shell {
    max-height: calc(100vh - 6rem);
    overflow-y: auto;
    overscroll-behavior: contain;
    padding-right: 2px;
  }
}
.plaza-sidebar-shell::-webkit-scrollbar { width: 6px; }
.plaza-sidebar-shell::-webkit-scrollbar-track { background: transparent; }
.plaza-sidebar-shell::-webkit-scrollbar-thumb { border-radius: 9999px; background: #d1d5db; }
.plaza-search-input::-webkit-search-cancel-button,
.plaza-search-input::-webkit-search-decoration { -webkit-appearance: none; appearance: none; }
.plaza-description { line-height: 1.7; overflow-wrap: anywhere; }
.plaza-description :deep(h1), .plaza-description :deep(h2), .plaza-description :deep(h3) { @apply mb-2 mt-3 font-semibold text-gray-900 first:mt-0 dark:text-white; }
.plaza-description :deep(p) { @apply mb-2 text-gray-600 last:mb-0 dark:text-dark-300; }
.plaza-description :deep(a) { @apply text-primary-600 underline underline-offset-4 hover:text-primary-700 dark:text-primary-300; }
.plaza-description :deep(ul) { @apply mb-2 list-disc pl-5; }
.plaza-description :deep(ol) { @apply mb-2 list-decimal pl-5; }
.plaza-description :deep(li) { @apply mb-0.5 text-gray-600 dark:text-dark-300; }
.plaza-description :deep(code) { @apply rounded bg-gray-100 px-1.5 py-0.5 font-mono text-xs dark:bg-dark-800; }
.plaza-mobile-filters-enter-active, .plaza-mobile-filters-leave-active { transition: opacity 180ms ease; }
.plaza-mobile-filters-enter-active > div:last-child, .plaza-mobile-filters-leave-active > div:last-child { transition: transform 220ms ease; }
.plaza-mobile-filters-enter-from, .plaza-mobile-filters-leave-to { opacity: 0; }
.plaza-mobile-filters-enter-from > div:last-child, .plaza-mobile-filters-leave-to > div:last-child { transform: translateX(-100%); }
</style>