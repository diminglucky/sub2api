<template>
  <Teleport to="body">
    <Transition name="plaza-drawer">
      <div v-if="open" class="fixed inset-0 z-[100000030]">
        <div class="absolute inset-0 bg-slate-950/35 backdrop-blur-[2px]" @click="$emit('close')"></div>
        <aside class="absolute inset-y-0 right-0 flex w-full max-w-5xl flex-col border-l border-slate-200 bg-slate-50 shadow-2xl dark:border-dark-700 dark:bg-dark-950" role="dialog" aria-modal="true" :aria-label="card?.name || t('modelPlaza.cards.details')">
          <header class="flex items-start gap-3 border-b border-slate-200 bg-white px-5 py-4 dark:border-dark-700 dark:bg-dark-900">
            <div class="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-slate-50 ring-1 ring-inset ring-slate-200 dark:bg-dark-800 dark:ring-dark-700">
              <PlatformIcon v-if="card" :platform="card.platform as GroupPlatform" size="lg" />
            </div>
            <div class="min-w-0 flex-1">
              <h2 class="truncate text-base font-semibold text-slate-950 dark:text-white">{{ card?.name }}</h2>
              <p class="mt-0.5 text-xs text-slate-500 dark:text-dark-400">{{ platformLabel }} · {{ t(`modelPlaza.windows.${window}`) }}</p>
            </div>
            <button ref="closeButton" type="button" class="rounded-lg p-1.5 text-slate-400 transition hover:bg-slate-100 hover:text-slate-700 dark:hover:bg-dark-800 dark:hover:text-dark-200" :aria-label="t('modelPlaza.cards.close')" @click="$emit('close')">
              <Icon name="x" size="sm" />
            </button>
          </header>

          <div class="flex-1 overflow-y-auto p-5">
            <section data-testid="official-pricing" class="rounded-2xl border border-slate-200 bg-white p-4 dark:border-dark-700 dark:bg-dark-900">
              <div class="flex flex-wrap items-start justify-between gap-2">
                <div>
                  <h3 class="text-sm font-semibold text-slate-900 dark:text-white">{{ t('modelPlaza.cards.officialPricing') }}</h3>
                  <p class="mt-1 text-xs text-slate-400 dark:text-dark-500">{{ t('modelPlaza.cards.officialPricingHint') }}</p>
                </div>
                <span class="rounded-full bg-slate-100 px-2.5 py-1 text-[11px] font-medium text-slate-500 dark:bg-dark-800 dark:text-dark-300">{{ officialUnitLabel }}</span>
              </div>
              <div class="mt-4 grid grid-cols-2 gap-3 sm:grid-cols-4">
                <div v-for="item in officialPriceItems" :key="item.key" class="rounded-xl border border-slate-100 bg-slate-50/70 p-3 dark:border-dark-800 dark:bg-dark-950/40">
                  <p class="text-[11px] font-medium text-slate-400 dark:text-dark-500">{{ item.label }}</p>
                  <p class="mt-1 font-mono text-lg font-semibold text-slate-950 dark:text-white">{{ item.value }}</p>
                  <p v-if="item.converted" class="mt-0.5 font-mono text-[10px] text-slate-400 dark:text-dark-500">≈ {{ item.converted }}</p>
                </div>
              </div>
            </section>

            <section data-testid="group-pricing" class="mt-4 rounded-2xl border border-slate-200 bg-white p-4 dark:border-dark-700 dark:bg-dark-900">
              <div class="flex flex-wrap items-end justify-between gap-2">
                <div>
                  <h3 class="text-sm font-semibold text-slate-900 dark:text-white">{{ t('modelPlaza.cards.groupPricing') }}</h3>
                  <p class="mt-1 text-xs text-slate-400 dark:text-dark-500">{{ t('modelPlaza.cards.groupPricingHint') }}</p>
                  <p class="mt-1 text-[11px] font-medium text-primary-500 dark:text-primary-400">{{ t('modelPlaza.cards.groupPerformanceHint') }}</p>
                </div>
                <span class="text-xs text-slate-400 dark:text-dark-500">{{ t('modelPlaza.cards.supportedGroupCount', { count: groupRows.length }) }}</span>
              </div>

              <div v-if="groupRows.length" class="mt-4 overflow-x-auto rounded-xl border border-slate-100 dark:border-dark-800">
                <table v-if="imageTierLabels.length" class="w-full min-w-[720px] table-auto border-collapse text-sm tabular-nums">
                  <thead>
                    <tr class="border-b border-slate-100 bg-slate-50/80 text-left text-[11px] font-medium text-slate-400 dark:border-dark-800 dark:bg-dark-950/30 dark:text-dark-500">
                      <th class="px-4 py-3">{{ t('modelPlaza.cards.group') }}</th>
                      <th class="px-3 py-3 text-right">{{ t('modelPlaza.cards.rate') }}</th>
                      <th class="px-3 py-3 text-right">{{ t('modelPlaza.cards.performance') }}</th>
                      <th v-for="label in imageTierLabels" :key="label" class="px-3 py-3 text-right">{{ label }}</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr v-for="row in groupRows" :key="row.id" data-testid="group-pricing-row" tabindex="0" :aria-selected="row.id === selectedPerformanceGroupId" class="cursor-pointer border-b border-slate-100 outline-none transition last:border-b-0 focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-primary-400 dark:border-dark-800" :class="row.id === selectedPerformanceGroupId ? 'bg-primary-50/80 ring-1 ring-inset ring-primary-200 dark:bg-primary-500/10 dark:ring-primary-500/30' : row.current ? 'bg-primary-50/40 hover:bg-primary-50/70 dark:bg-primary-500/5 dark:hover:bg-primary-500/10' : 'hover:bg-slate-50 dark:hover:bg-dark-800/50'" @click="selectPerformanceGroup(row.id)" @keydown.enter="selectPerformanceGroup(row.id)" @keydown.space.prevent="selectPerformanceGroup(row.id)">
                      <td class="px-4 py-3">
                        <div class="flex items-center gap-2">
                          <span class="h-1.5 w-1.5 shrink-0 rounded-full bg-primary-500"></span>
                          <span class="font-medium text-slate-800 dark:text-dark-100">{{ row.name }}</span>
                          <span v-if="row.current" class="rounded-full bg-primary-100 px-1.5 py-0.5 text-[10px] font-medium text-primary-700 dark:bg-primary-500/10 dark:text-primary-300">{{ t('modelPlaza.cards.currentGroup') }}</span>
                          <span v-if="row.timeMultiplier !== 1" class="rounded-full bg-amber-100 px-1.5 py-0.5 text-[10px] font-medium text-amber-700 dark:bg-amber-400/10 dark:text-amber-300">{{ t('modelPlaza.cards.activeTimeMultiplier', { multiplier: formatPlazaRate(row.timeMultiplier) }) }}</span>
                        </div>
                      </td>
                      <td class="px-3 py-3 text-right font-mono font-semibold text-primary-600 dark:text-primary-400">{{ formatPlazaRate(row.rate) }}x</td>
                      <td class="px-3 py-3 text-right">
                        <div v-if="row.performance" class="ml-auto flex min-w-[8.5rem] flex-col items-end gap-0.5 font-mono text-[11px]">
                          <span class="inline-flex items-center gap-1.5 font-semibold" :class="performanceTone(row.performance)"><span class="h-1.5 w-1.5 rounded-full bg-current"></span>{{ performanceRate(row.performance) }}</span>
                          <span class="text-slate-500 dark:text-dark-400">{{ t('modelPlaza.cards.latency') }} {{ performanceLatency(row.performance) }}</span>
                          <span class="text-slate-500 dark:text-dark-400">{{ t('modelPlaza.cards.throughput') }} {{ performanceThroughput(row.performance) }}</span>
                        </div>
                        <span v-else class="text-slate-300 dark:text-dark-600">—</span>
                      </td>
                      <td v-for="label in imageTierLabels" :key="label" class="px-3 py-3 text-right font-mono text-slate-700 dark:text-dark-200">{{ row.tierPrices[label] ?? '-' }}</td>
                    </tr>
                  </tbody>
                </table>
                <table v-else class="w-full min-w-[720px] table-auto border-collapse text-sm tabular-nums">
                  <thead>
                    <tr class="border-b border-slate-100 bg-slate-50/80 text-left text-[11px] font-medium text-slate-400 dark:border-dark-800 dark:bg-dark-950/30 dark:text-dark-500">
                      <th class="px-4 py-3">{{ t('modelPlaza.cards.group') }}</th>
                      <th class="px-3 py-3 text-right">{{ t('modelPlaza.cards.rate') }}</th>
                      <th class="px-3 py-3 text-right">{{ t('modelPlaza.cards.performance') }}</th>
                      <th class="px-3 py-3 text-right">{{ t('modelPlaza.cards.input') }}</th>
                      <th class="px-3 py-3 text-right">{{ t('modelPlaza.cards.output') }}</th>
                      <th class="px-3 py-3 text-right">{{ t('modelPlaza.cards.cacheWrite') }}</th>
                      <th class="px-4 py-3 text-right">{{ t('modelPlaza.cards.cacheRead') }}</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr v-for="row in groupRows" :key="row.id" data-testid="group-pricing-row" tabindex="0" :aria-selected="row.id === selectedPerformanceGroupId" class="cursor-pointer border-b border-slate-100 outline-none transition last:border-b-0 focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-primary-400 dark:border-dark-800" :class="row.id === selectedPerformanceGroupId ? 'bg-primary-50/80 ring-1 ring-inset ring-primary-200 dark:bg-primary-500/10 dark:ring-primary-500/30' : row.current ? 'bg-primary-50/40 hover:bg-primary-50/70 dark:bg-primary-500/5 dark:hover:bg-primary-500/10' : 'hover:bg-slate-50 dark:hover:bg-dark-800/50'" @click="selectPerformanceGroup(row.id)" @keydown.enter="selectPerformanceGroup(row.id)" @keydown.space.prevent="selectPerformanceGroup(row.id)">
                      <td class="px-4 py-3">
                        <div class="flex items-center gap-2">
                          <span class="h-1.5 w-1.5 shrink-0 rounded-full bg-primary-500"></span>
                          <span class="font-medium text-slate-800 dark:text-dark-100">{{ row.name }}</span>
                          <span v-if="row.current" class="rounded-full bg-primary-100 px-1.5 py-0.5 text-[10px] font-medium text-primary-700 dark:bg-primary-500/10 dark:text-primary-300">{{ t('modelPlaza.cards.currentGroup') }}</span>
                          <span v-if="row.timeMultiplier !== 1" class="rounded-full bg-amber-100 px-1.5 py-0.5 text-[10px] font-medium text-amber-700 dark:bg-amber-400/10 dark:text-amber-300">{{ t('modelPlaza.cards.activeTimeMultiplier', { multiplier: formatPlazaRate(row.timeMultiplier) }) }}</span>
                        </div>
                      </td>
                      <td class="px-3 py-3 text-right font-mono font-semibold text-primary-600 dark:text-primary-400">{{ formatPlazaRate(row.rate) }}x</td>
                      <td class="px-3 py-3 text-right">
                        <div v-if="row.performance" class="ml-auto flex min-w-[8.5rem] flex-col items-end gap-0.5 font-mono text-[11px]">
                          <span class="inline-flex items-center gap-1.5 font-semibold" :class="performanceTone(row.performance)"><span class="h-1.5 w-1.5 rounded-full bg-current"></span>{{ performanceRate(row.performance) }}</span>
                          <span class="text-slate-500 dark:text-dark-400">{{ t('modelPlaza.cards.latency') }} {{ performanceLatency(row.performance) }}</span>
                          <span class="text-slate-500 dark:text-dark-400">{{ t('modelPlaza.cards.throughput') }} {{ performanceThroughput(row.performance) }}</span>
                        </div>
                        <span v-else class="text-slate-300 dark:text-dark-600">—</span>
                      </td>
                      <td class="px-3 py-3 text-right font-mono text-slate-700 dark:text-dark-200">{{ row.input }}</td>
                      <td class="px-3 py-3 text-right font-mono text-slate-700 dark:text-dark-200">{{ row.output }}</td>
                      <td class="px-3 py-3 text-right font-mono text-slate-700 dark:text-dark-200">{{ row.cacheWrite }}</td>
                      <td class="px-4 py-3 text-right font-mono text-slate-700 dark:text-dark-200">{{ row.cacheRead }}</td>
                    </tr>
                  </tbody>
                </table>
              </div>
              <p v-else class="mt-4 rounded-xl bg-slate-50 px-4 py-6 text-center text-sm text-slate-400 dark:bg-dark-950/40 dark:text-dark-500">{{ t('modelPlaza.cards.noGroup') }}</p>
            </section>

            <section data-testid="model-performance" class="mt-4 rounded-2xl border border-slate-200 bg-white p-4 dark:border-dark-700 dark:bg-dark-900">
              <div class="mb-3 flex flex-wrap items-start justify-between gap-2">
                <div>
                  <h3 class="text-sm font-semibold text-slate-900 dark:text-white">{{ t('modelPlaza.cards.groupPerformance') }}</h3>
                  <p v-if="selectedGroupName" data-testid="selected-performance-group" class="mt-1 text-xs text-slate-400 dark:text-dark-500">{{ selectedGroupName }} · {{ t('modelPlaza.cards.groupPerformanceHint') }}</p>
                </div>
                <span class="text-xs text-slate-400 dark:text-dark-500">{{ t(`modelPlaza.windows.${window}`) }}</span>
              </div>
              <PlazaModelPerformanceStrip v-if="selectedPerformance" :performance="selectedPerformance" :window="window" variant="panel" />
              <p v-else class="rounded-xl bg-slate-50 px-4 py-6 text-center text-sm text-slate-400 dark:bg-dark-950/40 dark:text-dark-500">
                {{ t('modelPlaza.cards.noPerformance') }}
              </p>
            </section>
          </div>
        </aside>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import PlazaModelPerformanceStrip from './PlazaModelPerformanceStrip.vue'
