<template>
  <article class="group flex h-full cursor-pointer flex-col rounded-xl border border-gray-200 bg-white p-4 transition hover:border-gray-300 hover:shadow-[0_8px_30px_rgba(0,0,0,0.04)] dark:border-dark-700 dark:bg-dark-900 dark:hover:border-dark-600" @click="$emit('open', card.key)">
    <header class="flex items-start gap-2.5">
      <div class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-gray-50 ring-1 ring-inset ring-gray-200 dark:bg-dark-800 dark:ring-dark-700">
        <PlatformIcon :platform="card.platform as GroupPlatform" size="sm" />
      </div>
      <div class="min-w-0 flex-1">
        <div class="flex min-w-0 items-center justify-between gap-2">
          <p class="truncate text-[10px] font-medium uppercase tracking-[0.08em] text-gray-400 dark:text-dark-500">{{ platformLabel }}</p>
          <span class="shrink-0 rounded-md bg-gray-100 px-2 py-1 text-[10px] font-medium text-gray-600 dark:bg-dark-800 dark:text-dark-300">{{ billingLabel }}</span>
        </div>
        <div class="mt-1 flex min-w-0 items-start gap-1.5">
          <h3 class="min-w-0 flex-1 break-words font-mono text-[15px] font-semibold leading-5 tracking-tight text-gray-950 [overflow-wrap:anywhere] dark:text-white" :title="card.name">{{ card.name }}</h3>
          <button type="button" class="mt-0.5 inline-flex h-5 w-5 shrink-0 items-center justify-center rounded text-gray-300 opacity-0 transition hover:bg-gray-100 hover:text-gray-600 group-hover:opacity-100 focus-visible:opacity-100 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500 dark:hover:bg-dark-800 dark:hover:text-dark-200" :aria-label="t('modelPlaza.cards.copyModel')" @click.stop="copyModel">
            <Icon name="copy" size="xs" class="h-3.5 w-3.5" aria-hidden="true" />
          </button>
        </div>
      </div>
    </header>

    <div class="mt-4 border-t border-gray-100 pt-4 dark:border-dark-800">
      <div :class="hasActiveTimePricing ? 'rounded-lg border border-amber-200 bg-amber-50/80 px-2.5 py-2 dark:border-amber-400/20 dark:bg-amber-400/10' : ''">
        <div class="flex items-center justify-between gap-3">
          <div class="flex min-w-0 items-center gap-1.5">
            <p class="text-[10px] font-medium uppercase tracking-[0.08em]" :class="hasActiveTimePricing ? 'text-amber-800 dark:text-amber-200' : 'text-gray-400 dark:text-dark-500'">{{ hasActiveTimePricing ? t('modelPlaza.cards.currentPrice') : t('modelPlaza.cards.groupPrice') }}</p>
            <span v-if="hasActiveTimePricing" data-testid="current-price-multiplier" class="rounded-md bg-amber-500 px-2 py-0.5 font-mono text-[11px] font-bold text-white shadow-sm">×{{ formatPlazaRate(activeTimePricing.multiplier) }}</span>
          </div>
          <span class="shrink-0 text-[10px] text-gray-400 dark:text-dark-500">{{ unitBadgeLabel }}</span>
        </div>

        <template v-if="card.billingMode === 'token'">
          <div class="mt-2 grid grid-cols-3 gap-2.5">
            <div class="min-w-0">
              <p class="text-[11px] text-gray-400 dark:text-dark-500">{{ t('modelPlaza.cards.input') }}</p>
              <p data-testid="primary-input-price" class="mt-1 whitespace-nowrap font-mono text-[13px] font-bold" :class="hasActiveTimePricing ? 'text-amber-700 dark:text-amber-300' : 'text-gray-950 dark:text-white'">{{ formatPlazaTokenPrice(currentInputPrice, unit, card.usdToCnyRate) }}</p>
              <span v-if="hasActiveTimePricing" data-testid="base-input-price" class="mt-0.5 block whitespace-nowrap font-mono text-[9px] text-gray-400 line-through decoration-gray-400 decoration-[1.5px] dark:text-dark-500">{{ t('modelPlaza.cards.originalPrice') }} {{ formatPlazaTokenPrice(card.inputPricePerToken, unit, card.usdToCnyRate) }}</span>
            </div>
            <div class="min-w-0">
              <p class="text-[11px] text-gray-400 dark:text-dark-500">{{ t('modelPlaza.cards.output') }}</p>
              <p data-testid="primary-output-price" class="mt-1 whitespace-nowrap font-mono text-[13px] font-bold" :class="hasActiveTimePricing ? 'text-amber-700 dark:text-amber-300' : 'text-gray-950 dark:text-white'">{{ formatPlazaTokenPrice(currentOutputPrice, unit, card.usdToCnyRate) }}</p>
              <span v-if="hasActiveTimePricing" data-testid="base-output-price" class="mt-0.5 block whitespace-nowrap font-mono text-[9px] text-gray-400 line-through decoration-gray-400 decoration-[1.5px] dark:text-dark-500">{{ t('modelPlaza.cards.originalPrice') }} {{ formatPlazaTokenPrice(card.outputPricePerToken, unit, card.usdToCnyRate) }}</span>
            </div>
            <div class="min-w-0">
              <p class="text-[11px] text-gray-400 dark:text-dark-500">{{ t('modelPlaza.cards.cache') }}</p>
              <p data-testid="primary-cache-price" class="mt-1 whitespace-nowrap font-mono text-[13px] font-bold" :class="hasActiveTimePricing ? 'text-amber-700 dark:text-amber-300' : 'text-gray-950 dark:text-white'">{{ formatPlazaTokenPrice(currentCacheReadPrice, unit, card.usdToCnyRate) }}</p>
              <span v-if="hasActiveTimePricing" data-testid="base-cache-price" class="mt-0.5 block whitespace-nowrap font-mono text-[9px] text-gray-400 line-through decoration-gray-400 decoration-[1.5px] dark:text-dark-500">{{ t('modelPlaza.cards.originalPrice') }} {{ formatPlazaTokenPrice(card.cacheReadPricePerToken, unit, card.usdToCnyRate) }}</span>
            </div>
          </div>
        </template>
        <template v-else>
          <div v-if="requestPriceTiers.length" class="mt-2 grid gap-2" :class="requestPriceTiers.length > 1 ? 'grid-cols-3' : 'grid-cols-1'">
            <div v-for="tier in requestPriceTiers" :key="tier.label || 'request'" class="min-w-0 rounded-lg bg-gray-50 px-2.5 py-2 dark:bg-dark-950/50">
              <p v-if="tier.label" class="text-[10px] font-medium text-gray-400 dark:text-dark-500">{{ tier.label }}</p>
              <p class="mt-0.5 whitespace-nowrap font-mono text-[13px] font-bold" :class="hasActiveTimePricing ? 'text-amber-700 dark:text-amber-300' : 'text-gray-950 dark:text-white'">{{ formatPlazaRequestPrice(multiplyPrice(tier.price, activeTimePricing.multiplier), card.usdToCnyRate) }}</p>
              <span v-if="hasActiveTimePricing" class="mt-0.5 block whitespace-nowrap font-mono text-[9px] text-gray-400 line-through decoration-gray-400 decoration-[1.5px] dark:text-dark-500">{{ t('modelPlaza.cards.originalPrice') }} {{ formatPlazaRequestPrice(tier.price, card.usdToCnyRate) }}</span>
            </div>
          </div>
          <template v-else>
            <p class="mt-2 whitespace-nowrap font-mono text-lg font-bold" :class="hasActiveTimePricing ? 'text-amber-700 dark:text-amber-300' : 'text-gray-950 dark:text-white'">{{ formatPlazaRequestPrice(multiplyPrice(card.requestPrice, activeTimePricing.multiplier), card.usdToCnyRate) }}</p>
            <span v-if="hasActiveTimePricing" class="mt-0.5 block whitespace-nowrap font-mono text-[9px] text-gray-400 line-through decoration-gray-400 decoration-[1.5px] dark:text-dark-500">{{ t('modelPlaza.cards.originalPrice') }} {{ formatPlazaRequestPrice(card.requestPrice, card.usdToCnyRate) }}</span>
          </template>
        </template>
      </div>

      <div v-if="timePeriods.length" class="mt-3 space-y-1.5 rounded-lg bg-amber-50/50 p-2.5 dark:bg-amber-500/5">
        <p class="flex items-center justify-between gap-2 text-[10px] font-medium text-amber-700 dark:text-amber-300">
          <span>{{ t('modelPlaza.cards.timePricing') }}</span>
          <span v-if="hasActiveTimePricing" data-testid="active-time-pricing" class="rounded-full bg-amber-200/80 px-1.5 py-0.5 font-mono text-[9px] text-amber-800 dark:bg-amber-400/15 dark:text-amber-200">
            {{ t('modelPlaza.cards.activeTimeMultiplier', { multiplier: formatPlazaRate(activeTimePricing.multiplier) }) }}
          </span>
        </p>
        <div v-for="period in timePeriods" :key="period.start_time + period.end_time" class="flex items-center justify-between gap-2 rounded px-1 py-0.5" :class="isActiveTimePeriod(period) ? 'bg-amber-100/80 dark:bg-amber-400/10' : ''">
          <span class="flex shrink-0 items-center gap-1 font-mono text-[10px] text-gray-500 dark:text-dark-400">
            {{ formatTimeWindow(period) }}
            <span class="rounded bg-amber-100 px-1 py-px font-sans text-[8px] font-semibold text-amber-700 dark:bg-amber-400/10 dark:text-amber-300">×{{ formatPlazaRate(period.multiplier) }}</span>
            <span v-if="isActiveTimePeriod(period)" class="rounded bg-amber-500 px-1 py-px font-sans text-[8px] font-semibold text-white">{{ t('modelPlaza.cards.current') }}</span>
          </span>
          <span class="min-w-0 truncate text-right font-mono text-[11px] font-semibold text-gray-800 dark:text-dark-100">{{ periodPriceSummary(period) }}</span>
        </div>
      </div>

      <div v-if="officialSummary" class="mt-3 flex items-start justify-between gap-3 text-[11px]">
        <div class="min-w-0">
          <p class="truncate text-gray-400 dark:text-dark-500">{{ t('modelPlaza.cards.officialPrice') }} {{ officialSummary.primary }}</p>
          <p v-if="officialSummary.secondary" class="mt-0.5 truncate text-[10px] text-gray-400/80 dark:text-dark-600">≈ {{ officialSummary.secondary }}</p>
        </div>
        <span v-if="savingsPercent != null" class="shrink-0 rounded-full bg-emerald-50 px-2 py-0.5 font-medium text-emerald-700 dark:bg-emerald-500/10 dark:text-emerald-300">{{ t('modelPlaza.cards.savings', { percent: savingsPercent }) }}</span>
      </div>
    </div>

    <div class="mt-4 flex items-center justify-between gap-3 rounded-lg bg-gray-50 px-3 py-2 dark:bg-dark-950/40">
      <div class="min-w-0">
        <p class="truncate text-xs font-medium text-gray-700 dark:text-dark-200">{{ card.group?.name || t('modelPlaza.cards.noGroup') }}</p>
        <p class="mt-0.5 text-[10px] text-gray-400 dark:text-dark-500">{{ t('modelPlaza.cards.bestGroup') }} · {{ t('modelPlaza.cards.groupCount', { count: card.groupIds.length }) }}</p>
      </div>
      <div class="flex shrink-0 items-center gap-1">
        <span v-if="hasActiveTimePricing" class="rounded-full bg-amber-100 px-1.5 py-0.5 text-[9px] font-medium text-amber-700 dark:bg-amber-400/10 dark:text-amber-300">{{ t('modelPlaza.cards.current') }}</span>
        <span class="rounded-md bg-white px-2 py-1 font-mono text-[11px] font-semibold text-primary-600 ring-1 ring-inset ring-gray-200 dark:bg-dark-900 dark:text-primary-300 dark:ring-dark-700">{{ formatPlazaRate(currentEffectiveRate) }}x</span>
      </div>
    </div>

    <div class="mt-4 border-t border-gray-100 pt-3 dark:border-dark-800">
      <PlazaModelPerformanceStrip :performance="displayPerformance" :window="window">
        <div class="flex shrink-0 items-center gap-1 text-[11px] text-gray-400 dark:text-dark-500">
          <button type="button" class="inline-flex items-center gap-0.5 font-medium text-gray-600 transition hover:text-primary-600 dark:text-dark-300 dark:hover:text-primary-300" @click.stop="$emit('open', card.key)">
            {{ t('modelPlaza.cards.details') }}
            <Icon name="chevronRight" size="xs" class="h-3 w-3" />
          </button>
        </div>
      </PlazaModelPerformanceStrip>
    </div>
  </article>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import PlazaModelPerformanceStrip from './PlazaModelPerformanceStrip.vue'
