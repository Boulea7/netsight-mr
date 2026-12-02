import type {
  ActionEvent,
  ConfirmActionResponse,
  DeviceNode,
  ExecuteActionResponse,
  HostTelemetry,
  RamBudget,
  SignalAction,
} from '../protocol/types'
import { computeRechargedRam, createInitialRamBudget, spendRam } from './ram'

export interface SimGridSnapshot {
  devices: DeviceNode[]
  ram: RamBudget
  host: HostTelemetry
  events: ActionEvent[]
}

function buildCanonicalActions(deviceId: string): SignalAction[] {
  const dimLabel = deviceId === 'room-lighting' ? 'Trigger Dim' : 'Trigger Dim'
  const dimDesc =
    deviceId === 'room-lighting'
      ? 'Modulate ambient room luminaire between 100% and 28%'
      : 'Step display / optical luminance to stealth 35% curve'

  const audioDesc =
    deviceId === 'console-deck'
      ? 'Route spatial master bus between Studio Monitors & XR Spatial'
      : 'Switch active audio output channel to spatial headset bus'

  return [
    {
      id: 'snapshot',
      label: 'Snapshot',
      description: 'Capture lossless telemetry frame from active device buffer',
      tier: 1,
      tier_label: 'Recon',
      ram_cost: 2,
      cooldown_sec: 4,
      cooldown_remaining_ms: 0,
      requires_confirm: false,
      handler: 'simgrid.snapshot',
    },
    {
      id: 'extract-telemetry',
      label: 'Extract Telemetry',
      description: 'Pull live thermal, process, and link diagnostics packet',
      tier: 1,
      tier_label: 'Recon',
      ram_cost: 2,
      cooldown_sec: 5,
      cooldown_remaining_ms: 0,
      requires_confirm: false,
      handler: 'simgrid.telemetry',
    },
    {
      id: 'route-audio',
      label: 'Route Audio',
      description: audioDesc,
      tier: 2,
      tier_label: 'Control',
      ram_cost: 4,
      cooldown_sec: 7,
      cooldown_remaining_ms: 0,
      requires_confirm: false,
      handler: 'simgrid.audio',
    },
    {
      id: 'trigger-dim',
      label: dimLabel,
      description: dimDesc,
      tier: 2,
      tier_label: 'Control',
      ram_cost: 4,
      cooldown_sec: 6,
      cooldown_remaining_ms: 0,
      requires_confirm: false,
      handler: 'simgrid.dim',
    },
    {
      id: 'isolate-node',
      label: 'Isolate Node',
      description: 'Hold to quarantine network uplink or restore from air-gap',
      tier: 3,
      tier_label: 'System',
      ram_cost: 6,
      cooldown_sec: 10,
      cooldown_remaining_ms: 0,
      requires_confirm: true,
      handler: 'simgrid.isolate',
    },
  ]
}

