import { describe, expect, it } from 'vitest'
import { sortKeyGroupOptions } from '../keyGroupProviders'

describe('sortKeyGroupOptions', () => {
  it('keeps the same platform together and sorts by effective rate ascending', () => {
    const options = [
      { label: 'gpt plus号池', platform: 'openai' as const, rate: 0.15, userRate: null },
      { label: 'claude 稳定', platform: 'anthropic' as const, rate: 0.3, userRate: null },
      { label: 'gpt pro号池', platform: 'openai' as const, rate: 0.3, userRate: null },
      { label: 'gpt plus 特惠', platform: 'openai' as const, rate: 0.15, userRate: 0.11 },
      { label: 'claude 特惠', platform: 'anthropic' as const, rate: 0.3, userRate: 0.1 },
      { label: 'pro 特惠', platform: 'openai' as const, rate: 0.2, userRate: null },
      { label: 'gpt 生图', platform: 'openai' as const, rate: 1, userRate: null }
    ]

    expect(sortKeyGroupOptions(options).map(option => option.label)).toEqual([
      'claude 特惠',
      'claude 稳定',
      'gpt plus 特惠',
      'gpt plus号池',
      'pro 特惠',
      'gpt pro号池',
      'gpt 生图'
    ])
  })
})