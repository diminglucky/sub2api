import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'

import GatewayOrb from '../GatewayOrb.vue'

afterEach(() => {
  vi.restoreAllMocks()
})

describe('GatewayOrb', () => {
  it('renders a canvas globe with provider labels and an accessible summary', () => {
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(null)

    const wrapper = mount(GatewayOrb, {
      props: {
        providers: [
          { name: 'OpenAI', x: 24, y: 34 },
          { name: 'Claude', x: 80, y: 28 },
          { name: 'Gemini', x: 16, y: 72 },
          { name: 'DeepSeek', x: 82, y: 76 },
        ],
      },
    })

    expect(wrapper.get('[data-testid="gateway-orb"]').attributes('role')).toBe('img')
    expect(wrapper.get('[data-testid="gateway-orb"]').attributes('aria-label')).toContain('OpenAI')
    expect(wrapper.get('[data-testid="gateway-orb-sphere"]').attributes('aria-hidden')).toBe('true')
    expect(wrapper.get('[data-testid="gateway-orb-sphere"]').find('canvas').exists()).toBe(true)
    expect(wrapper.findAll('[data-testid="gateway-orb-provider"]').map(node => node.text())).toEqual([
      'OpenAI',
      'Claude',
      'Gemini',
      'DeepSeek',
    ])
  })
})