export function createInitialSimDevices(): DeviceNode[] {
  return [
    {
      id: 'workstation-mac',
      name: 'Workstation Mac',
      kind: 'workstation',
      subtitle: 'Studio Arm64 · DisplayLink 5K',
      status: 'online',
      signal_strength: -38,
      latency_ms: 3.4,
      stream_url: '/stream/workstation-mac.mjpeg',
      snapshot_url: '/api/v1/devices/workstation-mac/snapshot.jpg',
      state: {
        dimmed: false,
        brightness_pct: 84,
        audio_routed: false,
        audio_bus: 'Studio Monitors',
        isolated: false,
      },
      metrics: {
        cpu_percent: 31.4,
        ram_percent: 58.2,
        thermal_c: 49.5,
        fps: 60,
        brightness_pct: 84,
        active_app: 'NetSight Telemetry · zsh',
        audio_route: 'Studio Monitors',
      },
      actions: buildCanonicalActions('workstation-mac'),
      spatial: { xPct: 49, yPct: 54, depthM: 1.45, zone: 'DESK-CORE' },
    },
    {
      id: 'console-deck',
      name: 'Console Deck',
      kind: 'media',
      subtitle: 'Spatial Synth · 32-Ch Audio Bus',
      status: 'online',
      signal_strength: -43,
      latency_ms: 4.8,
      stream_url: '/stream/console-deck.mjpeg',
      snapshot_url: '/api/v1/devices/console-deck/snapshot.jpg',
      state: {
        dimmed: false,
        brightness_pct: 78,
        audio_routed: false,
        audio_bus: 'Nearfield XLR',
        isolated: false,
      },
      metrics: {
        cpu_percent: 18.7,
        ram_percent: 42.0,
        thermal_c: 41.2,
        audio_db: -11.4,
        brightness_pct: 78,
        active_track: 'Night City Signal · 124 BPM',
        audio_route: 'Nearfield XLR',
      },
      actions: buildCanonicalActions('console-deck'),
      spatial: { xPct: 20, yPct: 83, depthM: 1.2, zone: 'MEDIA-BAY' },
    },
    {
      id: 'room-lighting',
      name: 'Room Lighting Node',
      kind: 'smart_node',
      subtitle: 'Matter Thread · Ambient Bar',
      status: 'online',
      signal_strength: -46,
      latency_ms: 6.1,
      stream_url: '/stream/room-lighting.mjpeg',
      snapshot_url: '/api/v1/devices/room-lighting/snapshot.jpg',
      state: {
        dimmed: false,
        brightness_pct: 92,
        audio_routed: false,
        audio_bus: 'Sync Reactive Off',
        isolated: false,
      },
      metrics: {
        brightness_pct: 92,
        color_temp_k: 4400,
        power_watts: 26.4,
        thermal_c: 36.8,
        audio_route: 'Reactive Off',
      },
      actions: buildCanonicalActions('room-lighting'),
      spatial: { xPct: 49, yPct: 17, depthM: 2.35, zone: 'CEILING-ARC' },
    },
    {
      id: 'camera-uplink',
      name: 'Camera Uplink',
      kind: 'camera',
      subtitle: 'Optical PTZ · 4K60 Spatial Feed',
      status: 'online',
      signal_strength: -41,
      latency_ms: 8.2,
      stream_url: '/stream/camera-uplink.mjpeg',
      snapshot_url: '/api/v1/devices/camera-uplink/snapshot.jpg',
      state: {
        dimmed: false,
        brightness_pct: 88,
        audio_routed: false,
        audio_bus: 'Ambient Mic Muted',
        isolated: false,
      },
      metrics: {
        fps: 60,
        bitrate_mbps: 18.4,
        thermal_c: 44.1,
        brightness_pct: 88,
        audio_route: 'Ambient Mic Muted',
      },
      actions: buildCanonicalActions('camera-uplink'),
      spatial: { xPct: 20, yPct: 17, depthM: 2.1, zone: 'NORTH-OPTIC' },
    },
  ]
}

export function createInitialHostTelemetry(): HostTelemetry {
  return {
    cpu_percent: 32.6,
    ram_percent: 58.4,
    ram_used_gb: 18.7,
    ram_total_gb: 32.0,
    gpu_percent: 27.1,
    thermal_c: 51.2,
    thermal_state: 'nominal',
    active_app: 'NetSight MR · WebSpatial',
    active_track: 'Night City Signal · 124 BPM',
    media_playing: true,
    display_brightness: 84,
    uptime_sec: 14820,
  }
}

export class SimGridEngine {
  private devices: DeviceNode[]
  private ram: RamBudget
  private host: HostTelemetry
  private events: ActionEvent[] = []
  private cooldownUntilMs = new Map<string, number>()
  private pendingConfirmTokens = new Map<string, { deviceId: string; actionId: string; expiresAtMs: number }>()
  private seq = 0

  constructor(nowMs: number = Date.now()) {
    this.devices = createInitialSimDevices()
    this.ram = createInitialRamBudget(nowMs)
    this.host = createInitialHostTelemetry()
  }

  private actionKey(deviceId: string, actionId: string): string {
    return `${deviceId}:${actionId}`
  }

  public getSnapshot(nowMs: number = Date.now()): SimGridSnapshot {
    const updatedRam = computeRechargedRam(this.ram, nowMs)
    this.ram = updatedRam

    const hydratedDevices = this.devices.map((device) => ({
      ...device,
      state: { ...device.state },
      metrics: { ...device.metrics },
      actions: device.actions.map((action) => {
        const until = this.cooldownUntilMs.get(this.actionKey(device.id, action.id)) ?? 0
        return {
          ...action,
          cooldown_remaining_ms: Math.max(0, until - nowMs),
        }
      }),
    }))

    return {
      devices: hydratedDevices,
      ram: updatedRam,
      host: { ...this.host },
      events: [...this.events],
    }
  }

