import type { GroupPlatform } from '@/types'

export type KeyGroupProvider = 'anthropic' | 'openai' | 'domestic' | 'other'

export const KEY_GROUP_PROVIDERS = ['anthropic', 'openai', 'domestic', 'other'] as const

// Classify by the configured upstream platform, never by a group's display name.
const PROVIDER_BY_PLATFORM: Record<GroupPlatform, KeyGroupProvider> = {
  anthropic: 'anthropic',
  openai: 'openai',
  kimi: 'domestic',
  zhipu: 'domestic',
  deepseek: 'domestic',
  minimax: 'domestic',
  gemini: 'other',
  grok: 'other',
  antigravity: 'other',
  composite: 'other',
  opencode_go: 'other',
  typesafe: 'other',
  command_code: 'other',
  cline: 'other',
  ollama_cloud: 'other'
}

export function getKeyGroupProvider(platform: GroupPlatform): KeyGroupProvider {
  return PROVIDER_BY_PLATFORM[platform] ?? 'other'
}

// Collections use representative provider marks rather than an invented brand logo.
export const KEY_GROUP_PROVIDER_ICONS: Record<KeyGroupProvider, GroupPlatform[]> = {
  anthropic: ['anthropic'],
  openai: ['openai'],
  domestic: ['deepseek', 'kimi'],
  other: ['gemini', 'grok']
}

export interface KeyGroupSortableOption {
  label: string
  platform: GroupPlatform
  rate: number
  userRate?: number | null
}

function finiteRate(value: number | null | undefined, fallback = Number.POSITIVE_INFINITY): number {
  return value != null && Number.isFinite(value) ? value : fallback
}

/**
 * Group options by provider/platform, then sort each group by the effective
 * user rate (custom user rate when present, otherwise the group default).
 */
export function sortKeyGroupOptions<T extends KeyGroupSortableOption>(options: T[]): T[] {
  const providerRank = new Map<KeyGroupProvider, number>(
    KEY_GROUP_PROVIDERS.map((provider, index) => [provider, index]),
  )
  return [...options].sort((a, b) => {
    const providerDelta =
      (providerRank.get(getKeyGroupProvider(a.platform)) ?? KEY_GROUP_PROVIDERS.length) -
      (providerRank.get(getKeyGroupProvider(b.platform)) ?? KEY_GROUP_PROVIDERS.length)
    if (providerDelta !== 0) return providerDelta

    const platformDelta = a.platform.localeCompare(b.platform)
    if (platformDelta !== 0) return platformDelta

    return finiteRate(a.userRate, finiteRate(a.rate)) - finiteRate(b.userRate, finiteRate(b.rate))
  })
}