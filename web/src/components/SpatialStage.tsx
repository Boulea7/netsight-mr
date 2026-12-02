import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { BoxEntity, Entity, Reality, SceneGraph, UnlitMaterial, useSpatialReady } from '@webspatial/react-sdk'
import type {
  ActionEvent,
  AestheticTheme,
  ConnectionMode,
  DeviceNode,
  HostTelemetry,
  RamBudget,
  SignalAction,
} from '../protocol/types'
import type { AcquisitionState } from '../engine/fsm'
import { BezierTether, type TetherAnchorPoints } from './BezierTether'
import { LiveDeviceFeed } from './LiveDeviceFeed'
import { SignalActionDeck } from './SignalActionDeck'
import { DeviceKindIcon } from './Icons'

interface SpatialStageProps {
  devices: DeviceNode[]
  ram: RamBudget
  host: HostTelemetry
  acquisition: AcquisitionState
  mode: ConnectionMode
  theme: AestheticTheme
  latestEvent: ActionEvent | null
  errorBanner: string | null
  busyActionId: string | null
  getStreamUrl: (device: DeviceNode) => string | undefined
  getSnapshotUrl: (device: DeviceNode) => string | undefined
  onGazeEnter: (deviceId: string) => void
  onGazeLeave: (deviceId: string) => void
  onSelectDevice: (deviceId: string) => void
  onOpenDeck: () => void
  onCloseDeck: () => void
  onExecuteAction: (deviceId: string, action: SignalAction, confirmed: boolean) => void
}

function getFeedPlacementClass(_device: DeviceNode): string {
  // Anchored in the dedicated mid-left unobstructed spatial pocket between Camera Uplink (top)
  // and Console Deck (bottom), facing Workstation Mac & Room Lighting cleanly across the tether span.
  return 'feed-pos-mid-left'
}