  public tick(nowMs: number = Date.now()): SimGridSnapshot {
    const phase = nowMs / 1600
    const cpu = Math.round((31 + Math.sin(phase) * 7.5 + Math.cos(phase * 0.43) * 3.2) * 10) / 10
    const gpu = Math.round((25 + Math.cos(phase * 0.8) * 6.4) * 10) / 10
    const thermal = Math.round((50.2 + Math.sin(phase * 0.35) * 2.1) * 10) / 10
    const ramPct = Math.round((58.0 + Math.sin(phase * 0.25) * 1.4) * 10) / 10

    this.host = {
      ...this.host,
      cpu_percent: Math.max(8, Math.min(96, cpu)),
      gpu_percent: Math.max(5, Math.min(95, gpu)),
      thermal_c: thermal,
      thermal_state: thermal > 72 ? 'throttled' : thermal > 60 ? 'warm' : 'nominal',
      ram_percent: ramPct,
      ram_used_gb: Math.round((ramPct / 100) * this.host.ram_total_gb * 10) / 10,
      uptime_sec: this.host.uptime_sec + 1,
    }

    this.devices = this.devices.map((dev) => {
      if (dev.id === 'workstation-mac') {
        return {
          ...dev,
          latency_ms: Math.round((3.1 + Math.abs(Math.sin(phase)) * 1.1) * 10) / 10,
          metrics: {
            ...dev.metrics,
            cpu_percent: this.host.cpu_percent,
            ram_percent: this.host.ram_percent,
            thermal_c: this.host.thermal_c,
          },
        }
      }
      if (dev.id === 'console-deck') {
        return {
          ...dev,
          metrics: {
            ...dev.metrics,
            audio_db: Math.round((-12.5 + Math.sin(phase * 1.9) * 3.8) * 10) / 10,
          },
        }
      }
      if (dev.id === 'camera-uplink') {
        return {
          ...dev,
          metrics: {
            ...dev.metrics,
            bitrate_mbps:
              dev.state.isolated ? 0 : Math.round((18.2 + Math.cos(phase * 1.2) * 1.6) * 10) / 10,
            fps: dev.state.isolated ? 0 : 60,
          },
        }
      }
      return dev
    })

    return this.getSnapshot(nowMs)
  }

  public requestConfirm(
    deviceId: string,
    actionId: string,
    nowMs: number = Date.now(),
  ): ConfirmActionResponse {
    const token = `sim-confirm-${deviceId}-${actionId}-${++this.seq}`
    const expiresAtMs = nowMs + 15_000
    this.pendingConfirmTokens.set(token, { deviceId, actionId, expiresAtMs })
    return {
      confirm_token: token,
      expires_at: new Date(expiresAtMs).toISOString(),
      device_id: deviceId,
      action_id: actionId,
      hold_ms: 1200,
    }
  }

