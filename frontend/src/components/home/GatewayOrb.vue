<template>
  <div
    data-testid="gateway-orb"
    class="gateway-orb"
    role="img"
    :aria-label="ariaLabel"
  >
    <div
      data-testid="gateway-orb-sphere"
      class="gateway-orb__sphere"
      aria-hidden="true"
    >
      <div class="gateway-orb__shell"></div>
      <canvas ref="canvasRef" class="gateway-orb__canvas"></canvas>
      <div class="gateway-orb__rim"></div>
    </div>

    <div
      v-for="provider in providers"
      :key="provider.name"
      data-testid="gateway-orb-provider"
      class="gateway-orb__provider"
      :style="providerStyle(provider)"
      aria-hidden="true"
    >
      <span class="gateway-orb__provider-dot"></span>
      <span>{{ provider.name }}</span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'

export interface OrbProvider {
  name: string
  x: number
  y: number
  delay?: number
}

type Vector3 = {
  x: number
  y: number
  z: number
}

type GlobeMarker = Vector3 & {
  name: string
}

type LandRegion = {
  lat: number
  latRadius: number
  lon: number
  lonRadius: number
}

const props = withDefaults(defineProps<{ providers?: OrbProvider[] }>(), {
  providers: () => [
    { name: 'OpenAI', x: 11, y: 10, delay: 0 },
    { name: 'Anthropic', x: 81, y: 19, delay: 1800 },
    { name: 'Google Gemini', x: 12, y: 74, delay: 3400 },
    { name: 'DeepSeek', x: 84, y: 81, delay: 5100 },
  ],
})

const canvasRef = ref<HTMLCanvasElement | null>(null)
let cleanupAnimation: (() => void) | undefined

const ariaLabel = computed(() => `AI model gateway globe connecting ${props.providers.map(provider => provider.name).join(', ')}`)

function providerStyle(provider: OrbProvider) {
  return {
    left: `${provider.x}%`,
    top: `${provider.y}%`,
    animationDelay: `${provider.delay ?? 0}ms`,
  }
}

const LAND_REGIONS: LandRegion[] = [
  { lat: 52, lon: -108, latRadius: 28, lonRadius: 44 },
  { lat: 14, lon: -86, latRadius: 14, lonRadius: 18 },
  { lat: -18, lon: -62, latRadius: 34, lonRadius: 20 },
  { lat: 53, lon: 18, latRadius: 19, lonRadius: 34 },
  { lat: 7, lon: 20, latRadius: 34, lonRadius: 24 },
  { lat: 46, lon: 92, latRadius: 31, lonRadius: 68 },
  { lat: 23, lon: 78, latRadius: 16, lonRadius: 16 },
  { lat: -25, lon: 135, latRadius: 15, lonRadius: 23 },
  { lat: 72, lon: -42, latRadius: 12, lonRadius: 17 },
]

const GOLDEN_ANGLE = Math.PI * (3 - Math.sqrt(5))

function isLandPoint(latitude: number, longitude: number) {
  return LAND_REGIONS.some((region) => {
    const latDistance = (latitude - region.lat) / region.latRadius
    const lonDistance = (longitude - region.lon) / region.lonRadius
    return latDistance * latDistance + lonDistance * lonDistance <= 1
  })
}

const SPHERE_POINTS: Vector3[] = (() => {
  const points: Vector3[] = []
  const sampleCount = 1450

  for (let index = 0; index < sampleCount; index++) {
    const y = 1 - ((index + 0.5) * 2) / sampleCount
    const ringRadius = Math.sqrt(1 - y * y)
    const theta = GOLDEN_ANGLE * index
    const x = Math.cos(theta) * ringRadius
    const z = Math.sin(theta) * ringRadius
    const latitude = (Math.asin(y) * 180) / Math.PI
    const longitude = (Math.atan2(z, x) * 180) / Math.PI

    if (isLandPoint(latitude, longitude)) points.push({ x, y, z })
  }

  return points
})()

function latLonToVector(latitude: number, longitude: number): Vector3 {
  const lat = (latitude * Math.PI) / 180
  const lon = (longitude * Math.PI) / 180
  const cosLat = Math.cos(lat)
  return {
    x: cosLat * Math.cos(lon),
    y: Math.sin(lat),
    z: cosLat * Math.sin(lon),
  }
}

const GLOBE_MARKERS: GlobeMarker[] = [
  { name: 'San Francisco', ...latLonToVector(37.77, -122.42) },
  { name: 'London', ...latLonToVector(51.51, -0.13) },
  { name: 'Singapore', ...latLonToVector(1.35, 103.82) },
  { name: 'Tokyo', ...latLonToVector(35.68, 139.65) },
]

const GLOBE_ARCS = [
  [GLOBE_MARKERS[0], GLOBE_MARKERS[1]],
  [GLOBE_MARKERS[2], GLOBE_MARKERS[3]],
] as const

