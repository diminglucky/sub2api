<template>
  <section
    v-if="visible"
    id="pricing"
    class="scroll-mt-[72px] border-t border-[#eadfd4] bg-[#fcfaf7] py-16 sm:py-20 dark:border-dark-800 dark:bg-dark-950"
  >
    <div class="mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
      <div class="flex flex-col gap-5 sm:flex-row sm:items-end sm:justify-between">
        <div class="max-w-2xl">
          <p class="text-xs font-semibold uppercase tracking-[0.18em] text-[#fb6415]">Pricing</p>
          <h2 class="mt-3 text-3xl font-semibold tracking-[-0.035em] text-[#171513] sm:text-4xl dark:text-white">
            {{ t('homePricing.title') }}
          </h2>
          <p class="mt-4 text-base leading-7 text-[#746d67] dark:text-dark-300">
            {{ t('homePricing.description') }}
          </p>
        </div>
        <router-link
          v-if="showEntry"
          to="/model-plaza"
          class="inline-flex shrink-0 items-center gap-1.5 text-sm font-medium text-[#c0410b] transition hover:text-[#fb6415] dark:text-primary-300"
        >
          {{ t('homePricing.viewAll') }} <span aria-hidden="true">→</span>
        </router-link>
      </div>

      <p
        v-if="error && response"
        role="status"
        class="mt-5 rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-800 dark:border-amber-500/30 dark:bg-amber-500/10 dark:text-amber-300"
      >
        {{ t('homePricing.refreshFailed') }}
      </p>

      <div
        v-if="loading && !response"
        class="mt-8 flex min-h-48 items-center justify-center rounded-3xl border border-[#eadfd4] bg-white/70 dark:border-dark-800 dark:bg-dark-900/70"
      >
        <div class="h-8 w-8 animate-spin rounded-full border-2 border-[#fb6415]/25 border-t-[#fb6415]"></div>
      </div>
      <div
        v-else-if="error && !response"
        role="alert"
        class="mt-8 rounded-3xl border border-red-200 bg-red-50 px-5 py-10 text-center text-sm text-red-600 dark:border-red-500/30 dark:bg-red-500/10 dark:text-red-300"
      >
        {{ t('modelPlaza.loadFailed') }}
      </div>
      <div
        v-else-if="!lowestGroup"
        class="mt-8 rounded-3xl border border-dashed border-[#d8c7b8] bg-[#fff7ef] px-5 py-12 text-center dark:border-dark-700 dark:bg-dark-900/50"
      >
        <h3 class="text-base font-semibold text-[#2a2522] dark:text-dark-100">{{ t('homePricing.gptEmptyTitle') }}</h3>
        <p class="mx-auto mt-3 max-w-lg text-sm leading-7 text-[#8b7d72] dark:text-dark-400">
          {{ canManage ? t('homePricing.emptyAdminDescription') : t('homePricing.emptyDescription') }}
        </p>
        <router-link
          v-if="canManage"
          to="/admin/channels"
          class="mt-5 inline-flex min-h-10 items-center gap-2 rounded-full bg-[#fb6415] px-5 text-sm font-semibold text-[#171513] hover:bg-[#ff7a33]"
        >
          {{ t('homePricing.configurePricing') }}
          <Icon name="arrowRight" size="sm" />
        </router-link>
      </div>

      <div
        v-else
        data-testid="lowest-gpt-group"
        class="mt-9 overflow-hidden rounded-[2rem] border border-[#eadfd4] bg-white shadow-[0_28px_70px_-50px_rgba(91,64,46,0.4)] dark:border-dark-800 dark:bg-dark-900"
      >
        <div class="relative overflow-hidden border-b border-[#eadfd4] px-5 py-5 sm:px-7 dark:border-dark-800">
          <div class="pointer-events-none absolute inset-0 bg-[radial-gradient(circle_at_4%_20%,rgba(251,100,21,0.12),transparent_36%),radial-gradient(circle_at_92%_0%,rgba(76,102,255,0.08),transparent_32%)]"></div>
          <div class="relative flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
            <div class="flex min-w-0 items-center gap-3">
              <span class="flex h-11 w-11 shrink-0 items-center justify-center rounded-2xl border border-[#eadfd4] bg-white/80 shadow-sm dark:border-dark-700 dark:bg-dark-800">
                <PlatformIcon :platform="lowestGroup.platform as GroupPlatform" size="md" />
              </span>
              <div class="min-w-0">
                <div class="flex flex-wrap items-center gap-2">
                  <h3 class="truncate text-base font-semibold text-[#171513] dark:text-white">{{ lowestGroup.name }}</h3>
                  <span class="rounded-full bg-[#ffeadc] px-2.5 py-1 text-[11px] font-semibold text-[#9d3e0a] dark:bg-primary-500/10 dark:text-primary-300">{{ groupRate }}x</span>
                </div>
                <p class="mt-1 text-xs text-[#8b7d72] dark:text-dark-400">{{ t('homePricing.lowestGroupHint') }}</p>
              </div>
            </div>
            <div class="text-sm text-[#8b7d72] dark:text-dark-400">{{ t('homePricing.modelCount', { count: previewModels.length }) }}</div>
          </div>
        </div>

        <div class="grid gap-3 p-4 sm:grid-cols-2 sm:p-5 xl:grid-cols-3">
          <article
            v-for="model in previewModels"
            :key="model.name"
            class="group rounded-2xl border border-[#eee5dc] bg-[#fffdfb] p-4 transition hover:-translate-y-0.5 hover:border-[#d8c7b8] hover:shadow-[0_16px_36px_-28px_rgba(91,64,46,0.35)] dark:border-dark-800 dark:bg-dark-950/40 dark:hover:border-dark-700"
          >
            <div class="flex items-start justify-between gap-3">
              <div class="min-w-0">
                <h4 class="truncate text-sm font-semibold text-[#171513] dark:text-white">{{ model.name }}</h4>
                <p class="mt-1 text-[11px] uppercase tracking-[0.12em] text-[#a49386] dark:text-dark-500">{{ model.platform }}</p>
              </div>
              <span class="rounded-full border border-[#eadfd4] bg-white px-2 py-1 text-[10px] font-medium text-[#8b7d72] dark:border-dark-700 dark:bg-dark-900 dark:text-dark-300">¥ / 1M</span>
            </div>

            <div class="mt-4 space-y-2">
              <div v-for="metric in model.metrics" :key="metric.key" class="grid grid-cols-[1fr_auto_auto] items-center gap-3 rounded-xl bg-[#fff7ef] px-3 py-2.5 dark:bg-dark-900/80">
                <span class="text-xs text-[#8b7d72] dark:text-dark-400">{{ metric.label }}</span>
                <span class="font-mono text-[10px] leading-4 text-[#a49386] line-through decoration-[#cfc1b6] decoration-[1.5px] dark:text-dark-500">{{ metric.official }}</span>
                <span class="font-mono text-sm font-semibold text-[#c0410b] dark:text-primary-300">{{ metric.paid }}</span>
              </div>
            </div>

            <div class="mt-3 flex items-center justify-between text-[10px] text-[#a49386] dark:text-dark-500">
              <span>{{ t('homePricing.officialLabel') }} → {{ t('homePricing.yourPriceLabel') }}</span>
              <router-link
                v-if="showEntry"
                to="/model-plaza"
                class="font-medium text-[#9d3e0a] transition group-hover:text-[#fb6415] dark:text-primary-300"
              >
                {{ t('modelPlaza.cards.details') }}
              </router-link>
            </div>
          </article>
        </div>

        <div class="flex flex-col gap-3 border-t border-[#eadfd4] bg-[#fffaf6] px-5 py-4 text-xs text-[#8b7d72] sm:flex-row sm:items-center sm:justify-between sm:px-7 dark:border-dark-800 dark:bg-dark-950/30 dark:text-dark-400">
          <span>{{ t('homePricing.previewHint') }}</span>
          <router-link v-if="showEntry" to="/model-plaza" class="font-medium text-[#c0410b] hover:text-[#fb6415] dark:text-primary-300">
            {{ t('homePricing.viewAll') }} <span aria-hidden="true">→</span>
          </router-link>
        </div>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import { getModelPlaza, type ModelPlazaGroup, type ModelPlazaResponse, type PlazaModel } from '@/api/modelPlaza'
