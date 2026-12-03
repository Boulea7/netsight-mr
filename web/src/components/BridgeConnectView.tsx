import { useEffect, useState } from 'react'
import type {
  BridgeLinkState,
  ComputeProtocol,
  DeviceNode,
  DiscoveryScanResponse,
  HealthResponse,
  HubsStatusResponse,
  OnboardingStage,
  OnboardingStatus,
  SmartTVProtocol,
  SpatialAnchor,
} from '../protocol/types'
import { buildGazeDropBeamUrl, isGazeDropEligible } from '../bridge/client'
import { formatLocalizedError, useI18n, type TranslationKey } from '../i18n'
import { BeamIcon, DeviceKindIcon, PinIcon, RadarIcon } from './Icons'

export interface HubMutations {
  onRefreshHubs: () => Promise<void>
  onSaveHomeAssistant: (input: { url: string; token: string }) => Promise<void>
  onDeleteHomeAssistant: () => Promise<void>
  onSaveMatter: (input: { ws_url: string }) => Promise<void>
  onDeleteMatter: () => Promise<void>
  onSaveMiIO: (input: { name: string; ip: string; token: string; model?: string }) => Promise<void>
  onDeleteMiIO: (id: string) => Promise<void>
  onSaveONVIF: (input: {
    name: string
    host: string
    port?: number
    username?: string
    password?: string
    rtsp_url?: string
  }) => Promise<void>
  onDeleteONVIF: (id: string) => Promise<void>
  onSaveSmartTV: (input: {
    name: string
    protocol: SmartTVProtocol
    host: string
    port?: number
  }) => Promise<void>
  onDeleteSmartTV: (id: string) => Promise<void>
  onSaveComputeHost: (input: {
    name: string
    protocol: ComputeProtocol
    host: string
    user?: string
    mac?: string
  }) => Promise<void>
  onDeleteComputeHost: (id: string) => Promise<void>
}

interface BridgeConnectViewProps {
  activeStage: OnboardingStage
  onSelectStage: (stage: OnboardingStage) => void
  linkState: BridgeLinkState
  bridgeUrl: string
  bridgeHealth: HealthResponse | null
  bridgeStatusText: string
  bridgeError: string | null
  wsRttMs: number | null
  reconnectInfo: { attempt: number; delayMs: number } | null
  devices: DeviceNode[]
  discoveryResult: DiscoveryScanResponse | null
  scanningLan: boolean
  hubs: HubsStatusResponse | null
  anchors: SpatialAnchor[]
  prefillDevice: DeviceNode | null
  onProbeBridge: (url: string) => Promise<void>
  onAutoPair: (url: string) => Promise<void>
  onClaimAndConnect: (url: string, code: string) => Promise<void>
  onDisconnect: () => void
  onScanDiscovery: () => Promise<void>
  hubMutations: HubMutations
  onUpsertAnchor: (anchor: Omit<SpatialAnchor, 'updated_at'>) => Promise<void>
  onDeleteAnchor: (deviceId: string) => Promise<void>
  onLockOnStage: (deviceId: string) => void
  onReturnToStage: () => void
}

function onboardingBadgeKey(status: OnboardingStatus): TranslationKey {
  switch (status) {
    case 'LIVE_READY':
      return 'badgeLiveReady'
    case 'PAIRING_REQUIRED':
      return 'badgePairingRequired'
    case 'CONFIGURED':
      return 'badgeConfigured'
  }
}

function generateAnchorUuid(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID()
  }
  return `anchor-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 10)}`
}

