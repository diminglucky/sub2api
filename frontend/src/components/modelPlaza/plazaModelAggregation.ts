import { BILLING_MODE_TOKEN, type BillingMode } from '@/constants/channel'
import type {
  ModelPlazaGroup,
  ModelPlazaResponse,
  PlazaModel,
  PlazaModelGroupPerformance,
  PlazaModelPerformance,
  PlazaModelSummary,
  PlazaOfficialCurrency,
  PlazaOfficialPricing,
  PlazaTimePricing,
  PlazaTimePricingPeriod
} from '@/api/modelPlaza'
import { formatScaled, formatScaledWithSymbol } from '@/utils/pricing'

export type PlazaTokenUnit = '1M' | '1K'
export type PlazaViewMode = 'cards' | 'table'
export type PlazaBillingFilter = 'all' | BillingMode
export type PlazaSortOption =
  | 'recommended'
  | 'input_asc'
  | 'input_desc'
  | 'output_asc'
  | 'output_desc'
  | 'success_desc'
  | 'ttft_asc'

export interface PlazaModelPriceTier {
  label: string
  price: number
}
/**
 * Public cards summarize the best experience across a model's groups:
 * fastest group average TTFT and highest group average throughput. The
 * aggregate status and duration remain unchanged.
 */
export function resolvePlazaCardPerformance(
  performance: PlazaModelPerformance | null,
  performanceByGroup: PlazaModelGroupPerformance[] | undefined,
  window: PlazaModelPerformance['window'],
): PlazaModelPerformance | null {
  const base = performance ?? {
    window,
    success_rate: 0,
    ttft_p50_ms: null,
    duration_p50_ms: null,
  }
  const groups = performanceByGroup ?? []
  const latencies = groups
    .map(group => group.ttft_avg_ms ?? group.ttft_p50_ms)
    .filter((value): value is number => value != null && Number.isFinite(value) && value > 0)
  const throughputs = groups
    .map(group => group.avg_tps)
    .filter((value): value is number => value != null && Number.isFinite(value) && value > 0)
  if (latencies.length === 0 && throughputs.length === 0) return performance

  const fastestLatency = latencies.length ? Math.min(...latencies) : base.ttft_avg_ms ?? base.ttft_p50_ms
  const highestThroughput = throughputs.length ? Math.max(...throughputs) : base.avg_tps
  return {
    ...base,
    ttft_avg_ms: fastestLatency ?? null,
    ttft_p50_ms: fastestLatency ?? null,
    avg_tps: highestThroughput ?? null,
  }
}


export interface PlazaActiveTimePricing {
  multiplier: number
  period: PlazaTimePricingPeriod | null
}

/**
 * 返回指定时刻生效的分时倍率。时区与后端计费保持一致；配置无效时安全回落为 1。
 * 时段按配置时区的每日 [start, end) 判断，end=00:00 表示当天结束。
 */
export function resolvePlazaTimePricing(
  timePricing: PlazaTimePricing | null | undefined,
  at: Date = new Date(),
): PlazaActiveTimePricing {
  const fallback = { multiplier: 1, period: null }
  if (!timePricing?.periods?.length || !Number.isFinite(at.getTime())) return fallback

  const timezone = timePricing.timezone?.trim()
  if (!timezone) return fallback

  let parts: Intl.DateTimeFormatPart[]
  try {
    parts = new Intl.DateTimeFormat('en-US', {
      timeZone: timezone,
      weekday: 'short',
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
      hourCycle: 'h23',
    }).formatToParts(at)
  } catch {
    return fallback
  }

  const weekday = parts.find(part => part.type === 'weekday')?.value
  if (timePricing.weekdays_only && (weekday === 'Sat' || weekday === 'Sun')) return fallback

  const hour = Number(parts.find(part => part.type === 'hour')?.value)
  const minute = Number(parts.find(part => part.type === 'minute')?.value)
  const second = Number(parts.find(part => part.type === 'second')?.value)
  if (![hour, minute, second].every(Number.isFinite)) return fallback
  const secondOfDay = hour * 3600 + minute * 60 + second

  const period = timePricing.periods.find(item => {
    if (!Number.isFinite(item.multiplier) || item.multiplier <= 0) return false
    const start = parsePlazaClockTime(item.start_time, false)
    const end = parsePlazaClockTime(item.end_time, true)
    return start != null && end != null && start < end && secondOfDay >= start && secondOfDay < end
  })
  return period ? { multiplier: period.multiplier, period } : fallback
}

