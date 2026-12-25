import type { KnownKoolnaPhase } from '../api/phases.gen'

const bootstrappingStyle = 'border border-phase-bootstrapping/40 bg-phase-bootstrapping/10 text-phase-bootstrapping'

const phaseBadgeStyles: Record<KnownKoolnaPhase, string> = {
  Running: 'border border-phase-running/40 bg-phase-running/10 text-phase-running',
  Pending: 'border border-phase-pending/40 bg-phase-pending/10 text-phase-pending',
  PullingImage: 'border border-phase-pending/40 bg-phase-pending/10 text-phase-pending',
  Suspended: 'border border-phase-suspended/40 bg-phase-suspended/10 text-phase-suspended',
  Failed: 'border border-phase-failed/40 bg-phase-failed/10 text-phase-failed',
  Bootstrapping: bootstrappingStyle,
}

export function badgeStyle(phase: string): string {
  return Object.hasOwn(phaseBadgeStyles, phase)
    ? phaseBadgeStyles[phase as KnownKoolnaPhase]
    : bootstrappingStyle
}