onMounted(() => {
  const canvas = canvasRef.value
  if (!canvas) return

  const context = canvas.getContext('2d')
  if (!context) return

  const reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)')
  let frameId = 0
  let width = 0
  let height = 0
  let dotColor = '#57534e'
  let primaryColor = '#fb6415'
  let isDarkTheme = false
  let angle = 0.72
  let lastFrameTime = performance.now()

  const readColors = () => {
    const canvasStyle = getComputedStyle(canvas)
    dotColor = canvasStyle.color
    primaryColor = canvasStyle.getPropertyValue('--orb-accent').trim() || '#fb6415'
    isDarkTheme = document.documentElement.classList.contains('dark')
  }

  const resizeCanvas = () => {
    const rect = canvas.getBoundingClientRect()
    const pixelRatio = Math.min(window.devicePixelRatio || 1, 2)
    width = rect.width
    height = rect.height
    canvas.width = Math.max(1, Math.round(width * pixelRatio))
    canvas.height = Math.max(1, Math.round(height * pixelRatio))
    context.setTransform(pixelRatio, 0, 0, pixelRatio, 0, 0)
    readColors()
  }

  const rotatePoint = (point: Vector3) => {
    const cosAngle = Math.cos(angle)
    const sinAngle = Math.sin(angle)
    const rotatedX = point.x * cosAngle - point.z * sinAngle
    const rotatedZ = point.x * sinAngle + point.z * cosAngle
    const tilt = -0.17
    const cosTilt = Math.cos(tilt)
    const sinTilt = Math.sin(tilt)

    return {
      x: rotatedX,
      y: point.y * cosTilt - rotatedZ * sinTilt,
      z: point.y * sinTilt + rotatedZ * cosTilt,
    }
  }

  const draw = (time: number) => {
    const delta = Math.min(time - lastFrameTime, 32)
    lastFrameTime = time
    if (!reducedMotion.matches) angle += delta * 0.00017

    const size = Math.min(width, height)
    const centerX = width / 2
    const centerY = height / 2
    const radius = size * 0.405

    context.clearRect(0, 0, width, height)
    context.fillStyle = dotColor
    context.strokeStyle = dotColor

    for (const point of SPHERE_POINTS) {
      const projected = rotatePoint(point)
      const frontness = Math.max(0, projected.z)
      const alpha = projected.z < -0.12
        ? 0
        : (isDarkTheme ? 0.16 : 0.3) + frontness * (isDarkTheme ? 0.54 : 0.62)

      if (alpha <= 0) continue

      const dotRadius = Math.max(
        0.55,
        size * (isDarkTheme ? 0.00155 : 0.0019) * (0.72 + frontness * 0.48),
      )

      context.globalAlpha = alpha
      context.beginPath()
      context.arc(
        centerX + projected.x * radius,
        centerY - projected.y * radius,
        dotRadius,
        0,
        Math.PI * 2,
      )
      context.fill()
    }

    const projectedMarkers = GLOBE_MARKERS.map(marker => ({
      ...rotatePoint(marker),
      name: marker.name,
    }))

    context.lineWidth = Math.max(0.75, size * 0.0015)
    context.strokeStyle = primaryColor
    context.lineDashOffset = -time * 0.012

    for (const [startMarker, endMarker] of GLOBE_ARCS) {
      const start = rotatePoint(startMarker)
      const end = rotatePoint(endMarker)
      if (start.z < 0 || end.z < 0) continue

      const startX = centerX + start.x * radius
      const startY = centerY - start.y * radius
      const endX = centerX + end.x * radius
      const endY = centerY - end.y * radius
      const controlX = (startX + endX) / 2
      const controlY = (startY + endY) / 2 - radius * 0.24

      context.globalAlpha = 0.32
      context.setLineDash([4, 7])
      context.beginPath()
      context.moveTo(startX, startY)
      context.quadraticCurveTo(controlX, controlY, endX, endY)
      context.stroke()
      context.setLineDash([])

      const pulseProgress = reducedMotion.matches ? 0.55 : (time * 0.00018) % 1
      const inverseProgress = 1 - pulseProgress
      const pulseX = inverseProgress * inverseProgress * startX
        + 2 * inverseProgress * pulseProgress * controlX
        + pulseProgress * pulseProgress * endX
      const pulseY = inverseProgress * inverseProgress * startY
        + 2 * inverseProgress * pulseProgress * controlY
        + pulseProgress * pulseProgress * endY

      context.globalAlpha = 0.9
      context.shadowBlur = 12
      context.shadowColor = primaryColor
      context.beginPath()
      context.arc(
        pulseX,
        pulseY,
        Math.max(1.3, size * 0.0028),
        0,
        Math.PI * 2,
      )
      context.fillStyle = primaryColor
      context.fill()
      context.shadowBlur = 0
    }

    projectedMarkers.forEach((marker, index) => {
      if (marker.z < 0.02) return

      const markerX = centerX + marker.x * radius
      const markerY = centerY - marker.y * radius
      const pulse = reducedMotion.matches
        ? 0
        : (Math.sin(time * 0.0024 + index * 1.2) + 1) / 2
      const ringRadius = Math.max(4.5, size * 0.009) + pulse * 4

      context.globalAlpha = 0.14 + (1 - pulse) * 0.14
      context.fillStyle = primaryColor
      context.beginPath()
      context.arc(markerX, markerY, ringRadius, 0, Math.PI * 2)
      context.fill()

      context.globalAlpha = 0.95
      context.shadowBlur = 10
      context.shadowColor = primaryColor
      context.beginPath()
      context.arc(
        markerX,
        markerY,
        Math.max(2.4, size * 0.0046),
        0,
        Math.PI * 2,
      )
      context.fill()
      context.shadowBlur = 0
    })

    context.globalAlpha = 1
  }

  const animate = (time: number) => {
    draw(time)
    frameId = window.requestAnimationFrame(animate)
  }

  const restart = () => {
    window.cancelAnimationFrame(frameId)
    lastFrameTime = performance.now()
    if (reducedMotion.matches) draw(lastFrameTime)
    else frameId = window.requestAnimationFrame(animate)
  }

  const onResize = () => {
    resizeCanvas()
    if (reducedMotion.matches) draw(lastFrameTime)
  }

  const resizeObserver = typeof ResizeObserver === 'undefined'
    ? null
    : new ResizeObserver(onResize)
  resizeObserver?.observe(canvas)
  if (!resizeObserver) window.addEventListener('resize', onResize)

  const themeObserver = new MutationObserver(() => {
    readColors()
    if (reducedMotion.matches) draw(lastFrameTime)
  })
  themeObserver.observe(document.documentElement, {
    attributeFilter: ['class'],
    attributes: true,
  })

  resizeCanvas()
  restart()
  reducedMotion.addEventListener('change', restart)

  cleanupAnimation = () => {
    window.cancelAnimationFrame(frameId)
    resizeObserver?.disconnect()
    if (!resizeObserver) window.removeEventListener('resize', onResize)
    themeObserver.disconnect()
    reducedMotion.removeEventListener('change', restart)
  }
})

