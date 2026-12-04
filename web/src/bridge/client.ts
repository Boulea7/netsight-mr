import type {
  ActionEvent,
  AnchorsResponse,
  BridgeErrorDetail,
  ComputeProtocol,
  ConfirmActionResponse,
  DeviceKind,
  DeviceNode,
  DevicesResponse,
  DeviceStateUpdate,
  DeviceStatus,
  DiscoveryScanResponse,
  ExecuteActionResponse,
  HealthResponse,
  HostTelemetry,
  HubsStatusResponse,
  OnboardingStatus,
  PairSessionResponse,
  RamBudget,
  SignalAction,
  SmartTVProtocol,
  SpatialAnchor,
  TelemetryEnvelope,
  TelemetryPayload,
} from '../protocol/types'
import { createInitialRamBudget } from '../engine/ram'

export const DEFAULT_BRIDGE_URL = 'http://127.0.0.1:9477'

export const STORAGE_BRIDGE_URL_KEY = 'netsight_bridge_url'
export const STORAGE_BRIDGE_TOKEN_KEY = 'netsight_bridge_token'

/** Exponential backoff sequence for WebSocket reconnects: 1s -> 2s -> 4s -> 8s -> 15s */
export const RECONNECT_BACKOFF_MS = [1000, 2000, 4000, 8000, 15000] as const

