import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import PlazaPricingSidebar from '../PlazaPricingSidebar.vue'
import type { PlazaModelCardData } from '../plazaModelAggregation'

vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key }),
}))

const cards = [
  { platform: 'openai', billingMode: 'token', effectiveRate: 0.1 },
  { platform: 'anthropic', billingMode: 'image', effectiveRate: 0.2 }
] as PlazaModelCardData[]

describe('PlazaPricingSidebar', () => {
  it('shows billing types, providers and rates from all cards', () => {
    const wrapper = mount(PlazaPricingSidebar, {
      props: {
        cards,
        selectedPlatform: 'all',
        selectedBilling: 'all',
        selectedRate: 'all',
      },
      global: { stubs: { Icon: true, PlatformIcon: true } },
    })

    const text = wrapper.text()
    expect(text).toContain('Anthropic')
    expect(text).toContain('OpenAI')
    expect(text).toContain('modelPlaza.cards.billingToken')
    expect(text).toContain('modelPlaza.cards.billingImage')
    expect(text).toContain('0.1x')
    expect(text).toContain('0.2x')
  })
})
