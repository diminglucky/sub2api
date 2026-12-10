<template>
  <!-- 后台内嵌形态:?embedded=1 且已登录,套完整后台布局 -->
  <AppLayout v-if="isEmbedded">
    <ModelPlazaContent :response="data" :loading="loading" :error="loadFailed" :performance-window="performanceWindow" embedded @refresh="loadModelPlaza" @update:performance-window="changePerformanceWindow" />
  </AppLayout>

  <!-- 独立形态:自带导航条(logo/站名 + 登录/回后台) -->
  <div v-else class="min-h-screen bg-white dark:bg-dark-950">
    <PlazaNavBar />
    <main class="mx-auto max-w-[1720px] px-4 py-6 sm:px-6 lg:px-8 lg:py-8">
      <ModelPlazaContent :response="data" :loading="loading" :error="loadFailed" :performance-window="performanceWindow" @refresh="loadModelPlaza" @update:performance-window="changePerformanceWindow" />
    </main>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import AppLayout from '@/components/layout/AppLayout.vue'
import PlazaNavBar from '@/components/modelPlaza/PlazaNavBar.vue'
import ModelPlazaContent from '@/components/modelPlaza/ModelPlazaContent.vue'
import { getModelPlaza, type ModelPlazaResponse, type PlazaPerformanceWindow } from '@/api/modelPlaza'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'

const route = useRoute()
const appStore = useAppStore()
const authStore = useAuthStore()

// embedded=1 但未登录(如转发的链接)自动降级为独立形态。
const isEmbedded = computed(() => route.query.embedded === '1' && authStore.isAuthenticated)

const data = ref<ModelPlazaResponse | null>(null)
const loading = ref(true)
const loadFailed = ref(false)
const performanceWindow = ref<PlazaPerformanceWindow>('24h')
let requestSequence = 0
let autoRefreshTimer: ReturnType<typeof setInterval> | null = null
const MODEL_PLAZA_REFRESH_MS = 5 * 60 * 1000

async function loadModelPlaza() {
  const requestID = ++requestSequence
  loading.value = true
  loadFailed.value = false
  try {
    const result = await getModelPlaza({ performanceWindow: performanceWindow.value })
    if (requestID === requestSequence) data.value = result
  } catch {
    if (requestID === requestSequence) loadFailed.value = true
  } finally {
    if (requestID === requestSequence) loading.value = false
  }
}

function changePerformanceWindow(value: PlazaPerformanceWindow) {
  if (performanceWindow.value === value) return
  performanceWindow.value = value
  void loadModelPlaza()
}

onMounted(async () => {
  // 独立形态导航条需要站点名/Logo;有 __APP_CONFIG__ 注入时同步命中缓存。
  void appStore.fetchPublicSettings()
  await loadModelPlaza()
  autoRefreshTimer = setInterval(() => {
    if (document.visibilityState !== 'visible' || loading.value) return
    void loadModelPlaza()
  }, MODEL_PLAZA_REFRESH_MS)
})

onBeforeUnmount(() => {
  if (autoRefreshTimer) {
    clearInterval(autoRefreshTimer)
    autoRefreshTimer = null
  }
})
</script>
