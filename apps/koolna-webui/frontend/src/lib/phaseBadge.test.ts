import { describe, expect, it } from 'vitest'
import { badgeStyle } from './phaseBadge'

function styleFor(name: string): string {
  return `border border-phase-${name}/40 bg-phase-${name}/10 text-phase-${name}`
}

const bootstrapping = styleFor('bootstrapping')

describe('badgeStyle', () => {
  it.each([
    ['Running', styleFor('running')],
    ['Pending', styleFor('pending')],
    ['PullingImage', styleFor('pending')],
    ['Suspended', styleFor('suspended')],
    ['Failed', styleFor('failed')],
    ['Bootstrapping', bootstrapping],
  ])('gives the %s phase its own style', (phase, expected) => {
    expect(badgeStyle(phase)).toBe(expected)
  })

  it.each(['Installing dotfiles', 'Cloning repository', ''])(
    'gives the unnamed step "%s" the bootstrapping style',
    (phase) => {
      expect(badgeStyle(phase)).toBe(bootstrapping)
    },
  )

  it.each(['Failed to install dotfiles', 'Running postinstall', 'PendingX', 'Pull'])(
    'does not treat "%s" as a named phase it merely resembles',
    (phase) => {
      expect(badgeStyle(phase)).toBe(bootstrapping)
    },
  )

  it.each(['constructor', 'toString', '__proto__'])(
    'gives the Object.prototype name "%s" the bootstrapping style',
    (phase) => {
      expect(badgeStyle(phase)).toBe(bootstrapping)
    },
  )
})
