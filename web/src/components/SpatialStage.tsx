import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { BoxEntity, Entity, Reality, SceneGraph, UnlitMaterial, useSpatialReady } from '@webspatial/react-sdk'
import type {
  ActionEvent,
  AestheticTheme,
  BridgeLinkState,
  DeviceNode,
  HealthResponse,
  OnboardingStage,
  RamBudget,
  SignalAction,
} from '../protocol/types'
import type { AcquisitionState } from '../engine/fsm'
import { useI18n, type TranslationKey } from '../i18n'
import { BezierTether, type TetherAnchorPoints } from './BezierTether'
import { LiveDeviceFeed } from './LiveDeviceFeed'
import { SignalActionDeck } from './SignalActionDeck'
import { DeviceKindIcon, PinIcon, RadarIcon } from './Icons'

interface SpatialStageProps {
  devices: DeviceNode[]
  ram: RamBudget
  acquisition: AcquisitionState
  linkState: BridgeLinkState
  bridgeUrl: string
  bridgeHealth: HealthResponse | null
  bridgeError: string | null
  scanningLan: boolean
  theme: AestheticTheme
  latestEvent: ActionEvent | null
  errorBanner: string | null
  busyActionId: string | null
  getStreamUrl: (device: DeviceNode) => string | undefined
  getHlsUrl: (device: DeviceNode) => string | undefined
  onNegotiateWhep: (deviceId: string, sdpOffer: string) => Promise<string>
  onGazeEnter: (deviceId: string) => void
  onGazeLeave: (deviceId: string) => void
  onSelectDevice: (deviceId: string) => void
  onOpenDeck: () => void
  onCloseDeck: () => void
  onExecuteAction: (deviceId: string, action: SignalAction, confirmed: boolean) => void
  onQuickAutoPair: () => Promise<void>
  onRetryProbe: () => Promise<void>
  onScanDiscovery: () => Promise<void>
  onOpenWizardStage: (stage: OnboardingStage, device?: DeviceNode) => void
}

function getFeedPlacementClass(_device: DeviceNode): string {
  return 'feed-pos-mid-left'
}

function statusBadgeKey(status: DeviceNode['status']): TranslationKey {
  switch (status) {
    case 'online':
      return 'statusOnline'
    case 'offline':
      return 'statusOffline'
    case 'dimmed':
      return 'statusDimmed'
    case 'isolated':
      return 'statusIsolated'
    case 'alert':
      return 'statusAlert'
    case 'pairing_required':
      return 'statusPairingRequired'
    case 'configured':
      return 'statusConfigured'
  }
}