import { platformDisplayName } from '@/constants/platformCatalog'
import { BILLING_MODE_IMAGE, BILLING_MODE_VIDEO } from '@/constants/channel'
import type { GroupPlatform } from '@/types'
import type { ModelPlazaGroup, PlazaModel, PlazaModelGroupPerformance, PlazaPerformanceWindow } from '@/api/modelPlaza'
import {
  formatPlazaOfficialPrice,
  formatPlazaRate,
  formatPlazaRequestPrice,
  formatPlazaTokenPrice,
  resolvePlazaRequestPriceTiers,
  resolvePlazaTimePricing,
  type PlazaModelCardData,
} from './plazaModelAggregation'

const props = withDefaults(defineProps<{
  open: boolean
  card: PlazaModelCardData | null
  groups: ModelPlazaGroup[]
  window: PlazaPerformanceWindow
  now?: Date
}>(), { now: () => new Date() })
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const closeButton = ref<HTMLButtonElement | null>(null)
const selectedPerformanceGroupId = ref<number | null>(null)

const platformLabel = computed(() => platformDisplayName(props.card?.platform))
const cardSourceNames = computed(() => {
  const card = props.card
  if (!card) return new Set<string>()
  return new Set((card.sourceNames?.length ? card.sourceNames : [card.name]).map(name => name.trim().toLowerCase()))
})
const matchedGroups = computed(() => {
  const card = props.card
  if (!card) return []
  const names = cardSourceNames.value
  return props.groups.flatMap(group => group.models
    .filter(model => model.platform.toLowerCase() === card.platform.toLowerCase() && names.has(model.name.trim().toLowerCase()))
    .map(model => ({ group, model })))
})
const primaryModel = computed<PlazaModel | null>(() => props.card?.model ?? matchedGroups.value[0]?.model ?? null)
const officialPricing = computed(() => primaryModel.value?.official_pricing ?? null)
const officialUnitLabel = computed(() =>
  officialPricing.value?.currency === 'CNY' ? t('modelPlaza.cards.unitM') : t('modelPlaza.cards.unitUsdM'),
)
const officialPriceItems = computed(() => [
  { key: 'input', label: t('modelPlaza.cards.input'), ...formatPlazaOfficialPrice(officialPricing.value?.input_price, officialPricing.value, props.card?.usdToCnyRate, 1_000_000) },
  { key: 'output', label: t('modelPlaza.cards.output'), ...formatPlazaOfficialPrice(officialPricing.value?.output_price, officialPricing.value, props.card?.usdToCnyRate, 1_000_000) },
  { key: 'cacheWrite', label: t('modelPlaza.cards.cacheWrite'), ...formatPlazaOfficialPrice(officialPricing.value?.cache_write_price, officialPricing.value, props.card?.usdToCnyRate, 1_000_000) },
  { key: 'cacheRead', label: t('modelPlaza.cards.cacheRead'), ...formatPlazaOfficialPrice(officialPricing.value?.cache_read_price, officialPricing.value, props.card?.usdToCnyRate, 1_000_000) },
].map(item => ({ ...item, value: item.primary, converted: item.secondary })))
const groupPerformanceById = computed(() => new Map(
  (props.card?.performanceByGroup ?? []).map(performance => [performance.group_id, performance]),
))
const groupRows = computed(() => {
  const byGroup = new Map<number, {
    id: number
    name: string
    rate: number
    input: string
    output: string
    cacheWrite: string
    cacheRead: string
    tierPrices: Record<string, string>
    performance: PlazaModelGroupPerformance | null
    priceRate: number
    timeMultiplier: number
    current: boolean
  }>()
  for (const { group, model } of matchedGroups.value) {
    const timeMultiplier = resolvePlazaTimePricing(model.time_pricing, props.now).multiplier
    const rate = effectiveRate(group, model)
    const priceRate = rate * timeMultiplier
    const pricing = model.pricing
    const tiers = resolvePlazaRequestPriceTiers(group, model)
    let row = byGroup.get(group.id)
    if (!row) {
      row = {
        id: group.id,
        name: group.name,
        rate,
        input: formatUnitPrice(pricing?.input_price, priceRate),
        output: formatUnitPrice(pricing?.output_price, priceRate),
        cacheWrite: formatUnitPrice(pricing?.cache_write_price, priceRate),
        cacheRead: formatUnitPrice(pricing?.cache_read_price, priceRate),
        tierPrices: {},
        performance: groupPerformanceById.value.get(group.id) ?? null,
        priceRate,
        timeMultiplier,
        current: group.id === props.card?.group?.id,
      }
      byGroup.set(group.id, row)
    }
    for (const tier of tiers) {
      if (tier.label) row.tierPrices[tier.label] = formatRequestPrice(tier.price * timeMultiplier)
    }
  }
  return [...byGroup.values()].sort((a, b) => a.rate - b.rate || a.name.localeCompare(b.name))
})
const selectedPerformance = computed(() => {
  const groupID = selectedPerformanceGroupId.value
  return groupID == null ? null : groupPerformanceById.value.get(groupID) ?? null
})
const selectedGroupName = computed(() =>
  groupRows.value.find(row => row.id === selectedPerformanceGroupId.value)?.name ?? '',
)


