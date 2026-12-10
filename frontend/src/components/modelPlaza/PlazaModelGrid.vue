<template>
  <div v-if="cards.length" class="grid items-stretch gap-4 sm:grid-cols-2 xl:grid-cols-3 min-[1680px]:grid-cols-4">
    <PlazaModelCard v-for="card in cards" :key="card.key" :card="card" :unit="unit" :window="window" :now="now" @open="$emit('open', $event)" />
  </div>
  <div v-else class="rounded-2xl border border-dashed border-slate-300 px-6 py-16 text-center dark:border-dark-700">
    <div class="mx-auto flex h-11 w-11 items-center justify-center rounded-xl bg-slate-100 text-slate-400 dark:bg-dark-800 dark:text-dark-500">
      <Icon name="search" size="md" class="h-5 w-5" />
    </div>
    <h3 class="mt-4 text-sm font-semibold text-slate-800 dark:text-white">{{ t('modelPlaza.emptyTitle') }}</h3>
    <p class="mt-1 text-xs text-slate-400 dark:text-dark-500">{{ t('modelPlaza.emptySearch') }}</p>
    <button type="button" class="mt-4 rounded-lg bg-slate-900 px-3 py-2 text-xs font-medium text-white dark:bg-white dark:text-slate-950" @click="$emit('clear')">
      {{ t('modelPlaza.filters.clear') }}
    </button>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import PlazaModelCard from './PlazaModelCard.vue'
import type { PlazaPerformanceWindow } from '@/api/modelPlaza'
import type { PlazaModelCardData, PlazaTokenUnit } from './plazaModelAggregation'

defineProps<{
  cards: PlazaModelCardData[]
  unit: PlazaTokenUnit
  window: PlazaPerformanceWindow
  now?: Date
}>()
defineEmits<{ open: [key: string]; clear: [] }>()
const { t } = useI18n()
</script>
