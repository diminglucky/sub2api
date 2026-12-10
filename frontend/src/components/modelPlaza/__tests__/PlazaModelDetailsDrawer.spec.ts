import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'

import PlazaModelDetailsDrawer from '../PlazaModelDetailsDrawer.vue'
import type { PlazaModelCardData } from '../plazaModelAggregation'
import type { ModelPlazaGroup } from '@/api/modelPlaza'

vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key }),
}))

const pricing = {
  billing_mode: 'token',
  input_price: 5e-6,
  output_price: 25e-6,
  cache_write_price: 6.25e-6,
  cache_read_price: 0.5e-6,
  image_input_price: null,
  image_output_price: null,
  per_request_price: null,
  intervals: [],
}

const model = {
  name: 'claude-opus-5',
  platform: 'anthropic',
  pricing,
  official_pricing: {
    currency: 'USD',
    input_price: 5e-6,
    output_price: 25e-6,
    cache_write_price: 6.25e-6,
    cache_read_price: 0.5e-6,
  },
}

const groups = [
  {
    id: 1,
    name: 'Claude Pro',
    platform: 'anthropic',
    rate_multiplier: 0.85,
    user_rate_multiplier: null,
    subscription_type: 'standard',
    image_rate_independent: false,
    image_rate_multiplier: 1,
    video_rate_independent: false,
    video_rate_multiplier: 1,
    models: [model],
  },
  {
    id: 2,
    name: 'Claude Team',
    platform: 'anthropic',
    rate_multiplier: 0.5,
    user_rate_multiplier: null,
    subscription_type: 'standard',
    image_rate_independent: false,
    image_rate_multiplier: 1,
    video_rate_independent: false,
    video_rate_multiplier: 1,
    models: [model],
  },
] as unknown as ModelPlazaGroup[]

const card = {
  key: 'anthropic\u0000claude-opus-5',
  name: 'claude-opus-5',
  platform: 'anthropic',
  groupIds: [1, 2],
  usdToCnyRate: 7.2,
  performance: { window: '24h', success_rate: 0.91, ttft_p50_ms: 900, duration_p50_ms: 11000, avg_tps: 18 },
  performanceByGroup: [
    { group_id: 1, window: '24h', success_rate: 0.97, ttft_p50_ms: 800, duration_p50_ms: 9000, avg_tps: 22 },
    { group_id: 2, window: '24h', success_rate: 0.88, ttft_p50_ms: 1200, duration_p50_ms: 14000, avg_tps: 11 },
  ],
  group: groups[0],
  model,
  billingMode: 'token',
  effectiveRate: 0.85,
  inputPricePerToken: 4.25e-6,
  outputPricePerToken: 21.25e-6,
  cacheReadPricePerToken: 0.425e-6,
  requestPrice: null,
  requestPriceTiers: [],
  sourceNames: ['claude-opus-5'],
} as PlazaModelCardData

function mountDrawer() {
  return mount(PlazaModelDetailsDrawer, {
    props: { open: true, card, groups, window: '24h' },
    global: {
      stubs: {
        Teleport: true,
        Transition: false,
        Icon: true,
        PlatformIcon: true,
        GroupBadge: true,
        PlazaModelPricingTable: true,
      },
    },
  })
}