export const DEFAULT_PLAZA_USD_TO_CNY_RATE = 7.2

export interface PlazaOfficialPriceDisplay {
  primary: string
  secondary: string | null
  currency: PlazaOfficialCurrency
}

export function normalizePlazaUSDToCNYRate(value: number | null | undefined): number {
  return value != null && Number.isFinite(value) && value > 0 && value <= 1000
    ? value
    : DEFAULT_PLAZA_USD_TO_CNY_RATE
}

/** Official catalog values are normalized USD and always converted to CNY for display. */
export function formatPlazaOfficialPrice(
  value: number | null | undefined,
  official: PlazaOfficialPricing | null | undefined,
  _usdToCnyRate: number | null | undefined,
  scale = 1_000_000,
): PlazaOfficialPriceDisplay {
  const currency: PlazaOfficialCurrency = official?.currency === 'CNY' ? 'CNY' : 'USD'
  if (value == null || !Number.isFinite(value)) return { primary: '-', secondary: null, currency }
  if (currency === 'USD') {
    return { primary: formatScaledWithSymbol(value, scale, 2, '$'), secondary: null, currency }
  }
  return { primary: formatScaledWithSymbol(value, scale, 2, '¥'), secondary: null, currency }
}

export function plazaOfficialPriceCNY(
  value: number | null | undefined,
  usdToCnyRate: number | null | undefined,
): number | null {
  if (value == null || !Number.isFinite(value)) return null
  return value * normalizePlazaUSDToCNYRate(usdToCnyRate)
}

export function extractPlazaModelVersion(name: string): number[] {
  const normalized = name.trim().toLowerCase().replace(/_/g, '-').replace(/ /g, '-')
  const patterns = [
    /^gpt-?(\d+(?:[.-]\d+)*)/,
    /^o(\d+(?:[.-]\d+)*)/,
    /^claude-(\d+(?:-\d+)*)/,
    /^claude-(?:fable|mythos|opus|sonnet|haiku)-(\d+(?:-\d+)*)/,
    /^gemini-(\d+(?:[.-]\d+)*)/,
    /^grok-(\d+(?:[.-]\d+)*)/,
    /^deepseek-?v?(\d+(?:[.-]\d+)*)/,
    /^glm-(\d+(?:[.-]\d+)*)/,
    /^qwen-?v?(\d+(?:[.-]\d+)*)/,
    /^minimax-m(\d+(?:[.-]\d+)*)/,
    /^kimi-k(\d+(?:[.-]\d+)*)/,
  ]
  for (const pattern of patterns) {
    const match = pattern.exec(normalized)
    if (match?.[1]) return match[1].split(/[.-]/).map(Number).filter(Number.isFinite)
  }
  return []
}

/** Recommended order: newest recognizable model version first, then platform/name for stability. */
export function comparePlazaModelsByRecency(
  a: Pick<PlazaModelCardData, 'name' | 'platform'>,
  b: Pick<PlazaModelCardData, 'name' | 'platform'>,
): number {
  const av = extractPlazaModelVersion(a.name)
  const bv = extractPlazaModelVersion(b.name)
  const length = Math.max(av.length, bv.length)
  for (let i = 0; i < length; i++) {
    const difference = (bv[i] ?? 0) - (av[i] ?? 0)
    if (difference !== 0) return difference
  }
  if (a.platform !== b.platform) return a.platform.localeCompare(b.platform)
  return a.name.localeCompare(b.name)
}

export function formatPlazaRate(value: number): string {
  if (!Number.isFinite(value)) return '1'
  return Number(value.toFixed(4)).toString()
}