import type { GroupPlatform } from '@/types'
import { formatScaled } from '@/utils/pricing'

const props = defineProps<{ visible: boolean; showEntry: boolean; canManage?: boolean }>()
const { t } = useI18n()
const canManage = computed(() => props.canManage === true)
const response = ref<ModelPlazaResponse | null>(null)
const loading = ref(false)
const error = ref(false)
let requestController: AbortController | undefined

function isGptModel(model: PlazaModel) {
  return /gpt/i.test(model.name ?? '')
}

function parseGptVersion(name: string) {
  const match = name.match(/gpt[-_\s]?(\d+)(?:[._-](\d+))?(?:[._-](\d+))?/i)
  if (!match) return null
  return {
    major: Number(match[1]),
    minor: Number(match[2] ?? 0),
    patch: Number(match[3] ?? 0),
  }
}

function selectLatestGptModels(models: PlazaModel[]): PlazaModel[] {
  const gptModels = models.filter(isGptModel)
  const versioned = gptModels
    .map(model => ({ model, version: parseGptVersion(model.name ?? '') }))
    .filter((item): item is { model: PlazaModel; version: { major: number; minor: number; patch: number } } => item.version !== null)

  if (versioned.length === 0) return gptModels

  const unversioned = gptModels.filter(model => parseGptVersion(model.name ?? '') === null)

  return versioned
    .sort((a, b) =>
      b.version.major - a.version.major ||
      b.version.minor - a.version.minor ||
      b.version.patch - a.version.patch ||
      a.model.name.localeCompare(b.model.name))
    .map(item => item.model)
    .concat(unversioned)
    .slice(0, 3)
}