watch(
  () => [props.open, props.card?.key, props.card?.group?.id, groupRows.value.map(row => row.id).join(',')],
  () => {
    if (!props.open) return
    const rows = groupRows.value
    const preferred = rows.find(row => row.id === props.card?.group?.id)
    selectedPerformanceGroupId.value = preferred?.id ?? rows.find(row => row.performance)?.id ?? rows[0]?.id ?? null
  },
  { immediate: true },
)

const imageTierLabels = computed(() => {
  const labels = new Set<string>()
  for (const row of groupRows.value) {
    for (const label of Object.keys(row.tierPrices)) labels.add(label)
  }
  return [...labels].sort((a, b) => {
    const order = ['1K', '2K', '4K']
    const ai = order.indexOf(a)
    const bi = order.indexOf(b)
    return (ai < 0 ? order.length : ai) - (bi < 0 ? order.length : bi) || a.localeCompare(b)
  })
})

watch(() => props.open, async open => {
  if (!open) {
    window.removeEventListener('keydown', onKeydown)
    return
  }
  window.addEventListener('keydown', onKeydown)
  await nextTick()
  closeButton.value?.focus()
}, { immediate: true })
onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown))

function effectiveRate(group: ModelPlazaGroup, model: PlazaModel): number {
  const billingMode = model.pricing?.billing_mode
  if (billingMode === BILLING_MODE_IMAGE && group.image_rate_independent) return group.image_rate_multiplier
  if (billingMode === BILLING_MODE_VIDEO && group.video_rate_independent) return group.video_rate_multiplier
  return group.user_rate_multiplier ?? group.rate_multiplier
}

