export type AestheticTheme = 'cyber-optics' | 'ctos-minimal'

export type RailView = 'stage' | 'signals' | 'bridge'

export type ConnectionMode = 'simgrid' | 'bridge'

export type DeviceKind = 'workstation' | 'media' | 'smart_node' | 'camera'

export type DeviceStatus = 'online' | 'dimmed' | 'isolated' | 'alert'

export type ActionTier = 1 | 2 | 3

export type AcquisitionPhase = 'SCANNING' | 'ACQUIRING' | 'LOCKED' | 'DECK_OPEN'

export interface SignalAction {
  id: string
  label: string
  description: string
  tier: ActionTier
  tier_label: string
  ram_cost: number
  cooldown_sec: number
  cooldown_remaining_ms: number
  requires_confirm: boolean
  handler?: string
}

export interface DeviceMetrics {
  cpu_percent?: number
  ram_percent?: number
  thermal_c?: number
  fps?: number
  bitrate_mbps?: number
  brightness_pct?: number
  color_temp_k?: number
  power_watts?: number
  audio_db?: number
  audio_route?: string
  active_app?: string
  active_track?: string
  [key: string]: string | number | boolean | undefined
}

export interface DeviceState {
  dimmed?: boolean
  brightness_pct?: number
  audio_routed?: boolean
  audio_bus?: string
  isolated?: boolean
  last_snapshot_at?: string
  last_telemetry_at?: string
  [key: string]: string | number | boolean | undefined
}

export interface DeviceNode {
  id: string
  name: string
  kind: DeviceKind
  subtitle: string
  status: DeviceStatus
  signal_strength: number
  latency_ms: number
  stream_url: string
  snapshot_url: string
  state: DeviceState
  metrics: DeviceMetrics
  actions: SignalAction[]
  /** Spatial room viewport normalized anchor coordinates (0..100%) */
  spatial: {
    xPct: number
    yPct: number
    depthM: number
    zone: string
  }
}

export interface RamBudget {
  available: number
  available_int: number
  max: number
  recharge_per_sec: number
  updated_at: string
}

export interface HostTelemetry {
  cpu_percent: number
  ram_percent: number
  ram_used_gb: number
  ram_total_gb: number
  gpu_percent: number
  thermal_c: number
  thermal_state: 'nominal' | 'warm' | 'throttled'
  active_app: string
  active_track: string
  media_playing: boolean
  display_brightness: number
  uptime_sec: number
}

export interface ActionEvent {
  execution_id: string
  device_id: string
  device_name: string
  action_id: string
  label: string
  tier: ActionTier
  ram_cost: number
  ok: boolean
  output: string
  timestamp: string
}

export interface HealthResponse {
  status: string
  service?: string
  version: string
  mode: 'demo' | 'live'
  pair_required: boolean
  demo_pair_code?: string
  devices_count?: number
  ws_path?: string
}

export interface PairClaimResponse {
  token: string
  expires_at: string
  scopes: string[]
  session_id: string
}

export interface ConfirmActionResponse {
  confirm_token: string
  expires_at: string
  device_id: string
  action_id: string
  hold_ms: number
}

export interface ExecuteActionResponse {
  execution_id: string
  ok: boolean
  device_id: string
  action_id: string
  label: string
  tier: ActionTier
  ram_cost: number
  ram_budget: RamBudget
  cooldown_until?: string
  output: string
  device_state?: DeviceState
  timestamp: string
}

export interface DevicesResponse {
  mode: 'demo' | 'live'
  timestamp: string
  ram_budget: RamBudget
  devices: DeviceNode[]
}

export interface TelemetryPayload {
  mode: 'demo' | 'live'
  host: HostTelemetry
  ram_budget: RamBudget
  devices: DeviceNode[]
  recent_events?: ActionEvent[]
}

export interface TelemetryEnvelope {
  type: 'telemetry' | 'action_event' | 'pong' | 'error'
  seq?: number
  timestamp: string
  payload?: TelemetryPayload | ActionEvent | { message?: string; code?: string }
}

export interface BridgeErrorDetail {
  status: number
  code: string
  message: string
  confirm_token?: string
  retry_after_ms?: number
  ram_budget?: RamBudget
}
