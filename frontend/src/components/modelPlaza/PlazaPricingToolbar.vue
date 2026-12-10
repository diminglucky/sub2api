<template>
  <div class="flex flex-col gap-3 xl:flex-row xl:items-center xl:justify-between">
    <div class="flex min-w-0 flex-1 items-center gap-2">
      <button type="button" class="inline-flex items-center gap-1.5 rounded-md border border-gray-200 px-3 py-2 text-xs font-medium text-gray-600 dark:border-dark-700 dark:text-dark-300 lg:hidden" @click="$emit('openFilters')">
        <Icon name="filter" size="xs" class="h-3.5 w-3.5" />
        {{ t('modelPlaza.toolbar.filters') }}
      </button>
      <label class="flex min-w-0 flex-1 items-center gap-2 rounded-md border border-gray-200 bg-white px-3 py-2.5 dark:border-dark-700 dark:bg-dark-900">
        <Icon name="search" size="sm" class="h-4 w-4 shrink-0 text-gray-400" />
        <input :value="searchQuery" type="search" :placeholder="t('modelPlaza.toolbar.searchPlaceholder')" class="plaza-search-input min-w-0 flex-1 bg-transparent text-sm text-gray-900 outline-none placeholder:text-gray-400 dark:text-white" @input="$emit('update:searchQuery', ($event.target as HTMLInputElement).value)" />
        <button v-if="searchQuery" type="button" class="rounded p-0.5 text-gray-400 transition hover:text-gray-700 dark:hover:text-dark-200" :aria-label="t('modelPlaza.filters.clear')" @click="$emit('update:searchQuery', '')">
          <Icon name="x" size="xs" class="h-3.5 w-3.5" />
        </button>
      </label>
    </div>

    <div class="flex shrink-0 flex-wrap items-center gap-2">
      <label class="inline-flex min-w-[150px] items-center rounded-md border border-gray-200 bg-white px-3 py-2.5 text-xs text-gray-600 dark:border-dark-700 dark:bg-dark-900 dark:text-dark-300">
        <select :value="sortBy" class="w-full bg-transparent pr-1 outline-none" :aria-label="t('modelPlaza.toolbar.sort')" @change="$emit('update:sort', ($event.target as HTMLSelectElement).value as PlazaSortOption)">
          <option value="recommended">{{ t('modelPlaza.sort.recommended') }}</option>
          <option value="success_desc">{{ t('modelPlaza.sort.success') }}</option>
          <option value="ttft_asc">{{ t('modelPlaza.sort.ttft') }}</option>
          <option value="input_asc">{{ t('modelPlaza.sort.inputAsc') }}</option>
          <option value="input_desc">{{ t('modelPlaza.sort.inputDesc') }}</option>
          <option value="output_asc">{{ t('modelPlaza.sort.outputAsc') }}</option>
          <option value="output_desc">{{ t('modelPlaza.sort.outputDesc') }}</option>
        </select>
      </label>

      <button type="button" class="inline-flex h-10 w-10 items-center justify-center rounded-md border border-gray-200 text-gray-500 transition hover:bg-gray-50 dark:border-dark-700 dark:text-dark-300 dark:hover:bg-dark-800" :aria-label="t('modelPlaza.toolbar.refresh')" @click="$emit('refresh')">
        <Icon name="refresh" size="xs" class="h-4 w-4" />
      </button>

      <div class="inline-flex overflow-hidden rounded-md border border-gray-200 dark:border-dark-700">
        <button type="button" class="inline-flex h-10 w-10 items-center justify-center transition" :class="viewMode === 'cards' ? activeClass : idleClass" :aria-label="t('modelPlaza.toolbar.cards')" @click="$emit('update:view', 'cards')">
          <Icon name="grid" size="xs" class="h-4 w-4" />
        </button>
        <button type="button" class="inline-flex h-10 w-10 items-center justify-center border-l transition dark:border-dark-700" :class="viewMode === 'table' ? activeClass : idleClass" :aria-label="t('modelPlaza.toolbar.table')" @click="$emit('update:view', 'table')">
          <Icon name="chartBar" size="xs" class="h-4 w-4" />
        </button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import type { PlazaSortOption, PlazaViewMode } from './plazaModelAggregation'

defineProps<{
  searchQuery: string
  count: number
  total: number
  activeFilterCount: number
  sortBy: PlazaSortOption
  viewMode: PlazaViewMode
}>()

defineEmits<{
  openFilters: []
  refresh: []
  'update:searchQuery': [value: string]
  'update:sort': [value: PlazaSortOption]
  'update:view': [value: PlazaViewMode]
}>()

const { t } = useI18n()
const activeClass = 'bg-primary-500 text-white dark:bg-primary-500'
const idleClass = 'bg-white text-gray-500 hover:bg-gray-50 dark:bg-dark-900 dark:text-dark-300 dark:hover:bg-dark-800'
</script>

<style scoped>
.plaza-search-input::-webkit-search-cancel-button,
.plaza-search-input::-webkit-search-decoration { -webkit-appearance: none; appearance: none; }
</style>