export function SpatialStage({
  devices,
  ram,
  host,
  acquisition,
  mode,
  theme,
  latestEvent,
  errorBanner,
  busyActionId,
  getStreamUrl,
  getSnapshotUrl,
  onGazeEnter,
  onGazeLeave,
  onSelectDevice,
  onOpenDeck,
  onCloseDeck,
  onExecuteAction,
}: SpatialStageProps) {
  const spatialReady = useSpatialReady()
  const stageRef = useRef<HTMLDivElement | null>(null)
  const feedRef = useRef<HTMLDivElement | null>(null)
  const deckRef = useRef<HTMLDivElement | null>(null)
  const deviceRefs = useRef<Record<string, HTMLButtonElement | null>>({})

  const [tetherPoints, setTetherPoints] = useState<TetherAnchorPoints | null>(null)
  const [parallax, setParallax] = useState({ x: 0, y: 0 })

  const lockedDevice = devices.find((d) => d.id === acquisition.lockedDeviceId) ?? null
  const roomLightNode = devices.find((d) => d.id === 'room-lighting')
  const roomLightDimmed = Boolean(roomLightNode?.state.dimmed || roomLightNode?.state.isolated)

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
        feedTarget = { x: width * 0.48, y: height * 0.25 }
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

  return (
    <div
      ref={stageRef}
      className={`spatial-stage ${roomLightDimmed ? 'room-dimmed' : ''}`}
      data-testid="spatial-stage"
      data-phase={acquisition.phase}
      onPointerMove={handleStagePointerMove}
      enable-xr-monitor
    >
      {/* Simulated 3D MR Spatial Studio Backdrop */}
      <div
        className="spatial-room-backdrop"
        style={{
          transform: `translate3d(${(-parallax.x).toFixed(1)}px, ${(-parallax.y).toFixed(1)}px, 0)`,
        }}
        aria-hidden="true"
      >
        <svg className="room-wireframe-svg" viewBox="0 0 1200 760" preserveAspectRatio="none">
          {/* Perspective studio walls & desk geometry */}
          <defs>
            <radialGradient id="room-ceiling-glow" cx="62%" cy="18%" r="48%">
              <stop
                offset="0%"
                stopColor={roomLightDimmed ? 'rgba(255, 174, 43, 0.14)' : 'rgba(54, 229, 255, 0.24)'}
              />
              <stop offset="100%" stopColor="rgba(54, 229, 255, 0)" />
            </radialGradient>
            <linearGradient id="desk-plane-grad" x1="0%" y1="0%" x2="0%" y2="100%">
              <stop offset="0%" stopColor="rgba(54, 229, 255, 0.12)" />
              <stop offset="100%" stopColor="rgba(54, 229, 255, 0.02)" />
            </linearGradient>
          </defs>
          <rect x="0" y="0" width="1200" height="760" fill="url(#room-ceiling-glow)" />

          {/* Back wall horizon frame */}
          <rect x="190" y="120" width="820" height="390" className="room-line" fill="none" />
          <line x1="0" y1="0" x2="190" y2="120" className="room-line" />
          <line x1="1200" y1="0" x2="1010" y2="120" className="room-line" />
          <line x1="0" y1="760" x2="190" y2="510" className="room-line" />
          <line x1="1200" y1="760" x2="1010" y2="510" className="room-line" />

          {/* Studio desk surface silhouette */}
          <polygon points="115,590 250,455 830,455 960,590" fill="url(#desk-plane-grad)" className="room-desk-line" />
          {/* Architectural floor radial scan rings */}
          <ellipse cx="480" cy="545" rx="340" ry="62" className="room-ring" fill="none" />
          <ellipse cx="480" cy="545" rx="205" ry="36" className="room-ring-inner" fill="none" />

          {/* Subtle ceiling luminaire architectural fixture */}
          <rect
            x="470"
            y="84"
            width="230"
            height="12"
            rx="6"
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

      {/* Live Animated Glowing Bézier Data Tether */}
      <BezierTether
        points={tetherPoints}
        device={lockedDevice}
        phase={acquisition.phase}
        theme={theme}
        pulseActionId={acquisition.pulseActionId}
      />

      {/* 4 Gaze-Lockable Physical Spatial Devices */}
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
                aria-label={`${device.name}, ${device.status}, ${device.spatial.depthM} meters away`}
                aria-pressed={isLocked}
              >
                {/* Animated 4-corner tactical optics reticle brackets hugging outer perimeter */}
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

                {/* Holographic scanline sweep on acquired/locked target */}
                {(isAcquiring || isLocked) && <span className="node-scanline" aria-hidden="true" />}

                <div className="device-core-glyph">
                  <DeviceKindIcon kind={device.kind} size={26} />
                </div>

                <div className="device-plate">
                  <div className="device-plate-top">
                    <span className={`device-dot status-${device.status}`} />
                    <span className="device-name">{device.name}</span>
                  </div>
                  <div className="device-plate-meta">
                    <span>{device.spatial.depthM.toFixed(1)}m</span>
                    <span>{device.signal_strength} dBm</span>
                    <span>
                      {isLocked
                        ? 'LOCKED'
                        : isAcquiring
                          ? `LOCK ${Math.round(acquisition.dwellProgress * 100)}%`
                          : device.status.toUpperCase()}
                    </span>
                  </div>
                </div>
              </button>

              {/* When gaze-dwell reaches LOCKED (before deck opens), offer 1-tap Open Deck pill */}
              {isLocked && acquisition.phase === 'LOCKED' && (
                <button
                  type="button"
                  className="open-deck-pill glass-hud"
                  data-testid="open-deck-pill"
                  onClick={onOpenDeck}
                >
                  Open Signal Deck
                </button>
              )}
            </div>
          )
        })}
      </div>

      {/* Floating Live Device Screen Feed (connected via Bézier Tether Branch A) */}
      {lockedDevice && (acquisition.phase === 'LOCKED' || acquisition.phase === 'DECK_OPEN') && (
        <LiveDeviceFeed
          device={lockedDevice}
          host={host}
          mode={mode}
          theme={theme}
          streamUrl={getStreamUrl(lockedDevice)}
          snapshotUrl={getSnapshotUrl(lockedDevice)}
          feedRef={feedRef}
          positionClass={getFeedPlacementClass(lockedDevice)}
          lastActionLabel={
            latestEvent && latestEvent.device_id === lockedDevice.id
              ? `${latestEvent.label} · ${latestEvent.output}`
              : undefined
          }
        />
      )}

      {/* Tiered Signal Action Deck (connected via Bézier Tether Branch B) */}
      {lockedDevice && acquisition.phase === 'DECK_OPEN' && (
        <SignalActionDeck
          device={lockedDevice}
          ram={ram}
          deckRef={deckRef}
          onExecuteAction={onExecuteAction}
          onCloseDeck={onCloseDeck}
          latestEvent={latestEvent}
          errorBanner={errorBanner}
          busyActionId={busyActionId}
        />
      )}

      {/* Minimal unobtrusive reticle guide when scanning with no locked target */}
      {acquisition.phase === 'SCANNING' && (
        <div className="scanning-hint-pill glass-hud" data-testid="scanning-hint" enable-xr>
          <span className="scan-dot" />
          <span>Hover to gaze-acquire or tap any spatial node to deploy Signal Deck</span>
        </div>
      )}
    </div>
  )
}