import { platformDisplayName } from '@/constants/platformCatalog'
import { useClipboard } from '@/composables/useClipboard'
import type { GroupPlatform } from '@/types'
import type { PlazaPerformanceWindow, PlazaTimePricingPeriod } from '@/api/modelPlaza'
import {
  formatPlazaOfficialPrice,
  formatPlazaRate,
  formatPlazaRequestPrice,
  formatPlazaTokenPrice,
  resolvePlazaCardPerformance,
  resolvePlazaTimePricing,
  type PlazaModelCardData,
  type PlazaTokenUnit,
} from './plazaModelAggregation'

const props = withDefaults(defineProps<{
  card: PlazaModelCardData
  unit: PlazaTokenUnit
  window: PlazaPerformanceWindow
  now?: Date
}>(), { now: () => new Date() })

defineEmits<{ open: [key: string] }>()

const { t } = useI18n()
const { copyToClipboard } = useClipboard()

const platformLabel = computed(() => platformDisplayName(props.card.platform))
const displayPerformance = computed(() => resolvePlazaCardPerformance(props.card.performance, props.card.performanceByGroup, props.window))
const requestPriceTiers = computed(() => props.card.requestPriceTiers ?? [])
const timePeriods = computed(() => props.card.model?.time_pricing?.periods ?? [])
const activeTimePricing = computed(() => resolvePlazaTimePricing(props.card.model?.time_pricing, props.now))
const hasActiveTimePricing = computed(() => activeTimePricing.value.multiplier !== 1)
const currentInputPrice = computed(() => multiplyPrice(props.card.inputPricePerToken, activeTimePricing.value.multiplier))
const currentOutputPrice = computed(() => multiplyPrice(props.card.outputPricePerToken, activeTimePricing.value.multiplier))
const currentCacheReadPrice = computed(() => multiplyPrice(props.card.cacheReadPricePerToken, activeTimePricing.value.multiplier))
const currentEffectiveRate = computed(() => props.card.effectiveRate)
const billingLabel = computed(() => {
  switch (props.card.billingMode) {
    case 'image': return t('modelPlaza.cards.billingImage')
    case 'video': return t('modelPlaza.cards.billingVideo')
    case 'per_request': return t('modelPlaza.cards.billingRequest')
    default: return t('modelPlaza.cards.billingToken')
  }
})
const unitBadgeLabel = computed(() => {
  if (props.card.billingMode === 'image') return t('modelPlaza.cards.perImage')
  if (props.card.billingMode === 'video' || props.card.billingMode === 'per_request') return t('modelPlaza.cards.perRequest')
  return props.unit === '1M' ? t('modelPlaza.cards.unitM') : t('modelPlaza.cards.unitK')
})
const officialSummary = computed(() => {
  const official = props.card.model?.official_pricing
  if (!official || props.card.billingMode !== 'token') return null
  const scale = props.unit === '1K' ? 1_000 : 1_000_000
  const input = formatPlazaOfficialPrice(official.input_price, official, props.card.usdToCnyRate, scale)
  const output = formatPlazaOfficialPrice(official.output_price, official, props.card.usdToCnyRate, scale)
  if (input.primary === '-' && output.primary === '-') return null
  return {
    primary: `${input.primary} / ${output.primary}`,
    secondary: input.secondary && output.secondary ? `${input.secondary} / ${output.secondary}` : null,
  }
})
const savingsPercent = computed(() => {
  const official = props.card.model?.official_pricing
  if (!official || props.card.billingMode !== 'token') return null
  const pairs = [
    [currentInputPrice.value, official.input_price],
    [currentOutputPrice.value, official.output_price]
  ] as Array<[number | null, number | null]>
  const ratios = pairs
    .filter((pair): pair is [number, number] => pair[0] != null && pair[1] != null && pair[0] > 0 && pair[1] > 0)
    .map(([paid, original]) => paid / original)
  if (ratios.length === 0) return null
  const ratio = Math.min(...ratios)
  if (ratio >= 1) return null
  return Math.round((1 - ratio) * 100)
})