const FALLBACK_SPATIAL_SLOTS = [
  { xPct: 48, yPct: 52, depthM: 1.5, zone: 'CENTER-ARC' },
  { xPct: 24, yPct: 24, depthM: 2.1, zone: 'NORTH-WEST' },
  { xPct: 50, yPct: 20, depthM: 2.3, zone: 'NORTH-CORE' },
  { xPct: 24, yPct: 78, depthM: 1.3, zone: 'SOUTH-WEST' },
  { xPct: 74, yPct: 28, depthM: 2.0, zone: 'NORTH-EAST' },
  { xPct: 74, yPct: 74, depthM: 1.7, zone: 'SOUTH-EAST' },
  { xPct: 38, yPct: 34, depthM: 1.8, zone: 'MID-ARC-A' },
  { xPct: 62, yPct: 62, depthM: 1.6, zone: 'MID-ARC-B' },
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

export function loadStoredBridgeSession(): { baseUrl: string; token: string } {
  try {
    const savedUrl = globalThis.localStorage?.getItem(STORAGE_BRIDGE_URL_KEY)
    const savedToken = globalThis.localStorage?.getItem(STORAGE_BRIDGE_TOKEN_KEY)
    return {
      baseUrl: savedUrl ? normalizeBaseUrl(savedUrl) : DEFAULT_BRIDGE_URL,
      token: savedToken ? savedToken.trim() : '',
    }
  } catch {
    return { baseUrl: DEFAULT_BRIDGE_URL, token: '' }
  }
}

export function saveStoredBridgeSession(baseUrl: string, token: string): void {
  try {
    globalThis.localStorage?.setItem(STORAGE_BRIDGE_URL_KEY, normalizeBaseUrl(baseUrl))
    if (token.trim()) {
      globalThis.localStorage?.setItem(STORAGE_BRIDGE_TOKEN_KEY, token.trim())
    } else {
      globalThis.localStorage?.removeItem(STORAGE_BRIDGE_TOKEN_KEY)
    }
  } catch {
    // Ignore storage unavailability
  }
}

export function clearStoredBridgeSession(): void {
  try {
    globalThis.localStorage?.removeItem(STORAGE_BRIDGE_TOKEN_KEY)
  } catch {
    // Ignore storage unavailability
  }
}

// T25/M10: long-lived pairing tokens must never be embedded in URL query
// strings (they leak via logs, history and Referer). These builders only
// normalize the URL; callers authenticate HTTP requests with the
// Authorization: Bearer header. Browser WebSocket/MJPEG endpoints that cannot
// set headers must use the short-lived one-time ticket contract owned by
// bridge task T13 instead of `?token=`. The token parameter is kept for
// call-site compatibility but is intentionally not appended to the URL.
export function buildWsUrl(baseUrl: string, wsPath: string, _token?: string): string {
  const cleanBase = normalizeBaseUrl(baseUrl)
  const wsBase = cleanBase.replace(/^http:\/\//i, 'ws://').replace(/^https:\/\//i, 'wss://')
  const normalizedPath = wsPath.startsWith('/') ? wsPath : `/${wsPath}`
  return `${wsBase}${normalizedPath}`
}

export function buildAuthedMediaUrl(baseUrl: string, pathOrUrl: string, _token?: string): string {
  const trimmed = pathOrUrl.trim()
  if (!trimmed) return ''
  const cleanBase = normalizeBaseUrl(baseUrl)
  return /^https?:\/\//i.test(trimmed)
    ? trimmed
    : `${cleanBase}${trimmed.startsWith('/') ? trimmed : `/${trimmed}`}`
}

export function isGazeDropEligible(device: Pick<DeviceNode, 'kind' | 'protocol' | 'protocols' | 'subtitle' | 'ip' | 'host'>): boolean {
  if (device.kind === 'workstation' || device.kind === 'compute') {
    return true
  }
  const combined = `${device.protocol ?? ''} ${(device.protocols ?? []).join(' ')} ${device.subtitle ?? ''}`.toLowerCase()
  return (
    combined.includes('gazedrop') ||
    combined.includes('ssh') ||
    combined.includes('adb') ||
    combined.includes('mac')
  )
}

export function buildGazeDropBeamUrl(
  device: Pick<DeviceNode, 'id' | 'ip' | 'host' | 'name' | 'kind'>,
): string {
  const host = (device.ip || device.host || '').trim()
  return `gazedrop://beam?peer=${encodeURIComponent(device.id)}&host=${encodeURIComponent(host)}&name=${encodeURIComponent(device.name)}&kind=${encodeURIComponent(device.kind)}`
}

function normalizeKind(rawKind: unknown): DeviceKind {
  const k = String(rawKind ?? '').toLowerCase()
  if (k === 'workstation' || k === 'desktop' || k === 'mac') return 'workstation'
  if (k === 'media' || k === 'media_console' || k === 'console') return 'media'
  if (k === 'tv' || k === 'smart_tv') return 'tv'
  if (k === 'speaker' || k === 'audio') return 'speaker'
  if (k === 'smart_node' || k === 'lighting' || k === 'light' || k === 'switch') return 'smart_node'
  if (k === 'camera' || k === 'security_feed' || k === 'onvif') return 'camera'
  if (k === 'hub' || k === 'bridge' || k === 'gateway') return 'hub'
  if (k === 'compute' || k === 'server' || k === 'ssh' || k === 'adb') return 'compute'
  return 'smart_node'
}

function normalizeStatus(rawStatus: unknown): DeviceStatus {
  const s = String(rawStatus ?? 'online').toLowerCase()
  if (
    s === 'online' ||
    s === 'offline' ||
    s === 'pairing_required' ||
    s === 'configured' ||
    s === 'dimmed' ||
    s === 'isolated' ||
    s === 'alert'
  ) {
    return s
  }
  return 'online'
}

function normalizeOnboardingStatus(raw: unknown, fallbackStatus: DeviceStatus): OnboardingStatus {
  const s = String(raw ?? '').toUpperCase()
  if (s === 'LIVE_READY' || s === 'PAIRING_REQUIRED' || s === 'CONFIGURED') {
    return s
  }
  if (fallbackStatus === 'pairing_required') return 'PAIRING_REQUIRED'
  if (fallbackStatus === 'configured') return 'CONFIGURED'
  return 'LIVE_READY'
}

export function normalizeAnchor(raw: unknown): SpatialAnchor | null {
  if (!raw || typeof raw !== 'object') return null
  const obj = raw as Record<string, unknown>
  const deviceId = String(obj.device_id ?? '')
  if (!deviceId) return null
  return {
    device_id: deviceId,
    world_anchor_uuid: String(obj.world_anchor_uuid ?? ''),
    label: String(obj.label ?? deviceId),
    kind: String(obj.kind ?? 'smart_node'),
    world_x: Number(obj.world_x ?? 0),
    world_y: Number(obj.world_y ?? 0),
    world_z: Number(obj.world_z ?? -1.5),
    qx: typeof obj.qx === 'number' ? obj.qx : 0,
    qy: typeof obj.qy === 'number' ? obj.qy : 0,
    qz: typeof obj.qz === 'number' ? obj.qz : 0,
    qw: typeof obj.qw === 'number' ? obj.qw : 1,
    viewport_x: typeof obj.viewport_x === 'number' ? obj.viewport_x : undefined,
    viewport_y: typeof obj.viewport_y === 'number' ? obj.viewport_y : undefined,
    room_id: typeof obj.room_id === 'string' && obj.room_id ? obj.room_id : undefined,
    updated_at: typeof obj.updated_at === 'string' ? obj.updated_at : undefined,
  }
}

function normalizeViewportCoord(val: number | undefined, fallback: number): number {
  if (typeof val !== 'number' || !Number.isFinite(val)) return fallback
  const pct = val > 0 && val <= 1 ? val * 100 : val
  return Math.max(12, Math.min(88, pct))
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
  const requiresConfirm = Boolean(raw.requires_confirm ?? tier === 3)
  const rawHold = Number(raw.hold_ms)
  const holdMs = Number.isFinite(rawHold) && rawHold > 0 ? rawHold : requiresConfirm ? 1500 : 0

  return {
    id: String(raw.id ?? ''),
    label: String(raw.label ?? raw.id ?? 'Action'),
    description: String(raw.description ?? ''),
    tier,
    tier_label: tierLabel,
    ram_cost: Number(raw.ram_cost ?? (tier === 3 ? 6 : tier === 2 ? 4 : 2)),
    cooldown_sec: Number(raw.cooldown_sec ?? Number(raw.cooldown_ms ?? 5000) / 1000),
    cooldown_remaining_ms: Math.max(0, Number(raw.cooldown_remaining_ms ?? 0)),
    requires_confirm: requiresConfirm,
    hold_ms: holdMs,
    handler: typeof raw.handler === 'string' ? raw.handler : undefined,
  }
}

export function normalizeDevice(raw: Record<string, unknown>, index: number): DeviceNode {
  const id = String(raw.id ?? `node-${index}`)
  const status = normalizeStatus(raw.status)
  const onboardingStatus = normalizeOnboardingStatus(raw.onboarding_status, status)
  const anchor = normalizeAnchor(raw.anchor)
  const fallbackSlot = FALLBACK_SPATIAL_SLOTS[index % FALLBACK_SPATIAL_SLOTS.length]

  const depthFromAnchor = anchor
    ? Math.max(0.5, Math.hypot(anchor.world_x, anchor.world_y, anchor.world_z))
    : fallbackSlot.depthM

  const protocol = String(raw.protocol ?? '').trim()
  const protocols = Array.isArray(raw.protocols)
    ? raw.protocols.map((p) => String(p)).filter(Boolean)
    : protocol
      ? [protocol]
      : []

  const hasVideo = Boolean(raw.has_video)
  const rawStreamUrl = typeof raw.stream_url === 'string' ? raw.stream_url.trim() : ''
  const rawSnapshotUrl = typeof raw.snapshot_url === 'string' ? raw.snapshot_url.trim() : ''
  const rtspUrl = typeof raw.rtsp_url === 'string' && raw.rtsp_url.trim() ? raw.rtsp_url.trim() : undefined
  const hlsUrl = typeof raw.hls_url === 'string' && raw.hls_url.trim() ? raw.hls_url.trim() : undefined
  const whepUrl = typeof raw.whep_url === 'string' && raw.whep_url.trim() ? raw.whep_url.trim() : undefined

  const rawActions = Array.isArray(raw.actions) ? raw.actions : []
  const openPorts = Array.isArray(raw.open_ports)
    ? raw.open_ports.map((p) => Number(p)).filter((n) => Number.isFinite(n))
    : undefined
  const sources = Array.isArray(raw.sources)
    ? raw.sources.map((s) => String(s)).filter(Boolean)
    : undefined

  const zone =
    anchor?.room_id ||
    (typeof raw.area === 'string' && raw.area.trim()) ||
    (protocol ? protocol.toUpperCase() : fallbackSlot.zone)

  return {
    id,
    name: String(raw.name ?? id),
    kind: normalizeKind(raw.kind ?? raw.category),
    subtitle: String(raw.subtitle ?? raw.summary ?? protocol ?? 'LAN Device'),
    status,
    onboarding_status: onboardingStatus,
    pairing_hint: typeof raw.pairing_hint === 'string' && raw.pairing_hint.trim() ? raw.pairing_hint.trim() : undefined,
    protocol: protocol || protocols[0] || 'lan',
    protocols,
    host: typeof raw.host === 'string' && raw.host.trim() ? raw.host.trim() : undefined,
    ip: typeof raw.ip === 'string' && raw.ip.trim() ? raw.ip.trim() : undefined,
    port: typeof raw.port === 'number' && raw.port > 0 ? raw.port : undefined,
    open_ports: openPorts,
    mac: typeof raw.mac === 'string' && raw.mac.trim() ? raw.mac.trim() : undefined,
    vendor: typeof raw.vendor === 'string' && raw.vendor.trim() ? raw.vendor.trim() : undefined,
    model: typeof raw.model === 'string' && raw.model.trim() ? raw.model.trim() : undefined,
    manufacturer:
      typeof raw.manufacturer === 'string' && raw.manufacturer.trim() ? raw.manufacturer.trim() : undefined,
    area: typeof raw.area === 'string' && raw.area.trim() ? raw.area.trim() : undefined,
    signal_strength: Number.isFinite(Number(raw.signal_strength ?? raw.signal_dbm))
      ? Number(raw.signal_strength ?? raw.signal_dbm)
      : 0,
    latency_ms: Number.isFinite(Number(raw.latency_ms)) ? Number(raw.latency_ms) : 0,
    has_video: hasVideo,
    stream_url: hasVideo ? rawStreamUrl : '',
    snapshot_url: hasVideo ? rawSnapshotUrl : '',
    rtsp_url: rtspUrl,
    hls_url: hlsUrl,
    whep_url: whepUrl,
    sources,
    state: (typeof raw.state === 'object' && raw.state !== null ? raw.state : {}) as DeviceNode['state'],
    metrics: (typeof raw.metrics === 'object' && raw.metrics !== null ? raw.metrics : {}) as DeviceNode['metrics'],
    actions: rawActions
      .filter((a): a is Record<string, unknown> => typeof a === 'object' && a !== null)
      .map(normalizeAction),
    anchor,
    discovered_at: typeof raw.discovered_at === 'string' ? raw.discovered_at : undefined,
    last_seen_at: typeof raw.last_seen_at === 'string' ? raw.last_seen_at : undefined,
    spatial: {
      xPct: normalizeViewportCoord(anchor?.viewport_x, fallbackSlot.xPct),
      yPct: normalizeViewportCoord(anchor?.viewport_y, fallbackSlot.yPct),
      depthM: Number(depthFromAnchor.toFixed(2)),
      zone,
    },
  }
}

export function applyAnchorToDevice(device: DeviceNode, anchor: SpatialAnchor | null): DeviceNode {
  if (!anchor) {
    return { ...device, anchor: null }
  }
  const depthM = Math.max(0.5, Math.hypot(anchor.world_x, anchor.world_y, anchor.world_z))
  return {
    ...device,
    anchor,
    spatial: {
      xPct: normalizeViewportCoord(anchor.viewport_x, device.spatial.xPct),
      yPct: normalizeViewportCoord(anchor.viewport_y, device.spatial.yPct),
      depthM: Number(depthM.toFixed(2)),
      zone: anchor.room_id || device.spatial.zone,
    },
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

export function normalizeHostTelemetry(raw: unknown): HostTelemetry | null {
  if (!raw || typeof raw !== 'object') return null
  const obj = raw as Record<string, unknown>

  const gpuAvailable =
    typeof obj.gpu_available === 'boolean'
      ? obj.gpu_available
      : typeof obj.gpu_percent === 'number' && Number.isFinite(obj.gpu_percent)
  const gpuPercent =
    gpuAvailable && typeof obj.gpu_percent === 'number' && Number.isFinite(obj.gpu_percent)
      ? obj.gpu_percent
      : null

  const rawThermal = obj.thermal_c ?? obj.temp_c
  const thermalAvailable =
    typeof obj.thermal_available === 'boolean'
      ? obj.thermal_available
      : typeof rawThermal === 'number' && Number.isFinite(rawThermal)
  const thermalC =
    thermalAvailable && typeof rawThermal === 'number' && Number.isFinite(rawThermal)
      ? rawThermal
      : null

  const thermalState =
    obj.thermal_state === 'throttled' ||
    obj.thermal_state === 'warm' ||
    obj.thermal_state === 'nominal' ||
    obj.thermal_state === 'unknown'
      ? obj.thermal_state
      : thermalC === null
        ? 'unknown'
        : thermalC > 75
          ? 'throttled'
          : thermalC > 62
            ? 'warm'
            : 'nominal'

  const volumePercent =
    typeof obj.volume_percent === 'number' && Number.isFinite(obj.volume_percent)
      ? obj.volume_percent
      : null

  const displayBrightness =
    typeof obj.display_brightness === 'number' && Number.isFinite(obj.display_brightness)
      ? obj.display_brightness
      : null

  return {
    hostname: String(obj.hostname ?? ''),
    model: String(obj.model ?? ''),
    os: String(obj.os ?? ''),
    cpu_percent: Number(obj.cpu_percent ?? obj.cpu_pct ?? 0),
    load_avg_1m: Number(obj.load_avg_1m ?? 0),
    ram_percent: Number(obj.ram_percent ?? obj.mem_pct ?? 0),
    ram_used_gb: Number(obj.ram_used_gb ?? 0),
    ram_total_gb: Number(obj.ram_total_gb ?? 0),
    gpu_percent: gpuPercent,
    gpu_available: gpuAvailable,
    thermal_c: thermalC,
    thermal_available: thermalAvailable,
    thermal_state: thermalState,
    active_app: String(obj.active_app ?? ''),
    active_track: String(obj.active_track ?? ''),
    media_playing: Boolean(obj.media_playing ?? false),
    volume_percent: volumePercent,
    muted: Boolean(obj.muted ?? false),
    display_brightness: displayBrightness,
    displays: Array.isArray(obj.displays) ? (obj.displays as HostTelemetry['displays']) : [],
    uptime_sec: Number(obj.uptime_sec ?? 0),
  }
}

export interface TelemetrySocketHandlers {
  onOpen?: () => void
  onTelemetry: (payload: TelemetryPayload) => void
  onActionEvent?: (event: ActionEvent) => void
  onDiscoveryUpdate?: (update: DiscoveryScanResponse) => void
  onDeviceState?: (update: DeviceStateUpdate) => void
  onPong?: (rttMs: number) => void
  onReconnecting?: (attempt: number, delayMs: number) => void
  onClose?: (code: number, reason: string) => void
  onError?: (message: string) => void
  /** Enable exponential-backoff reconnect (1s -> 2s -> 4s -> 8s -> 15s). Default: true */
  autoReconnect?: boolean
}

export class NetdeckBridgeClient {
  private baseUrl: string
  private token: string = ''
  private wsPath: string = '/ws/telemetry'
  private discoveryPath: string = '/api/v1/discovery/scan'
  private fetchImpl: typeof fetch
  private wsImpl: typeof WebSocket | undefined

  constructor(options?: {
    baseUrl?: string
    token?: string
    fetchImpl?: typeof fetch
    wsImpl?: typeof WebSocket
  }) {
    this.baseUrl = normalizeBaseUrl(options?.baseUrl ?? DEFAULT_BRIDGE_URL)
    this.token = options?.token?.trim() ?? ''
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

  public hasToken(): boolean {
    return this.token.length > 0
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

  // ---- Stage 1: Health & Pairing ----

  public async checkHealth(): Promise<HealthResponse> {
    const raw = await this.requestJson<Record<string, unknown>>('/api/v1/health', {
      method: 'GET',
      auth: false,
    })
    if (typeof raw.ws_path === 'string' && raw.ws_path.length > 0) {
      this.wsPath = raw.ws_path
    }
    if (typeof raw.discovery_path === 'string' && raw.discovery_path.length > 0) {
      this.discoveryPath = raw.discovery_path
    }
    return {
      status: String(raw.status ?? (raw.ok ? 'ok' : 'unknown')),
      ok: Boolean(raw.ok ?? raw.status === 'ok'),
      service: typeof raw.service === 'string' ? raw.service : 'netdeck-bridge',
      version: String(raw.version ?? '0.2.0'),
      mode: 'live',
      pair_required: Boolean(raw.pair_required ?? true),
      auto_pair_available: Boolean(raw.auto_pair_available ?? false),
      bridge_id: typeof raw.bridge_id === 'string' ? raw.bridge_id : undefined,
      hostname: typeof raw.hostname === 'string' ? raw.hostname : undefined,
      devices_count: Number(raw.devices_count ?? 0),
      live_ready_count: Number(raw.live_ready_count ?? 0),
      pairing_required_count: Number(raw.pairing_required_count ?? 0),
      ws_path: this.wsPath,
      discovery_path: this.discoveryPath,
    }
  }

  public async autoPair(clientName: string = 'NetSight WebSpatial'): Promise<PairSessionResponse> {
    const res = await this.requestJson<PairSessionResponse>('/api/v1/pair/auto', {
      method: 'POST',
      auth: false,
      body: JSON.stringify({
        client_name: clientName,
        platform: 'webspatial',
      }),
    })
    if (res.token) {
      this.token = res.token.trim()
    }
    return res
  }

  public async claimPairing(
    code: string,
    clientName: string = 'NetSight WebSpatial',
  ): Promise<PairSessionResponse> {
    const res = await this.requestJson<PairSessionResponse>('/api/v1/pair/claim', {
      method: 'POST',
      auth: false,
      body: JSON.stringify({
        code: code.trim(),
        client_name: clientName,
        platform: 'webspatial',
      }),
    })
    if (res.token) {
      this.token = res.token.trim()
    }
    return res
  }

  // ---- Stage 0: Discovery & Devices ----

  public async scanDiscovery(options?: {
    method?: 'GET' | 'POST'
    refresh?: boolean
    timeout_ms?: number
    probe_ports?: boolean
  }): Promise<DiscoveryScanResponse> {
    const method = options?.method ?? 'POST'
    let raw: Record<string, unknown>
    if (method === 'GET') {
      const qs = options?.refresh ? '?refresh=true' : ''
      raw = await this.requestJson<Record<string, unknown>>(`${this.discoveryPath}${qs}`, {
        method: 'GET',
      })
    } else {
      raw = await this.requestJson<Record<string, unknown>>(this.discoveryPath, {
        method: 'POST',
        body: JSON.stringify({
          timeout_ms: options?.timeout_ms ?? 3500,
          probe_ports: options?.probe_ports ?? true,
        }),
      })
    }
    return this.normalizeDiscoveryResponse(raw)
  }

  private normalizeDiscoveryResponse(raw: Record<string, unknown>): DiscoveryScanResponse {
    const rawDevices = Array.isArray(raw.devices) ? raw.devices : []
    const devices = rawDevices
      .filter((d): d is Record<string, unknown> => typeof d === 'object' && d !== null)
      .map((d, i) => normalizeDevice(d, i))
    const countsObj =
      typeof raw.counts === 'object' && raw.counts !== null
        ? (raw.counts as Record<string, unknown>)
        : {}
    return {
      ok: Boolean(raw.ok ?? true),
      scan_id: String(raw.scan_id ?? ''),
      scanning: Boolean(raw.scanning ?? false),
      scanned_at: typeof raw.scanned_at === 'string' ? raw.scanned_at : new Date().toISOString(),
      duration_ms: Number(raw.duration_ms ?? 0),
      counts: {
        total: Number(countsObj.total ?? devices.length),
        live_ready: Number(
          countsObj.live_ready ??
            devices.filter((d) => d.onboarding_status === 'LIVE_READY').length,
        ),
        pairing_required: Number(
          countsObj.pairing_required ??
            devices.filter((d) => d.onboarding_status === 'PAIRING_REQUIRED').length,
        ),
        configured: Number(
          countsObj.configured ??
            devices.filter((d) => d.onboarding_status === 'CONFIGURED').length,
        ),
      },
      devices,
    }
  }

  public async fetchDevices(): Promise<DevicesResponse> {
    const raw = await this.requestJson<Record<string, unknown>>('/api/v1/devices', {
      method: 'GET',
    })
    const rawDevices = Array.isArray(raw.devices) ? raw.devices : []
    return {
      mode: 'live',
      timestamp: typeof raw.timestamp === 'string' ? raw.timestamp : new Date().toISOString(),
      ram_budget: normalizeRamBudget(raw.ram_budget ?? raw.ram),
      devices: rawDevices
        .filter((d): d is Record<string, unknown> => typeof d === 'object' && d !== null)
        .map((d, i) => normalizeDevice(d, i)),
    }
  }

  // ---- Stage 2: Protocol Hubs ----

  public async fetchHubs(): Promise<HubsStatusResponse> {
    const raw = await this.requestJson<Record<string, unknown>>('/api/v1/hubs', {
      method: 'GET',
    })
    const ha =
      typeof raw.home_assistant === 'object' && raw.home_assistant !== null
        ? (raw.home_assistant as HubsStatusResponse['home_assistant'])
        : { configured: false, connected: false }
    const matter =
      typeof raw.matter === 'object' && raw.matter !== null
        ? (raw.matter as HubsStatusResponse['matter'])
        : { configured: false, connected: false }
    return {
      home_assistant: ha,
      matter,
      miio_devices: Array.isArray(raw.miio_devices)
        ? (raw.miio_devices as HubsStatusResponse['miio_devices'])
        : [],
      onvif_cameras: Array.isArray(raw.onvif_cameras)
        ? (raw.onvif_cameras as HubsStatusResponse['onvif_cameras'])
        : [],
      smart_tvs: Array.isArray(raw.smart_tvs)
        ? (raw.smart_tvs as HubsStatusResponse['smart_tvs'])
        : [],
      compute_hosts: Array.isArray(raw.compute_hosts)
        ? (raw.compute_hosts as HubsStatusResponse['compute_hosts'])
        : [],
    }
  }

  public async saveHomeAssistant(input: { url: string; token: string }): Promise<Record<string, unknown>> {
    return this.requestJson<Record<string, unknown>>('/api/v1/hubs/home-assistant', {
      method: 'POST',
      body: JSON.stringify({ url: input.url.trim(), token: input.token.trim() }),
    })
  }

  public async deleteHomeAssistant(): Promise<Record<string, unknown>> {
    return this.requestJson<Record<string, unknown>>('/api/v1/hubs/home-assistant', {
      method: 'DELETE',
    })
  }

  public async saveMatter(input: { ws_url: string }): Promise<Record<string, unknown>> {
    return this.requestJson<Record<string, unknown>>('/api/v1/hubs/matter', {
      method: 'POST',
      body: JSON.stringify({ ws_url: input.ws_url.trim() }),
    })
  }

  public async deleteMatter(): Promise<Record<string, unknown>> {
    return this.requestJson<Record<string, unknown>>('/api/v1/hubs/matter', {
      method: 'DELETE',
    })
  }

  public async saveMiIO(input: {
    id?: string
    name: string
    ip: string
    token: string
    model?: string
  }): Promise<Record<string, unknown>> {
    return this.requestJson<Record<string, unknown>>('/api/v1/hubs/miio', {
      method: 'POST',
      body: JSON.stringify({
        ...(input.id ? { id: input.id } : {}),
        name: input.name.trim(),
        ip: input.ip.trim(),
        token: input.token.trim(),
        ...(input.model?.trim() ? { model: input.model.trim() } : {}),
      }),
    })
  }

  public async deleteMiIO(id: string): Promise<Record<string, unknown>> {
    return this.requestJson<Record<string, unknown>>(`/api/v1/hubs/miio/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    })
  }

  public async saveONVIF(input: {
    id?: string
    name: string
    host: string
    port?: number
    xaddr?: string
    username?: string
    password?: string
    rtsp_url?: string
  }): Promise<Record<string, unknown>> {
    return this.requestJson<Record<string, unknown>>('/api/v1/hubs/onvif', {
      method: 'POST',
      body: JSON.stringify({
        ...(input.id ? { id: input.id } : {}),
        name: input.name.trim(),
        host: input.host.trim(),
        ...(input.port ? { port: input.port } : {}),
        ...(input.xaddr?.trim() ? { xaddr: input.xaddr.trim() } : {}),
        ...(input.username?.trim() ? { username: input.username.trim() } : {}),
        ...(input.password ? { password: input.password } : {}),
        ...(input.rtsp_url?.trim() ? { rtsp_url: input.rtsp_url.trim() } : {}),
      }),
    })
  }

  public async deleteONVIF(id: string): Promise<Record<string, unknown>> {
    return this.requestJson<Record<string, unknown>>(`/api/v1/hubs/onvif/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    })
  }

  public async saveSmartTV(input: {
    id?: string
    name: string
    protocol: SmartTVProtocol
    host: string
    port?: number
    client_key?: string
    token?: string
  }): Promise<Record<string, unknown>> {
    return this.requestJson<Record<string, unknown>>('/api/v1/hubs/tv', {
      method: 'POST',
      body: JSON.stringify({
        ...(input.id ? { id: input.id } : {}),
        name: input.name.trim(),
        protocol: input.protocol,
        host: input.host.trim(),
        ...(input.port ? { port: input.port } : {}),
        ...(input.client_key?.trim() ? { client_key: input.client_key.trim() } : {}),
        ...(input.token?.trim() ? { token: input.token.trim() } : {}),
      }),
    })
  }

  public async deleteSmartTV(id: string): Promise<Record<string, unknown>> {
    return this.requestJson<Record<string, unknown>>(`/api/v1/hubs/tv/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    })
  }

  public async saveComputeHost(input: {
    id?: string
    name: string
    protocol: ComputeProtocol
    host: string
    port?: number
    user?: string
    mac?: string
  }): Promise<Record<string, unknown>> {
    return this.requestJson<Record<string, unknown>>('/api/v1/hubs/compute', {
      method: 'POST',
      body: JSON.stringify({
        ...(input.id ? { id: input.id } : {}),
        name: input.name.trim(),
        protocol: input.protocol,
        host: input.host.trim(),
        ...(input.port ? { port: input.port } : {}),
        ...(input.user?.trim() ? { user: input.user.trim() } : {}),
        ...(input.mac?.trim() ? { mac: input.mac.trim() } : {}),
      }),
    })
  }

  public async deleteComputeHost(id: string): Promise<Record<string, unknown>> {
    return this.requestJson<Record<string, unknown>>(`/api/v1/hubs/compute/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    })
  }

  // ---- Stage 3: Spatial Anchors ----

  public async fetchAnchors(): Promise<AnchorsResponse> {
    const raw = await this.requestJson<Record<string, unknown>>('/api/v1/anchors', {
      method: 'GET',
    })
    const list = Array.isArray(raw.anchors) ? raw.anchors : []
    return {
      anchors: list.map(normalizeAnchor).filter((a): a is SpatialAnchor => a !== null),
    }
  }

  public async upsertAnchor(
    anchor: Omit<SpatialAnchor, 'updated_at'>,
  ): Promise<{ ok: boolean; anchor: SpatialAnchor }> {
    const raw = await this.requestJson<Record<string, unknown>>('/api/v1/anchors', {
      method: 'POST',
      body: JSON.stringify(anchor),
    })
    const saved = normalizeAnchor(raw.anchor ?? anchor) ?? {
      ...anchor,
      updated_at: new Date().toISOString(),
    }
    return { ok: Boolean(raw.ok ?? true), anchor: saved }
  }

  public async deleteAnchor(deviceId: string): Promise<{ ok: boolean; device_id: string }> {
    const raw = await this.requestJson<Record<string, unknown>>(
      `/api/v1/anchors/${encodeURIComponent(deviceId)}`,
      { method: 'DELETE' },
    )
    return { ok: Boolean(raw.ok ?? true), device_id: String(raw.device_id ?? deviceId) }
  }

  // ---- Actions & Breach Confirmation ----

  public async requestConfirmToken(deviceId: string, actionId: string): Promise<ConfirmActionResponse> {
    const raw = await this.requestJson<Record<string, unknown>>('/api/v1/actions/confirm', {
      method: 'POST',
      body: JSON.stringify({
        device_id: deviceId,
        action_id: actionId,
      }),
    })
    return {
      confirm_token: String(raw.confirm_token ?? ''),
      expires_at: String(raw.expires_at ?? ''),
      device_id: String(raw.device_id ?? deviceId),
      action_id: String(raw.action_id ?? actionId),
      hold_ms: Number(raw.hold_ms ?? 1500),
    }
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

  // ---- Media & WHEP Video ----

  public getStreamUrl(device: DeviceNode): string | undefined {
    if (!device.has_video || !device.stream_url) return undefined
    return buildAuthedMediaUrl(this.baseUrl, device.stream_url, this.token)
  }

  public getSnapshotUrl(device: DeviceNode): string | undefined {
    if (!device.has_video || !device.snapshot_url) return undefined
    return buildAuthedMediaUrl(this.baseUrl, device.snapshot_url, this.token)
  }

  public getHlsUrl(device: DeviceNode): string | undefined {
    if (!device.has_video || !device.hls_url) return undefined
    return buildAuthedMediaUrl(this.baseUrl, device.hls_url, this.token)
  }

  public async negotiateWhep(deviceId: string, sdpOffer: string): Promise<string> {
    const headers = new Headers({
      'Content-Type': 'application/sdp',
      Accept: 'application/sdp',
    })
    if (this.token) {
      headers.set('Authorization', `Bearer ${this.token}`)
    }
    const res = await this.fetchImpl(
      `${this.baseUrl}/api/v1/devices/${encodeURIComponent(deviceId)}/whep`,
      {
        method: 'POST',
        headers,
        body: sdpOffer,
      },
    )
    if (!res.ok) {
      throw new BridgeRequestError({
        status: res.status,
        code: `whep_http_${res.status}`,
        message: `WHEP stream negotiation failed (${res.status})`,
      })
    }
    return res.text()
  }

  // ---- Telemetry WebSocket with Exponential Backoff (1s -> 2s -> 4s -> 8s -> 15s) ----

  public connectTelemetry(handlers: TelemetrySocketHandlers): () => void {
    if (!this.wsImpl) {
      handlers.onError?.('WebSocket API unavailable in current environment')
      return () => {}
    }

    const autoReconnect = handlers.autoReconnect !== false
    let closedByCaller = false
    let activeWs: WebSocket | null = null
    let pingInterval: ReturnType<typeof setInterval> | null = null
    let reconnectTimer: ReturnType<typeof setTimeout> | null = null
    let reconnectAttempt = 0

    const clearTimers = () => {
      if (pingInterval) {
        clearInterval(pingInterval)
        pingInterval = null
      }
      if (reconnectTimer) {
        clearTimeout(reconnectTimer)
        reconnectTimer = null
      }
    }

    const openSocket = () => {
      if (closedByCaller || !this.wsImpl) return
      const url = buildWsUrl(this.baseUrl, this.wsPath, this.token)
      const ws = new this.wsImpl(url)
      activeWs = ws
      let pingSentAt = 0

      ws.onopen = () => {
        if (closedByCaller) return
        reconnectAttempt = 0
        handlers.onOpen?.()
        if (pingInterval) clearInterval(pingInterval)
        pingInterval = setInterval(() => {
          if (ws.readyState === ws.OPEN) {
            pingSentAt = Date.now()
            ws.send(JSON.stringify({ type: 'ping' }))
          }
        }, 8000)
      }

      ws.onmessage = (evt: MessageEvent) => {
        if (closedByCaller) return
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

          if (envelope.type === 'discovery_update') {
            const payload = (
              envelope.payload && typeof envelope.payload === 'object' ? envelope.payload : envelope
            ) as Record<string, unknown>
            handlers.onDiscoveryUpdate?.(this.normalizeDiscoveryResponse(payload))
            return
          }

          if (envelope.type === 'device_state' && envelope.payload && typeof envelope.payload === 'object') {
            const p = envelope.payload as Record<string, unknown>
            const deviceObj =
              p.device && typeof p.device === 'object'
                ? normalizeDevice(p.device as Record<string, unknown>, 0)
                : undefined
            const deviceId = String(p.device_id ?? deviceObj?.id ?? '')
            if (deviceId) {
              handlers.onDeviceState?.({
                device_id: deviceId,
                status: p.status ? normalizeStatus(p.status) : deviceObj?.status,
                onboarding_status: p.onboarding_status
                  ? normalizeOnboardingStatus(p.onboarding_status, normalizeStatus(p.status))
                  : deviceObj?.onboarding_status,
                state:
                  typeof p.state === 'object' && p.state !== null
                    ? (p.state as DeviceNode['state'])
                    : deviceObj?.state,
                metrics:
                  typeof p.metrics === 'object' && p.metrics !== null
                    ? (p.metrics as DeviceNode['metrics'])
                    : deviceObj?.metrics,
                device: deviceObj,
              })
            }
            return
          }

          // telemetry envelope
          const data = (
            envelope.payload && typeof envelope.payload === 'object' ? envelope.payload : envelope
          ) as Record<string, unknown>
          const rawDevices = Array.isArray(data.devices) ? data.devices : []
          const recentEvents = Array.isArray(data.recent_events)
            ? (data.recent_events as ActionEvent[])
            : undefined

          handlers.onTelemetry({
            mode: 'live',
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
        if (closedByCaller) return

        handlers.onClose?.(evt.code, evt.reason)

        // Stop auto-reconnect on explicit auth rejection codes (4401/4403)
        if (!autoReconnect || evt.code === 4401 || evt.code === 4403) {
          return
        }

        const delayMs =
          RECONNECT_BACKOFF_MS[Math.min(reconnectAttempt, RECONNECT_BACKOFF_MS.length - 1)]
        reconnectAttempt += 1
        handlers.onReconnecting?.(reconnectAttempt, delayMs)
        reconnectTimer = setTimeout(() => {
          reconnectTimer = null
          openSocket()
        }, delayMs)
      }
    }

    openSocket()

    return () => {
      closedByCaller = true
      clearTimers()
      if (activeWs && (activeWs.readyState === activeWs.OPEN || activeWs.readyState === activeWs.CONNECTING)) {
        activeWs.close(1000, 'client_disconnect')
      }
      activeWs = null
    }
  }
}
