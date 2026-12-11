import { describe, expect, it } from 'vitest'
import { buildPlazaModelCards, comparePlazaModelsByRecency, formatPlazaOfficialPrice, formatPlazaRate, formatPlazaRequestPrice, formatPlazaTokenPrice, resolvePlazaTimePricing } from '../plazaModelAggregation'
import type { ModelPlazaGroup, ModelPlazaResponse, PlazaModel } from '@/api/modelPlaza'

function model(name: string, platform: string, input: number, output: number): PlazaModel {
  return {
    name,
    platform,
    pricing: {
      billing_mode: 'token',
      input_price: input,
      output_price: output,
      cache_write_price: null,
      cache_read_price: null,
      image_input_price: null,
      image_output_price: null,
      per_request_price: null,
      intervals: []
    },
    official_pricing: null
  }
}

function group(id: number, name: string, models: PlazaModel[], rate = 1): ModelPlazaGroup {
  return {
    id,
    name,
    description: '',
    platform: models[0]?.platform ?? 'openai',
    subscription_type: 'standard',
    rate_multiplier: rate,
    peak_rate_enabled: false,
    peak_start: '',
    peak_end: '',
    peak_rate_multiplier: 1,
    is_exclusive: false,
    image_rate_independent: false,
    image_rate_multiplier: 1,
    video_rate_independent: false,
    video_rate_multiplier: 1,
    long_context_pricing_enabled: false,
    models
  }
}

