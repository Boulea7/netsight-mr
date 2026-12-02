import { describe, expect, it } from 'vitest'
import type { ActionEvent } from '../../protocol/types'
import { mergeActionEvents } from '../events'

describe('mergeActionEvents (newest-first ordering, deduplication & device_name fallback)', () => {
  const devices = [
    { id: 'workstation-mac', name: 'Workstation Mac' },
    { id: 'camera-uplink', name: 'Camera Uplink' },
  ]

  const makeEvent = (overrides: Partial<ActionEvent>): ActionEvent => ({
    execution_id: 'exec-1',
    device_id: 'workstation-mac',
    device_name: '',
    action_id: 'snapshot',
    label: 'Snapshot',
    tier: 1,
    ram_cost: 2,
    ok: true,
    output: 'Frame captured',
    timestamp: '2026-12-03T04:10:00.000Z',
    ...overrides,
  })

  it('sorts oldest-first telemetry snapshots into newest-first order and resolves device names', () => {
    const older = makeEvent({
      execution_id: 'exec-1',
      device_id: 'workstation-mac',
      timestamp: '2026-12-03T04:10:01.000Z',
    })
    const newer = makeEvent({
      execution_id: 'exec-2',
      device_id: 'camera-uplink',
      action_id: 'isolate-node',
      label: 'Isolate Node',
      tier: 3,
      ram_cost: 6,
      timestamp: '2026-12-03T04:10:05.000Z',
    })

    const merged = mergeActionEvents([], [older, newer], devices)
    expect(merged.map((e) => e.execution_id)).toEqual(['exec-2', 'exec-1'])
    expect(merged[0].device_name).toBe('Camera Uplink')
    expect(merged[1].device_name).toBe('Workstation Mac')
  })

  it('deduplicates by execution_id and never lets an older telemetry snapshot overwrite a newer event', () => {
    const newestLocal = makeEvent({
      execution_id: 'exec-3',
      device_id: 'camera-uplink',
      device_name: 'Camera Uplink',
      action_id: 'isolate-node',
      label: 'Isolate Node',
      timestamp: '2026-12-03T04:10:09.000Z',
    })

    const staleSnapshot = [
      makeEvent({
        execution_id: 'exec-1',
        device_id: 'workstation-mac',
        timestamp: '2026-12-03T04:10:01.000Z',
      }),
      makeEvent({
        execution_id: 'exec-3',
        device_id: 'camera-uplink',
        device_name: '',
        action_id: 'isolate-node',
        label: 'Isolate Node',
        timestamp: '2026-12-03T04:10:09.000Z',
      }),
    ]

    const merged = mergeActionEvents([newestLocal], staleSnapshot, devices)
    expect(merged).toHaveLength(2)
    expect(merged[0].execution_id).toBe('exec-3')
    expect(merged[0].device_name).toBe('Camera Uplink')
    expect(merged[1].execution_id).toBe('exec-1')
  })

  it('falls back to device_id when device is unknown and device_name is blank', () => {
    const unknown = makeEvent({
      execution_id: 'exec-x',
      device_id: 'custom-node-09',
      device_name: '',
    })
    const merged = mergeActionEvents([], [unknown], devices)
    expect(merged[0].device_name).toBe('custom-node-09')
  })
})