function parsePlazaClockTime(value: string, end: boolean): number | null {
  const normalized = value.trim()
  if (end && (normalized === '00:00' || normalized === '00:00:00')) return 24 * 3600
  const match = /^(\d{2}):(\d{2})(?::(\d{2}))?$/.exec(normalized)
  if (!match) return null
  const hour = Number(match[1])
  const minute = Number(match[2])
  const second = Number(match[3] ?? 0)
  if (hour > 23 || minute > 59 || second > 59) return null
  return hour * 3600 + minute * 60 + second
}

export interface PlazaModelCardData {
  key: string
  name: string
  platform: string
  groupIds: number[]
  performance: PlazaModelPerformance | null
  performanceByGroup: PlazaModelGroupPerformance[]
  group: ModelPlazaGroup | null
  model: PlazaModel | null
  billingMode: BillingMode
  effectiveRate: number
  inputPricePerToken: number | null
  outputPricePerToken: number | null
  cacheReadPricePerToken: number | null
  requestPrice: number | null
  requestPriceTiers: PlazaModelPriceTier[]
  /** USD → CNY 展示汇率，只用于官方美元参考价换算。 */
  usdToCnyRate?: number
  /** 合并后的逻辑卡片来源模型名，例如图片卡片对应的 1K/2K/4K。 */
  sourceNames: string[]
}

interface ModelMatch {
  group: ModelPlazaGroup
  model: PlazaModel
}

const IMAGE_TIER_ALIAS_RE = /^(1k|2k|4k)$/i
const IMAGE_TIER_ORDER = ['1K', '2K', '4K']

export function plazaModelKey(platform: string, name: string): string {
  return `${platform.trim().toLowerCase()}\u0000${name.trim().toLowerCase()}`
}

export function buildPlazaModelCards(
  response: ModelPlazaResponse | null,
  selectedGroupId: number | 'all'
): PlazaModelCardData[] {
  if (!response) return []
  const summaries = response.models?.length ? response.models : deriveSummaries(response.groups)
  const usdToCnyRate = normalizePlazaUSDToCNYRate(response.usd_to_cny_rate)
  const cards: PlazaModelCardData[] = []

  for (const summary of summaries) {
    const matches = collectMatches(response.groups, summary.platform, summary.name)
    if (matches.length === 0) continue
    const match = selectMatch(matches, selectedGroupId)
    const performance = summary.performance ?? null
    const performanceByGroup = summary.performance_by_group ?? []
    const groupIds = [...new Set([...(summary.group_ids ?? []), ...matches.map(item => item.group.id)])].sort((a, b) => a - b)
    const billingMode = (match.model.pricing?.billing_mode ?? BILLING_MODE_TOKEN) as BillingMode
    const effectiveRate = match.group.user_rate_multiplier ?? match.group.rate_multiplier
    const requestPriceTiers = billingMode === BILLING_MODE_TOKEN
      ? []
      : resolvePlazaRequestPriceTiers(match.group, match.model)
    const pricing = match.model.pricing

    cards.push({
      key: plazaModelKey(summary.platform, summary.name),
      name: summary.name || match.model.name,
      platform: summary.platform || match.model.platform,
      groupIds,
      performance,
      performanceByGroup,
      group: match.group,
      model: match.model,
      billingMode,
      effectiveRate,
      inputPricePerToken: multiply(pricing?.input_price, effectiveRate),
      outputPricePerToken: multiply(pricing?.output_price, effectiveRate),
      cacheReadPricePerToken: multiply(pricing?.cache_read_price, effectiveRate),
      requestPrice: minimumTierPrice(requestPriceTiers) ?? multiply(pricing?.per_request_price, resolveRequestRate(match.group, billingMode)),
      requestPriceTiers,
      usdToCnyRate,
      sourceNames: [summary.name || match.model.name]
    })
  }

  return mergeImageResolutionCards(cards).sort((a, b) => {
    if (a.platform !== b.platform) return a.platform.localeCompare(b.platform)
    return a.name.localeCompare(b.name)
  })
}

