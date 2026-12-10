import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import PlazaModelCard from '../PlazaModelCard.vue'
import type { PlazaModelCardData } from '../plazaModelAggregation'

const { copyToClipboard } = vi.hoisted(() => ({ copyToClipboard: vi.fn().mockResolvedValue(true) }))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard }) }))
vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return { ...actual, useI18n: () => ({ t: (key: string) => key }) }
})

const card: PlazaModelCardData = {
  key: 'openai\u0000gpt-5.6',
  name: 'gpt-5.6',
  platform: 'openai',
  groupIds: [1, 2],
  performance: {
    window: '24h',
    success_rate: 0.995,
    ttft_p50_ms: 850,
    duration_p50_ms: 12000,
    avg_tps: 24.8,
    recent_success_series: Array.from({ length: 24 }, (_, index) => ({
      bucket_start: new Date(2026, 11, 9, index).toISOString(),
      success_rate: index === 23 ? 0.95 : 1
    }))
  },
  group: null,
  model: null,
  billingMode: 'token',
  effectiveRate: 1,
  inputPricePerToken: 3e-6,
  outputPricePerToken: 15e-6,
  cacheReadPricePerToken: 0.3e-6,
  requestPrice: null,
  requestPriceTiers: [],
  sourceNames: ['gpt-5.6']
}