function isActiveTimePeriod(period: PlazaTimePricingPeriod): boolean {
  const active = activeTimePricing.value.period
  return active != null &&
    active.start_time === period.start_time &&
    active.end_time === period.end_time &&
    active.multiplier === period.multiplier
}

function formatTimeWindow(period: { start_time: string; end_time: string }): string {
  const clock = (value: string) => value.replace(/^(\d{2}:\d{2}):00$/, '$1')
  return clock(period.start_time) + '–' + clock(period.end_time)
}

function periodPriceSummary(period: { multiplier: number }): string {
  if (props.card.billingMode === 'token') {
    return [
      formatPlazaTokenPrice(multiplyPrice(props.card.inputPricePerToken, period.multiplier), props.unit, props.card.usdToCnyRate),
      formatPlazaTokenPrice(multiplyPrice(props.card.outputPricePerToken, period.multiplier), props.unit, props.card.usdToCnyRate),
      formatPlazaTokenPrice(multiplyPrice(props.card.cacheReadPricePerToken, period.multiplier), props.unit, props.card.usdToCnyRate)
    ].join(' / ')
  }
  return formatPlazaRequestPrice(multiplyPrice(props.card.requestPrice, period.multiplier), props.card.usdToCnyRate) + ' ' + unitBadgeLabel.value
}

function multiplyPrice(value: number | null, multiplier: number): number | null {
  return value == null ? null : value * multiplier
}

async function copyModel() {
  await copyToClipboard(props.card.name)
}
</script>