describe('PlazaModelDetailsDrawer', () => {
  it('shows official base pricing before all matching group prices', () => {
    const wrapper = mountDrawer()

    const official = wrapper.get('[data-testid="official-pricing"]')
    const groupPricing = wrapper.get('[data-testid="group-pricing"]')

    expect(official.text()).toContain('$5.00')
    expect(official.text()).toContain('$25.00')
    expect(official.text()).toContain('¥36.00')
    expect(official.text()).toContain('¥180.00')
    expect(groupPricing.text()).toContain('Claude Pro')
    expect(groupPricing.text()).toContain('Claude Team')
    expect(groupPricing.text()).toContain('¥4.25')
    expect(groupPricing.text()).toContain('¥2.50')
    const groupNames = wrapper.findAll('[data-testid="group-pricing-row"]').map(row => row.findAll('td')[0].text())
    expect(groupNames[0]).toContain('Claude Team')
    expect(groupNames[1]).toContain('Claude Pro')
    expect(
      official.element.compareDocumentPosition(groupPricing.element) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy()
  })
  it('switches the performance panel when a different group is selected', async () => {
    const wrapper = mountDrawer()

    expect(wrapper.get('[data-testid="selected-performance-group"]').text()).toContain('Claude Pro')
    expect(wrapper.get('[data-testid="model-performance"]').text()).toContain('97.00%')

    const teamRow = wrapper.findAll('[data-testid="group-pricing-row"]')
      .find(row => row.text().includes('Claude Team'))
    expect(teamRow).toBeTruthy()
    await teamRow!.trigger('click')

    expect(wrapper.get('[data-testid="selected-performance-group"]').text()).toContain('Claude Team')
    expect(wrapper.get('[data-testid="model-performance"]').text()).toContain('88.00%')
  })

  it('shows one image group row with all resolution tiers from merged source names', () => {
    const imagePricing = {
      billing_mode: 'image',
      input_price: null,
      output_price: null,
      cache_write_price: null,
      cache_read_price: null,
      image_input_price: null,
      image_output_price: null,
      per_request_price: 0.1,
      intervals: [
        { min_tokens: 0, max_tokens: null, tier_label: '1K', input_price: null, output_price: null, cache_write_price: null, cache_read_price: null, per_request_price: 0.08 },
        { min_tokens: 0, max_tokens: null, tier_label: '2K', input_price: null, output_price: null, cache_write_price: null, cache_read_price: null, per_request_price: 0.09 },
        { min_tokens: 0, max_tokens: null, tier_label: '4K', input_price: null, output_price: null, cache_write_price: null, cache_read_price: null, per_request_price: 0.1 },
      ],
    }
    const imageModel = (name: string) => ({ name, platform: 'openai', pricing: imagePricing, official_pricing: null })
    const imageGroups = [
      {
        id: 15,
        name: 'gpt 生图',
        platform: 'openai',
        rate_multiplier: 1,
        user_rate_multiplier: null,
        subscription_type: 'standard',
        image_rate_independent: false,
        image_rate_multiplier: 1,
        video_rate_independent: false,
        video_rate_multiplier: 1,
        models: [imageModel('1K'), imageModel('2K'), imageModel('4K')],
      },
    ] as unknown as ModelPlazaGroup[]
    const imageCard = {
      ...card,
      key: 'openai\u0000image:gpt 生图',
      name: 'gpt 生图',
      platform: 'openai',
      billingMode: 'image',
      group: imageGroups[0],
      model: imageGroups[0].models[0],
      requestPrice: 0.08,
      requestPriceTiers: [
        { label: '1K', price: 0.08 },
        { label: '2K', price: 0.09 },
        { label: '4K', price: 0.1 },
      ],
      sourceNames: ['1K', '2K', '4K'],
    } as PlazaModelCardData
    const wrapper = mount(PlazaModelDetailsDrawer, {
      props: { open: true, card: imageCard, groups: imageGroups, window: '24h' },
      global: {
        stubs: { Teleport: true, Transition: false, Icon: true, PlatformIcon: true, GroupBadge: true, PlazaModelPricingTable: true },
      },
    })

    const section = wrapper.get('[data-testid="group-pricing"]')
    const rows = wrapper.findAll('[data-testid="group-pricing-row"]')
    expect(section.text()).toContain('1K')
    expect(section.text()).toContain('2K')
    expect(section.text()).toContain('4K')
    expect(rows).toHaveLength(1)
    expect(rows[0].text()).toContain('¥0.08')
    expect(rows[0].text()).toContain('¥0.09')
    expect(rows[0].text()).toContain('¥0.10')
  })
})