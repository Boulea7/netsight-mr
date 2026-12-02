import type { ActionEvent, DeviceNode } from '../protocol/types'

function resolveDeviceName(
  evt: ActionEvent,
  deviceMap: Map<string, string>,
  fallbackName?: string,
): string {
  const direct = typeof evt.device_name === 'string' ? evt.device_name.trim() : ''
  if (direct) return direct
  const mapped = deviceMap.get(evt.device_id)
  if (mapped) return mapped
  const prev = typeof fallbackName === 'string' ? fallbackName.trim() : ''
  if (prev) return prev
  return evt.device_id
}

function parseEventTimeMs(timestamp: string): number {
  const ms = Date.parse(timestamp)
  return Number.isFinite(ms) ? ms : 0
}

/**
 * Merges incoming and existing ActionEvents, resolving missing device names from known
 * devices, deduplicating by execution_id, and sorting strictly newest-first by timestamp.
 */
export function mergeActionEvents(
  existing: ActionEvent[],
  incoming: ActionEvent[],
  devices: Pick<DeviceNode, 'id' | 'name'>[] = [],
  limit: number = 32,
): ActionEvent[] {
  const deviceMap = new Map<string, string>()
  for (const dev of devices) {
    if (dev.id && dev.name) {
      deviceMap.set(dev.id, dev.name)
    }
  }

  const byKey = new Map<string, { event: ActionEvent; order: number }>()
  let seq = 0

  // Process existing first, then incoming so richer incoming fields merge cleanly
  for (const raw of existing) {
    if (!raw) continue
    const key = raw.execution_id || `${raw.device_id}:${raw.action_id}:${raw.timestamp}`
    byKey.set(key, {
      event: {
        ...raw,
        device_name: resolveDeviceName(raw, deviceMap),
      },
      order: seq++,
    })
  }

  for (const raw of incoming) {
    if (!raw) continue
    const key = raw.execution_id || `${raw.device_id}:${raw.action_id}:${raw.timestamp}`
    const prev = byKey.get(key)
    const merged: ActionEvent = {
      ...prev?.event,
      ...raw,
      device_name: resolveDeviceName(raw, deviceMap, prev?.event.device_name),
      output: raw.output || prev?.event.output || '',
    }
    byKey.set(key, {
      event: merged,
      // Give newly seen incoming events higher tie-break priority when timestamps are equal
      order: prev ? prev.order : seq++,
    })
  }

  return Array.from(byKey.values())
    .sort((a, b) => {
      const timeDiff = parseEventTimeMs(b.event.timestamp) - parseEventTimeMs(a.event.timestamp)
      if (timeDiff !== 0) return timeDiff
      return b.order - a.order
    })
    .slice(0, Math.max(1, limit))
    .map((entry) => entry.event)
}
