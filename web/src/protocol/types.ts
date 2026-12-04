// T08 IP rename (candidate names pending user confirmation, see the kanban
// IP_RENAME_MAP.md section 3.3): the former third-party-derived minimal theme
// id is now the original 'metro-frost' (都市霜白 / Metro Frost);
// 'cyber-optics' (赛博光学 / Cyber Optics) was already an original id.
export type AestheticTheme = 'cyber-optics' | 'metro-frost'

export type RailView = 'stage' | 'signals' | 'bridge'

export type OnboardingStage = 0 | 1 | 2 | 3

export type BridgeLinkState =
  | 'probing'
  | 'unpaired'
  | 'connecting'
  | 'connected'
  | 'reconnecting'

export type DeviceKind =
  | 'workstation'
  | 'media'
  | 'tv'
  | 'speaker'
  | 'smart_node'
  | 'camera'
  | 'hub'
  | 'compute'

export type DeviceStatus =
  | 'online'
  | 'offline'
  | 'pairing_required'
  | 'configured'
  | 'dimmed'
  | 'isolated'
  | 'alert'

export type OnboardingStatus = 'LIVE_READY' | 'PAIRING_REQUIRED' | 'CONFIGURED'

export type ActionTier = 1 | 2 | 3

export type AcquisitionPhase = 'SCANNING' | 'ACQUIRING' | 'LOCKED' | 'DECK_OPEN'

export interface SpatialAnchor {
  device_id: string
  world_anchor_uuid: string
  label: string
  kind: DeviceKind | string
  world_x: number
  world_y: number
  world_z: number
  qx?: number
  qy?: number
  qz?: number
  qw?: number
  viewport_x?: number
  viewport_y?: number
  room_id?: string
  updated_at?: string
}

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
  hold_ms: number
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
  onboarding_status: OnboardingStatus
  pairing_hint?: string
  protocol: string
  protocols: string[]
  host?: string
  ip?: string
  port?: number
  open_ports?: number[]
  mac?: string
  vendor?: string
  model?: string
  manufacturer?: string
  area?: string
  signal_strength: number
  latency_ms: number
  has_video: boolean
  stream_url: string
  snapshot_url: string
  rtsp_url?: string
  hls_url?: string
  whep_url?: string
  sources?: string[]
  state: DeviceState
  metrics: DeviceMetrics
  actions: SignalAction[]
  anchor: SpatialAnchor | null
  discovered_at?: string
  last_seen_at?: string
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

export interface HostDisplayInfo {
  id?: string
  name?: string
  width?: number
  height?: number
  primary?: boolean
}

export interface HostTelemetry {
  hostname: string
  model: string
  os: string
  cpu_percent: number
  load_avg_1m: number
  ram_percent: number
  ram_used_gb: number
  ram_total_gb: number
  gpu_percent: number | null
  gpu_available: boolean
  thermal_c: number | null
  thermal_available: boolean
  thermal_state: 'nominal' | 'warm' | 'throttled' | 'unknown'
  active_app: string
  active_track: string
  media_playing: boolean
  volume_percent: number | null
  muted: boolean
  display_brightness: number | null
  displays: HostDisplayInfo[]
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
  ok: boolean
  service: string
  version: string
  mode: 'live'
  pair_required: boolean
  auto_pair_available: boolean
  bridge_id?: string
  hostname?: string
  devices_count: number
  live_ready_count: number
  pairing_required_count: number
  ws_path: string
  discovery_path: string
}

export interface PairSessionResponse {
  token: string
  expires_at: string
  scopes: string[]
  session_id: string
  mode?: 'live'
  auto_paired?: boolean
}

export interface DiscoveryCounts {
  total: number
  live_ready: number
  pairing_required: number
  configured: number
}

export interface DiscoveryScanResponse {
  ok: boolean
  scan_id: string
  scanning: boolean
  scanned_at: string
  duration_ms: number
  counts: DiscoveryCounts
  devices: DeviceNode[]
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
  mode: 'live'
  timestamp: string
  ram_budget: RamBudget
  devices: DeviceNode[]
}

export interface HomeAssistantHubStatus {
  configured: boolean
  connected: boolean
  url?: string
  entity_count?: number
  error?: string
}

export interface MatterHubStatus {
  configured: boolean
  connected: boolean
  ws_url?: string
  node_count?: number
  error?: string
}

export interface MiIOHubDevice {
  id: string
  name: string
  ip: string
  model?: string
  updated_at?: string
}

export interface ONVIFHubCamera {
  id: string
  name: string
  host: string
  port?: number
  xaddr?: string
  username?: string
  rtsp_url?: string
  has_ptz?: boolean
  updated_at?: string
}

export type SmartTVProtocol = 'webos' | 'tizen' | 'chromecast' | 'airplay'

export interface SmartTVHubEntry {
  id: string
  name: string
  protocol: SmartTVProtocol
  host: string
  port?: number
  updated_at?: string
}

export type ComputeProtocol = 'ssh' | 'adb' | 'wol'

export interface ComputeHubEntry {
  id: string
  name: string
  protocol: ComputeProtocol
  host: string
  port?: number
  user?: string
  mac?: string
  updated_at?: string
}

export interface HubsStatusResponse {
  home_assistant: HomeAssistantHubStatus
  matter: MatterHubStatus
  miio_devices: MiIOHubDevice[]
  onvif_cameras: ONVIFHubCamera[]
  smart_tvs: SmartTVHubEntry[]
  compute_hosts: ComputeHubEntry[]
}

export interface AnchorsResponse {
  anchors: SpatialAnchor[]
}

export interface DeviceStateUpdate {
  device_id: string
  status?: DeviceStatus
  onboarding_status?: OnboardingStatus
  state?: DeviceState
  metrics?: DeviceMetrics
  device?: DeviceNode
}

export interface TelemetryPayload {
  mode: 'live'
  host: HostTelemetry | null
  ram_budget: RamBudget
  devices: DeviceNode[]
  recent_events?: ActionEvent[]
}

export interface TelemetryEnvelope {
  type: 'telemetry' | 'action_event' | 'discovery_update' | 'device_state' | 'pong' | 'error'
  seq?: number
  timestamp: string
  payload?: unknown
}

export interface BridgeErrorDetail {
  status: number
  code: string
  message: string
  confirm_token?: string
  retry_after_ms?: number
  ram_budget?: RamBudget
}
