import type {
  ActionEvent,
  BridgeErrorDetail,
  ConfirmActionResponse,
  DeviceKind,
  DeviceNode,
  DevicesResponse,
  ExecuteActionResponse,
  HealthResponse,
  HostTelemetry,
  PairClaimResponse,
  RamBudget,
  SignalAction,
  TelemetryEnvelope,
  TelemetryPayload,
} from '../protocol/types'
import { createInitialHostTelemetry } from '../engine/simgrid'
import { createInitialRamBudget } from '../engine/ram'

export const DEFAULT_BRIDGE_URL = 'http://127.0.0.1:9477'

const DEFAULT_SPATIAL_SLOTS: Record<string, { xPct: number; yPct: number; depthM: number; zone: string }> = {
  'workstation-mac': { xPct: 49, yPct: 54, depthM: 1.45, zone: 'DESK-CORE' },
  'console-deck': { xPct: 20, yPct: 83, depthM: 1.2, zone: 'MEDIA-BAY' },
  'room-lighting': { xPct: 49, yPct: 17, depthM: 2.35, zone: 'CEILING-ARC' },
  'camera-uplink': { xPct: 20, yPct: 17, depthM: 2.1, zone: 'NORTH-OPTIC' },
}

const FALLBACK_SPATIAL_SLOTS = [
  { xPct: 49, yPct: 54, depthM: 1.5, zone: 'ZONE-A' },
  { xPct: 20, yPct: 83, depthM: 1.3, zone: 'ZONE-B' },
  { xPct: 49, yPct: 17, depthM: 2.2, zone: 'ZONE-C' },
  { xPct: 20, yPct: 17, depthM: 2.0, zone: 'ZONE-D' },
]

export class BridgeRequestError extends Error {
  public readonly detail: BridgeErrorDetail

  constructor(detail: BridgeErrorDetail) {
    super(detail.message)
    this.name = 'BridgeRequestError'
    this.detail = detail
  }
}

export function normalizeBaseUrl(url: string): string {
  return url.trim().replace(/\/+$/, '') || DEFAULT_BRIDGE_URL
}