export function BridgeConnectView({
  activeStage,
  onSelectStage,
  linkState,
  bridgeUrl,
  bridgeHealth,
  bridgeStatusText,
  bridgeError,
  wsRttMs,
  reconnectInfo,
  devices,
  discoveryResult,
  scanningLan,
  hubs,
  anchors,
  prefillDevice,
  onProbeBridge,
  onAutoPair,
  onClaimAndConnect,
  onDisconnect,
  onScanDiscovery,
  hubMutations,
  onUpsertAnchor,
  onDeleteAnchor,
  onLockOnStage,
  onReturnToStage,
}: BridgeConnectViewProps) {
  const { locale, t } = useI18n()
  const isPaired = linkState === 'connected' || linkState === 'reconnecting' || linkState === 'connecting'

  // Stage 1 state
  const [urlInput, setUrlInput] = useState(bridgeUrl)
  const [codeInput, setCodeInput] = useState('')
  const [busyStage1, setBusyStage1] = useState(false)

  // Stage 2 Protocol Hub form states
  const [hubFeedback, setHubFeedback] = useState<{ ok: boolean; text: string } | null>(null)
  const [busyHub, setBusyHub] = useState<string | null>(null)

  const [haUrl, setHaUrl] = useState('http://homeassistant.local:8123')
  const [haToken, setHaToken] = useState('')
  const [matterWsUrl, setMatterWsUrl] = useState('ws://127.0.0.1:5580/ws')

  const [miioName, setMiioName] = useState('')
  const [miioIp, setMiioIp] = useState('')
  const [miioToken, setMiioToken] = useState('')
  const [miioModel, setMiioModel] = useState('')

  const [onvifName, setOnvifName] = useState('')
  const [onvifHost, setOnvifHost] = useState('')
  const [onvifPort, setOnvifPort] = useState('')
  const [onvifUser, setOnvifUser] = useState('')
  const [onvifPass, setOnvifPass] = useState('')
  const [onvifRtsp, setOnvifRtsp] = useState('')

  const [tvName, setTvName] = useState('')
  const [tvProtocol, setTvProtocol] = useState<SmartTVProtocol>('webos')
  const [tvHost, setTvHost] = useState('')
  const [tvPort, setTvPort] = useState('')

  const [computeName, setComputeName] = useState('')
  const [computeProtocol, setComputeProtocol] = useState<ComputeProtocol>('ssh')
  const [computeHost, setComputeHost] = useState('')
  const [computeUser, setComputeUser] = useState('')
  const [computeMac, setComputeMac] = useState('')

  // Stage 3 Spatial Anchor state
  const [anchorDeviceId, setAnchorDeviceId] = useState('')
  const [anchorLabel, setAnchorLabel] = useState('')
  const [anchorRoomId, setAnchorRoomId] = useState('STUDIO')
  const [anchorViewportX, setAnchorViewportX] = useState(50)
  const [anchorViewportY, setAnchorViewportY] = useState(46)
  const [anchorWorldX, setAnchorWorldX] = useState(0)
  const [anchorWorldY, setAnchorWorldY] = useState(1.2)
  const [anchorWorldZ, setAnchorWorldZ] = useState(-1.6)
  const [anchorFeedback, setAnchorFeedback] = useState<{ ok: boolean; text: string } | null>(null)
  const [busyAnchor, setBusyAnchor] = useState(false)

  useEffect(() => {
    setUrlInput(bridgeUrl)
  }, [bridgeUrl])

  useEffect(() => {
    if (hubs?.home_assistant?.url) {
      setHaUrl(hubs.home_assistant.url)
    }
    if (hubs?.matter?.ws_url) {
      setMatterWsUrl(hubs.matter.ws_url)
    }
  }, [hubs])

  // Prefill Stage 2 / Stage 3 forms when user selects a discovered device
  useEffect(() => {
    if (!prefillDevice) return
    const host = prefillDevice.ip || prefillDevice.host || ''
    if (prefillDevice.kind === 'camera' || prefillDevice.protocol.includes('onvif') || prefillDevice.protocol.includes('rtsp')) {
      setOnvifName(prefillDevice.name)
      setOnvifHost(host)
      if (prefillDevice.port) setOnvifPort(String(prefillDevice.port))
      if (prefillDevice.rtsp_url) setOnvifRtsp(prefillDevice.rtsp_url)
    } else if (prefillDevice.kind === 'tv' || prefillDevice.kind === 'media') {
      setTvName(prefillDevice.name)
      setTvHost(host)
      if (prefillDevice.port) setTvPort(String(prefillDevice.port))
      const p = prefillDevice.protocol.toLowerCase()
      if (p.includes('tizen')) setTvProtocol('tizen')
      else if (p.includes('cast')) setTvProtocol('chromecast')
      else if (p.includes('airplay')) setTvProtocol('airplay')
      else setTvProtocol('webos')
    } else if (prefillDevice.kind === 'workstation' || prefillDevice.kind === 'compute') {
      setComputeName(prefillDevice.name)
      setComputeHost(host)
      if (prefillDevice.mac) setComputeMac(prefillDevice.mac)
      const p = prefillDevice.protocol.toLowerCase()
      if (p.includes('adb')) setComputeProtocol('adb')
      else if (p.includes('wol')) setComputeProtocol('wol')
      else setComputeProtocol('ssh')
    } else if (prefillDevice.protocol.toLowerCase().includes('miio')) {
      setMiioName(prefillDevice.name)
      setMiioIp(host)
      if (prefillDevice.model) setMiioModel(prefillDevice.model)
    }

    setAnchorDeviceId(prefillDevice.id)
    setAnchorLabel(prefillDevice.name)
    setAnchorViewportX(Math.round(prefillDevice.spatial.xPct))
    setAnchorViewportY(Math.round(prefillDevice.spatial.yPct))
    if (prefillDevice.anchor) {
      setAnchorWorldX(prefillDevice.anchor.world_x)
      setAnchorWorldY(prefillDevice.anchor.world_y)
      setAnchorWorldZ(prefillDevice.anchor.world_z)
      if (prefillDevice.anchor.room_id) setAnchorRoomId(prefillDevice.anchor.room_id)
    }
  }, [prefillDevice])

  // Default Stage 3 selected device
  useEffect(() => {
    if (!anchorDeviceId && devices.length > 0) {
      const first = devices[0]
      setAnchorDeviceId(first.id)
      setAnchorLabel(first.name)
      setAnchorViewportX(Math.round(first.spatial.xPct))
      setAnchorViewportY(Math.round(first.spatial.yPct))
    }
  }, [anchorDeviceId, devices])

  const radarDevices = discoveryResult?.devices ?? devices
  const radarCounts = discoveryResult?.counts ?? {
    total: radarDevices.length,
    live_ready: radarDevices.filter((d) => d.onboarding_status === 'LIVE_READY').length,
    pairing_required: radarDevices.filter((d) => d.onboarding_status === 'PAIRING_REQUIRED').length,
    configured: radarDevices.filter((d) => d.onboarding_status === 'CONFIGURED').length,
  }

  const handleProbe = async () => {
    setBusyStage1(true)
    try {
      await onProbeBridge(urlInput)
    } finally {
      setBusyStage1(false)
    }
  }

  const handleAutoPair = async () => {
    setBusyStage1(true)
    try {
      await onAutoPair(urlInput)
    } finally {
      setBusyStage1(false)
    }
  }

  const handleClaimPair = async () => {
    if (!codeInput.trim()) return
    setBusyStage1(true)
    try {
      await onClaimAndConnect(urlInput, codeInput.trim())
      setCodeInput('')
    } finally {
      setBusyStage1(false)
    }
  }

  const runHubAction = async (hubKey: string, hubLabel: string, fn: () => Promise<void>, isDelete = false) => {
    setBusyHub(hubKey)
    setHubFeedback(null)
    try {
      await fn()
      setHubFeedback({
        ok: true,
        text: isDelete ? t('stage2RemovedOk', { hub: hubLabel }) : t('stage2SavedOk', { hub: hubLabel }),
      })
    } catch (err) {
      setHubFeedback({
        ok: false,
        text: formatLocalizedError(locale, err, 'errHubOpFailed'),
      })
    } finally {
      setBusyHub(null)
    }
  }

  const handlePinAnchor = async () => {
    const dev = devices.find((d) => d.id === anchorDeviceId)
    if (!dev) return
    setBusyAnchor(true)
    setAnchorFeedback(null)
    try {
      await onUpsertAnchor({
        device_id: dev.id,
        world_anchor_uuid: dev.anchor?.world_anchor_uuid || generateAnchorUuid(),
        label: anchorLabel.trim() || dev.name,
        kind: dev.kind,
        world_x: Number(anchorWorldX) || 0,
        world_y: Number(anchorWorldY) || 1.2,
        world_z: Number(anchorWorldZ) || -1.6,
        qx: 0,
        qy: 0,
        qz: 0,
        qw: 1,
        viewport_x: anchorViewportX,
        viewport_y: anchorViewportY,
        room_id: anchorRoomId.trim() || undefined,
      })
      setAnchorFeedback({ ok: true, text: t('stage3PinnedOk', { name: anchorLabel.trim() || dev.name }) })
    } catch (err) {
      setAnchorFeedback({
        ok: false,
        text: formatLocalizedError(locale, err, 'errAnchorSaveFailed'),
      })
    } finally {
      setBusyAnchor(false)
    }
  }

  const handleDeleteAnchor = async (deviceId: string) => {
    setBusyAnchor(true)
    setAnchorFeedback(null)
    try {
      await onDeleteAnchor(deviceId)
      setAnchorFeedback({ ok: true, text: t('stage3UnpinnedOk', { id: deviceId }) })
    } catch (err) {
      setAnchorFeedback({
        ok: false,
        text: formatLocalizedError(locale, err, 'errAnchorDeleteFailed'),
      })
    } finally {
      setBusyAnchor(false)
    }
  }

  const handlePadClick = (e: React.MouseEvent<HTMLDivElement>) => {
    const rect = e.currentTarget.getBoundingClientRect()
    if (!rect.width || !rect.height) return
    const xPct = Math.round(Math.max(12, Math.min(88, ((e.clientX - rect.left) / rect.width) * 100)))
    const yPct = Math.round(Math.max(14, Math.min(86, ((e.clientY - rect.top) / rect.height) * 100)))
    setAnchorViewportX(xPct)
    setAnchorViewportY(yPct)
    // Derive intuitive 3D meters around the viewer
    setAnchorWorldX(Number((((xPct - 50) / 50) * 1.8).toFixed(2)))
    setAnchorWorldY(Number((1.8 - (yPct / 100) * 1.2).toFixed(2)))
  }

  return (
    <section className="overlay-panel glass-hud" data-testid="bridge-connect-view" enable-xr>
      <div className="panel-header">
        <div>
          <div className="deck-eyebrow">{t('wizardEyebrow')}</div>
          <h1 className="panel-title">{t('wizardTitle')}</h1>
        </div>
        <button type="button" className="spatial-cta-btn" onClick={onReturnToStage}>
          {t('wizardReturnStage')}
        </button>
      </div>

      {/* 4-Stage Guided Stepper */}
      <div className="wizard-stepper" role="navigation" aria-label={t('wizardTitle')}>
        {([
          [0, 'stage0Tab'],
          [1, 'stage1Tab'],
          [2, 'stage2Tab'],
          [3, 'stage3Tab'],
        ] as const).map(([stage, key]) => (
          <button
            key={stage}
            type="button"
            className={`wizard-step-btn ${activeStage === stage ? 'is-active' : ''}`}
            data-testid={`wizard-stage-${stage}-btn`}
            onClick={() => onSelectStage(stage)}
          >
            <span className="wizard-step-index">0{stage}</span>
            <span className="wizard-step-label">{t(key)}</span>
          </button>
        ))}
      </div>

      {/* ==================== STAGE 0: LIVE LAN RADAR ==================== */}
      {activeStage === 0 && (
        <div className="wizard-stage-panel" data-testid="wizard-stage-0">
          <div className="stage-panel-head">
            <div>
              <h2>{t('stage0Title')}</h2>
              <p>{t('stage0Subtitle')}</p>
            </div>
            {isPaired ? (
              <button
                type="button"
                className="spatial-cta-btn"
                data-testid="radar-scan-btn"
                disabled={scanningLan}
                onClick={() => void onScanDiscovery()}
              >
                <RadarIcon size={18} />
                <span>{scanningLan ? t('stage0ScanningBtn') : t('stage0ScanBtn')}</span>
              </button>
            ) : (
              <button
                type="button"
                className="spatial-cta-btn"
                data-testid="radar-go-stage1-btn"
                onClick={() => onSelectStage(1)}
              >
                {t('stage0GoStage1')}
              </button>
            )}
          </div>

          <div className="radar-hero-row">
            {/* Animated Kiroshi SVG Radar Sweep */}
            <div className="radar-scope-box" aria-hidden="true">
              <svg className="radar-sweep-svg" viewBox="0 0 180 180">
                <defs>
                  <linearGradient id="radar-sweep-grad" x1="0%" y1="0%" x2="100%" y2="100%">
                    <stop offset="0%" stopColor="var(--ns-cyan)" stopOpacity="0.45" />
                    <stop offset="100%" stopColor="var(--ns-cyan)" stopOpacity="0" />
                  </linearGradient>
                </defs>
                <circle cx="90" cy="90" r="80" className="radar-ring" />
                <circle cx="90" cy="90" r="54" className="radar-ring" />
                <circle cx="90" cy="90" r="28" className="radar-ring" />
                <line x1="90" y1="10" x2="90" y2="170" className="radar-axis" />
                <line x1="10" y1="90" x2="170" y2="90" className="radar-axis" />
                <g className={`radar-sweep-arm ${scanningLan ? 'is-fast' : ''}`}>
                  <path d="M 90 90 L 90 12 A 78 78 0 0 1 146 36 Z" fill="url(#radar-sweep-grad)" />
                  <line x1="90" y1="90" x2="90" y2="12" stroke="var(--ns-cyan)" strokeWidth="2" />
                </g>
                {radarDevices.slice(0, 10).map((d, i) => {
                  const angle = (i * 137.5 * Math.PI) / 180
                  const dist = 24 + ((i * 19) % 50)
                  const cx = 90 + Math.cos(angle) * dist
                  const cy = 90 + Math.sin(angle) * dist
                  const blipClass =
                    d.onboarding_status === 'LIVE_READY'
                      ? 'blip-live'
                      : d.onboarding_status === 'CONFIGURED'
                        ? 'blip-configured'
                        : 'blip-pairing'
                  return <circle key={d.id} cx={cx} cy={cy} r="4.2" className={`radar-blip ${blipClass}`} />
                })}
                <circle cx="90" cy="90" r="3.5" fill="var(--ns-amber)" />
              </svg>
            </div>

            <div className="radar-counts-col">
              <div className="radar-stat-grid">
                <div className="radar-stat-tile">
                  <span className="tile-label">{t('stage0Total')}</span>
                  <strong className="tile-value">
                    {isPaired ? radarCounts.total : bridgeHealth?.devices_count ?? 0}
                  </strong>
                </div>
                <div className="radar-stat-tile is-live">
                  <span className="tile-label">{t('badgeLiveReady')}</span>
                  <strong className="tile-value">
                    {isPaired ? radarCounts.live_ready : bridgeHealth?.live_ready_count ?? 0}
                  </strong>
                </div>
                <div className="radar-stat-tile is-pairing">
                  <span className="tile-label">{t('badgePairingRequired')}</span>
                  <strong className="tile-value">
                    {isPaired ? radarCounts.pairing_required : bridgeHealth?.pairing_required_count ?? 0}
                  </strong>
                </div>
                <div className="radar-stat-tile is-configured">
                  <span className="tile-label">{t('badgeConfigured')}</span>
                  <strong className="tile-value">{isPaired ? radarCounts.configured : 0}</strong>
                </div>
              </div>

              {discoveryResult && (
                <div className="radar-meta-line">
                  {t('stage0LastScan', {
                    time: discoveryResult.scanned_at.slice(11, 19),
                    ms: discoveryResult.duration_ms,
                  })}
                </div>
              )}
            </div>
          </div>

          {!isPaired ? (
            <div className="empty-state-card" data-testid="stage0-unpaired-notice">
              <h3>{t('stage0NeedPairTitle')}</h3>
              {bridgeHealth && (
                <p>
                  {t('stage0NeedPairDesc', {
                    total: bridgeHealth.devices_count,
                    live: bridgeHealth.live_ready_count,
                    pairing: bridgeHealth.pairing_required_count,
                  })}
                </p>
              )}
              <div className="field-row">
                {bridgeHealth?.auto_pair_available && (
                  <button
                    type="button"
                    className="spatial-cta-btn"
                    disabled={busyStage1}
                    onClick={() => void handleAutoPair()}
                  >
                    {t('stageAutoPairCta')}
                  </button>
                )}
                <button
                  type="button"
                  className="spatial-secondary-btn"
                  onClick={() => onSelectStage(1)}
                >
                  {t('stage0GoStage1')}
                </button>
              </div>
            </div>
          ) : radarDevices.length === 0 ? (
            <div className="empty-state-card">
              <h3>{t('stage0EmptyTitle')}</h3>
              <p>{t('stage0EmptyDesc')}</p>
            </div>
          ) : (
            <div className="radar-devices-grid" data-testid="radar-devices-list">
              {radarDevices.map((dev) => {
                const eligibleBeam = isGazeDropEligible(dev)
                return (
                  <article key={dev.id} className="radar-device-card" data-testid={`radar-card-${dev.id}`}>
                    <div className="radar-card-top">
                      <div className="radar-card-identity">
                        <span className="feed-icon-badge">
                          <DeviceKindIcon kind={dev.kind} size={18} />
                        </span>
                        <div>
                          <div className="radar-card-name">{dev.name}</div>
                          <div className="radar-card-sub">
                            {(dev.protocols.length > 0 ? dev.protocols.join(' · ') : dev.protocol).toUpperCase()}
                            {dev.ip || dev.host ? ` · ${dev.ip || dev.host}${dev.port ? `:${dev.port}` : ''}` : ''}
                          </div>
                        </div>
                      </div>
                      <span
                        className={`onboarding-badge badge-${dev.onboarding_status.toLowerCase()}`}
                        data-testid={`radar-badge-${dev.id}`}
                      >
                        {t(onboardingBadgeKey(dev.onboarding_status))}
                      </span>
                    </div>

                    {(dev.vendor || dev.model || dev.pairing_hint) && (
                      <div className="radar-card-meta">
                        {(dev.vendor || dev.model) && (
                          <span>{[dev.vendor, dev.model].filter(Boolean).join(' · ')}</span>
                        )}
                        {dev.pairing_hint && <span className="radar-hint-text">{dev.pairing_hint}</span>}
                      </div>
                    )}

                    <div className="radar-card-actions">
                      <button
                        type="button"
                        className="mini-action-btn is-primary"
                        onClick={() => onLockOnStage(dev.id)}
                      >
                        {t('stage0ActionLock')}
                      </button>
                      <button
                        type="button"
                        className="mini-action-btn"
                        onClick={() => {
                          setAnchorDeviceId(dev.id)
                          setAnchorLabel(dev.name)
                          onSelectStage(2)
                        }}
                      >
                        {t('stage0ActionConfigure')}
                      </button>
                      <button
                        type="button"
                        className="mini-action-btn"
                        onClick={() => {
                          setAnchorDeviceId(dev.id)
                          setAnchorLabel(dev.name)
                          onSelectStage(3)
                        }}
                      >
                        <PinIcon size={13} />
                        <span>{t('stage0ActionPin')}</span>
                      </button>
                      {eligibleBeam && (
                        <a
                          className="mini-action-btn is-gazedrop"
                          data-testid={`radar-gazedrop-${dev.id}`}
                          href={buildGazeDropBeamUrl(dev)}
                        >
                          <BeamIcon size={13} />
                          <span>GazeDrop XR</span>
                        </a>
                      )}
                    </div>
                  </article>
                )
              })}
            </div>
          )}
        </div>
      )}

      {/* ==================== STAGE 1: MAC COMPANION BRIDGE PAIR ==================== */}
      {activeStage === 1 && (
        <div className="wizard-stage-panel" data-testid="wizard-stage-1">
          <div className="stage-panel-head">
            <div>
              <h2>{t('stage1Title')}</h2>
              <p>{t('stage1Subtitle')}</p>
            </div>
            <span
              className={`status-chip ${
                linkState === 'connected'
                  ? 'status-online'
                  : linkState === 'reconnecting'
                    ? 'status-dimmed'
                    : 'status-pairing_required'
              }`}
              data-testid="stage1-link-chip"
            >
              {linkState === 'connected'
                ? `${t('linkLive')}${wsRttMs ? ` · ${wsRttMs}ms` : ''}`
                : linkState === 'reconnecting'
                  ? t('linkReconnecting', {
                      sec: Math.round((reconnectInfo?.delayMs ?? 1000) / 1000),
                    })
                  : t('linkUnpaired')}
            </span>
          </div>

          <div className="mode-card is-selected">
            <div className="bridge-form">
              <label className="field-label" htmlFor="bridge-url-input">
                {t('stage1UrlLabel')}
              </label>
              <div className="field-row">
                <input
                  id="bridge-url-input"
                  type="url"
                  className="spatial-input"
                  value={urlInput}
                  onChange={(e) => setUrlInput(e.target.value)}
                  placeholder="http://127.0.0.1:9477"
                />
                <button
                  type="button"
                  className="spatial-secondary-btn"
                  data-testid="probe-bridge-btn"
                  disabled={busyStage1}
                  onClick={() => void handleProbe()}
                >
                  {t('stage1ProbeBtn')}
                </button>
              </div>

              {bridgeHealth && (
                <div className="bridge-health-pill" data-testid="bridge-health-pill">
                  <div>
                    <div>
                      <strong>
                        {t('stage1HealthInfo', {
                          service: bridgeHealth.service,
                          version: bridgeHealth.version,
                          hostname: bridgeHealth.hostname || 'local',
                          mode: bridgeHealth.mode,
                        })}
                      </strong>
                    </div>
                    <div className="tile-sub">
                      {t('stageCountsSummary', {
                        total: bridgeHealth.devices_count,
                        live: bridgeHealth.live_ready_count,
                        pairing: bridgeHealth.pairing_required_count,
                      })}
                    </div>
                  </div>

                  {bridgeHealth.auto_pair_available && (
                    <button
                      type="button"
                      className="spatial-cta-btn"
                      data-testid="auto-pair-btn"
                      disabled={busyStage1}
                      onClick={() => void handleAutoPair()}
                    >
                      {t('stage1AutoPairBtn')}
                    </button>
                  )}
                </div>
              )}

              {bridgeHealth && !bridgeHealth.auto_pair_available && (
                <div className="tile-sub">{t('stage1AutoPairUnavailable')}</div>
              )}

              <label className="field-label" htmlFor="bridge-code-input">
                {t('stage1CodeLabel')}
              </label>
              <div className="field-row">
                <input
                  id="bridge-code-input"
                  type="text"
                  inputMode="numeric"
                  maxLength={12}
                  className="spatial-input"
                  value={codeInput}
                  onChange={(e) => setCodeInput(e.target.value)}
                  placeholder={t('stage1CodePlaceholder')}
                />
                <button
                  type="button"
                  className="spatial-cta-btn"
                  data-testid="pair-bridge-btn"
                  disabled={busyStage1 || !codeInput.trim()}
                  onClick={() => void handleClaimPair()}
                >
                  {t('stage1PairBtn')}
                </button>
              </div>

              {isPaired && (
                <div className="field-row">
                  <span className="tile-sub">{t('stage1SessionSaved')}</span>
                  <button
                    type="button"
                    className="spatial-secondary-btn"
                    data-testid="disconnect-bridge-btn"
                    onClick={onDisconnect}
                  >
                    {t('stage1DisconnectBtn')}
                  </button>
                </div>
              )}

              <div className="bridge-status-line" role="status">
                {bridgeError ? (
                  <span className="status-error">{bridgeError}</span>
                ) : (
                  <span>{bridgeStatusText}</span>
                )}
              </div>
            </div>
          </div>
        </div>
      )}

      {/* ==================== STAGE 2: PROTOCOL HUB CARDS ==================== */}
      {activeStage === 2 && (
        <div className="wizard-stage-panel" data-testid="wizard-stage-2">
          <div className="stage-panel-head">
            <div>
              <h2>{t('stage2Title')}</h2>
              <p>{t('stage2Subtitle')}</p>
            </div>
            {isPaired && (
              <button
                type="button"
                className="spatial-secondary-btn"
                data-testid="refresh-hubs-btn"
                disabled={busyHub !== null}
                onClick={() => void hubMutations.onRefreshHubs()}
              >
                {t('stage2RefreshHubs')}
              </button>
            )}
          </div>

          {!isPaired ? (
            <div className="empty-state-card">
              <p>{t('stage2LockedNotice')}</p>
              <button type="button" className="spatial-cta-btn" onClick={() => onSelectStage(1)}>
                {t('stage0GoStage1')}
              </button>
            </div>
          ) : (
            <>
              {hubFeedback && (
                <div
                  className={`deck-result-bar ${hubFeedback.ok ? 'is-ok' : 'is-error'}`}
                  data-testid="hub-feedback-bar"
                  role="status"
                >
                  {hubFeedback.text}
                </div>
              )}

              <div className="hubs-grid">
                {/* 1. Home Assistant */}
                <div className="hub-card" data-testid="hub-card-ha">
                  <div className="hub-card-top">
                    <h3>{t('hubHaTitle')}</h3>
                    <span
                      className={`status-chip ${
                        hubs?.home_assistant.connected
                          ? 'status-online'
                          : hubs?.home_assistant.configured
                            ? 'status-configured'
                            : 'status-pairing_required'
                      }`}
                    >
                      {hubs?.home_assistant.connected
                        ? t('stage2Connected')
                        : hubs?.home_assistant.configured
                          ? t('stage2Configured')
                          : t('stage2NotConfigured')}
                    </span>
                  </div>
                  {hubs?.home_assistant.configured && (
                    <div className="tile-sub">
                      {hubs.home_assistant.url}
                      {typeof hubs.home_assistant.entity_count === 'number'
                        ? ` · ${t('hubHaEntities', { count: hubs.home_assistant.entity_count })}`
                        : ''}
                    </div>
                  )}
                  {hubs?.home_assistant.error && (
                    <div className="status-error">{hubs.home_assistant.error}</div>
                  )}
                  <input
                    type="url"
                    className="spatial-input compact-input"
                    data-testid="ha-url-input"
                    value={haUrl}
                    onChange={(e) => setHaUrl(e.target.value)}
                    placeholder={t('hubHaUrl')}
                    aria-label={t('hubHaUrl')}
                  />
                  <input
                    type="password"
                    className="spatial-input compact-input"
                    data-testid="ha-token-input"
                    value={haToken}
                    onChange={(e) => setHaToken(e.target.value)}
                    placeholder={t('hubHaToken')}
                    aria-label={t('hubHaToken')}
                  />
                  <div className="hub-card-actions">
                    <button
                      type="button"
                      className="spatial-cta-btn"
                      data-testid="ha-save-btn"
                      disabled={busyHub === 'ha' || !haUrl.trim() || !haToken.trim()}
                      onClick={() =>
                        void runHubAction('ha', 'Home Assistant', async () => {
                          await hubMutations.onSaveHomeAssistant({ url: haUrl, token: haToken })
                          setHaToken('')
                        })
                      }
                    >
                      {t('stage2SaveBtn')}
                    </button>
                    {hubs?.home_assistant.configured && (
                      <button
                        type="button"
                        className="spatial-secondary-btn"
                        disabled={busyHub === 'ha'}
                        onClick={() =>
                          void runHubAction('ha', 'Home Assistant', hubMutations.onDeleteHomeAssistant, true)
                        }
                      >
                        {t('stage2RemoveBtn')}
                      </button>
                    )}
                  </div>
                </div>

                {/* 2. Matter Server */}
                <div className="hub-card" data-testid="hub-card-matter">
                  <div className="hub-card-top">
                    <h3>{t('hubMatterTitle')}</h3>
                    <span
                      className={`status-chip ${
                        hubs?.matter.connected
                          ? 'status-online'
                          : hubs?.matter.configured
                            ? 'status-configured'
                            : 'status-pairing_required'
                      }`}
                    >
                      {hubs?.matter.connected
                        ? t('stage2Connected')
                        : hubs?.matter.configured
                          ? t('stage2Configured')
                          : t('stage2NotConfigured')}
                    </span>
                  </div>
                  {hubs?.matter.configured && (
                    <div className="tile-sub">
                      {hubs.matter.ws_url}
                      {typeof hubs.matter.node_count === 'number'
                        ? ` · ${t('hubMatterNodes', { count: hubs.matter.node_count })}`
                        : ''}
                    </div>
                  )}
                  <input
                    type="url"
                    className="spatial-input compact-input"
                    data-testid="matter-ws-input"
                    value={matterWsUrl}
                    onChange={(e) => setMatterWsUrl(e.target.value)}
                    placeholder="ws://127.0.0.1:5580/ws"
                    aria-label={t('hubMatterWsUrl')}
                  />
                  <div className="hub-card-actions">
                    <button
                      type="button"
                      className="spatial-cta-btn"
                      data-testid="matter-save-btn"
                      disabled={busyHub === 'matter' || !matterWsUrl.trim()}
                      onClick={() =>
                        void runHubAction('matter', 'Matter', () =>
                          hubMutations.onSaveMatter({ ws_url: matterWsUrl }),
                        )
                      }
                    >
                      {t('stage2SaveBtn')}
                    </button>
                    {hubs?.matter.configured && (
                      <button
                        type="button"
                        className="spatial-secondary-btn"
                        disabled={busyHub === 'matter'}
                        onClick={() => void runHubAction('matter', 'Matter', hubMutations.onDeleteMatter, true)}
                      >
                        {t('stage2RemoveBtn')}
                      </button>
                    )}
                  </div>
                </div>

                {/* 3. Mi Home / miIO */}
                <div className="hub-card" data-testid="hub-card-miio">
                  <div className="hub-card-top">
                    <h3>{t('hubMiioTitle')}</h3>
                    <span className="tier-badge tier-1">{hubs?.miio_devices.length ?? 0}</span>
                  </div>
                  <div className="hub-two-col">
                    <input
                      type="text"
                      className="spatial-input compact-input"
                      value={miioName}
                      onChange={(e) => setMiioName(e.target.value)}
                      placeholder={t('hubMiioName')}
                      aria-label={t('hubMiioName')}
                    />
                    <input
                      type="text"
                      className="spatial-input compact-input"
                      value={miioIp}
                      onChange={(e) => setMiioIp(e.target.value)}
                      placeholder={t('hubMiioIp')}
                      aria-label={t('hubMiioIp')}
                    />
                  </div>
                  <div className="hub-two-col">
                    <input
                      type="password"
                      className="spatial-input compact-input"
                      value={miioToken}
                      onChange={(e) => setMiioToken(e.target.value)}
                      placeholder={t('hubMiioToken')}
                      aria-label={t('hubMiioToken')}
                    />
                    <input
                      type="text"
                      className="spatial-input compact-input"
                      value={miioModel}
                      onChange={(e) => setMiioModel(e.target.value)}
                      placeholder={t('hubMiioModel')}
                      aria-label={t('hubMiioModel')}
                    />
                  </div>
                  <button
                    type="button"
                    className="spatial-cta-btn"
                    data-testid="miio-save-btn"
                    disabled={busyHub === 'miio' || !miioName.trim() || !miioIp.trim() || !miioToken.trim()}
                    onClick={() =>
                      void runHubAction('miio', miioName, async () => {
                        await hubMutations.onSaveMiIO({
                          name: miioName,
                          ip: miioIp,
                          token: miioToken,
                          model: miioModel || undefined,
                        })
                        setMiioName('')
                        setMiioIp('')
                        setMiioToken('')
                        setMiioModel('')
                      })
                    }
                  >
                    {t('stage2AddBtn')}
                  </button>
                  {hubs && hubs.miio_devices.length > 0 && (
                    <div className="hub-entries-list">
                      {hubs.miio_devices.map((item) => (
                        <div key={item.id} className="hub-entry-row">
                          <span>
                            {item.name} · {item.ip}
                          </span>
                          <button
                            type="button"
                            className="mini-action-btn"
                            onClick={() =>
                              void runHubAction('miio', item.name, () => hubMutations.onDeleteMiIO(item.id), true)
                            }
                          >
                            {t('stage2RemoveBtn')}
                          </button>
                        </div>
                      ))}
                    </div>
                  )}
                </div>

                {/* 4. ONVIF / RTSP Camera */}
                <div className="hub-card" data-testid="hub-card-onvif">
                  <div className="hub-card-top">
                    <h3>{t('hubOnvifTitle')}</h3>
                    <span className="tier-badge tier-1">{hubs?.onvif_cameras.length ?? 0}</span>
                  </div>
                  <div className="hub-two-col">
                    <input
                      type="text"
                      className="spatial-input compact-input"
                      value={onvifName}
                      onChange={(e) => setOnvifName(e.target.value)}
                      placeholder={t('hubOnvifName')}
                      aria-label={t('hubOnvifName')}
                    />
                    <input
                      type="text"
                      className="spatial-input compact-input"
                      value={onvifHost}
                      onChange={(e) => setOnvifHost(e.target.value)}
                      placeholder={t('hubOnvifHost')}
                      aria-label={t('hubOnvifHost')}
                    />
                  </div>
                  <div className="hub-two-col">
                    <input
                      type="text"
                      className="spatial-input compact-input"
                      value={onvifUser}
                      onChange={(e) => setOnvifUser(e.target.value)}
                      placeholder={t('hubOnvifUser')}
                      aria-label={t('hubOnvifUser')}
                    />
                    <input
                      type="password"
                      className="spatial-input compact-input"
                      value={onvifPass}
                      onChange={(e) => setOnvifPass(e.target.value)}
                      placeholder={t('hubOnvifPass')}
                      aria-label={t('hubOnvifPass')}
                    />
                  </div>
                  <div className="hub-two-col">
                    <input
                      type="text"
                      className="spatial-input compact-input"
                      value={onvifRtsp}
                      onChange={(e) => setOnvifRtsp(e.target.value)}
                      placeholder={t('hubOnvifRtsp')}
                      aria-label={t('hubOnvifRtsp')}
                    />
                    <input
                      type="number"
                      className="spatial-input compact-input"
                      value={onvifPort}
                      onChange={(e) => setOnvifPort(e.target.value)}
                      placeholder={t('hubOnvifPort')}
                      aria-label={t('hubOnvifPort')}
                    />
                  </div>
                  <button
                    type="button"
                    className="spatial-cta-btn"
                    data-testid="onvif-save-btn"
                    disabled={busyHub === 'onvif' || !onvifName.trim() || !onvifHost.trim()}
                    onClick={() =>
                      void runHubAction('onvif', onvifName, async () => {
                        await hubMutations.onSaveONVIF({
                          name: onvifName,
                          host: onvifHost,
                          port: onvifPort ? Number(onvifPort) : undefined,
                          username: onvifUser || undefined,
                          password: onvifPass || undefined,
                          rtsp_url: onvifRtsp || undefined,
                        })
                        setOnvifName('')
                        setOnvifHost('')
                        setOnvifPort('')
                        setOnvifUser('')
                        setOnvifPass('')
                        setOnvifRtsp('')
                      })
                    }
                  >
                    {t('stage2AddBtn')}
                  </button>
                  {hubs && hubs.onvif_cameras.length > 0 && (
                    <div className="hub-entries-list">
                      {hubs.onvif_cameras.map((cam) => (
                        <div key={cam.id} className="hub-entry-row">
                          <span>
                            {cam.name} · {cam.host}
                          </span>
                          <button
                            type="button"
                            className="mini-action-btn"
                            onClick={() =>
                              void runHubAction('onvif', cam.name, () => hubMutations.onDeleteONVIF(cam.id), true)
                            }
                          >
                            {t('stage2RemoveBtn')}
                          </button>
                        </div>
                      ))}
                    </div>
                  )}
                </div>

                {/* 5. Smart TV */}
                <div className="hub-card" data-testid="hub-card-tv">
                  <div className="hub-card-top">
                    <h3>{t('hubTvTitle')}</h3>
                    <span className="tier-badge tier-1">{hubs?.smart_tvs.length ?? 0}</span>
                  </div>
                  <div className="hub-two-col">
                    <input
                      type="text"
                      className="spatial-input compact-input"
                      value={tvName}
                      onChange={(e) => setTvName(e.target.value)}
                      placeholder={t('hubTvName')}
                      aria-label={t('hubTvName')}
                    />
                    <select
                      className="spatial-input compact-input"
                      value={tvProtocol}
                      onChange={(e) => setTvProtocol(e.target.value as SmartTVProtocol)}
                      aria-label={t('hubTvProtocol')}
                    >
                      <option value="webos">LG webOS</option>
                      <option value="tizen">Samsung Tizen</option>
                      <option value="chromecast">Chromecast</option>
                      <option value="airplay">AirPlay</option>
                    </select>
                  </div>
                  <div className="hub-two-col">
                    <input
                      type="text"
                      className="spatial-input compact-input"
                      value={tvHost}
                      onChange={(e) => setTvHost(e.target.value)}
                      placeholder={t('hubTvHost')}
                      aria-label={t('hubTvHost')}
                    />
                    <input
                      type="number"
                      className="spatial-input compact-input"
                      value={tvPort}
                      onChange={(e) => setTvPort(e.target.value)}
                      placeholder={t('hubTvPort')}
                      aria-label={t('hubTvPort')}
                    />
                  </div>
                  <button
                    type="button"
                    className="spatial-cta-btn"
                    data-testid="tv-save-btn"
                    disabled={busyHub === 'tv' || !tvName.trim() || !tvHost.trim()}
                    onClick={() =>
                      void runHubAction('tv', tvName, async () => {
                        await hubMutations.onSaveSmartTV({
                          name: tvName,
                          protocol: tvProtocol,
                          host: tvHost,
                          port: tvPort ? Number(tvPort) : undefined,
                        })
                        setTvName('')
                        setTvHost('')
                        setTvPort('')
                      })
                    }
                  >
                    {t('stage2AddBtn')}
                  </button>
                  {hubs && hubs.smart_tvs.length > 0 && (
                    <div className="hub-entries-list">
                      {hubs.smart_tvs.map((tv) => (
                        <div key={tv.id} className="hub-entry-row">
                          <span>
                            {tv.name} ({tv.protocol}) · {tv.host}
                          </span>
                          <button
                            type="button"
                            className="mini-action-btn"
                            onClick={() =>
                              void runHubAction('tv', tv.name, () => hubMutations.onDeleteSmartTV(tv.id), true)
                            }
                          >
                            {t('stage2RemoveBtn')}
                          </button>
                        </div>
                      ))}
                    </div>
                  )}
                </div>

                {/* 6. Compute Host (SSH / ADB / WoL) */}
                <div className="hub-card" data-testid="hub-card-compute">
                  <div className="hub-card-top">
                    <h3>{t('hubComputeTitle')}</h3>
                    <span className="tier-badge tier-1">{hubs?.compute_hosts.length ?? 0}</span>
                  </div>
                  <div className="hub-two-col">
                    <input
                      type="text"
                      className="spatial-input compact-input"
                      value={computeName}
                      onChange={(e) => setComputeName(e.target.value)}
                      placeholder={t('hubComputeName')}
                      aria-label={t('hubComputeName')}
                    />
                    <select
                      className="spatial-input compact-input"
                      value={computeProtocol}
                      onChange={(e) => setComputeProtocol(e.target.value as ComputeProtocol)}
                      aria-label={t('hubComputeProtocol')}
                    >
                      <option value="ssh">SSH</option>
                      <option value="adb">ADB</option>
                      <option value="wol">Wake-on-LAN</option>
                    </select>
                  </div>
                  <div className="hub-two-col">
                    <input
                      type="text"
                      className="spatial-input compact-input"
                      value={computeHost}
                      onChange={(e) => setComputeHost(e.target.value)}
                      placeholder={t('hubComputeHost')}
                      aria-label={t('hubComputeHost')}
                    />
                    <input
                      type="text"
                      className="spatial-input compact-input"
                      value={computeUser}
                      onChange={(e) => setComputeUser(e.target.value)}
                      placeholder={t('hubComputeUser')}
                      aria-label={t('hubComputeUser')}
                    />
                  </div>
                  <input
                    type="text"
                    className="spatial-input compact-input"
                    value={computeMac}
                    onChange={(e) => setComputeMac(e.target.value)}
                    placeholder={t('hubComputeMac')}
                    aria-label={t('hubComputeMac')}
                  />
                  <button
                    type="button"
                    className="spatial-cta-btn"
                    data-testid="compute-save-btn"
                    disabled={busyHub === 'compute' || !computeName.trim() || !computeHost.trim()}
                    onClick={() =>
                      void runHubAction('compute', computeName, async () => {
                        await hubMutations.onSaveComputeHost({
                          name: computeName,
                          protocol: computeProtocol,
                          host: computeHost,
                          user: computeUser || undefined,
                          mac: computeMac || undefined,
                        })
                        setComputeName('')
                        setComputeHost('')
                        setComputeUser('')
                        setComputeMac('')
                      })
                    }
                  >
                    {t('stage2AddBtn')}
                  </button>
                  {hubs && hubs.compute_hosts.length > 0 && (
                    <div className="hub-entries-list">
                      {hubs.compute_hosts.map((host) => (
                        <div key={host.id} className="hub-entry-row">
                          <span>
                            {host.name} ({host.protocol}) · {host.host}
                          </span>
                          <button
                            type="button"
                            className="mini-action-btn"
                            onClick={() =>
                              void runHubAction(
                                'compute',
                                host.name,
                                () => hubMutations.onDeleteComputeHost(host.id),
                                true,
                              )
                            }
                          >
                            {t('stage2RemoveBtn')}
                          </button>
                        </div>
                      ))}
                    </div>
                  )}
                </div>
              </div>
            </>
          )}
        </div>
      )}

      {/* ==================== STAGE 3: PIN TO REALITY SPATIAL ANCHORS ==================== */}
      {activeStage === 3 && (
        <div className="wizard-stage-panel" data-testid="wizard-stage-3">
          <div className="stage-panel-head">
            <div>
              <h2>{t('stage3Title')}</h2>
              <p>{t('stage3Subtitle')}</p>
            </div>
          </div>

          {!isPaired ? (
            <div className="empty-state-card">
              <p>{t('stage3LockedNotice')}</p>
              <button type="button" className="spatial-cta-btn" onClick={() => onSelectStage(1)}>
                {t('stage0GoStage1')}
              </button>
            </div>
          ) : (
            <div className="anchor-layout-grid">
              <div className="mode-card">
                <label className="field-label" htmlFor="anchor-device-select">
                  {t('stage3SelectDevice')}
                </label>
                {devices.length === 0 ? (
                  <p className="tile-sub">{t('stage3NoDevices')}</p>
                ) : (
                  <>
                    <select
                      id="anchor-device-select"
                      className="spatial-input compact-input"
                      data-testid="anchor-device-select"
                      value={anchorDeviceId}
                      onChange={(e) => {
                        const nextId = e.target.value
                        setAnchorDeviceId(nextId)
                        const found = devices.find((d) => d.id === nextId)
                        if (found) {
                          setAnchorLabel(found.anchor?.label || found.name)
                          setAnchorViewportX(Math.round(found.spatial.xPct))
                          setAnchorViewportY(Math.round(found.spatial.yPct))
                        }
                      }}
                    >
                      {devices.map((d) => (
                        <option key={d.id} value={d.id}>
                          {d.name} ({d.ip || d.protocol})
                        </option>
                      ))}
                    </select>

                    <div className="hub-two-col">
                      <input
                        type="text"
                        className="spatial-input compact-input"
                        value={anchorLabel}
                        onChange={(e) => setAnchorLabel(e.target.value)}
                        placeholder={t('stage3Label')}
                        aria-label={t('stage3Label')}
                      />
                      <input
                        type="text"
                        className="spatial-input compact-input"
                        value={anchorRoomId}
                        onChange={(e) => setAnchorRoomId(e.target.value)}
                        placeholder={t('stage3RoomId')}
                        aria-label={t('stage3RoomId')}
                      />
                    </div>

                    <div className="tile-sub">
                      {t('stage3TapPadHint', { x: anchorViewportX, y: anchorViewportY })}
                    </div>

                    <div
                      className="anchor-placement-pad"
                      data-testid="anchor-placement-pad"
                      onClick={handlePadClick}
                      role="button"
                      tabIndex={0}
                      aria-label={t('stage3TapPadHint', { x: anchorViewportX, y: anchorViewportY })}
                    >
                      <div
                        className="anchor-placement-marker"
                        style={{ left: `${anchorViewportX}%`, top: `${anchorViewportY}%` }}
                      >
                        <PinIcon size={16} />
                        <span>{anchorLabel || anchorDeviceId}</span>
                      </div>
                    </div>

                    <div className="field-label">{t('stage3CoordsLabel')}</div>
                    <div className="hub-three-col">
                      <input
                        type="number"
                        step="0.1"
                        className="spatial-input compact-input"
                        value={anchorWorldX}
                        onChange={(e) => setAnchorWorldX(Number(e.target.value))}
                        aria-label={t('stage3WorldX')}
                      />
                      <input
                        type="number"
                        step="0.1"
                        className="spatial-input compact-input"
                        value={anchorWorldY}
                        onChange={(e) => setAnchorWorldY(Number(e.target.value))}
                        aria-label={t('stage3WorldY')}
                      />
                      <input
                        type="number"
                        step="0.1"
                        className="spatial-input compact-input"
                        value={anchorWorldZ}
                        onChange={(e) => setAnchorWorldZ(Number(e.target.value))}
                        aria-label={t('stage3WorldZ')}
                      />
                    </div>

                    <button
                      type="button"
                      className="spatial-cta-btn"
                      data-testid="pin-anchor-btn"
                      disabled={busyAnchor || !anchorDeviceId}
                      onClick={() => void handlePinAnchor()}
                    >
                      <PinIcon size={16} />
                      <span>{t('stage3PinBtn')}</span>
                    </button>
                  </>
                )}

                {anchorFeedback && (
                  <div
                    className={`deck-result-bar ${anchorFeedback.ok ? 'is-ok' : 'is-error'}`}
                    data-testid="anchor-feedback-bar"
                    role="status"
                  >
                    {anchorFeedback.text}
                  </div>
                )}
              </div>

              <div className="mode-card">
                <h3>{t('stage3PinnedListTitle', { count: anchors.length })}</h3>
                {anchors.length === 0 ? (
                  <p className="tile-sub">{t('stage3PinnedEmpty')}</p>
                ) : (
                  <div className="hub-entries-list" data-testid="pinned-anchors-list">
                    {anchors.map((a) => (
                      <div key={a.device_id} className="hub-entry-row" data-testid={`anchor-item-${a.device_id}`}>
                        <div>
                          <div className="radar-card-name">
                            {a.label} {a.room_id ? `· ${a.room_id}` : ''}
                          </div>
                          <div className="radar-card-sub">
                            ({a.world_x.toFixed(1)}m, {a.world_y.toFixed(1)}m, {a.world_z.toFixed(1)}m)
                          </div>
                        </div>
                        <button
                          type="button"
                          className="mini-action-btn"
                          data-testid={`unpin-anchor-${a.device_id}`}
                          disabled={busyAnchor}
                          onClick={() => void handleDeleteAnchor(a.device_id)}
                        >
                          {t('stage3UnpinBtn')}
                        </button>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            </div>
          )}
        </div>
      )}
    </section>
  )
}