function deriveSummaries(groups: ModelPlazaGroup[]): PlazaModelSummary[] {
  const byModel = new Map<string, PlazaModelSummary>()
  for (const group of groups) {
    for (const model of group.models) {
      const key = plazaModelKey(model.platform, model.name)
      const existing = byModel.get(key)
      if (existing) {
        if (!existing.group_ids.includes(group.id)) existing.group_ids.push(group.id)
        continue
      }
      byModel.set(key, {
        name: model.name,
        platform: model.platform,
        group_ids: [group.id],
        performance: null,
        performance_by_group: []
      })
    }
  }
  return [...byModel.values()]
}

function collectMatches(groups: ModelPlazaGroup[], platform: string, name: string): ModelMatch[] {
  const key = plazaModelKey(platform, name)
  const out: ModelMatch[] = []
  for (const group of groups) {
    for (const model of group.models) {
      if (plazaModelKey(model.platform, model.name) === key) {
        out.push({ group, model })
      }
    }
  }
  return out
}

function selectMatch(matches: ModelMatch[], selectedGroupId: number | 'all'): ModelMatch {
  if (selectedGroupId !== 'all') {
    const selected = matches.find(item => item.group.id === selectedGroupId)
    if (selected) return selected
  }
  return [...matches].sort((a, b) => modelPriceSortValue(a) - modelPriceSortValue(b))[0]
}

function modelPriceSortValue(match: ModelMatch): number {
  const pricing = match.model.pricing
  const billingMode = (pricing?.billing_mode ?? BILLING_MODE_TOKEN) as BillingMode
  if (billingMode !== BILLING_MODE_TOKEN) {
    const tiers = resolvePlazaRequestPriceTiers(match.group, match.model)
    const minimum = minimumTierPrice(tiers)
    if (minimum != null) return minimum
    return multiply(pricing?.per_request_price, resolveRequestRate(match.group, billingMode)) ?? Number.POSITIVE_INFINITY
  }
  const input = pricing?.input_price
  const output = pricing?.output_price
  const generalRate = match.group.user_rate_multiplier ?? match.group.rate_multiplier
  const value = input ?? output
  return value == null ? Number.POSITIVE_INFINITY : value * generalRate
}

export function resolvePlazaRequestPriceTiers(group: ModelPlazaGroup, model: PlazaModel): PlazaModelPriceTier[] {
  const pricing = model.pricing
  if (!pricing) return []
  const billingMode = (pricing.billing_mode ?? BILLING_MODE_TOKEN) as BillingMode
  const rate = resolveRequestRate(group, billingMode)
  const tiers = (pricing.intervals ?? [])
    .flatMap(interval => {
      if (interval.per_request_price == null) return []
      return [{
        label: (interval.tier_label ?? '').trim().toUpperCase(),
        price: interval.per_request_price * rate
      }]
    })
    .sort((a, b) => requestTierRank(a.label) - requestTierRank(b.label) || a.label.localeCompare(b.label))

  if (tiers.length > 0) return tiers
  if (pricing.per_request_price == null) return []
  return [{ label: '', price: pricing.per_request_price * rate }]
}

function resolveRequestRate(group: ModelPlazaGroup, billingMode: BillingMode): number {
  if (billingMode === 'image' && group.image_rate_independent) return group.image_rate_multiplier
  if (billingMode === 'video' && group.video_rate_independent) return group.video_rate_multiplier
  return group.user_rate_multiplier ?? group.rate_multiplier
}

