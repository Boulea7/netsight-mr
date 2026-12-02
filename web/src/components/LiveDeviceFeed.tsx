import { useEffect, useRef, useState } from 'react'
import type { AestheticTheme, ConnectionMode, DeviceNode, HostTelemetry } from '../protocol/types'
import { DeviceKindIcon } from './Icons'

interface LiveDeviceFeedProps {
  device: DeviceNode
  host: HostTelemetry
  mode: ConnectionMode
  theme: AestheticTheme
  streamUrl?: string
  snapshotUrl?: string
  feedRef?: React.RefObject<HTMLDivElement | null>
  positionClass: string
  lastActionLabel?: string
}

function drawProceduralFeed(
  ctx: CanvasRenderingContext2D,
  w: number,
  h: number,
  device: DeviceNode,
  host: HostTelemetry,
  theme: AestheticTheme,
  tSec: number,
  snapshotFlash: number,
): void {
  const isCyber = theme === 'cyber-optics'
  const bg = isCyber ? '#071019' : '#0e1b29'
  const primary = isCyber ? '#36e5ff' : '#38bdf8'
  const accent = isCyber ? '#ffae2b' : '#2dd4bf'
  const warn = '#ff4b6e'
  const dimFactor = device.state.dimmed ? 0.56 : 1.0

  ctx.save()
  ctx.fillStyle = bg
  ctx.fillRect(0, 0, w, h)

  // Subtle spatial grid
  ctx.strokeStyle = isCyber ? 'rgba(54, 229, 255, 0.08)' : 'rgba(56, 189, 248, 0.1)'
  ctx.lineWidth = 1
  for (let x = 24; x < w; x += 28) {
    ctx.beginPath()
    ctx.moveTo(x, 0)
    ctx.lineTo(x, h)
    ctx.stroke()
  }
  for (let y = 24; y < h; y += 24) {
    ctx.beginPath()
    ctx.moveTo(0, y)
    ctx.lineTo(w, y)
    ctx.stroke()
  }

  ctx.globalAlpha = dimFactor

  if (device.state.isolated) {
    // Air-gap quarantine screen
    ctx.strokeStyle = 'rgba(255, 75, 110, 0.25)'
    ctx.lineWidth = 10
    for (let i = -h; i < w + h; i += 28) {
      ctx.beginPath()
      ctx.moveTo(i, 0)
      ctx.lineTo(i - h, h)
      ctx.stroke()
    }
    ctx.fillStyle = 'rgba(18, 8, 14, 0.78)'
    ctx.fillRect(24, h / 2 - 34, w - 48, 68)
    ctx.strokeStyle = warn
    ctx.lineWidth = 1.5
    ctx.strokeRect(24, h / 2 - 34, w - 48, 68)

    ctx.fillStyle = warn
    ctx.font = '700 13px ui-monospace, SFMono-Regular, Menlo, monospace'
    ctx.textAlign = 'center'
    ctx.fillText('AIR-GAP QUARANTINE ACTIVE', w / 2, h / 2 - 6)
    ctx.fillStyle = '#f8d0d8'
    ctx.font = '600 10.5px ui-monospace, SFMono-Regular, Menlo, monospace'
    ctx.fillText(`${device.id.toUpperCase()} · HOLD TO RESTORE`, w / 2, h / 2 + 16)
    ctx.textAlign = 'left'
    ctx.restore()
    return
  }

  if (device.kind === 'workstation') {
    // Terminal + dual telemetry sparklines
    ctx.fillStyle = 'rgba(54, 229, 255, 0.12)'
    ctx.fillRect(0, 0, w, 24)
    ctx.fillStyle = primary
    ctx.font = '600 11px ui-monospace, SFMono-Regular, Menlo, monospace'
    ctx.fillText(`STUDIO-TTY // ${String(device.metrics.active_app ?? host.active_app).slice(0, 26)}`, 10, 16)

    const lines = [
      `$ netsight-bridge --telemetry --stream 60fps`,
      `cpu=${(device.metrics.cpu_percent ?? host.cpu_percent).toFixed(1)}%  gpu=${host.gpu_percent.toFixed(1)}%  temp=${(device.metrics.thermal_c ?? host.thermal_c).toFixed(1)}C`,
      `bus=${device.metrics.audio_route ?? 'Studio Monitors'}  luma=${device.metrics.brightness_pct ?? 84}%`,
      device.state.last_telemetry_at
        ? `[PKT] telemetry dump verified @ ${device.state.last_telemetry_at.slice(11, 19)}`
        : `[NET] mesh link locked · rtt=${device.latency_ms.toFixed(1)}ms`,
    ]
    ctx.font = '500 10.5px ui-monospace, SFMono-Regular, Menlo, monospace'
    lines.forEach((line, idx) => {
      ctx.fillStyle = idx === 3 && device.state.last_telemetry_at ? accent : '#cfe9f7'
      ctx.fillText(line, 10, 42 + idx * 17)
    })

    // Live CPU + GPU dual sparkline
    const baseY = h - 18
    ctx.beginPath()
    for (let x = 10; x < w - 10; x += 6) {
      const n = x / 34
      const y = baseY - 26 - Math.sin(n + tSec * 2.4) * 10 - Math.cos(n * 1.9 - tSec) * 6
      if (x === 10) ctx.moveTo(x, y)
      else ctx.lineTo(x, y)
    }
    ctx.strokeStyle = primary
    ctx.lineWidth = 2
    ctx.stroke()

    ctx.beginPath()
    for (let x = 10; x < w - 10; x += 6) {
      const n = x / 28
      const y = baseY - 14 - Math.cos(n + tSec * 1.8) * 8 - Math.sin(n * 2.3 + tSec) * 4
      if (x === 10) ctx.moveTo(x, y)
      else ctx.lineTo(x, y)
    }
    ctx.strokeStyle = accent
    ctx.lineWidth = 1.6
    ctx.stroke()
  } else if (device.kind === 'media') {
    // 28-bar audio spectrum analyzer + waveform
    ctx.fillStyle = primary
    ctx.font = '600 11px ui-monospace, SFMono-Regular, Menlo, monospace'
    ctx.fillText(`BUS // ${String(device.metrics.audio_route ?? 'Nearfield XLR').toUpperCase()}`, 10, 18)
    ctx.fillStyle = accent
    ctx.fillText(String(device.metrics.active_track ?? host.active_track).slice(0, 32), 10, 34)

    const bars = 26
    const barGap = 3
    const barW = (w - 24 - barGap * (bars - 1)) / bars
    for (let i = 0; i < bars; i++) {
      const energy =
        0.22 +
        0.55 * Math.abs(Math.sin(tSec * 3.8 + i * 0.42)) *
          (0.65 + 0.35 * Math.cos(tSec * 1.7 - i * 0.25))
      const bh = Math.max(8, energy * (h - 76))
      const x = 12 + i * (barW + barGap)
      const y = h - 22 - bh
      const grad = ctx.createLinearGradient(x, y, x, h - 22)
      grad.addColorStop(0, device.state.audio_routed ? accent : primary)
      grad.addColorStop(1, 'rgba(54, 229, 255, 0.18)')
      ctx.fillStyle = grad
      ctx.fillRect(x, y, barW, bh)
    }

    // Center phase wave
    ctx.beginPath()
    for (let x = 12; x < w - 12; x += 4) {
      const y = h - 12 + Math.sin(x * 0.08 + tSec * 6) * 4.5
      if (x === 12) ctx.moveTo(x, y)
      else ctx.lineTo(x, y)
    }
    ctx.strokeStyle = accent
    ctx.lineWidth = 1.5
    ctx.stroke()
  } else if (device.kind === 'smart_node') {
    // Luminaire curve & Kelvin temperature bar
    const bright = Number(device.metrics.brightness_pct ?? 92)
    const kelvin = Number(device.metrics.color_temp_k ?? 4400)
    const watts = Number(device.metrics.power_watts ?? 26.4)

    // Radiant light-bar arc simulation
    const glow = ctx.createRadialGradient(w / 2, 54, 8, w / 2, 54, 118)
    glow.addColorStop(
      0,
      device.state.dimmed ? 'rgba(255, 174, 43, 0.46)' : 'rgba(130, 230, 255, 0.48)',
    )
    glow.addColorStop(1, 'rgba(7, 16, 25, 0)')
    ctx.fillStyle = glow
    ctx.fillRect(0, 0, w, h)

    ctx.fillStyle = primary
    ctx.font = '600 11px ui-monospace, SFMono-Regular, Menlo, monospace'
    ctx.fillText(`MATTER LUMINA // ${bright}% · ${kelvin}K · ${watts.toFixed(1)}W`, 10, 18)

    // Light bar strip
    ctx.fillStyle = device.state.dimmed ? '#ffae2b' : '#bdf4ff'
    ctx.fillRect(28, 44, w - 56, 12)
    ctx.strokeStyle = primary
    ctx.strokeRect(24, 40, w - 48, 20)

    // Dimming curve spline
    ctx.beginPath()
    for (let x = 14; x < w - 14; x += 6) {
      const p = (x - 14) / (w - 28)
      const amp = (bright / 100) * 42
      const y = h - 22 - amp * (0.68 + 0.32 * Math.sin(p * Math.PI * 2 + tSec * 1.4))
      if (x === 14) ctx.moveTo(x, y)
      else ctx.lineTo(x, y)
    }
    ctx.strokeStyle = device.state.dimmed ? accent : primary
    ctx.lineWidth = 2.2
    ctx.stroke()
  } else {
    // Camera uplink optical wireframe + target tracking + timecode
    ctx.strokeStyle = 'rgba(54, 229, 255, 0.36)'
    ctx.lineWidth = 1.2
    // Perspective room wireframe
    ctx.strokeRect(58, 34, w - 116, h - 68)
    ctx.beginPath()
    ctx.moveTo(0, 0)
    ctx.lineTo(58, 34)
    ctx.moveTo(w, 0)
    ctx.lineTo(w - 58, 34)
    ctx.moveTo(0, h)
    ctx.lineTo(58, h - 34)
    ctx.moveTo(w, h)
    ctx.lineTo(w - 58, h - 34)
    ctx.stroke()

    // Moving optical tracking box
    const boxX = w / 2 - 36 + Math.sin(tSec * 1.1) * 34
    const boxY = h / 2 - 24 + Math.cos(tSec * 0.9) * 10
    ctx.strokeStyle = accent
    ctx.lineWidth = 1.6
    ctx.strokeRect(boxX, boxY, 72, 46)
    ctx.fillStyle = accent
    ctx.font = '600 9.5px ui-monospace, SFMono-Regular, Menlo, monospace'
    ctx.fillText('OBJ-01 99.2%', boxX + 3, boxY - 4)

    // REC indicator & SMPTE timecode
    const blink = Math.floor(tSec * 2) % 2 === 0
    if (blink) {
      ctx.fillStyle = warn
      ctx.beginPath()
      ctx.arc(16, 15, 4, 0, Math.PI * 2)
      ctx.fill()
    }
    ctx.fillStyle = '#e6f7ff'
    ctx.font = '600 10.5px ui-monospace, SFMono-Regular, Menlo, monospace'
    const frames = Math.floor((tSec * 60) % 60)
      .toString()
      .padStart(2, '0')
    const secs = Math.floor(tSec % 60)
      .toString()
      .padStart(2, '0')
    ctx.fillText(`REC 4K60  00:14:${secs}:${frames}`, 26, 19)
    ctx.fillStyle = primary
    ctx.fillText(`${Number(device.metrics.bitrate_mbps ?? 18.4).toFixed(1)} Mbps`, w - 76, 19)
  }

  // Animated scanline sweep bar
  const scanY = (tSec * 52) % h
  const scanGrad = ctx.createLinearGradient(0, scanY - 12, 0, scanY + 2)
  scanGrad.addColorStop(0, 'rgba(54, 229, 255, 0)')
  scanGrad.addColorStop(1, isCyber ? 'rgba(54, 229, 255, 0.2)' : 'rgba(56, 189, 248, 0.16)')
  ctx.fillStyle = scanGrad
  ctx.fillRect(0, scanY - 12, w, 14)

  // Snapshot flash feedback
  if (snapshotFlash > 0) {
    ctx.strokeStyle = 'rgba(235, 250, 255, 0.96)'
    ctx.lineWidth = 4
    ctx.strokeRect(2, 2, w - 4, h - 4)
    ctx.fillStyle = `rgba(54, 229, 255, ${0.22 * snapshotFlash})`
    ctx.fillRect(0, 0, w, h)
    ctx.fillStyle = '#e8fbff'
    ctx.font = '700 11px ui-monospace, SFMono-Regular, Menlo, monospace'
    ctx.fillText('SNAPSHOT CAPTURED', w - 134, h - 10)
  }

  ctx.restore()
}