function effectiveRate(group: ModelPlazaGroup) {
  return group.user_rate_multiplier ?? group.rate_multiplier
}

const lowestGroup = computed(() => {
  const candidates = (response.value?.groups ?? []).filter(group => group.models.some(isGptModel))
  if (candidates.length === 0) return null
  return candidates.reduce((acc, group) => (effectiveRate(group) < effectiveRate(acc) ? group : acc))
})
const groupRate = computed(() => lowestGroup.value ? effectiveRate(lowestGroup.value) : 1)
const previewModels = computed(() => {
  const group = lowestGroup.value
  if (!group) return []
  const rate = effectiveRate(group)
  return selectLatestGptModels(group.models).map(model => ({
    name: model.name,
    platform: model.platform,
    metrics: [
      { key: 'input', label: t('modelPlaza.cards.input'), official: formatUnit(model.official_pricing?.input_price), paid: formatUnit(model.pricing?.input_price, rate) },
      { key: 'output', label: t('modelPlaza.cards.output'), official: formatUnit(model.official_pricing?.output_price), paid: formatUnit(model.pricing?.output_price, rate) },
      { key: 'cacheWrite', label: t('modelPlaza.cards.cacheWrite'), official: formatUnit(model.official_pricing?.cache_write_price), paid: formatUnit(model.pricing?.cache_write_price, rate) },
      { key: 'cacheRead', label: t('modelPlaza.cards.cacheRead'), official: formatUnit(model.official_pricing?.cache_read_price), paid: formatUnit(model.pricing?.cache_read_price, rate) },
    ],
  }))
})

function formatUnit(value: number | null | undefined, rate = 1) {
  if (value == null) return '-'
  return formatScaled(value * rate, 1_000_000, 2)
}

async function load() {
  if (loading.value) return
  loading.value = true
  error.value = false
  requestController = new AbortController()
  const controller = requestController
  try {
    const result = await getModelPlaza({ signal: controller.signal })
    if (controller.signal.aborted) return
    response.value = result
  } catch {
    if (!controller.signal.aborted) error.value = true
  } finally {
    loading.value = false
  }
}

watch(() => props.visible, visible => { if (visible && !response.value) load() }, { immediate: true })
let refreshTimer: ReturnType<typeof setInterval> | undefined
onMounted(() => {
  refreshTimer = setInterval(() => {
    if (props.visible && !loading.value && document.visibilityState === 'visible') load()
  }, 5 * 60 * 1000)
})
onUnmounted(() => {
  if (refreshTimer) clearInterval(refreshTimer)
  requestController?.abort()
})
</script>



