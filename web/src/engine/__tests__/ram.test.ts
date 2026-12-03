import { describe, expect, it } from 'vitest'
import {
  buildRamCells,
  canAffordAction,
  computeRechargedRam,
  createInitialRamBudget,
  getCooldownProgress,
  spendRam,
} from '../ram'

describe('Cyberdeck RAM Budget Calculations', () => {
  it('initializes 12/12 RAM and deducts/recharges deterministically', () => {
    const t0 = 1_700_000_000_000
    const initial = createInitialRamBudget(t0)
    expect(initial.available_int).toBe(12)
    expect(initial.max).toBe(12)

    const spend1 = spendRam(initial, 4, t0)
    expect(spend1.ok).toBe(true)
    if (!spend1.ok) return
    expect(spend1.next.available_int).toBe(8)

    // Recharge 2.5 seconds at 1.0 RAM/sec -> 10.5 RAM (10 integer)
    const recharged = computeRechargedRam(spend1.next, t0 + 2500)
    expect(recharged.available).toBeCloseTo(10.5, 2)
    expect(recharged.available_int).toBe(10)

    // Clamps at max=12 even after long idle
    const full = computeRechargedRam(spend1.next, t0 + 60_000)
    expect(full.available).toBe(12)
    expect(full.available_int).toBe(12)
  })

  it('rejects spend when available integer RAM is insufficient', () => {
    const t0 = 1_700_000_000_000
    const low = { ...createInitialRamBudget(t0), available: 3.9, available_int: 3 }
    expect(canAffordAction(low, 4, t0)).toBe(false)
    expect(canAffordAction(low, 2, t0)).toBe(true)

    const attempt = spendRam(low, 6, t0)
    expect(attempt.ok).toBe(false)
  })

  it('builds tactical cell preview states accurately for spend and insufficient RAM', () => {
    const t0 = 1_700_000_000_000
    const budget = { ...createInitialRamBudget(t0), available: 6.5, available_int: 6 }

    const normalCells = buildRamCells(budget, 0)
    expect(normalCells).toHaveLength(12)
    expect(normalCells.filter((c) => c.state === 'filled')).toHaveLength(6)
    expect(normalCells[6].state).toBe('recharging')
    expect(normalCells[6].fillFraction).toBeCloseTo(0.5, 2)

    const previewSpend = buildRamCells(budget, 4)
    expect(previewSpend.filter((c) => c.state === 'preview-spend')).toHaveLength(4)

    const previewTooExpensive = buildRamCells(budget, 8)
    expect(previewTooExpensive.filter((c) => c.state === 'preview-insufficient')).toHaveLength(8)
  })

  it('computes cooldown ring progress correctly', () => {
    const prog = getCooldownProgress({
      id: 'trigger-dim',
      label: 'Trigger Dim',
      description: '',
      tier: 2,
      tier_label: 'Control',
      ram_cost: 4,
      cooldown_sec: 6,
      cooldown_remaining_ms: 3000,
      requires_confirm: false,
      hold_ms: 0,
    })
    expect(prog.active).toBe(true)
    expect(prog.ratioRemaining).toBeCloseTo(0.5, 2)
    expect(prog.remainingSecLabel).toBe('3.0s')
  })
})
