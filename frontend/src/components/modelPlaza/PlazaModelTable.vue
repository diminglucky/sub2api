<template>
  <div v-if="rows.length" class="overflow-x-auto rounded-xl border border-gray-200 bg-white dark:border-dark-700 dark:bg-dark-900">
    <table class="w-full min-w-[920px] text-sm">
      <thead class="bg-gray-50/80 text-left text-[11px] font-medium text-gray-400 dark:bg-dark-950/40 dark:text-dark-500">
        <tr>
          <th class="px-4 py-3">{{ t('modelPlaza.cards.model') }}</th>
          <th class="px-3 py-3">{{ t('modelPlaza.cards.input') }}</th>
          <th class="px-3 py-3">{{ t('modelPlaza.cards.output') }}</th>
          <th class="px-3 py-3">{{ t('modelPlaza.cards.successRate') }}</th>
          <th class="px-3 py-3">{{ t('modelPlaza.cards.ttft') }}</th>
          <th class="px-3 py-3">{{ t('modelPlaza.cards.duration') }}</th>
          <th class="px-4 py-3 text-right">{{ t('modelPlaza.cards.details') }}</th>
        </tr>
      </thead>
      <tbody class="divide-y divide-gray-100 dark:divide-dark-800">
        <tr v-for="row in rows" :key="row.key" class="cursor-pointer transition hover:bg-gray-50/70 dark:hover:bg-dark-800/50" :class="isActiveTimePeriod(row) ? 'bg-amber-50/70 dark:bg-amber-400/5' : ''" @click="$emit('open', row.card.key)">
          <td class="px-4 py-3">
            <div class="flex items-center gap-2.5">
              <PlatformIcon :platform="row.card.platform as GroupPlatform" size="sm" />
              <div>
                <p class="font-medium text-gray-950 dark:text-white">{{ row.card.name }}</p>
                <p class="mt-0.5 text-[11px] text-gray-400">{{ row.card.group?.name }}</p>
                <span v-if="row.period" class="mt-1 inline-flex items-center gap-1 rounded bg-gray-100 px-1.5 py-0.5 font-mono text-[10px] text-gray-500 dark:bg-dark-800 dark:text-dark-400">
                  {{ formatTimeWindow(row.period) }}
                  <span v-if="isActiveTimePeriod(row)" class="rounded bg-amber-500 px-1 py-px font-sans text-[8px] font-semibold text-white">{{ t('modelPlaza.cards.current') }}</span>
                </span>
              </div>
            </div>
          </td>
          <td class="px-3 py-3 font-mono text-xs text-gray-700 dark:text-dark-200">{{ inputPrice(row) }}</td>
          <td class="px-3 py-3 font-mono text-xs text-gray-700 dark:text-dark-200">{{ outputPrice(row) }}</td>
          <td v-if="!row.period" class="px-3 py-3 text-xs font-medium" :class="successClass(row.card)">{{ row.card.performance ? (row.card.performance.success_rate * 100).toFixed(2) + '%' : '-' }}</td>
          <td v-else class="px-3 py-3 text-xs text-gray-300 dark:text-dark-600">—</td>
          <td v-if="!row.period" class="px-3 py-3 font-mono text-xs text-gray-600 dark:text-dark-300">{{ formatLatency(cardPerformance(row.card)?.ttft_avg_ms ?? cardPerformance(row.card)?.ttft_p50_ms) }}</td>
          <td v-else class="px-3 py-3 text-xs text-gray-300 dark:text-dark-600">—</td>
          <td v-if="!row.period" class="px-3 py-3 font-mono text-xs text-gray-600 dark:text-dark-300">{{ formatLatency(row.card.performance?.duration_p50_ms) }}</td>
          <td v-else class="px-3 py-3 text-xs text-gray-300 dark:text-dark-600">—</td>
          <td class="px-4 py-3 text-right"><Icon name="chevronRight" size="xs" class="ml-auto h-4 w-4 text-gray-400" /></td>
        </tr>
      </tbody>
    </table>
  </div>
  <div v-else class="rounded-xl border border-dashed border-gray-300 px-6 py-16 text-center text-sm text-gray-400 dark:border-dark-700 dark:text-dark-500">
    {{ t('modelPlaza.emptyTitle') }}
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import type { GroupPlatform } from '@/types'
import type { PlazaTimePricingPeriod } from '@/api/modelPlaza'
import type { PlazaModelCardData, PlazaTokenUnit } from './plazaModelAggregation'
import { formatPlazaRequestPrice, formatPlazaTokenPrice, resolvePlazaCardPerformance, resolvePlazaTimePricing } from './plazaModelAggregation'

