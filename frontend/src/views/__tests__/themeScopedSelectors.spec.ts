import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'

const srcRoot = resolve(__dirname, '../..')

describe('theme overrides', () => {
  it('keeps dark selectors out of scoped SFC styles', () => {
    const homeSource = readFileSync(resolve(srcRoot, 'views/HomeView.vue'), 'utf8')
    const orbSource = readFileSync(resolve(srcRoot, 'components/home/GatewayOrb.vue'), 'utf8')
    const globalCss = readFileSync(resolve(srcRoot, 'style.css'), 'utf8')

    expect(homeSource).not.toContain(':global(.dark)')
    expect(orbSource).not.toContain(':global(.dark)')
    expect(globalCss).toContain('html.dark .home-hero__grid')
    expect(globalCss).toContain('html.dark .gateway-orb__shell')
  })
})