describe('plazaModelAggregation', () => {
  it('uses the selected group price and merges duplicate model groups', () => {
    const response: ModelPlazaResponse = {
      description: '',
      models: [{
        name: 'GPT-5.6',
        platform: 'openai',
        group_ids: [1, 2],
        performance: null,
        performance_by_group: [
          { group_id: 1, window: '24h', success_rate: 0.91, ttft_p50_ms: 900, duration_p50_ms: 11000, avg_tps: 18 },
          { group_id: 2, window: '24h', success_rate: 0.98, ttft_p50_ms: 700, duration_p50_ms: 8000, avg_tps: 25 },
        ],
      }],
      groups: [
        group(1, 'default', [model('gpt-5.6', 'openai', 1e-6, 4e-6)], 1),
        group(2, 'vip', [model('GPT-5.6', 'openai', 0.5e-6, 2e-6)], 0.8)
      ]
    }

    const cards = buildPlazaModelCards(response, 2)
    expect(cards).toHaveLength(1)
    expect(cards[0].name).toBe('GPT-5.6')
    expect(cards[0].key).toBe('openai\u0000gpt-5.6')
    expect(cards[0].groupIds).toEqual([1, 2])
    expect(cards[0].effectiveRate).toBe(0.8)
    expect(cards[0].inputPricePerToken).toBeCloseTo(0.4e-6)
    expect(cards[0].outputPricePerToken).toBeCloseTo(1.6e-6)
    expect(cards[0].performanceByGroup).toHaveLength(2)
    expect(cards[0].performanceByGroup[1].group_id).toBe(2)
    expect(cards[0].performanceByGroup[1].success_rate).toBe(0.98)
  })

  it('derives model summaries from groups when the backend models field is absent', () => {
    const response: ModelPlazaResponse = {
      description: '',
      groups: [
        group(1, 'default', [model('deepseek-chat', 'deepseek', 0.1e-6, 0.2e-6)])
      ]
    }

    const cards = buildPlazaModelCards(response, 'all')
    expect(cards).toHaveLength(1)
    expect(cards[0].name).toBe('deepseek-chat')
    expect(cards[0].group?.name).toBe('default')
    expect(cards[0].inputPricePerToken).toBeCloseTo(0.1e-6)
  })

  it('merges 1K/2K/4K aliases into one image product and keeps tier prices', () => {
    const image = (name: string, prices: Record<string, number>): PlazaModel => ({
      name,
      platform: 'openai',
      pricing: {
        billing_mode: 'image',
        input_price: null,
        output_price: null,
        cache_write_price: null,
        cache_read_price: null,
        image_input_price: null,
        image_output_price: null,
        per_request_price: 0.1,
        intervals: Object.entries(prices).map(([tier_label, per_request_price]) => ({
          min_tokens: 0,
          max_tokens: null,
          tier_label,
          input_price: null,
          output_price: null,
          cache_write_price: null,
          cache_read_price: null,
          per_request_price
        }))
      },
      official_pricing: null
    })
    const response: ModelPlazaResponse = {
      description: '',
      models: [
        { name: '1K', platform: 'openai', group_ids: [15, 47], performance: null },
        { name: '2K', platform: 'openai', group_ids: [15, 47], performance: null },
        { name: '4K', platform: 'openai', group_ids: [15, 47], performance: null }
      ],
      groups: [
        group(15, 'gpt 生图', [
          image('1K', { '1K': 0.12 }),
          image('2K', { '2K': 0.12 }),
          image('4K', { '4K': 0.12 })
        ]),
        group(47, '特惠gpt生图', [
          image('1K', { '1K': 0.08, '2K': 0.08, '4K': 0.08 }),
          image('2k', { '1K': 0.08, '2K': 0.08, '4K': 0.08 }),
          image('4k', { '1K': 0.08, '2K': 0.08, '4K': 0.08 })
        ])
      ]
    }

    const cards = buildPlazaModelCards(response, 'all')
    expect(cards).toHaveLength(1)
    expect(cards[0].name).toBe('gpt 生图')
    expect(cards[0].sourceNames).toEqual(['1K', '2K', '4K'])
    expect(cards[0].requestPrice).toBeCloseTo(0.08)
    expect(cards[0].requestPriceTiers).toEqual([
      { label: '1K', price: 0.08 },
      { label: '2K', price: 0.08 },
      { label: '4K', price: 0.08 }
    ])
    expect(cards[0].group?.name).toBe('特惠gpt生图')
  })
  it('resolves the active time-pricing period in the configured timezone', () => {
    const timePricing = {
      timezone: 'Asia/Shanghai',
      periods: [
        { start_time: '09:00', end_time: '12:00', multiplier: 2 },
        { start_time: '14:00', end_time: '18:00', multiplier: 2 },
      ],
    }

    const active = resolvePlazaTimePricing(timePricing, new Date('2026-12-10T03:30:00Z'))
    expect(active.multiplier).toBe(2)
    expect(active.period?.start_time).toBe('09:00')

    const inactive = resolvePlazaTimePricing(timePricing, new Date('2026-12-10T04:30:00Z'))
    expect(inactive.multiplier).toBe(1)
    expect(inactive.period).toBeNull()
  })

  it('honors weekdays-only time pricing', () => {
    const timePricing = {
      timezone: 'Asia/Shanghai',
      weekdays_only: true,
      periods: [{ start_time: '09:00', end_time: '12:00', multiplier: 2 }],
    }

    expect(resolvePlazaTimePricing(timePricing, new Date('2026-12-13T03:30:00Z')).multiplier).toBe(1)
    expect(resolvePlazaTimePricing(timePricing, new Date('2026-12-14T03:30:00Z')).multiplier).toBe(2)
    expect(formatPlazaRate(0.4 * 2)).toBe('0.8')
  })

  it('formats official reference prices in their native currencies', () => {
    const usd = formatPlazaOfficialPrice(3e-6, { currency: 'USD', input_price: 3e-6, output_price: null, cache_write_price: null, cache_read_price: null }, 7.2)
    expect(usd.primary).toBe('$3.00')
    expect(usd.secondary).toBeNull()

    const cny = formatPlazaOfficialPrice(0.15e-6, { currency: 'CNY', input_price: 0.15e-6, output_price: null, cache_write_price: null, cache_read_price: null }, 7.2)
    expect(cny.primary).toBe('¥0.15')
    expect(cny.secondary).toBeNull()
  })

  it('sorts recognizable model versions from newest to oldest', () => {
    const cards = [
      { name: 'gpt-5.5', platform: 'openai' },
      { name: 'gpt-6-sol', platform: 'openai' },
      { name: 'gpt-6.1-sol', platform: 'openai' },
      { name: 'gpt-6.2-sol', platform: 'openai' },
      { name: 'gpt-6.2-astra', platform: 'openai' },
    ].sort(comparePlazaModelsByRecency)

    expect(cards.map(card => card.name)).toEqual([
      'gpt-6.2-astra',
      'gpt-6.2-sol',
      'gpt-6.1-sol',
      'gpt-6-sol',
      'gpt-5.5',
    ])
  })

  it('compares multi-part model versions numerically', () => {
    const cards = [
      { name: 'grok-4.6', platform: 'grok' },
      { name: 'grok-4.20', platform: 'grok' },
    ].sort(comparePlazaModelsByRecency)
    expect(cards.map(card => card.name)).toEqual(['grok-4.20', 'grok-4.6'])
  })

  it('formats token prices per 1M and 1K', () => {
    expect(formatPlazaTokenPrice(3e-6, '1M')).toBe('¥3.00')
    expect(formatPlazaTokenPrice(3e-6, '1K')).toBe('¥0.003')
    expect(formatPlazaTokenPrice(3e-6, '1M', 7.2)).toBe('¥3.00')
    expect(formatPlazaRequestPrice(0.08, 7.2)).toBe('¥0.08')
    expect(formatPlazaTokenPrice(null, '1M')).toBe('-')
  })
})

