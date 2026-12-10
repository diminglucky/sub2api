import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { mount } from '@vue/test-utils'
import ModelPlazaContent from '../ModelPlazaContent.vue'
import type { ModelPlazaResponse } from '@/api/modelPlaza'

const { copyToClipboard } = vi.hoisted(() => ({ copyToClipboard: vi.fn().mockResolvedValue(true) }))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard }) }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ isAuthenticated: false }) }))
vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return { ...actual, useI18n: () => ({ t: (key: string, params?: Record<string, unknown>) => params ? `${key}:${JSON.stringify(params)}` : key }) }
})

const response: ModelPlazaResponse = {
  description: '',
  models: [
    { name: 'gpt-5.6', platform: 'openai', group_ids: [1], performance: { window: '24h', success_rate: 0.99, ttft_p50_ms: 800, duration_p50_ms: 12000 } },
    { name: 'deepseek-chat', platform: 'deepseek', group_ids: [1], performance: null }
  ],
  groups: [{
    id: 1,
    name: 'default',
    description: '',
    platform: 'openai',
    subscription_type: 'standard',
    rate_multiplier: 1,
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
    models: [
      { name: 'gpt-5.6', platform: 'openai', pricing: { billing_mode: 'token', input_price: 3e-6, output_price: 15e-6, cache_write_price: null, cache_read_price: null, image_input_price: null, image_output_price: null, per_request_price: null, intervals: [] }, official_pricing: null },
      { name: 'deepseek-chat', platform: 'deepseek', pricing: { billing_mode: 'token', input_price: 0.1e-6, output_price: 0.2e-6, cache_write_price: null, cache_read_price: null, image_input_price: null, image_output_price: null, per_request_price: null, intervals: [] }, official_pricing: null }
    ]
  }]
}

beforeEach(() => { setActivePinia(createPinia()) })
afterEach(() => { document.body.innerHTML = '' })

describe('ModelPlazaContent', () => {
  it('renders model cards and filters by search', async () => {
    const wrapper = mount(ModelPlazaContent, { props: { response, loading: false, performanceWindow: '24h' } })
    expect(wrapper.text()).toContain('gpt-5.6')
    expect(wrapper.text()).toContain('deepseek-chat')

    const search = wrapper.get('input[type="search"]')
    await search.setValue('deepseek')
    expect(wrapper.text()).not.toContain('gpt-5.6')
    expect(wrapper.text()).toContain('deepseek-chat')
  })

  it('centers the hero and keeps duplicate docs links out of the header', () => {
    const wrapper = mount(ModelPlazaContent, { props: { response, loading: false, performanceWindow: '24h' } })
    const hero = wrapper.get('section')

    expect(hero.get('h1').classes()).toContain('text-center')
    expect(hero.text()).toContain('modelPlaza.hero.live')
    expect(hero.text()).not.toContain('modelPlaza.nav.docs')
    expect(hero.html()).toContain('max-w-[1720px]')
    expect(wrapper.text()).not.toContain('modelPlaza.panels.priceComparison')
  })

  it('opens the details drawer from a model card', async () => {
    const wrapper = mount(ModelPlazaContent, { props: { response, loading: false, performanceWindow: '24h' }, attachTo: document.body })
    await wrapper.findAll('article')[0].trigger('click')
    await wrapper.vm.$nextTick()
    expect(document.body.textContent).toContain('modelPlaza.cards.groupPerformance')
    expect(document.body.textContent).not.toContain('modelPlaza.cards.activeUsers')
    expect(document.body.textContent).toContain('gpt-5.6')
  })
  it('clears an incompatible platform when selecting image billing', async () => {
    const filterResponse: ModelPlazaResponse = {
      description: '',
      models: [
        { name: 'claude-token', platform: 'anthropic', group_ids: [10], performance: null },
        { name: 'gpt-image', platform: 'openai', group_ids: [20], performance: null }
      ],
      groups: [
        {
          id: 10,
          name: 'Claude Group',
          description: '',
          platform: 'anthropic',
          subscription_type: 'standard',
          rate_multiplier: 1,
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
          models: [{
            name: 'claude-token',
            platform: 'anthropic',
            pricing: { billing_mode: 'token', input_price: 1e-6, output_price: 2e-6, cache_write_price: null, cache_read_price: null, image_input_price: null, image_output_price: null, per_request_price: null, intervals: [] },
            official_pricing: null
          }]
        },
        {
          id: 20,
          name: 'Image Group',
          description: '',
          platform: 'openai',
          subscription_type: 'standard',
          rate_multiplier: 1,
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
          models: [{
            name: 'gpt-image',
            platform: 'openai',
            pricing: { billing_mode: 'image', input_price: null, output_price: null, cache_write_price: null, cache_read_price: null, image_input_price: null, image_output_price: null, per_request_price: 0.1, intervals: [] },
            official_pricing: null
          }]
        }
      ]
    }
    const wrapper = mount(ModelPlazaContent, { props: { response: filterResponse, loading: false, performanceWindow: '24h' } })
    const anthropicButton = wrapper.findAll('button').find(button => button.text().includes('Anthropic'))
    const imageButton = wrapper.findAll('button').find(button => button.text().includes('modelPlaza.cards.billingImage'))
    expect(anthropicButton).toBeDefined()
    expect(imageButton).toBeDefined()
    await anthropicButton!.trigger('click')
    await imageButton!.trigger('click')
    await wrapper.vm.$nextTick()
    expect(wrapper.findAll('article')).toHaveLength(1)
    expect(wrapper.get('article').text()).toContain('gpt-image')
  })
})