export function buildWsUrl(baseUrl: string, wsPath: string, token: string): string {
  const cleanBase = normalizeBaseUrl(baseUrl)
  const wsBase = cleanBase.replace(/^http:\/\//i, 'ws://').replace(/^https:\/\//i, 'wss://')
  const normalizedPath = wsPath.startsWith('/') ? wsPath : `/${wsPath}`
  const sep = normalizedPath.includes('?') ? '&' : '?'
  return token ? `${wsBase}${normalizedPath}${sep}token=${encodeURIComponent(token)}` : `${wsBase}${normalizedPath}`
}

export function buildAuthedMediaUrl(baseUrl: string, pathOrUrl: string, token: string): string {
  const cleanBase = normalizeBaseUrl(baseUrl)
  const full = /^https?:\/\//i.test(pathOrUrl)
    ? pathOrUrl
    : `${cleanBase}${pathOrUrl.startsWith('/') ? pathOrUrl : `/${pathOrUrl}`}`
  if (!token) return full
  const sep = full.includes('?') ? '&' : '?'
  return `${full}${sep}token=${encodeURIComponent(token)}`
}

function normalizeKind(rawKind: unknown): DeviceKind {
  const k = String(rawKind ?? '').toLowerCase()
  if (k === 'workstation') return 'workstation'
  if (k === 'media' || k === 'media_console' || k === 'console') return 'media'
  if (k === 'smart_node' || k === 'lighting' || k === 'light') return 'smart_node'
  if (k === 'camera' || k === 'security_feed') return 'camera'
  return 'workstation'
}

export function normalizeAction(raw: Record<string, unknown>): SignalAction {
  const tierVal = Number(raw.tier ?? 1)
  const tier = (tierVal === 3 ? 3 : tierVal === 2 ? 2 : 1) as 1 | 2 | 3
  const tierLabel =
    typeof raw.tier_label === 'string' && raw.tier_label.length > 0
      ? raw.tier_label
      : tier === 3
        ? 'System'
        : tier === 2
          ? 'Control'
          : 'Recon'

  return {
    id: String(raw.id ?? ''),
    label: String(raw.label ?? raw.id ?? 'Action'),
    description: String(raw.description ?? ''),
    tier,
    tier_label: tierLabel,
    ram_cost: Number(raw.ram_cost ?? (tier === 3 ? 6 : tier === 2 ? 4 : 2)),
    cooldown_sec: Number(raw.cooldown_sec ?? (Number(raw.cooldown_ms ?? 5000) / 1000)),
    cooldown_remaining_ms: Math.max(0, Number(raw.cooldown_remaining_ms ?? 0)),
    requires_confirm: Boolean(raw.requires_confirm ?? tier === 3),
    handler: typeof raw.handler === 'string' ? raw.handler : undefined,
  }
}

export function normalizeDevice(raw: Record<string, unknown>, index: number): DeviceNode {
  const id = String(raw.id ?? `node-${index}`)
  const spatial = DEFAULT_SPATIAL_SLOTS[id] ?? FALLBACK_SPATIAL_SLOTS[index % FALLBACK_SPATIAL_SLOTS.length]
  const rawActions = Array.isArray(raw.actions) ? raw.actions : []
  const statusStr = String(raw.status ?? 'online').toLowerCase()
  const status =
    statusStr === 'isolated' || statusStr === 'dimmed' || statusStr === 'alert' ? statusStr : 'online'

  return {
    id,
    name: String(raw.name ?? id),
    kind: normalizeKind(raw.kind ?? raw.category),
    subtitle: String(raw.subtitle ?? raw.summary ?? raw.protocol ?? 'Spatial Bridge Node'),
    status,
    signal_strength: Number(raw.signal_strength ?? raw.signal_dbm ?? -42),
    latency_ms: Number(raw.latency_ms ?? 5.0),
    stream_url: String(raw.stream_url ?? `/stream/${id}.mjpeg`),
    snapshot_url: String(raw.snapshot_url ?? `/api/v1/devices/${id}/snapshot.jpg`),
    state: (typeof raw.state === 'object' && raw.state !== null ? raw.state : {}) as DeviceNode['state'],
    metrics: (typeof raw.metrics === 'object' && raw.metrics !== null ? raw.metrics : {}) as DeviceNode['metrics'],
    actions: rawActions
      .filter((a): a is Record<string, unknown> => typeof a === 'object' && a !== null)
      .map(normalizeAction),
    spatial,
  }
}

export function normalizeRamBudget(raw: unknown): RamBudget {
  if (!raw || typeof raw !== 'object') {
    return createInitialRamBudget()
  }
  const obj = raw as Record<string, unknown>
  const max = Math.max(1, Number(obj.max ?? 12))
  const available = Math.max(0, Math.min(max, Number(obj.available ?? obj.current ?? max)))
  const availableInt = Number.isFinite(Number(obj.available_int))
    ? Number(obj.available_int)
    : Math.floor(available + 1e-6)
  return {
    available,
    available_int: availableInt,
    max,
    recharge_per_sec: Number(obj.recharge_per_sec ?? 1.0),
    updated_at: typeof obj.updated_at === 'string' ? obj.updated_at : new Date().toISOString(),
  }
}

export function normalizeHostTelemetry(raw: unknown): HostTelemetry {
  const base = createInitialHostTelemetry()
  if (!raw || typeof raw !== 'object') return base
  const obj = raw as Record<string, unknown>
  const thermal = Number(obj.thermal_c ?? obj.temp_c ?? base.thermal_c)
  const thermalState =
    obj.thermal_state === 'throttled' || obj.thermal_state === 'warm' || obj.thermal_state === 'nominal'
      ? obj.thermal_state
      : thermal > 72
        ? 'throttled'
        : thermal > 60
          ? 'warm'
          : 'nominal'
  return {
    cpu_percent: Number(obj.cpu_percent ?? obj.cpu_pct ?? base.cpu_percent),
    ram_percent: Number(obj.ram_percent ?? obj.mem_pct ?? base.ram_percent),
    ram_used_gb: Number(obj.ram_used_gb ?? base.ram_used_gb),
    ram_total_gb: Number(obj.ram_total_gb ?? base.ram_total_gb),
    gpu_percent: Number(obj.gpu_percent ?? obj.gpu_pct ?? base.gpu_percent),
    thermal_c: thermal,
    thermal_state: thermalState,
    active_app: String(obj.active_app ?? base.active_app),
    active_track: String(obj.active_track ?? base.active_track),
    media_playing: Boolean(obj.media_playing ?? true),
    display_brightness: Number(obj.display_brightness ?? base.display_brightness),
    uptime_sec: Number(obj.uptime_sec ?? base.uptime_sec),
  }
}

export interface TelemetrySocketHandlers {
  onOpen?: () => void
  onTelemetry: (payload: TelemetryPayload) => void
  onActionEvent?: (event: ActionEvent) => void
  onPong?: (rttMs: number) => void
  onClose?: (code: number, reason: string) => void
  onError?: (message: string) => void
}

export class NetdeckBridgeClient {
  private baseUrl: string
  private token: string = ''
  private wsPath: string = '/ws/telemetry'
  private fetchImpl: typeof fetch
  private wsImpl: typeof WebSocket | undefined

  constructor(options?: {
    baseUrl?: string
    token?: string
    fetchImpl?: typeof fetch
    wsImpl?: typeof WebSocket
  }) {
    this.baseUrl = normalizeBaseUrl(options?.baseUrl ?? DEFAULT_BRIDGE_URL)
    this.token = options?.token ?? ''
    this.fetchImpl = options?.fetchImpl ?? globalThis.fetch.bind(globalThis)
    this.wsImpl = options?.wsImpl ?? (typeof WebSocket !== 'undefined' ? WebSocket : undefined)
  }

  public setBaseUrl(url: string): void {
    this.baseUrl = normalizeBaseUrl(url)
  }

  public getBaseUrl(): string {
    return this.baseUrl
  }

  public setToken(token: string): void {
    this.token = token.trim()
  }

  public getToken(): string {
    return this.token
  }

  private async requestJson<T>(
    path: string,
    init?: RequestInit & { auth?: boolean },
  ): Promise<T> {
    const headers = new Headers(init?.headers)
    if (!headers.has('Content-Type') && init?.body) {
      headers.set('Content-Type', 'application/json')
    }
    if (init?.auth !== false && this.token) {
      headers.set('Authorization', `Bearer ${this.token}`)
    }

    const res = await this.fetchImpl(`${this.baseUrl}${path}`, {
      ...init,
      headers,
    })

    let body: Record<string, unknown> = {}
    try {
      body = (await res.json()) as Record<string, unknown>
    } catch {
      body = {}
    }

    if (!res.ok) {
      const errObj =
        typeof body.error === 'object' && body.error !== null
          ? (body.error as Record<string, unknown>)
          : body
      throw new BridgeRequestError({
        status: res.status,
        code: String(errObj.code ?? body.code ?? `http_${res.status}`),
        message: String(errObj.message ?? body.message ?? `Bridge request failed (${res.status})`),
        confirm_token: typeof body.confirm_token === 'string' ? body.confirm_token : undefined,
        retry_after_ms: typeof body.retry_after_ms === 'number' ? body.retry_after_ms : undefined,
        ram_budget: body.ram_budget ? normalizeRamBudget(body.ram_budget) : undefined,
      })
    }

    return body as T
  }

  public async checkHealth(): Promise<HealthResponse> {
    const raw = await this.requestJson<Record<string, unknown>>('/api/v1/health', {
      method: 'GET',
      auth: false,
    })
    if (typeof raw.ws_path === 'string' && raw.ws_path.length > 0) {
      this.wsPath = raw.ws_path
    }
    return {
      status: String(raw.status ?? (raw.ok ? 'ok' : 'unknown')),
      service: typeof raw.service === 'string' ? raw.service : 'netdeck-bridge',
      version: String(raw.version ?? '0.1.0'),
      mode: raw.mode === 'live' ? 'live' : 'demo',
      pair_required: Boolean(raw.pair_required ?? raw.pairing_required ?? true),
      demo_pair_code: typeof raw.demo_pair_code === 'string' ? raw.demo_pair_code : undefined,
      devices_count: typeof raw.devices_count === 'number' ? raw.devices_count : undefined,
      ws_path: this.wsPath,
    }
  }

  public async claimPairing(code: string, clientName: string = 'NetSight WebSpatial'): Promise<PairClaimResponse> {
    const res = await this.requestJson<PairClaimResponse>('/api/v1/pair/claim', {
      method: 'POST',
      auth: false,
      body: JSON.stringify({
        code: code.trim(),
        client_name: clientName,
        platform: 'webspatial',
      }),
    })
    if (res.token) {
      this.token = res.token
    }
    return res
  }

  public async fetchDevices(): Promise<DevicesResponse> {
    const raw = await this.requestJson<Record<string, unknown>>('/api/v1/devices', {
      method: 'GET',
    })
    const rawDevices = Array.isArray(raw.devices) ? raw.devices : []
    return {
      mode: raw.mode === 'live' ? 'live' : 'demo',
      timestamp: typeof raw.timestamp === 'string' ? raw.timestamp : new Date().toISOString(),
      ram_budget: normalizeRamBudget(raw.ram_budget ?? raw.ram),
      devices: rawDevices
        .filter((d): d is Record<string, unknown> => typeof d === 'object' && d !== null)
        .map((d, i) => normalizeDevice(d, i)),
    }
  }

  public async requestConfirmToken(deviceId: string, actionId: string): Promise<ConfirmActionResponse> {
    return this.requestJson<ConfirmActionResponse>('/api/v1/actions/confirm', {
      method: 'POST',
      body: JSON.stringify({
        device_id: deviceId,
        action_id: actionId,
      }),
    })
  }

  public async executeAction(
    deviceId: string,
    actionId: string,
    confirmToken?: string,
  ): Promise<ExecuteActionResponse> {
    const payload: Record<string, unknown> = {
      device_id: deviceId,
      action_id: actionId,
    }
    if (confirmToken) {
      payload.confirm_token = confirmToken
    }
    const raw = await this.requestJson<Record<string, unknown>>('/api/v1/actions/execute', {
      method: 'POST',
      body: JSON.stringify(payload),
    })
    return {
      execution_id: String(raw.execution_id ?? ''),
      ok: Boolean(raw.ok ?? true),
      device_id: String(raw.device_id ?? deviceId),
      action_id: String(raw.action_id ?? actionId),
      label: String(raw.label ?? actionId),
      tier: (Number(raw.tier ?? 1) === 3 ? 3 : Number(raw.tier ?? 1) === 2 ? 2 : 1) as 1 | 2 | 3,
      ram_cost: Number(raw.ram_cost ?? 0),
      ram_budget: normalizeRamBudget(raw.ram_budget ?? raw.ram),
      cooldown_until: typeof raw.cooldown_until === 'string' ? raw.cooldown_until : undefined,
      output: String(raw.output ?? raw.message ?? 'Action executed'),
      device_state:
        typeof raw.device_state === 'object' && raw.device_state !== null
          ? (raw.device_state as DeviceNode['state'])
          : undefined,
      timestamp: typeof raw.timestamp === 'string' ? raw.timestamp : new Date().toISOString(),
    }
  }

  public getStreamUrl(device: DeviceNode): string {
    return buildAuthedMediaUrl(this.baseUrl, device.stream_url || `/stream/${device.id}.mjpeg`, this.token)
  }

  public getSnapshotUrl(device: DeviceNode): string {
    return buildAuthedMediaUrl(
      this.baseUrl,
      device.snapshot_url || `/api/v1/devices/${device.id}/snapshot.jpg`,
      this.token,
    )
  }

  public connectTelemetry(handlers: TelemetrySocketHandlers): () => void {
    if (!this.wsImpl) {
      handlers.onError?.('WebSocket API unavailable in current environment')
      return () => {}
    }

    const url = buildWsUrl(this.baseUrl, this.wsPath, this.token)
    const ws = new this.wsImpl(url)
    let pingSentAt = 0
    let pingInterval: ReturnType<typeof setInterval> | null = null
    let closedByCaller = false

    ws.onopen = () => {
      handlers.onOpen?.()
      pingInterval = setInterval(() => {
        if (ws.readyState === ws.OPEN) {
          pingSentAt = Date.now()
          ws.send(JSON.stringify({ type: 'ping' }))
        }
      }, 8000)
    }

    ws.onmessage = (evt: MessageEvent) => {
      try {
        const envelope = JSON.parse(String(evt.data)) as TelemetryEnvelope & Record<string, unknown>
        if (envelope.type === 'pong') {
          if (pingSentAt > 0) {
            handlers.onPong?.(Math.max(1, Date.now() - pingSentAt))
          }
          return
        }
        if (envelope.type === 'error') {
          const payload = envelope.payload as { message?: string } | undefined
          handlers.onError?.(payload?.message ?? 'Bridge stream error')
          return
        }
        if (envelope.type === 'action_event' && envelope.payload) {
          handlers.onActionEvent?.(envelope.payload as ActionEvent)
          return
        }

        // Handle telemetry envelope (both payload-wrapped #14 and flat fallback)
        const data = (
          envelope.payload && typeof envelope.payload === 'object' ? envelope.payload : envelope
        ) as Record<string, unknown>
        const rawDevices = Array.isArray(data.devices) ? data.devices : []
        const recentEvents = Array.isArray(data.recent_events)
          ? (data.recent_events as ActionEvent[])
          : undefined

        handlers.onTelemetry({
          mode: data.mode === 'live' ? 'live' : 'demo',
          host: normalizeHostTelemetry(data.host),
          ram_budget: normalizeRamBudget(data.ram_budget ?? data.ram),
          devices: rawDevices
            .filter((d): d is Record<string, unknown> => typeof d === 'object' && d !== null)
            .map((d, i) => normalizeDevice(d, i)),
          recent_events: recentEvents,
        })
      } catch {
        handlers.onError?.('Malformed telemetry frame from bridge')
      }
    }

    ws.onerror = () => {
      if (!closedByCaller) {
        handlers.onError?.('WebSocket transport error')
      }
    }

    ws.onclose = (evt: CloseEvent) => {
      if (pingInterval) {
        clearInterval(pingInterval)
        pingInterval = null
      }
      if (!closedByCaller) {
        handlers.onClose?.(evt.code, evt.reason)
      }
    }

    return () => {
      closedByCaller = true
      if (pingInterval) {
        clearInterval(pingInterval)
        pingInterval = null
      }
      if (ws.readyState === ws.OPEN || ws.readyState === ws.CONNECTING) {
        ws.close(1000, 'client_disconnect')
      }
    }
  }
}
