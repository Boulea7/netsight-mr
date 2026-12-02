import type { RamBudget, SignalAction } from '../protocol/types'

export const DEFAULT_MAX_RAM = 12
export const DEFAULT_RECHARGE_PER_SEC = 1.0

export function createInitialRamBudget(nowMs: number = Date.now()): RamBudget {
  return {
    available: DEFAULT_MAX_RAM,
    available_int: DEFAULT_MAX_RAM,
    max: DEFAULT_MAX_RAM,
    recharge_per_sec: DEFAULT_RECHARGE_PER_SEC,
    updated_at: new Date(nowMs).toISOString(),
  }
}

/**
 * Computes current continuous and integer RAM units given elapsed wall clock time.
 * Pure & monotonic: never exceeds `max`, never drops below 0.
 */
export function computeRechargedRam(budget: RamBudget, nowMs: number = Date.now()): RamBudget {
  const updatedMs = Date.parse(budget.updated_at)
  const elapsedSec = Number.isFinite(updatedMs) ? Math.max(0, (nowMs - updatedMs) / 1000) : 0
  const max = Math.max(1, budget.max || DEFAULT_MAX_RAM)
  const rechargeRate = Math.max(0, budget.recharge_per_sec ?? DEFAULT_RECHARGE_PER_SEC)
  const rawAvailable = Math.min(max, Math.max(0, budget.available + elapsedSec * rechargeRate))
  const clamped = Math.round(rawAvailable * 1000) / 1000
  return {
    available: clamped,
    available_int: Math.floor(clamped + 1e-6),
    max,
    recharge_per_sec: rechargeRate,
    updated_at: new Date(nowMs).toISOString(),
  }
}

export function canAffordAction(budget: RamBudget, cost: number, nowMs: number = Date.now()): boolean {
  const current = computeRechargedRam(budget, nowMs)
  return current.available_int >= cost && cost >= 0
}

export function spendRam(
  budget: RamBudget,
  cost: number,
  nowMs: number = Date.now(),
): { ok: true; next: RamBudget } | { ok: false; current: RamBudget } {
  const current = computeRechargedRam(budget, nowMs)
  if (current.available_int < cost) {
    return { ok: false, current }
  }
  const remaining = Math.max(0, Math.round((current.available - cost) * 1000) / 1000)
  return {
    ok: true,
    next: {
      ...current,
      available: remaining,
      available_int: Math.floor(remaining + 1e-6),
      updated_at: new Date(nowMs).toISOString(),
    },
  }
}

/**
 * Returns remaining recharge fraction (0..1) of the single actively recharging cell.
 */
export function getNextCellRechargeProgress(budget: RamBudget): number {
  if (budget.available_int >= budget.max) {
    return 0
  }
  const frac = budget.available - Math.floor(budget.available)
  return Math.max(0, Math.min(1, frac))
}

export function getCooldownProgress(action: SignalAction): {
  active: boolean
  remainingMs: number
  remainingSecLabel: string
  ratioRemaining: number
} {
  const totalMs = Math.max(1, action.cooldown_sec * 1000)
  const remainingMs = Math.max(0, action.cooldown_remaining_ms)
  return {
    active: remainingMs > 0,
    remainingMs,
    remainingSecLabel: `${(remainingMs / 1000).toFixed(1)}s`,
    ratioRemaining: Math.min(1, remainingMs / totalMs),
  }
}

export interface RamCellVisual {
  index: number
  state: 'filled' | 'recharging' | 'empty' | 'preview-spend' | 'preview-insufficient'
  fillFraction: number
}

/**
 * Builds visual states for each discrete tactical RAM bar segment (default 12 segments).
 */
export function buildRamCells(budget: RamBudget, previewCost: number = 0): RamCellVisual[] {
  const max = Math.max(1, budget.max)
  const availInt = Math.max(0, Math.min(max, budget.available_int))
  const rechargeFrac = getNextCellRechargeProgress(budget)
  const insufficient = previewCost > 0 && previewCost > availInt
  const spendStartIndex = Math.max(0, availInt - previewCost)

  const cells: RamCellVisual[] = []
  for (let i = 0; i < max; i++) {
    if (insufficient && i < previewCost) {
      cells.push({
        index: i,
        state: 'preview-insufficient',
        fillFraction: i < availInt ? 1 : 0.35,
      })
      continue
    }

    if (previewCost > 0 && !insufficient && i >= spendStartIndex && i < availInt) {
      cells.push({
        index: i,
        state: 'preview-spend',
        fillFraction: 1,
      })
      continue
    }

    if (i < availInt) {
      cells.push({ index: i, state: 'filled', fillFraction: 1 })
    } else if (i === availInt && rechargeFrac > 0.01) {
      cells.push({ index: i, state: 'recharging', fillFraction: rechargeFrac })
    } else {
      cells.push({ index: i, state: 'empty', fillFraction: 0 })
    }
  }
  return cells
}