function selectPerformanceGroup(groupID: number) {
  selectedPerformanceGroupId.value = groupID
}
function performanceRate(performance: PlazaModelGroupPerformance): string {
  const raw = performance.success_rate
  if (raw == null || !Number.isFinite(raw)) return '—'
  return Math.max(0, Math.min(100, raw <= 1 ? raw * 100 : raw)).toFixed(2) + '%'
}
function performanceLatency(performance: PlazaModelGroupPerformance): string {
  const ms = performance.ttft_avg_ms ?? performance.ttft_p50_ms
  if (ms == null || !Number.isFinite(ms) || ms <= 0) return '—'
  return ms >= 1000 ? (ms / 1000).toFixed(2) + 's' : Math.round(ms) + 'ms'
}
function performanceThroughput(performance: PlazaModelGroupPerformance): string {
  const tps = performance.avg_tps
  if (tps == null || !Number.isFinite(tps) || tps <= 0) return '—t/s'
  return tps.toFixed(1) + ' t/s'
}
function performanceTone(performance: PlazaModelGroupPerformance): string {
  const rate = Number.parseFloat(performanceRate(performance))
  if (!Number.isFinite(rate)) return 'text-slate-400 dark:text-dark-500'
  if (rate >= 90) return 'text-emerald-600 dark:text-emerald-400'
  if (rate >= 70) return 'text-amber-600 dark:text-amber-400'
  return 'text-red-600 dark:text-red-400'
}

function formatRequestPrice(value: number): string {
  return formatPlazaRequestPrice(value, props.card?.usdToCnyRate)
}
function formatUnitPrice(value: number | null | undefined, rate = 1): string {
  return formatPlazaTokenPrice(value == null ? null : value * rate, '1M', props.card?.usdToCnyRate)
}

function onKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape') emit('close')
}

</script>

<style scoped>
.plaza-drawer-enter-active,
.plaza-drawer-leave-active { transition: opacity 180ms ease; }
.plaza-drawer-enter-active aside,
.plaza-drawer-leave-active aside { transition: transform 220ms ease; }
.plaza-drawer-enter-from,
.plaza-drawer-leave-to { opacity: 0; }
.plaza-drawer-enter-from aside,
.plaza-drawer-leave-to aside { transform: translateX(100%); }
</style>