describe('PlazaModelCard', () => {
  it('shows performance and latency metrics without exposing user counts', () => {
    const wrapper = mount(PlazaModelCard, {
      props: { card, unit: '1M', window: '24h' }
    })
    expect(wrapper.text()).toContain('gpt-5.6')
    expect(wrapper.text()).not.toContain('100')
    expect(wrapper.text()).not.toContain('modelPlaza.cards.activeUsers')
    expect(wrapper.text()).toContain('99.50%')
    expect(wrapper.text()).toContain('12.00s')
    expect(wrapper.text()).toContain('24.8 t/s')
    expect(wrapper.text()).toContain('¥3.00')
    const statusBars = wrapper.get('[data-testid="performance-status-bars"]').findAll('[data-testid="performance-status-bar"]')
    expect(statusBars).toHaveLength(24)
    expect(statusBars.at(-1)?.attributes('title')).toContain('95.00%')
  })

  it('shows all image resolution prices with the paid tier price', () => {
    const wrapper = mount(PlazaModelCard, {
      props: {
        card: {
          ...card,
          key: 'openai\u0000image:gpt 生图',
          name: 'gpt 生图',
          billingMode: 'image',
          requestPrice: 0.08,
          requestPriceTiers: [
            { label: '1K', price: 0.08 },
            { label: '2K', price: 0.08 },
            { label: '4K', price: 0.1 }
          ],
          sourceNames: ['1K', '2K', '4K']
        },
        unit: '1M',
        window: '24h'
      }
    })
    const text = wrapper.text()
    expect(text).toContain('1K')
    expect(text).toContain('2K')
    expect(text).toContain('4K')
    expect(text).toContain('¥0.08')
    expect(text).toContain('¥0.10')
  })

  it('shows DeepSeek time-based price variants', () => {
    const wrapper = mount(PlazaModelCard, {
      props: {
        card: {
          ...card,
          model: {
            name: 'deepseek-v4-pro',
            platform: 'deepseek',
            pricing: null,
            official_pricing: null,
            time_pricing: {
              timezone: 'Asia/Shanghai',
              periods: [
                { start_time: '09:00', end_time: '12:00', multiplier: 2 },
                { start_time: '14:00', end_time: '18:00', multiplier: 2 }
              ]
            }
          }
        },
        unit: '1M',
        window: '24h',
        now: new Date('2026-12-10T03:30:00Z')
      }
    })
    const text = wrapper.text()
    expect(text).toContain('09:00–12:00')
    expect(text).toContain('14:00–18:00')
    expect(text).toContain('¥6.00 / ¥30.00 / ¥0.60')
    expect(wrapper.get('[data-testid="primary-input-price"]').text()).toBe('¥6.00')
    expect(wrapper.get('[data-testid="primary-output-price"]').text()).toBe('¥30.00')
    expect(wrapper.get('[data-testid="primary-cache-price"]').text()).toBe('¥0.60')
    expect(wrapper.get('[data-testid="base-input-price"]').text()).toContain('¥3.00')
    expect(wrapper.get('[data-testid="base-output-price"]').text()).toContain('¥15.00')
    expect(wrapper.get('[data-testid="base-cache-price"]').text()).toContain('¥0.30')
    expect(wrapper.get('[data-testid="current-price-multiplier"]').text()).toContain('×2')
    expect(wrapper.get('[data-testid="active-time-pricing"]').text()).toContain('modelPlaza.cards.activeTimeMultiplier')
  })

  it('applies the active time multiplier to request-based prices', () => {
    const wrapper = mount(PlazaModelCard, {
      props: {
        card: {
          ...card,
          key: 'deepseek\u0000image:deepseek-image',
          name: 'deepseek-image',
          billingMode: 'image',
          requestPrice: 0.1,
          requestPriceTiers: [
            { label: '1K', price: 0.1 },
            { label: '2K', price: 0.2 }
          ],
          model: {
            name: 'deepseek-image',
            platform: 'deepseek',
            pricing: null,
            official_pricing: null,
            time_pricing: {
              timezone: 'Asia/Shanghai',
              periods: [{ start_time: '14:00', end_time: '18:00', multiplier: 2 }]
            }
          }
        },
        unit: '1M',
        window: '24h',
        now: new Date('2026-12-10T07:30:00Z')
      }
    })

    expect(wrapper.text()).toContain('¥0.20')
    expect(wrapper.text()).toContain('modelPlaza.cards.originalPrice ¥0.10')
    expect(wrapper.text()).toContain('¥0.40')
    expect(wrapper.text()).toContain('modelPlaza.cards.originalPrice ¥0.20')
  })

  it('uses the standard price outside active time-pricing periods', () => {
    const wrapper = mount(PlazaModelCard, {
      props: {
        card: {
          ...card,
          model: {
            name: 'deepseek-v4-pro',
            platform: 'deepseek',
            pricing: null,
            official_pricing: null,
            time_pricing: {
              timezone: 'Asia/Shanghai',
              periods: [{ start_time: '09:00', end_time: '12:00', multiplier: 2 }]
            }
          }
        },
        unit: '1M',
        window: '24h',
        now: new Date('2026-12-10T04:30:00Z')
      }
    })

    expect(wrapper.get('[data-testid="primary-input-price"]').text()).toBe('¥3.00')
    expect(wrapper.find('[data-testid="active-time-pricing"]').exists()).toBe(false)
  })

  it('distinguishes USD official prices and shows the CNY conversion', () => {
    const wrapper = mount(PlazaModelCard, {
      props: {
        card: {
          ...card,
          usdToCnyRate: 7.2,
          model: {
            name: 'claude-opus-5',
            platform: 'anthropic',
            pricing: null,
            official_pricing: {
              currency: 'USD',
              input_price: 3e-6,
              output_price: 15e-6,
              cache_write_price: null,
              cache_read_price: null,
            },
          },
        },
        unit: '1M',
        window: '24h',
      },
    })

    expect(wrapper.text()).toContain('$3.00 / $15.00')
    expect(wrapper.text()).toContain('≈ ¥21.60 / ¥108.00')
  })

  it('shows CNY official prices directly for domestic providers', () => {
    const wrapper = mount(PlazaModelCard, {
      props: {
        card: {
          ...card,
          usdToCnyRate: 7.2,
          model: {
            name: 'deepseek-chat',
            platform: 'deepseek',
            pricing: null,
            official_pricing: {
              currency: 'CNY',
              input_price: 0.15e-6,
              output_price: 0.6e-6,
              cache_write_price: null,
              cache_read_price: null,
            },
          },
        },
        unit: '1M',
        window: '24h',
      },
    })

    expect(wrapper.text()).toContain('¥1.08 / ¥4.32')
    expect(wrapper.text()).not.toContain('$0.15 / $0.60')
  })

  it('does not fabricate metrics when no performance data exists', () => {
    const wrapper = mount(PlazaModelCard, {
      props: { card: { ...card, performance: null }, unit: '1M', window: '24h' }
    })
    expect(wrapper.text()).toContain('—t/s')
    expect(wrapper.text()).not.toContain('99.50%')
  })
})