export function SpatialStage({
  devices,
  ram,
  acquisition,
  linkState,
  bridgeUrl,
  bridgeHealth,
  bridgeError,
  scanningLan,
  theme,
  latestEvent,
  errorBanner,
  busyActionId,
  getStreamUrl,
  getHlsUrl,
  onNegotiateWhep,
  onGazeEnter,
  onGazeLeave,
  onSelectDevice,
  onOpenDeck,
  onCloseDeck,
  onExecuteAction,
  onQuickAutoPair,
  onRetryProbe,
  onScanDiscovery,
  onOpenWizardStage,
}: SpatialStageProps) {
  const { t } = useI18n()
  const spatialReady = useSpatialReady()
  const stageRef = useRef<HTMLDivElement | null>(null)
  const feedRef = useRef<HTMLDivElement | null>(null)
  const deckRef = useRef<HTMLDivElement | null>(null)
  const deviceRefs = useRef<Record<string, HTMLButtonElement | null>>({})

  const [tetherPoints, setTetherPoints] = useState<TetherAnchorPoints | null>(null)
  const [parallax, setParallax] = useState({ x: 0, y: 0 })
  const [autoPairing, setAutoPairing] = useState(false)

  const isPaired = linkState === 'connected' || linkState === 'reconnecting'
  const lockedDevice = devices.find((d) => d.id === acquisition.lockedDeviceId) ?? null
  const dimmedLightNode = devices.find(
    (d) => d.kind === 'smart_node' && Boolean(d.state.dimmed || d.state.isolated),
  )
  const roomLightDimmed = Boolean(dimmedLightNode)

  const recomputeTether = useCallback(() => {
    const stageEl = stageRef.current
    if (!stageEl || !lockedDevice || (acquisition.phase !== 'LOCKED' && acquisition.phase !== 'DECK_OPEN')) {
      setTetherPoints(null)
      return
    }

    const stageRect = stageEl.getBoundingClientRect()
    const width = stageRect.width || 1100
    const height = stageRect.height || 700
    const devEl = deviceRefs.current[lockedDevice.id]
    const feedEl = feedRef.current
    const deckEl = deckRef.current

    const hasMeasuredLayout = stageRect.width > 0 && stageRect.height > 0

    let origin: { x: number; y: number }
    if (devEl && hasMeasuredLayout) {
      const r = devEl.getBoundingClientRect()
      origin = {
        x: r.left - stageRect.left + r.width / 2,
        y: r.top - stageRect.top + r.height / 2,
      }
    } else {
      origin = {
        x: (lockedDevice.spatial.xPct / 100) * width,
        y: (lockedDevice.spatial.yPct / 100) * height,
      }
    }

    let feedTarget: { x: number; y: number } | null = null
    if (feedEl) {
      if (hasMeasuredLayout) {
        const fr = feedEl.getBoundingClientRect()
        const feedCenterX = fr.left - stageRect.left + fr.width / 2
        const connectLeft = feedCenterX > origin.x
        feedTarget = {
          x: connectLeft ? fr.left - stageRect.left : fr.right - stageRect.left,
          y: fr.top - stageRect.top + fr.height * 0.48,
        }
      } else {
        feedTarget = { x: width * 0.32, y: height * 0.48 }
      }
    }

    let deckTarget: { x: number; y: number } | null = null
    if (deckEl && acquisition.phase === 'DECK_OPEN') {
      if (hasMeasuredLayout) {
        const dr = deckEl.getBoundingClientRect()
        deckTarget = {
          x: dr.left - stageRect.left,
          y: dr.top - stageRect.top + Math.min(180, dr.height * 0.34),
        }
      } else {
        deckTarget = { x: width * 0.72, y: height * 0.42 }
      }
    }

    setTetherPoints({ origin, feedTarget, deckTarget, width, height })
  }, [lockedDevice, acquisition.phase])

  useLayoutEffect(() => {
    recomputeTether()
  }, [recomputeTether, devices, theme])

  useEffect(() => {
    const stageEl = stageRef.current
    if (!stageEl || typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(() => recomputeTether())
    ro.observe(stageEl)
    window.addEventListener('resize', recomputeTether)
    return () => {
      ro.disconnect()
      window.removeEventListener('resize', recomputeTether)
    }
  }, [recomputeTether])

  const handleStagePointerMove = (e: React.PointerEvent<HTMLDivElement>) => {
    const rect = e.currentTarget.getBoundingClientRect()
    if (!rect.width || !rect.height) return
    const nx = (e.clientX - rect.left) / rect.width - 0.5
    const ny = (e.clientY - rect.top) / rect.height - 0.5
    setParallax({ x: nx * 10, y: ny * 7 })
  }

  const handleOneTapPair = async () => {
    setAutoPairing(true)
    try {
      await onQuickAutoPair()
    } finally {
      setAutoPairing(false)
    }
  }

  return (
    <div
      ref={stageRef}
      className={`spatial-stage ${roomLightDimmed ? 'room-dimmed' : ''}`}
      data-testid="spatial-stage"
      data-phase={acquisition.phase}
      onPointerMove={handleStagePointerMove}
      enable-xr-monitor
    >
      {/* Kiroshi Spatial Architecture & Radar Sweep Backdrop */}
      <div
        className="spatial-room-backdrop"
        style={{
          transform: `translate3d(${(-parallax.x).toFixed(1)}px, ${(-parallax.y).toFixed(1)}px, 0)`,
        }}
        aria-hidden="true"
      >
        <svg className="room-wireframe-svg" viewBox="0 0 1200 760" preserveAspectRatio="none">
          <defs>
            <radialGradient id="room-ceiling-glow" cx="56%" cy="22%" r="52%">
              <stop
                offset="0%"
                stopColor={roomLightDimmed ? 'rgba(255, 174, 43, 0.14)' : 'rgba(54, 229, 255, 0.22)'}
              />
              <stop offset="100%" stopColor="rgba(54, 229, 255, 0)" />
            </radialGradient>
            <linearGradient id="desk-plane-grad" x1="0%" y1="0%" x2="0%" y2="100%">
              <stop offset="0%" stopColor="rgba(54, 229, 255, 0.1)" />
              <stop offset="100%" stopColor="rgba(54, 229, 255, 0.01)" />
            </linearGradient>
          </defs>
          <rect x="0" y="0" width="1200" height="760" fill="url(#room-ceiling-glow)" />

          <rect x="190" y="120" width="820" height="390" className="room-line" fill="none" />
          <line x1="0" y1="0" x2="190" y2="120" className="room-line" />
          <line x1="1200" y1="0" x2="1010" y2="120" className="room-line" />
          <line x1="0" y1="760" x2="190" y2="510" className="room-line" />
          <line x1="1200" y1="760" x2="1010" y2="510" className="room-line" />

          <polygon points="115,590 250,455 830,455 960,590" fill="url(#desk-plane-grad)" className="room-desk-line" />
          <ellipse cx="520" cy="545" rx="350" ry="64" className="room-ring" fill="none" />
          <ellipse cx="520" cy="545" rx="210" ry="38" className="room-ring-inner" fill="none" />
          <rect
            x="485"
            y="84"
            width="230"
            height="10"
            rx="5"
            className={`room-fixture-light ${roomLightDimmed ? 'is-dimmed' : ''}`}
          />
        </svg>
      </div>

      {/* Native WebSpatial <Reality> 3D indicator badge (mounts inside PICO OS 6 SpaceWebAppRuntime) */}
      {spatialReady && (
        <div className="xr-reality-anchor" aria-hidden="true">
          <Reality
            style={
              {
                width: 84,
                height: 84,
                '--xr-depth': 80,
                '--xr-back': 36,
              } as React.CSSProperties
            }
          >
            <UnlitMaterial
              id="netsightAnchorMat"
              color={theme === 'cyber-optics' ? '#36e5ff' : '#0099cc'}
            />
            <SceneGraph>
              <Entity>
                <BoxEntity width={0.07} height={0.07} depth={0.07} materials={['netsightAnchorMat']} />
              </Entity>
            </SceneGraph>
          </Reality>
        </div>
      )}

      {/* Stage Quick Actions Bar (visible when paired & devices exist) */}
      {isPaired && devices.length > 0 && (
        <div className="stage-top-toolbar" data-testid="stage-top-toolbar">
          <span className="stage-count-chip glass-hud">
            <span className="scan-dot" />
            <span>{t('stageDeviceCount', { count: devices.length })}</span>
          </span>
          <button
            type="button"
            className="stage-tool-btn glass-hud"
            data-testid="stage-quick-scan-btn"
            disabled={scanningLan}
            onClick={() => void onScanDiscovery()}
          >
            <RadarIcon size={16} />
            <span>{scanningLan ? t('stageScanningBusy') : t('stageQuickScan')}</span>
          </button>
          <button
            type="button"
            className="stage-tool-btn glass-hud"
            data-testid="stage-open-wizard-btn"
            onClick={() => onOpenWizardStage(2)}
          >
            <span>{t('stageQuickWizard')}</span>
          </button>
        </div>
      )}

      {/* Live Animated Glowing Bézier Data Tether */}
      <BezierTether
        points={tetherPoints}
        device={lockedDevice}
        phase={acquisition.phase}
        theme={theme}
        pulseActionId={acquisition.pulseActionId}
      />

      {/* Truthful Kiroshi Onboarding Card when Unpaired or Zero Real Devices */}
      {(!isPaired || devices.length === 0) && (
        <div className="stage-onboarding-center" data-testid="stage-onboarding-overlay">
          <div className="stage-onboarding-card glass-hud" enable-xr>
            <div className="stage-radar-emblem" aria-hidden="true">
              <svg className="stage-radar-svg" viewBox="0 0 112 112">
                <circle cx="56" cy="56" r="48" className="radar-ring" />
                <circle cx="56" cy="56" r="30" className="radar-ring" />
                <circle cx="56" cy="56" r="14" className="radar-ring" />
                <g className="radar-sweep-arm">
                  <line x1="56" y1="56" x2="56" y2="10" stroke="var(--ns-cyan)" strokeWidth="2.2" />
                  <circle cx="56" cy="10" r="3" fill="var(--ns-amber)" />
                </g>
                <circle cx="56" cy="56" r="3.5" fill="var(--ns-cyan)" />
              </svg>
            </div>

            <div className="deck-eyebrow">{t('stageUnpairedEyebrow')}</div>

            {!isPaired ? (
              <>
                <h1 className="onboarding-hero-title">{t('stageUnpairedTitle')}</h1>
                <p className="onboarding-hero-desc">{t('stageUnpairedDesc')}</p>

                {bridgeHealth ? (
                  <div className="onboarding-probe-banner is-ok" data-testid="stage-probe-ok">
                    <div>
                      <strong>
                        {t('stageBridgeDetected', {
                          service: bridgeHealth.service,
                          version: bridgeHealth.version,
                          hostname: bridgeHealth.hostname || 'Mac',
                        })}
                      </strong>
                      <div className="tile-sub">
                        {t('stageCountsSummary', {
                          total: bridgeHealth.devices_count,
                          live: bridgeHealth.live_ready_count,
                          pairing: bridgeHealth.pairing_required_count,
                        })}
                      </div>
                    </div>
                  </div>
                ) : (
                  <div className="onboarding-probe-banner is-offline" data-testid="stage-probe-offline">
                    <div>
                      <strong>{t('stageBridgeOffline', { url: bridgeUrl })}</strong>
                      <div className="tile-sub">{bridgeError || t('stageBridgeOfflineHint')}</div>
                    </div>
                  </div>
                )}

                <div className="onboarding-cta-row">
                  {bridgeHealth?.auto_pair_available && (
                    <button
                      type="button"
                      className="spatial-cta-btn"
                      data-testid="stage-auto-pair-btn"
                      disabled={autoPairing}
                      onClick={() => void handleOneTapPair()}
                    >
                      {t('stageAutoPairCta')}
                    </button>
                  )}
                  <button
                    type="button"
                    className={bridgeHealth?.auto_pair_available ? 'spatial-secondary-btn' : 'spatial-cta-btn'}
                    data-testid="stage-wizard-cta-btn"
                    onClick={() => onOpenWizardStage(bridgeHealth ? 1 : 0)}
                  >
                    {t('stageOpenWizardCta')}
                  </button>
                  {!bridgeHealth && (
                    <button
                      type="button"
                      className="spatial-secondary-btn"
                      data-testid="stage-retry-probe-btn"
                      onClick={() => void onRetryProbe()}
                    >
                      {t('stageRetryProbeCta')}
                    </button>
                  )}
                </div>
              </>
            ) : (
              <>
                <h2 className="onboarding-hero-title">{t('stageZeroDevicesTitle')}</h2>
                <p className="onboarding-hero-desc">{t('stageZeroDevicesDesc')}</p>
                <div className="onboarding-cta-row">
                  <button
                    type="button"
                    className="spatial-cta-btn"
                    data-testid="stage-scan-now-btn"
                    disabled={scanningLan}
                    onClick={() => void onScanDiscovery()}
                  >
                    <RadarIcon size={18} />
                    <span>{scanningLan ? t('stageScanningBusy') : t('stageScanNowCta')}</span>
                  </button>
                  <button
                    type="button"
                    className="spatial-secondary-btn"
                    data-testid="stage-open-hubs-btn"
                    onClick={() => onOpenWizardStage(2)}
                  >
                    {t('stageOpenHubsCta')}
                  </button>
                </div>
              </>
            )}
          </div>
        </div>
      )}

      {/* Real Discovered Spatial Devices */}
      {isPaired && devices.length > 0 && (
        <div className="spatial-devices-layer">
          {devices.map((device) => {
            const isLocked =
              acquisition.lockedDeviceId === device.id &&
              (acquisition.phase === 'LOCKED' || acquisition.phase === 'DECK_OPEN')
            const isAcquiring =
              acquisition.phase === 'ACQUIRING' && acquisition.gazedDeviceId === device.id
            const isGazed = acquisition.gazedDeviceId === device.id

            const dwellRadius = 31
            const dwellCirc = 2 * Math.PI * dwellRadius
            const dwellOffset = dwellCirc * (1 - (isAcquiring ? acquisition.dwellProgress : isLocked ? 1 : 0))

            return (
              <div
                key={device.id}
                className="device-anchor-wrap"
                style={{
                  left: `${device.spatial.xPct}%`,
                  top: `${device.spatial.yPct}%`,
                }}
              >
                <button
                  ref={(el) => {
                    deviceRefs.current[device.id] = el
                  }}
                  type="button"
                  className={`spatial-device-node kind-${device.kind} status-${device.status} ${
                    isLocked ? 'is-locked' : isAcquiring ? 'is-acquiring' : isGazed ? 'is-gazed' : ''
                  }`}
                  data-testid={`device-node-${device.id}`}
                  data-lock-state={isLocked ? 'locked' : isAcquiring ? 'acquiring' : 'idle'}
                  onPointerEnter={() => onGazeEnter(device.id)}
                  onPointerLeave={() => onGazeLeave(device.id)}
                  onClick={() => onSelectDevice(device.id)}
                  onSpatialTap={() => onSelectDevice(device.id)}
                  enable-xr
                  aria-label={`${device.name}, ${t(statusBadgeKey(device.status))}, ${device.spatial.depthM}m`}
                  aria-pressed={isLocked}
                >
                  {/* Animated 4-corner Kiroshi optics reticle brackets */}
                  <svg className="optics-brackets-svg" viewBox="0 0 184 116" preserveAspectRatio="none" aria-hidden="true">
                    <g className="bracket-corners">
                      <path d="M 8 28 L 8 8 L 28 8" />
                      <path d="M 156 8 L 176 8 L 176 28" />
                      <path d="M 176 88 L 176 108 L 156 108" />
                      <path d="M 28 108 L 8 108 L 8 88" />
                    </g>
                  </svg>

                  {(isAcquiring || isLocked) && (
                    <svg className="dwell-ring-svg" viewBox="0 0 76 76" aria-hidden="true">
                      <circle
                        cx="38"
                        cy="38"
                        r={dwellRadius}
                        className="dwell-ring"
                        strokeDasharray={dwellCirc}
                        strokeDashoffset={dwellOffset}
                        transform="rotate(-90 38 38)"
                      />
                    </svg>
                  )}

                  {(isAcquiring || isLocked) && <span className="node-scanline" aria-hidden="true" />}

                  {device.anchor && (
                    <span className="node-anchor-pin" title={t('stageNodeAnchored')}>
                      <PinIcon size={12} />
                    </span>
                  )}

                  <div className="device-core-glyph">
                    <DeviceKindIcon kind={device.kind} size={26} />
                  </div>

                  <div className="device-plate">
                    <div className="device-plate-top">
                      <span className={`device-dot status-${device.status}`} />
                      <span className="device-name">{device.name}</span>
                    </div>
                    <div className="device-plate-meta">
                      <span>{device.protocol.toUpperCase()}</span>
                      {device.ip && <span>{device.ip}</span>}
                      <span>
                        {isLocked
                          ? t('stageNodeLocked')
                          : isAcquiring
                            ? t('stageNodeLockPct', { pct: Math.round(acquisition.dwellProgress * 100) })
                            : t(statusBadgeKey(device.status))}
                      </span>
                    </div>
                  </div>
                </button>

                {isLocked && acquisition.phase === 'LOCKED' && (
                  <button
                    type="button"
                    className="open-deck-pill glass-hud"
                    data-testid="open-deck-pill"
                    onClick={onOpenDeck}
                  >
                    {t('stageOpenDeck')}
                  </button>
                )}
              </div>
            )
          })}
        </div>
      )}

      {/* Floating Live Video / Kiroshi Optical Diagnostic Card (Tether Branch A) */}
      {lockedDevice && (acquisition.phase === 'LOCKED' || acquisition.phase === 'DECK_OPEN') && (
        <LiveDeviceFeed
          device={lockedDevice}
          linkState={linkState}
          streamUrl={getStreamUrl(lockedDevice)}
          hlsUrl={getHlsUrl(lockedDevice)}
          onNegotiateWhep={onNegotiateWhep}
          onOpenProtocolHubs={(dev) => onOpenWizardStage(2, dev)}
          onPinDevice={(dev) => onOpenWizardStage(3, dev)}
          feedRef={feedRef}
          positionClass={getFeedPlacementClass(lockedDevice)}
          lastActionLabel={
            latestEvent && latestEvent.device_id === lockedDevice.id
              ? `${latestEvent.label} · ${latestEvent.output}`
              : undefined
          }
        />
      )}

      {/* Tiered Signal Action Deck (Tether Branch B) */}
      {lockedDevice && acquisition.phase === 'DECK_OPEN' && (
        <SignalActionDeck
          device={lockedDevice}
          ram={ram}
          deckRef={deckRef}
          onExecuteAction={onExecuteAction}
          onCloseDeck={onCloseDeck}
          onOpenProtocolHubs={(dev) => onOpenWizardStage(2, dev)}
          latestEvent={latestEvent}
          errorBanner={errorBanner}
          busyActionId={busyActionId}
        />
      )}

      {/* Minimal reticle guide when paired with live devices and scanning */}
      {isPaired && devices.length > 0 && acquisition.phase === 'SCANNING' && (
        <div className="scanning-hint-pill glass-hud" data-testid="scanning-hint" enable-xr>
          <span className="scan-dot" />
          <span>{t('stageScanningHint')}</span>
        </div>
      )}
    </div>
  )
}
