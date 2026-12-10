<template>
  <aside class="space-y-8">
    <section class="space-y-1">
      <button type="button" class="flex w-full items-center justify-between rounded px-2 py-1.5 text-left text-xs transition" :class="filterRowClass(selectedBilling === 'all')" @click="$emit('update:billing', 'all')">
        <span>{{ t('modelPlaza.filters.allTypes') }}</span>
        <span class="text-[10px] opacity-55">{{ cards.length }}</span>
      </button>
      <button v-for="item in billingOptions" :key="item.value" type="button" class="flex w-full items-center justify-between rounded px-2 py-1.5 text-left text-xs transition" :class="filterRowClass(selectedBilling === item.value)" @click="$emit('update:billing', item.value)">
        <span>{{ item.label }}</span>
        <span class="text-[10px] opacity-55">{{ item.count }}</span>
      </button>
    </section>

    <section>
      <h3 class="mb-2 px-2 text-xs font-semibold text-gray-700 dark:text-dark-200">{{ t('modelPlaza.filters.platformLabel') }}</h3>
      <div class="space-y-0.5">
        <button type="button" class="flex w-full items-center justify-between rounded px-2 py-2 text-left text-xs transition" :class="providerRowClass(selectedPlatform === 'all')" @click="$emit('update:platform', 'all')">
          <span>{{ t('modelPlaza.filters.allProviders') }}</span>
        </button>
        <button v-for="item in platformOptions" :key="item.platform" type="button" class="flex w-full items-center justify-between rounded px-2 py-2 text-left text-xs transition" :class="providerRowClass(selectedPlatform === item.platform)" @click="$emit('update:platform', item.platform)">
          <span>{{ item.label }}</span>
          <span class="text-[10px] opacity-55">{{ item.count }}</span>
        </button>
      </div>
    </section>

    <section>
      <h3 class="mb-2 px-2 text-xs font-semibold text-gray-700 dark:text-dark-200">{{ t('modelPlaza.filters.rateLabel') }}</h3>
      <div class="flex flex-wrap gap-1.5 px-2">
        <button type="button" class="rounded-md px-2 py-1 text-[11px] transition" :class="rateClass(selectedRate === 'all')" @click="$emit('update:rate', 'all')">{{ t('modelPlaza.filters.all') }}</button>
        <button v-for="item in rateOptions" :key="item.value" type="button" class="rounded-md px-2 py-1 text-[11px] transition" :class="rateClass(selectedRate === item.value)" @click="$emit('update:rate', item.value)">{{ formatPlazaRate(item.value) }}x</button>
      </div>
    </section>
  </aside>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { platformDisplayName } from '@/constants/platformCatalog'
import { formatPlazaRate, resolvePlazaTimePricing, type PlazaModelCardData } from './plazaModelAggregation'

type BillingFilter = 'all' | 'token' | 'per_request' | 'image' | 'video'

const props = defineProps<{
  cards: PlazaModelCardData[]
  selectedPlatform: string
  selectedBilling: BillingFilter
  selectedRate: number | 'all'
  now?: Date
}>()

defineEmits<{
  'update:platform': [value: string]
  'update:billing': [value: BillingFilter]
  'update:rate': [value: number | 'all']
  clear: []
}>()

const { t } = useI18n()

const platformOptions = computed(() => {
  const counts = new Map<string, number>()
  for (const card of props.cards) counts.set(card.platform, (counts.get(card.platform) ?? 0) + 1)
  return [...counts.entries()]
    .map(([platform, count]) => ({ platform, label: platformDisplayName(platform), count }))
    .sort((a, b) => b.count - a.count || a.label.localeCompare(b.label))
})

const billingOptions = computed(() => {
  const labels: Record<string, string> = {
    token: t('modelPlaza.cards.billingToken'),
    per_request: t('modelPlaza.cards.billingRequest'),
    image: t('modelPlaza.cards.billingImage'),
    video: t('modelPlaza.cards.billingVideo')
  }
  const counts = new Map<string, number>()
  for (const card of props.cards) counts.set(card.billingMode, (counts.get(card.billingMode) ?? 0) + 1)
  return [...counts.entries()].map(([value, count]) => ({ value: value as BillingFilter, label: labels[value] ?? value, count }))
})

const rateOptions = computed(() => [...new Set(props.cards.map(card => {
  const multiplier = resolvePlazaTimePricing(card.model?.time_pricing, props.now).multiplier
  return card.effectiveRate * multiplier
}))].sort((a, b) => a - b).map(value => ({ value })))

function filterRowClass(active: boolean): string {
  return active ? 'bg-primary-50 font-medium text-primary-700 dark:bg-primary-500/10 dark:text-primary-300' : 'text-gray-500 hover:bg-gray-50 hover:text-gray-900 dark:text-dark-400 dark:hover:bg-dark-800 dark:hover:text-dark-100'
}

function providerRowClass(active: boolean): string {
  return active ? 'bg-[#f25a00] font-medium text-white' : 'text-gray-500 hover:bg-gray-50 hover:text-gray-900 dark:text-dark-400 dark:hover:bg-dark-800 dark:hover:text-dark-100'
}

function rateClass(active: boolean): string {
  return active ? 'bg-primary-50 text-primary-700 ring-1 ring-inset ring-primary-200 dark:bg-primary-500/10 dark:text-primary-300' : 'text-gray-500 ring-1 ring-inset ring-gray-200 hover:bg-gray-50 dark:text-dark-400 dark:ring-dark-700 dark:hover:bg-dark-800'
}
</script>
