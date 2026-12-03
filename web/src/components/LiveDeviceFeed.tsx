import { useEffect, useMemo, useRef, useState } from 'react'
import type { BridgeLinkState, DeviceNode, OnboardingStatus } from '../protocol/types'
import { buildGazeDropBeamUrl, isGazeDropEligible } from '../bridge/client'
import { useI18n, type TranslationKey } from '../i18n'
import { BeamIcon, DeviceKindIcon, PinIcon } from './Icons'

type VideoTransport = 'mjpeg' | 'video' | 'whep'

interface LiveDeviceFeedProps {
  device: DeviceNode
  linkState: BridgeLinkState
  streamUrl?: string
  hlsUrl?: string
  onNegotiateWhep?: (deviceId: string, sdpOffer: string) => Promise<string>
  onOpenProtocolHubs: (device?: DeviceNode) => void
  onPinDevice?: (device: DeviceNode) => void
  feedRef?: React.RefObject<HTMLDivElement | null>
  positionClass: string
  lastActionLabel?: string
}

function isDirectVideoUrl(url: string): boolean {
  return /\.(m3u8|mp4|webm)(\?|$)/i.test(url)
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

function statusChipKey(status: DeviceNode['status']): TranslationKey {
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

export function LiveDeviceFeed({
  device,
  linkState,
  streamUrl,
  hlsUrl,
  onNegotiateWhep,
  onOpenProtocolHubs,
  onPinDevice,
  feedRef,
  positionClass,
  lastActionLabel,
}: LiveDeviceFeedProps) {
  const { t } = useI18n()
  const whepVideoRef = useRef<HTMLVideoElement | null>(null)
  const [streamError, setStreamError] = useState(false)
  const [retryEpoch, setRetryEpoch] = useState(0)
  const [preferredTransport, setPreferredTransport] = useState<VideoTransport | null>(null)

  const bridgePaired = linkState === 'connected' || linkState === 'reconnecting'

  // Determine real video transports exposed by this device (zero fake fallbacks!)
  const availableTransports = useMemo<VideoTransport[]>(() => {
    if (!bridgePaired || !device.has_video) return []
    const list: VideoTransport[] = []
    if (hlsUrl || (streamUrl && isDirectVideoUrl(streamUrl))) {
      list.push('video')
    }
    if (streamUrl && !isDirectVideoUrl(streamUrl)) {
      list.push('mjpeg')
    }
    if (device.whep_url && onNegotiateWhep && typeof RTCPeerConnection !== 'undefined') {
      list.push('whep')
    }
    return list
  }, [bridgePaired, device.has_video, device.whep_url, hlsUrl, onNegotiateWhep, streamUrl])

  const activeTransport: VideoTransport | null = useMemo(() => {
    if (availableTransports.length === 0) return null
    if (preferredTransport && availableTransports.includes(preferredTransport)) {
      return preferredTransport
    }
    // Prefer MJPEG when `/stream/:id.mjpeg` is directly exposed for instant compatibility,
    // otherwise HLS/direct <video> or WHEP WebRTC.
    if (availableTransports.includes('mjpeg')) return 'mjpeg'
    return availableTransports[0]
  }, [availableTransports, preferredTransport])

  useEffect(() => {
    setStreamError(false)
    setPreferredTransport(null)
  }, [device.id, streamUrl, hlsUrl, device.whep_url])

  // Real WHEP SDP offer->answer negotiation when activeTransport === 'whep'
  useEffect(() => {
    if (activeTransport !== 'whep' || streamError || !onNegotiateWhep) return
    if (typeof RTCPeerConnection === 'undefined') {
      setStreamError(true)
      return
    }

    let cancelled = false
    const pc = new RTCPeerConnection()
    pc.addTransceiver('video', { direction: 'recvonly' })
    pc.addTransceiver('audio', { direction: 'recvonly' })

    pc.ontrack = (evt) => {
      const videoEl = whepVideoRef.current
      if (videoEl && evt.streams[0]) {
        videoEl.srcObject = evt.streams[0]
      }
    }

    pc.onconnectionstatechange = () => {
      if (!cancelled && (pc.connectionState === 'failed' || pc.connectionState === 'disconnected')) {
        setStreamError(true)
      }
    }

    void (async () => {
      try {
        const offer = await pc.createOffer()
        await pc.setLocalDescription(offer)
        if (!offer.sdp || cancelled) return
        const answerSdp = await onNegotiateWhep(device.id, offer.sdp)
        if (cancelled) return
        await pc.setRemoteDescription({ type: 'answer', sdp: answerSdp })
      } catch {
        if (!cancelled) setStreamError(true)
      }
    })()

    return () => {
      cancelled = true
      pc.close()
    }
  }, [activeTransport, device.id, onNegotiateWhep, retryEpoch, streamError])

  const showLiveVideo = Boolean(activeTransport) && !streamError
  const directVideoSrc = hlsUrl || (streamUrl && isDirectVideoUrl(streamUrl) ? streamUrl : undefined)

  // Honest real telemetry pills — strictly from real fields on device, never invented numbers!
  const realMetricPills = useMemo(() => {
    const pills: string[] = []
    if (typeof device.metrics.cpu_percent === 'number') {
      pills.push(`CPU ${device.metrics.cpu_percent.toFixed(0)}%`)
    }
    if (typeof device.metrics.ram_percent === 'number') {
      pills.push(`MEM ${device.metrics.ram_percent.toFixed(0)}%`)
    }
    if (typeof device.metrics.thermal_c === 'number') {
      pills.push(`${device.metrics.thermal_c.toFixed(1)}°C`)
    }
    if (typeof device.metrics.fps === 'number') {
      pills.push(`${device.metrics.fps} FPS`)
    }
    if (typeof device.metrics.bitrate_mbps === 'number') {
      pills.push(`${device.metrics.bitrate_mbps.toFixed(1)} Mbps`)
    }
    if (typeof device.metrics.brightness_pct === 'number') {
      pills.push(`LUMA ${device.metrics.brightness_pct}%`)
    }
    if (typeof device.metrics.power_watts === 'number') {
      pills.push(`${device.metrics.power_watts.toFixed(1)}W`)
    }
    if (pills.length < 3 && device.latency_ms > 0) {
      pills.push(t('feedLatency', { ms: device.latency_ms.toFixed(1) }))
    }
    if (pills.length < 3 && device.signal_strength !== 0) {
      pills.push(t('feedSignal', { dbm: device.signal_strength }))
    }
    if (pills.length < 3 && device.port) {
      pills.push(t('feedPort', { port: device.port }))
    }
    return pills.slice(0, 3)
  }, [device, t])

  const gazeDropEligible = isGazeDropEligible(device)
  const gazeDropUrl = gazeDropEligible ? buildGazeDropBeamUrl(device) : ''

  const sourceSubtitle = !showLiveVideo
    ? t('feedSourceDiagnostic')
    : activeTransport === 'mjpeg'
      ? t('feedSourceMjpeg')
      : activeTransport === 'whep'
        ? t('feedSourceWhep')
        : t('feedSourceHls')

  const diagnosticTitle = !bridgePaired
    ? t('feedBridgeUnpairedTitle')
    : streamError
      ? t('feedStreamErrorTitle')
      : t('feedNoStreamTitle')

  const diagnosticDesc = !bridgePaired
    ? t('feedBridgeUnpairedDesc')
    : streamError
      ? t('feedStreamErrorDesc')
      : t('feedNoStreamDesc')

  const addressDisplay = device.ip || device.host
    ? `${device.ip || device.host}${device.port ? `:${device.port}` : ''}`
    : t('metricUnavailable')

  const vendorModel = [device.vendor || device.manufacturer, device.model].filter(Boolean).join(' · ')

  const cycleTransport = () => {
    if (availableTransports.length < 2 || !activeTransport) return
    const idx = availableTransports.indexOf(activeTransport)
    setStreamError(false)
    setPreferredTransport(availableTransports[(idx + 1) % availableTransports.length])
  }

  return (
    <aside
      ref={feedRef}
      className={`live-device-feed glass-hud ${positionClass}`}
      data-testid="live-device-feed"
      enable-xr
      aria-label={t('feedAriaLabel', { name: device.name })}
    >
      <div className="feed-header">
        <div className="feed-title-group">
          <span className="feed-icon-badge">
            <DeviceKindIcon kind={device.kind} size={18} />
          </span>
          <div className="feed-title-wrap">
            <div className="feed-title">{device.name}</div>
            <div className="feed-subtitle">
              {device.spatial.zone} · {sourceSubtitle}
            </div>
          </div>
        </div>
        <span className={`status-chip status-${device.status}`}>
          {t(statusChipKey(device.status))}
        </span>
      </div>

      {showLiveVideo ? (
        <div className="feed-viewport" data-testid="live-video-viewport">
          {activeTransport === 'mjpeg' && streamUrl && (
            <img
              key={`${device.id}-mjpeg-${retryEpoch}`}
              className="feed-mjpeg"
              data-testid="live-mjpeg-img"
              src={streamUrl}
              alt={t('feedAriaLabel', { name: device.name })}
              onError={() => setStreamError(true)}
            />
          )}

          {activeTransport === 'video' && directVideoSrc && (
            <video
              key={`${device.id}-video-${retryEpoch}`}
              className="feed-video"
              data-testid="live-video-element"
              src={directVideoSrc}
              autoPlay
              muted
              playsInline
              onError={() => setStreamError(true)}
            />
          )}

          {activeTransport === 'whep' && (
            <video
              ref={whepVideoRef}
              key={`${device.id}-whep-${retryEpoch}`}
              className="feed-video"
              data-testid="live-whep-video"
              autoPlay
              muted
              playsInline
              onError={() => setStreamError(true)}
            />
          )}

          {/* Pure-CSS Kiroshi scanline & tactical optical frame overlay */}
          <div className="kiroshi-video-overlay" aria-hidden="true">
            <span className="kiroshi-live-badge">{t('feedLiveBadge')}</span>
            {availableTransports.length > 1 && (
              <button
                type="button"
                className="kiroshi-source-switch"
                onClick={cycleTransport}
                title={t('feedSwitchSource')}
              >
                {activeTransport?.toUpperCase()}
              </button>
            )}
          </div>
        </div>
      ) : (
        <div className="optical-diagnostic-card" data-testid="optical-diagnostic-card">
          <div className="diag-header-row">
            <span className="diag-headline">{diagnosticTitle}</span>
            <span
              className={`onboarding-badge badge-${device.onboarding_status.toLowerCase()}`}
              data-testid="diag-onboarding-badge"
            >
              {t(onboardingBadgeKey(device.onboarding_status))}
            </span>
          </div>

          <p className="diag-desc">{diagnosticDesc}</p>

          <dl className="diag-grid">
            <div className="diag-row">
              <dt>{t('feedDiagProtocol')}</dt>
              <dd>{(device.protocols.length > 0 ? device.protocols.join(' / ') : device.protocol).toUpperCase()}</dd>
            </div>
            <div className="diag-row">
              <dt>{t('feedDiagIp')}</dt>
              <dd>{addressDisplay}</dd>
            </div>
            {vendorModel && (
              <div className="diag-row">
                <dt>{t('feedDiagVendor')}</dt>
                <dd>{vendorModel}</dd>
              </div>
            )}
            {device.pairing_hint && (
              <div className="diag-row diag-row-full">
                <dt>{t('feedDiagHint')}</dt>
                <dd>{device.pairing_hint}</dd>
              </div>
            )}
          </dl>

          <div className="diag-actions-row">
            <button
              type="button"
              className="diag-action-btn is-primary"
              data-testid="diag-open-hubs-btn"
              onClick={() => onOpenProtocolHubs(device)}
            >
              {t('feedOpenHubsBtn')}
            </button>

            {streamError && device.has_video && (
              <button
                type="button"
                className="diag-action-btn"
                data-testid="diag-retry-stream-btn"
                onClick={() => {
                  setStreamError(false)
                  setRetryEpoch((n) => n + 1)
                }}
              >
                {t('feedRetryStreamBtn')}
              </button>
            )}

            {gazeDropEligible && (
              <a
                className="diag-action-btn is-gazedrop"
                data-testid="gazedrop-beam-link"
                href={gazeDropUrl}
              >
                <BeamIcon size={14} />
                <span>{t('feedGazeDropBtn')}</span>
              </a>
            )}
          </div>
        </div>
      )}

      {realMetricPills.length > 0 && (
        <div className="feed-metrics-row">
          {realMetricPills.map((pill) => (
            <span key={pill} className="metric-pill">
              {pill}
            </span>
          ))}
        </div>
      )}

      {(showLiveVideo && gazeDropEligible) || onPinDevice ? (
        <div className="feed-quick-links">
          {showLiveVideo && gazeDropEligible && (
            <a
              className="quick-link-chip is-gazedrop"
              data-testid="gazedrop-beam-link"
              href={gazeDropUrl}
            >
              <BeamIcon size={14} />
              <span>{t('feedGazeDropBtn')}</span>
            </a>
          )}
          {onPinDevice && (
            <button
              type="button"
              className="quick-link-chip"
              data-testid="feed-pin-anchor-btn"
              onClick={() => onPinDevice(device)}
            >
              <PinIcon size={14} />
              <span>{t('stage0ActionPin')}</span>
            </button>
          )}
        </div>
      ) : null}

      {lastActionLabel && (
        <div className="feed-action-echo" data-testid="feed-action-echo">
          <span className="echo-dot" />
          <span>{lastActionLabel}</span>
        </div>
      )}
    </aside>
  )
}