export function LiveDeviceFeed({
  device,
  host,
  mode,
  theme,
  streamUrl,
  snapshotUrl,
  feedRef,
  positionClass,
  lastActionLabel,
}: LiveDeviceFeedProps) {
  const canvasRef = useRef<HTMLCanvasElement | null>(null)
  const [streamError, setStreamError] = useState(false)
  const [snapshotFlash, setSnapshotFlash] = useState(0)

  useEffect(() => {
    setStreamError(false)
  }, [device.id, mode, streamUrl])

  useEffect(() => {
    if (!device.state.last_snapshot_at) return
    setSnapshotFlash(1)
    const timer = setTimeout(() => setSnapshotFlash(0), 900)
    return () => clearTimeout(timer)
  }, [device.state.last_snapshot_at])

  const useLiveMjpeg = mode === 'bridge' && Boolean(streamUrl) && !streamError

  useEffect(() => {
    if (useLiveMjpeg) return
    const canvas = canvasRef.current
    if (!canvas) return
    let ctx: CanvasRenderingContext2D | null = null
    try {
      ctx = canvas.getContext('2d')
    } catch {
      return
    }
    if (!ctx) return

    let rafId = 0
    const startMs = performance.now()
    const renderFrame = (now: number) => {
      const tSec = (now - startMs) / 1000
      drawProceduralFeed(ctx!, canvas.width, canvas.height, device, host, theme, tSec, snapshotFlash)
      rafId = requestAnimationFrame(renderFrame)
    }
    // Render one immediate frame synchronously for deterministic tests/screenshots
    drawProceduralFeed(ctx, canvas.width, canvas.height, device, host, theme, 1.2, snapshotFlash)
    rafId = requestAnimationFrame(renderFrame)
    return () => cancelAnimationFrame(rafId)
  }, [device, host, theme, useLiveMjpeg, snapshotFlash])

  const primaryMetric =
    device.kind === 'workstation'
      ? `CPU ${(device.metrics.cpu_percent ?? host.cpu_percent).toFixed(0)}%`
      : device.kind === 'media'
        ? `LVL ${Number(device.metrics.audio_db ?? -11.4).toFixed(1)} dB`
        : device.kind === 'smart_node'
          ? `LUMA ${Number(device.metrics.brightness_pct ?? 92)}%`
          : `RATE ${Number(device.metrics.bitrate_mbps ?? 18.4).toFixed(1)} Mbps`

  const secondaryMetric =
    device.kind === 'smart_node'
      ? `${Number(device.metrics.color_temp_k ?? 4400)}K`
      : `${Number(device.metrics.thermal_c ?? host.thermal_c).toFixed(1)}°C`

  const tertiaryMetric =
    device.kind === 'media'
      ? String(device.metrics.audio_route ?? 'XLR')
      : device.kind === 'camera'
        ? `${Number(device.metrics.fps ?? 60)} FPS`
        : device.kind === 'smart_node'
          ? `${Number(device.metrics.power_watts ?? 26.4).toFixed(1)}W`
          : `LUMA ${Number(device.metrics.brightness_pct ?? 84)}%`

  return (
    <aside
      ref={feedRef}
      className={`live-device-feed glass-hud ${positionClass}`}
      data-testid="live-device-feed"
      enable-xr
      aria-label={`Live feed for ${device.name}`}
    >
      <div className="feed-header">
        <div className="feed-title-group">
          <span className="feed-icon-badge">
            <DeviceKindIcon kind={device.kind} size={18} />
          </span>
          <div>
            <div className="feed-title">{device.name}</div>
            <div className="feed-subtitle">
              {device.spatial.zone} · {useLiveMjpeg ? 'MJPEG STREAM' : 'LIVE FEED'}
            </div>
          </div>
        </div>
        <span className={`status-chip status-${device.status}`}>
          {device.status.toUpperCase()}
        </span>
      </div>

      <div className="feed-viewport">
        {useLiveMjpeg ? (
          <img
            className="feed-mjpeg"
            src={streamUrl}
            alt={`Live MJPEG stream from ${device.name}`}
            onError={() => setStreamError(true)}
          />
        ) : (
          <canvas
            ref={canvasRef}
            className="feed-canvas"
            width={320}
            height={176}
            aria-label={`Live procedural stream for ${device.name}`}
          />
        )}
        {snapshotUrl && mode === 'bridge' && streamError && (
          <span className="feed-fallback-tag">FALLBACK SIM RENDER</span>
        )}
      </div>

      <div className="feed-metrics-row">
        <span className="metric-pill">{primaryMetric}</span>
        <span className="metric-pill">{secondaryMetric}</span>
        <span className="metric-pill">{tertiaryMetric}</span>
      </div>

      {lastActionLabel && (
        <div className="feed-action-echo" data-testid="feed-action-echo">
          <span className="echo-dot" />
          <span>{lastActionLabel}</span>
        </div>
      )}
    </aside>
  )
}
