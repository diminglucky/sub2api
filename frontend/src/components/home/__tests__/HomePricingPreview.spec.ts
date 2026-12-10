import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import HomePricingPreview from '../HomePricingPreview.vue'

const getModelPlaza = vi.hoisted(() => vi.fn())
vi.mock('@/api/modelPlaza', () => ({ getModelPlaza }))
vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key })
}))

function group(id: number, name: string, platform: string, rate: number, models: string[]) {
  return {
    id,
    name,
    description: '',
    platform,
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
    models: models.map(model => ({
      name: model,
      platform,
      pricing: {
        billing_mode: 'token',
        input_price: 5e-6,
        output_price: 30e-6,
        cache_write_price: 6.25e-6,
        cache_read_price: 0.5e-6,
        image_input_price: null,
        image_output_price: null,
        per_request_price: null,
        intervals: []
      },
      official_pricing: {
        input_price: 5e-6,
        output_price: 30e-6,
        cache_write_price: 6.25e-6,
        cache_read_price: 0.5e-6
      }
    }))
  }
}

const response = {
  description: '',
  groups: [
    group(1, 'OpenAI 标准', 'openai', 0.2, ['gpt-5', 'gpt-5-mini']),
    group(2, 'Anthropic', 'anthropic', 0.05, ['claude-sonnet']),
    group(3, 'OpenAI 特价', 'openai', 0.08, ['gpt-5.1-codex'])
  ]
}

function mountPreview() {
  return mount(HomePricingPreview, {
    props: { visible: true, showEntry: true },
    global: {
      stubs: {
        Icon: true,
        RouterLink: true,
      },
    }
  })
}

describe('HomePricingPreview', () => {
  beforeEach(() => { getModelPlaza.mockReset() })
  afterEach(() => { vi.useRealTimers(); vi.restoreAllMocks() })

  it('renders the cheapest GPT group as a compact official-vs-paid price card', async () => {
    getModelPlaza.mockResolvedValue(response)
    const wrapper = mountPreview()
    await flushPromises()

    const preview = wrapper.get('[data-testid="lowest-gpt-group"]')
    expect(preview.text()).toContain('OpenAI 特价')
    expect(preview.text()).toContain('gpt-5.1-codex')
    expect(preview.text()).toContain('¥5.00')
    expect(preview.text()).toContain('¥0.40')
    expect(wrapper.text()).not.toContain('claude-sonnet')
    expect(wrapper.text()).not.toContain('gpt-5-mini')
    wrapper.unmount()
  })

  it('keeps the newest three models and drops the oldest when new versions appear', async () => {
    getModelPlaza.mockResolvedValue({
      description: '',
      groups: [group(3, 'OpenAI 特价', 'openai', 0.08, ['gpt-5.5', 'gpt-6.1', 'gpt-6.2', 'gpt-6.2-mini'])],
    })
    const wrapper = mountPreview()
    await flushPromises()

    const preview = wrapper.get('[data-testid="lowest-gpt-group"]')
    expect(preview.text()).toContain('gpt-6.2')
    expect(preview.text()).toContain('gpt-6.2-mini')
    expect(preview.text()).toContain('gpt-6.1')
    expect(preview.text()).not.toContain('gpt-5.5')
    expect(preview.findAll('article')).toHaveLength(3)
    wrapper.unmount()
  })

  it('shows a failed request instead of a group', async () => {
    getModelPlaza.mockRejectedValue(new Error('unavailable'))
    const wrapper = mountPreview()
    await flushPromises()

    expect(wrapper.text()).toContain('modelPlaza.loadFailed')
    expect(wrapper.find('[data-testid="lowest-gpt-group"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('shows the empty state when no GPT pricing is published', async () => {
    getModelPlaza.mockResolvedValue({ description: '', groups: [group(2, 'Anthropic', 'anthropic', 0.05, ['claude-sonnet'])] })
    const wrapper = mountPreview()
    await flushPromises()

    expect(wrapper.text()).toContain('homePricing.gptEmptyTitle')
    expect(wrapper.find('[data-testid="lowest-gpt-group"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('switches to the new cheapest GPT group on the refresh timer and stops after unmount', async () => {
    vi.useFakeTimers()
    vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('visible')
    getModelPlaza
      .mockResolvedValueOnce(response)
      .mockResolvedValue({ description: '', groups: [group(4, 'OpenAI 闪购', 'openai', 0.03, ['gpt-5'])] })
    const wrapper = mountPreview()
    await flushPromises()
    expect(wrapper.get('[data-testid="lowest-gpt-group"]').text()).toContain('OpenAI 特价')

    await vi.advanceTimersByTimeAsync(5 * 60 * 1000)
    await flushPromises()
    expect(wrapper.get('[data-testid="lowest-gpt-group"]').text()).toContain('OpenAI 闪购')

    wrapper.unmount()
    await vi.advanceTimersByTimeAsync(5 * 60 * 1000)
    expect(getModelPlaza).toHaveBeenCalledTimes(2)
  })

  it('keeps the last group when a refresh fails', async () => {
    vi.useFakeTimers()
    vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('visible')
    getModelPlaza.mockResolvedValueOnce(response).mockRejectedValue(new Error('network'))
    const wrapper = mountPreview()
    await flushPromises()

    await vi.advanceTimersByTimeAsync(5 * 60 * 1000)
    await flushPromises()

    expect(wrapper.get('[data-testid="lowest-gpt-group"]').text()).toContain('OpenAI 特价')
    expect(wrapper.get('[role="status"]').text()).toContain('homePricing.refreshFailed')
    wrapper.unmount()
  })
})