function mergeImageResolutionCards(cards: PlazaModelCardData[]): PlazaModelCardData[] {
  const ordinary: PlazaModelCardData[] = []
  const buckets = new Map<string, { name: string; cards: PlazaModelCardData[] }>()

  for (const card of cards) {
    if (card.billingMode !== 'image' || !IMAGE_TIER_ALIAS_RE.test(card.name.trim())) {
      ordinary.push(card)
      continue
    }
    const name = imageProductName(card.group?.name || card.name)
    const key = `${card.platform.toLowerCase()}\u0000${name.toLowerCase()}`
    const bucket = buckets.get(key)
    if (bucket) bucket.cards.push(card)
    else buckets.set(key, { name, cards: [card] })
  }

  for (const bucket of buckets.values()) {
    const ranked = [...bucket.cards].sort((a, b) =>
      (a.requestPrice ?? Number.POSITIVE_INFINITY) - (b.requestPrice ?? Number.POSITIVE_INFINITY) ||
      b.requestPriceTiers.length - a.requestPriceTiers.length
    )
    const base = ranked[0]
    const tiers = mergePriceTiers(bucket.cards.flatMap(card => card.requestPriceTiers))
    ordinary.push({
      ...base,
      key: plazaModelKey(base.platform, `image:${bucket.name}`),
      name: bucket.name,
      groupIds: [...new Set(bucket.cards.flatMap(card => card.groupIds))].sort((a, b) => a - b),
      performance: bucket.cards.find(card => card.performance)?.performance ?? null,
      performanceByGroup: mergeGroupPerformance(bucket.cards),
      requestPrice: minimumTierPrice(tiers) ?? base.requestPrice,
      requestPriceTiers: tiers,
      sourceNames: uniqueCaseInsensitive(bucket.cards.flatMap(card => card.sourceNames))
    })
  }

  return ordinary
}

function mergeGroupPerformance(cards: PlazaModelCardData[]): PlazaModelGroupPerformance[] {
  const byGroup = new Map<number, PlazaModelGroupPerformance>()
  for (const card of cards) {
    for (const performance of card.performanceByGroup) {
      if (!byGroup.has(performance.group_id)) byGroup.set(performance.group_id, performance)
    }
  }
  return [...byGroup.values()].sort((a, b) => a.group_id - b.group_id)
}

function imageProductName(raw: string): string {
  const trimmed = raw.trim()
  const normalized = trimmed
    .replace(/^(特惠|优惠|折扣|特价|discount|promo|sale)\s*/i, '')
    .replace(/([a-z0-9])([\u4e00-\u9fff])/gi, '$1 $2')
    .replace(/\s+/g, ' ')
    .trim()
  return normalized || trimmed || '图片生成'
}

function mergePriceTiers(tiers: PlazaModelPriceTier[]): PlazaModelPriceTier[] {
  const byLabel = new Map<string, PlazaModelPriceTier>()
  for (const tier of tiers) {
    const existing = byLabel.get(tier.label)
    if (!existing || tier.price < existing.price) byLabel.set(tier.label, tier)
  }
  return [...byLabel.values()].sort((a, b) =>
    requestTierRank(a.label) - requestTierRank(b.label) || a.label.localeCompare(b.label)
  )
}

function uniqueCaseInsensitive(values: string[]): string[] {
  const seen = new Set<string>()
  const out: string[] = []
  for (const value of values) {
    const key = value.trim().toLowerCase()
    if (!key || seen.has(key)) continue
    seen.add(key)
    out.push(value)
  }
  return out
}

function requestTierRank(label: string): number {
  const index = IMAGE_TIER_ORDER.indexOf(label)
  return index >= 0 ? index : IMAGE_TIER_ORDER.length
}

function minimumTierPrice(tiers: PlazaModelPriceTier[]): number | null {
  if (tiers.length === 0) return null
  return Math.min(...tiers.map(tier => tier.price))
}

function multiply(value: number | null | undefined, rate: number): number | null {
  if (value == null) return null
  return value * rate
}

export function tokenPriceScale(unit: PlazaTokenUnit): number {
  return unit === '1K' ? 1_000 : 1_000_000
}

export function formatPlazaTokenPrice(
  value: number | null | undefined,
  unit: PlazaTokenUnit,
  _usdToCnyRate?: number | null,
): string {
  // Configured paid prices are CNY values. The exchange rate applies only to
  // USD official reference prices, never to the amount users actually pay.
  return formatScaled(value ?? null, tokenPriceScale(unit), 2)
}

export function formatPlazaRequestPrice(value: number | null | undefined, _usdToCnyRate?: number | null): string {
  return formatScaled(value ?? null, 1, 2)
}