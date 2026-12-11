<template>
  <div v-if="variant === 'strip'" class="flex w-full min-w-0 items-center justify-between gap-3">
    <dl class="flex min-w-0 items-start gap-5 text-xs tabular-nums">
      <div class="w-24 shrink-0">
        <dt class="flex items-center justify-between gap-1 text-[11px] leading-4 text-gray-400 dark:text-dark-500">
          <span>{{ t('modelPlaza.cards.status') }}</span>
          <span class="font-mono text-gray-600 dark:text-dark-300">{{ successRateLabel }}</span>
        </dt>
        <dd data-testid="performance-status-bars" class="mt-1 flex h-3 w-24 items-center gap-px" role="group" :aria-label="statusLabel">
          <span v-for="(sample, index) in statusBars" :key="index" data-testid="performance-status-bar" role="img" :aria-label="barTitle(sample)" :title="barTitle(sample)" class="h-full w-[3px] shrink-0 rounded-sm" :class="barClass(sample.rate)"></span>
        </dd>
      </div>
      <div class="shrink-0" :title="t('modelPlaza.cards.latencyHint')">
        <dt class="text-[11px] leading-4 text-gray-400 dark:text-dark-500">{{ t('modelPlaza.cards.latency') }}</dt>
        <dd class="mt-1 whitespace-nowrap font-mono text-gray-700 dark:text-dark-200">{{ latencyLabel }}</dd>
      </div>
      <div class="shrink-0" :title="t('modelPlaza.cards.throughput')">
        <dt class="text-[11px] leading-4 text-gray-400 dark:text-dark-500">{{ t('modelPlaza.cards.throughput') }}</dt>
        <dd class="mt-1 whitespace-nowrap font-mono text-gray-700 dark:text-dark-200">{{ throughputLabel }}</dd>
      </div>
    </dl>
    <slot />
  </div>

  <div v-else class="space-y-3">
    <div class="grid grid-cols-1 gap-2 sm:grid-cols-3">
      <div class="rounded-lg border border-gray-100 bg-gray-50/70 p-3 dark:border-dark-800 dark:bg-dark-950/40">
        <p class="text-[10px] font-medium uppercase tracking-wider text-gray-400 dark:text-dark-500">{{ t('modelPlaza.cards.status') }}</p>
        <p class="mt-1 font-mono text-lg font-semibold" :class="successTextClass">{{ successRateLabel }}</p>
      </div>
      <div class="rounded-lg border border-gray-100 bg-gray-50/70 p-3 dark:border-dark-800 dark:bg-dark-950/40">
        <p class="text-[10px] font-medium uppercase tracking-wider text-gray-400 dark:text-dark-500" :title="t('modelPlaza.cards.latencyHint')">{{ t('modelPlaza.cards.latency') }}</p>
        <p class="mt-1 font-mono text-lg font-semibold text-gray-950 dark:text-white">{{ latencyLabel }}</p>
      </div>
      <div class="rounded-lg border border-gray-100 bg-gray-50/70 p-3 dark:border-dark-800 dark:bg-dark-950/40">
        <p class="text-[10px] font-medium uppercase tracking-wider text-gray-400 dark:text-dark-500">{{ t('modelPlaza.cards.throughput') }}</p>
        <p class="mt-1 font-mono text-lg font-semibold text-gray-950 dark:text-white">{{ throughputLabel }}</p>
      </div>
    </div>
    <div class="rounded-lg border border-gray-100 bg-white px-3 py-3 dark:border-dark-800 dark:bg-dark-950/30">
      <div class="flex items-center justify-between text-[11px] text-gray-400 dark:text-dark-500">
        <span>{{ t('modelPlaza.cards.status') }}</span>
        <span>{{ successRateLabel }}</span>
      </div>
      <div data-testid="performance-status-bars" class="mt-2 flex h-4 w-full items-center gap-1" role="group" :aria-label="statusLabel">
        <span v-for="(sample, index) in statusBars" :key="index" data-testid="performance-status-bar" role="img" :aria-label="barTitle(sample)" :title="barTitle(sample)" class="h-full flex-1 rounded-sm" :class="barClass(sample.rate)"></span>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { PlazaModelPerformance, PlazaPerformanceWindow } from '@/api/modelPlaza'

const props = withDefaults(defineProps<{
  performance: PlazaModelPerformance | null
  window: PlazaPerformanceWindow
  variant?: 'strip' | 'panel'
}>(), { variant: 'strip' })

const { t, locale: i18nLocale } = useI18n()
const STATUS_SAMPLE_LIMIT = 24

const normalizedSuccessRate = computed(() => {
  const raw = props.performance?.success_rate
  if (raw == null || !Number.isFinite(raw)) return null
  return Math.max(0, Math.min(100, raw <= 1 ? raw * 100 : raw))
})
const successRateLabel = computed(() => normalizedSuccessRate.value == null ? '—' : normalizedSuccessRate.value.toFixed(2) + '%')
interface StatusBarSample {
  bucketStart: string | null
  rate: number | null
}

const statusBars = computed<StatusBarSample[]>(() => {
  const series = (props.performance?.recent_success_series ?? [])
    .slice(-STATUS_SAMPLE_LIMIT)
    .map(point => ({
      bucketStart: point.bucket_start,
      rate: point.success_rate == null ? null : Math.max(0, Math.min(100, point.success_rate <= 1 ? point.success_rate * 100 : point.success_rate))
    }))
  const empty = Array.from({ length: Math.max(0, STATUS_SAMPLE_LIMIT - series.length) }, () => ({ bucketStart: null, rate: null }))
  return [...empty, ...series]
})
const statusLabel = computed(() => statusBars.value.some(sample => sample.rate != null)
  ? t('modelPlaza.cards.status') + ' ' + successRateLabel.value
  : t('modelPlaza.cards.noPerformance'))

function barTitle(sample: StatusBarSample): string {
  if (!sample.bucketStart || sample.rate == null) return t('modelPlaza.cards.noDataInPeriod')
  const date = new Date(sample.bucketStart)
  const time = new Intl.DateTimeFormat(i18nLocale?.value ?? 'zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit'
  }).format(date)
  return time + ' · ' + t('modelPlaza.cards.status') + ' ' + sample.rate.toFixed(2) + '%'
}
const latencyLabel = computed(() => {
  const ms = props.performance?.ttft_avg_ms ?? props.performance?.ttft_p50_ms ?? null
  if (ms == null || !Number.isFinite(ms) || ms <= 0) return '—s'
  return ms >= 1000 ? (ms / 1000).toFixed(2) + 's' : Math.round(ms) + 'ms'
})
const throughputLabel = computed(() => {
  const tps = props.performance?.avg_tps
  if (tps == null || !Number.isFinite(tps) || tps <= 0) return '—t/s'
  if (tps >= 1000) return (tps / 1000).toFixed(1) + 'K t/s'
  return tps.toFixed(tps < 10 ? 2 : 1) + ' t/s'
})
const successTextClass = computed(() => {
  const rate = normalizedSuccessRate.value ?? 0
  if (rate >= 100) return 'text-emerald-600 dark:text-emerald-400'
  if (rate >= 90) return 'text-emerald-500 dark:text-emerald-300'
  if (rate >= 70) return 'text-amber-600 dark:text-amber-400'
  return 'text-red-600 dark:text-red-400'
})

function barClass(value: number | null): string {
  if (value == null) return 'bg-gray-300/80 dark:bg-dark-600'
  if (value >= 100) return 'bg-emerald-500'
  if (value >= 90) return 'bg-emerald-400'
  if (value >= 70) return 'bg-amber-500'
  return 'bg-red-500'
}
</script>