const props = withDefaults(defineProps<{ cards: PlazaModelCardData[]; unit: PlazaTokenUnit; now?: Date }>(), { now: () => new Date() })
defineEmits<{ open: [key: string] }>()
const { t } = useI18n()

interface TableRow { card: PlazaModelCardData; period: PlazaTimePricingPeriod | null; key: string }
const rows = computed<TableRow[]>(() => props.cards.flatMap(card => {
  const periods = card.model?.time_pricing?.periods ?? []
  return [
    { card, period: null, key: card.key },
    ...periods.map((period, index) => ({ card, period, key: card.key + ':period:' + index }))
  ]
}))

function isActiveTimePeriod(row: TableRow): boolean {
  if (!row.period) return false
  const active = resolvePlazaTimePricing(row.card.model?.time_pricing, props.now).period
  return active != null &&
    active.start_time === row.period.start_time &&
    active.end_time === row.period.end_time &&
    active.multiplier === row.period.multiplier
}

function cardPerformance(card: PlazaModelCardData) {
  return resolvePlazaCardPerformance(card.performance, card.performanceByGroup, card.performance?.window ?? '24h')
}

function formatLatency(ms: number | null | undefined): string {
  if (ms == null) return '-'
  return ms >= 1000 ? (ms / 1000).toFixed(1) + 's' : Math.round(ms) + ' ms'
}
function inputPrice(row: TableRow): string {
  const card = row.card
  if (card.billingMode !== 'token') return requestPriceSummary(card, row.period)
  return formatPlazaTokenPrice(multiply(card.inputPricePerToken, row.period?.multiplier), props.unit, card.usdToCnyRate)
}
function outputPrice(row: TableRow): string {
  if (row.card.billingMode !== 'token') return '-'
  return formatPlazaTokenPrice(multiply(row.card.outputPricePerToken, row.period?.multiplier), props.unit, row.card.usdToCnyRate)
}
function requestPriceSummary(card: PlazaModelCardData, period: PlazaTimePricingPeriod | null): string {
  const multiplier = period?.multiplier ?? 1
  const tiers = card.requestPriceTiers.filter(tier => tier.label)
  if (!tiers.length) return formatPlazaRequestPrice(multiply(card.requestPrice, multiplier), card.usdToCnyRate)
  return tiers.map(tier => tier.label + ' ' + formatPlazaRequestPrice(tier.price * multiplier, card.usdToCnyRate)).join(' · ')
}
function multiply(value: number | null, multiplier = 1): number | null {
  return value == null ? null : value * multiplier
}
function formatTimeWindow(period: PlazaTimePricingPeriod): string {
  const clock = (value: string) => value.replace(/^(\d{2}:\d{2}):00$/, '$1')
  return clock(period.start_time) + '–' + clock(period.end_time)
}
function successClass(card: PlazaModelCardData): string {
  const rate = card.performance?.success_rate ?? 0
  if (rate >= 0.99) return 'text-emerald-600 dark:text-emerald-400'
  if (rate >= 0.95) return 'text-amber-600 dark:text-amber-400'
  return 'text-rose-600 dark:text-rose-400'
}
</script>
