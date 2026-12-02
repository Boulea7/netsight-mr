import { describe, expect, it } from 'vitest'
import { SimGridEngine } from '../simgrid'

describe('SimGrid Zero-Backend Engine', () => {
  it('exposes the 4 canonical spatial devices with tiered actions', () => {
    const sim = new SimGridEngine(10_000)
    const snap = sim.getSnapshot(10_000)
    expect(snap.devices.map((d) => d.id)).toEqual([
      'workstation-mac',
      'console-deck',
      'room-lighting',
      'camera-uplink',
    ])
    expect(snap.ram.available_int).toBe(12)
    expect(snap.devices[0].actions.map((a) => a.id)).toEqual([
      'snapshot',
      'extract-telemetry',
      'route-audio',
      'trigger-dim',
      'isolate-node',
    ])
  })

  it('executes Tier-1 & Tier-2 actions, deducts RAM, enforces cooldowns, and mutates state', () => {
    const t0 = 100_000
    const sim = new SimGridEngine(t0)

    const dimRes = sim.executeAction('room-lighting', 'trigger-dim', undefined, t0)
    expect(dimRes.ok).toBe(true)
    if (!dimRes.ok) return
    expect(dimRes.result.ram_cost).toBe(4)
    expect(dimRes.result.ram_budget.available_int).toBe(8)

    const snapAfter = sim.getSnapshot(t0 + 100)
    const lighting = snapAfter.devices.find((d) => d.id === 'room-lighting')!
    expect(lighting.state.dimmed).toBe(true)
    expect(lighting.status).toBe('dimmed')
    expect(lighting.metrics.brightness_pct).toBe(28)

    // Cooldown prevents immediate re-trigger
    const secondTry = sim.executeAction('room-lighting', 'trigger-dim', undefined, t0 + 1000)
    expect(secondTry.ok).toBe(false)
    if (!secondTry.ok) {
      expect(secondTry.code).toBe('cooldown_active')
    }
  })

  it('requires valid confirm token for Tier-3 Isolate Node and toggles quarantine state', () => {
    const t0 = 200_000
    const sim = new SimGridEngine(t0)

    // Without confirm token -> rejected with confirmation_required + fresh token
    const unconfirmed = sim.executeAction('camera-uplink', 'isolate-node', undefined, t0)
    expect(unconfirmed.ok).toBe(false)
    if (unconfirmed.ok) return
    expect(unconfirmed.code).toBe('confirmation_required')
    expect(unconfirmed.confirm_token).toBeTruthy()

    // With valid confirm token -> succeeds, spends 6 RAM, isolates camera
    const confirmed = sim.executeAction(
      'camera-uplink',
      'isolate-node',
      unconfirmed.confirm_token,
      t0 + 500,
    )
    expect(confirmed.ok).toBe(true)
    if (!confirmed.ok) return
    expect(confirmed.result.ram_budget.available_int).toBe(6)

    const snap = sim.getSnapshot(t0 + 600)
    const cam = snap.devices.find((d) => d.id === 'camera-uplink')!
    expect(cam.state.isolated).toBe(true)
    expect(cam.status).toBe('isolated')
    expect(cam.metrics.fps).toBe(0)
    expect(snap.events[0].action_id).toBe('isolate-node')
  })

  it('rejects non-allowlisted action IDs cleanly', () => {
    const sim = new SimGridEngine(300_000)
    const res = sim.executeAction('workstation-mac', 'rm-rf-root', undefined, 300_000)
    expect(res.ok).toBe(false)
    if (!res.ok) {
      expect(res.code).toBe('action_not_allowlisted')
    }
  })
})