onBeforeUnmount(() => {
  cleanupAnimation?.()
})
</script>

<style scoped>
.gateway-orb {
  position: relative;
  isolation: isolate;
  width: min(100%, 560px);
  aspect-ratio: 1;
}

.gateway-orb__sphere {
  position: absolute;
  inset: 0;
}

.gateway-orb__shell {
  position: absolute;
  inset: 8%;
  border-radius: 999px;
  background: radial-gradient(
    circle at 36% 27%,
    #ffffff 0%,
    #fbf8f2 28%,
    #f0ebe2 68%,
    #e4ddd1 100%
  );
  box-shadow:
    0 36px 90px -36px rgb(110 82 54 / 0.34),
    inset 0 0 0 1px rgb(255 255 255 / 0.92),
    inset -22px -28px 72px rgb(139 116 89 / 0.14);
}

.gateway-orb__canvas {
  --orb-accent: #fb6415;
  position: absolute;
  inset: 8%;
  width: 84%;
  height: 84%;
  color: #57534e;
}

.gateway-orb__rim {
  position: absolute;
  inset: 8%;
  border: 1px solid rgb(214 211 209 / 0.7);
  border-radius: 999px;
  pointer-events: none;
}

.gateway-orb__provider {
  position: absolute;
  z-index: 2;
  display: inline-flex;
  align-items: center;
  gap: 8px;
  transform: translate(-50%, -50%);
  border: 1px solid rgb(214 211 209 / 0.8);
  border-radius: 999px;
  background: rgb(255 255 255 / 0.9);
  box-shadow: 0 10px 28px -16px rgb(60 40 20 / 0.45);
  padding: 6px 12px;
  color: #292524;
  font-size: 11px;
  font-weight: 600;
  line-height: 1.2;
  white-space: nowrap;
  backdrop-filter: blur(12px);
  animation: gateway-orb-drift 7s ease-in-out infinite;
}

.gateway-orb__provider-dot {
  width: 6px;
  height: 6px;
  flex: 0 0 auto;
  border-radius: 999px;
  background: #fb6415;
}





@keyframes gateway-orb-drift {
  0%, 100% { translate: 0 0; }
  50% { translate: 0 -8px; }
}

@media (max-width: 640px) {
  .gateway-orb {
    width: min(100%, 430px);
  }

  .gateway-orb__provider {
    gap: 6px;
    padding: 5px 9px;
    font-size: 10px;
  }
}

@media (prefers-reduced-motion: reduce) {
  .gateway-orb__provider {
    animation: none;
  }
}
</style>