  public executeAction(
    deviceId: string,
    actionId: string,
    confirmToken?: string,
    nowMs: number = Date.now(),
  ): { ok: true; result: ExecuteActionResponse } | { ok: false; code: string; message: string; confirm_token?: string } {
    const device = this.devices.find((d) => d.id === deviceId)
    if (!device) {
      return { ok: false, code: 'device_not_found', message: `Device "${deviceId}" not found` }
    }
    const action = device.actions.find((a) => a.id === actionId)
    if (!action) {
      return { ok: false, code: 'action_not_allowlisted', message: `Action "${actionId}" is not allowlisted` }
    }

    // Cooldown gate
    const key = this.actionKey(deviceId, actionId)
    const cooldownUntil = this.cooldownUntilMs.get(key) ?? 0
    if (cooldownUntil > nowMs) {
      return {
        ok: false,
        code: 'cooldown_active',
        message: `${action.label} recharging (${((cooldownUntil - nowMs) / 1000).toFixed(1)}s left)`,
      }
    }

    // Tier-3 secondary confirmation gate
    if (action.requires_confirm) {
      const pending = confirmToken ? this.pendingConfirmTokens.get(confirmToken) : undefined
      const valid =
        pending &&
        pending.deviceId === deviceId &&
        pending.actionId === actionId &&
        pending.expiresAtMs >= nowMs
      if (!valid) {
        const fresh = this.requestConfirm(deviceId, actionId, nowMs)
        return {
          ok: false,
          code: 'confirmation_required',
          message: `Hold to confirm Tier-3 action "${action.label}"`,
          confirm_token: fresh.confirm_token,
        }
      }
      this.pendingConfirmTokens.delete(confirmToken!)
    }

    // RAM budget gate
    const spend = spendRam(this.ram, action.ram_cost, nowMs)
    if (!spend.ok) {
      this.ram = spend.current
      return {
        ok: false,
        code: 'insufficient_ram',
        message: `Requires ${action.ram_cost} RAM (${spend.current.available_int}/${spend.current.max} available)`,
      }
    }

    this.ram = spend.next
    const nextCooldownUntil = nowMs + action.cooldown_sec * 1000
    this.cooldownUntilMs.set(key, nextCooldownUntil)

    const isoNow = new Date(nowMs).toISOString()
    let output = ''

    switch (actionId) {
      case 'snapshot': {
        device.state.last_snapshot_at = isoNow
        output = `Frame buffer captured from ${device.name} (${device.metrics.fps ?? 60}fps, lossless HDR)`
        break
      }
      case 'extract-telemetry': {
        device.state.last_telemetry_at = isoNow
        const temp = device.metrics.thermal_c ?? this.host.thermal_c
        output = `Packet decoded: ${device.name} · ${device.signal_strength} dBm · ${device.latency_ms}ms · ${temp}°C`
        break
      }
      case 'route-audio': {
        const routed = !device.state.audio_routed
        device.state.audio_routed = routed
        const nextBus = routed ? 'XR Spatial Binaural' : device.kind === 'media' ? 'Nearfield XLR' : 'Studio Monitors'
        device.state.audio_bus = nextBus
        device.metrics.audio_route = nextBus
        output = `Audio bus rerouted -> ${nextBus}`
        break
      }
      case 'trigger-dim': {
        const dimmed = !device.state.dimmed
        device.state.dimmed = dimmed
        const targetPct = dimmed ? (device.kind === 'smart_node' ? 28 : 35) : device.kind === 'smart_node' ? 92 : 84
        device.state.brightness_pct = targetPct
        device.metrics.brightness_pct = targetPct
        if (device.kind === 'smart_node') {
          device.metrics.color_temp_k = dimmed ? 2900 : 4400
          device.metrics.power_watts = dimmed ? 8.2 : 26.4
        }
        if (device.id === 'workstation-mac') {
          this.host.display_brightness = targetPct
        }
        if (!device.state.isolated) {
          device.status = dimmed ? 'dimmed' : 'online'
        }
        output = dimmed
          ? `${device.name} stepped down to ${targetPct}% stealth luminance`
          : `${device.name} restored to ${targetPct}% luminance`
        break
      }
      case 'isolate-node': {
        const isolated = !device.state.isolated
        device.state.isolated = isolated
        device.status = isolated ? 'isolated' : device.state.dimmed ? 'dimmed' : 'online'
        if (device.kind === 'camera') {
          device.metrics.fps = isolated ? 0 : 60
          device.metrics.bitrate_mbps = isolated ? 0 : 18.4
        }
        output = isolated
          ? `${device.name} quarantined — uplink sealed (air-gap active)`
          : `${device.name} restored to active spatial mesh`
        break
      }
      default: {
        output = `Executed ${action.label} on ${device.name}`
      }
    }

    const executionId = `sim-exec-${++this.seq}`
    const event: ActionEvent = {
      execution_id: executionId,
      device_id: device.id,
      device_name: device.name,
      action_id: action.id,
      label: action.label,
      tier: action.tier,
      ram_cost: action.ram_cost,
      ok: true,
      output,
      timestamp: isoNow,
    }
    this.events = [event, ...this.events].slice(0, 32)

    return {
      ok: true,
      result: {
        execution_id: executionId,
        ok: true,
        device_id: device.id,
        action_id: action.id,
        label: action.label,
        tier: action.tier,
        ram_cost: action.ram_cost,
        ram_budget: this.ram,
        cooldown_until: new Date(nextCooldownUntil).toISOString(),
        output,
        device_state: { ...device.state },
        timestamp: isoNow,
      },
    }
  }
}
